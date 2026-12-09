// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// windowFuncs are the wired window functions; keep in lockstep with the applyWindow switch.
var windowFuncs = []string{"ROW_NUMBER", "RANK", "DENSE_RANK", "NTILE", "PERCENT_RANK", "CUME_DIST", "LAG", "LEAD", "FIRST_VALUE", "LAST_VALUE", "PERCENTILE_CONT", "PERCENTILE_DISC", "SUM", "AVG", "COUNT", "COUNT_BIG", "MIN", "MAX", "STDEV", "STDEVP", "VAR", "VARP"}

// WindowFuncNames returns the wired window-function names, sorted.
func WindowFuncNames() []string {
	out := append([]string(nil), windowFuncs...)
	sort.Strings(out)
	return out
}

// materializeWindows computes each window function of the select list and the ORDER BY, however deep in an expression, into a synthetic appended column and rewrites its place to read that column, so projection and the expressions around it pick it up like any other column.
func materializeWindows(cols []catalog.Column, idx map[string]int, rows [][]any, sel []tds.SelectItem, order []tds.OrderItem, env *Env) ([]catalog.Column, [][]any, []tds.SelectItem, []tds.OrderItem, error) {
	var lift windowLift
	newSel := make([]tds.SelectItem, len(sel))
	for k, it := range sel {
		switch {
		case it.Window != nil:
			newSel[k] = tds.SelectItem{Column: lift.add(it.Window), Alias: it.Alias}
			env.markKind(newSel[k].Column, env.windowKind(it.Window))
		case it.Expr != nil:
			it.Expr = lift.value(it.Expr)
			newSel[k] = it
		default:
			newSel[k] = it
		}
	}
	newOrder := order
	for i, o := range order {
		if o.Expr == nil {
			continue
		}
		if e := lift.value(o.Expr); e != o.Expr {
			if &newOrder[0] == &order[0] {
				newOrder = append([]tds.OrderItem{}, order...)
			}
			newOrder[i].Expr = e
		}
	}
	if len(lift.defs) == 0 {
		return cols, rows, sel, order, nil
	}
	newCols := append([]catalog.Column{}, cols...)
	out := make([][]any, len(rows))
	for r := range rows {
		out[r] = append([]any{}, rows[r]...)
	}
	for _, d := range lift.defs {
		vals, err := computeWindow(d.spec, idx, rows, env)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		wt := windowColType(d.spec, cols, idx)
		wt.NonNull, wt.Nullable = false, true
		newCols = append(newCols, catalog.Column{Name: d.name, Type: wt})
		for r := range out {
			out[r] = append(out[r], vals[r])
		}
	}
	return newCols, out, newSel, newOrder, nil
}

func windowColType(w *tds.WindowSpec, cols []catalog.Column, idx map[string]int) types.Type {
	switch w.Func {
	case "ROW_NUMBER", "RANK", "DENSE_RANK", "NTILE":
		return types.Type{Kind: types.Int64}
	case "PERCENT_RANK", "CUME_DIST", "PERCENTILE_CONT", "PERCENTILE_DISC":
		return types.Type{Kind: types.Float64}
	case "LAG", "LEAD", "FIRST_VALUE", "LAST_VALUE", "MIN", "MAX":
		if len(w.Args) > 0 {
			return exprType(w.Args[0], cols, idx)
		}
	case "COUNT":
		return types.Type{Kind: types.Int32}
	case "COUNT_BIG":
		return types.Type{Kind: types.Int64}
	case "STDEV", "STDEVP", "VAR", "VARP":
		return types.Type{Kind: types.Float64}
	case "SUM", "AVG":
		if len(w.Args) > 0 {
			fn := tds.AggSum
			if w.Func == "AVG" {
				fn = tds.AggAvg
			}
			return sumType(fn, exprType(w.Args[0], cols, idx))
		}
		return types.Type{Kind: types.Float64}
	}
	return types.Type{Kind: types.String, MaxLen: 4000}
}

// computeWindow returns one value per input row (indexed by original position): partition the rows,
// order each partition, then apply the function over that ordered sequence.
func computeWindow(w *tds.WindowSpec, idx map[string]int, rows [][]any, env *Env) ([]any, error) {
	args, err := readWindowArgs(w, idx, env)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(rows))
	pIdx := make([]int, 0, len(w.PartitionBy))
	for k, pc := range w.PartitionBy {
		if k < len(w.PartitionExprs) && w.PartitionExprs[k] != nil {
			pIdx = append(pIdx, -1)
			continue
		}
		i, ok := resolveCol(idx, pc)
		if !ok {
			return nil, fmt.Errorf("exec: unknown PARTITION BY column %q", pc)
		}
		pIdx = append(pIdx, i)
	}
	partitions := map[string][]int{}
	var order []string
	pNat, pExact := partNationals(w, pIdx, env), partExact(w, pIdx, env)
	for r := range rows {
		key, err := partKey(rows[r], pIdx, w.PartitionExprs, idx, pExact, pNat, env)
		if err != nil {
			return nil, err
		}
		if _, ok := partitions[key]; !ok {
			order = append(order, key)
		}
		partitions[key] = append(partitions[key], r)
	}
	for _, key := range order {
		members := partitions[key]
		if err := orderMembers(members, rows, idx, w.OrderBy, env); err != nil {
			return nil, err
		}
		if err := applyWindow(w, args, members, rows, idx, env, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// partExact is for each PARTITION BY term whether a COLLATE written in it tells its texts apart by case; nil where none does.
func partExact(w *tds.WindowSpec, pIdx []int, env *Env) []bool {
	var out []bool
	for k := range pIdx {
		expr := k < len(w.PartitionExprs) && w.PartitionExprs[k] != nil
		if expr && env.operandKind(w.PartitionExprs[k]) != collNone || !expr && k < len(w.PartitionBy) && env.kindOfCol(w.PartitionBy[k]) != collNone {
			if out == nil {
				out = make([]bool, len(pIdx))
			}
			out[k] = true
		}
	}
	return out
}

// partNationals is for each PARTITION BY term whether it is an nvarchar; nil where none is.
func partNationals(w *tds.WindowSpec, pIdx []int, env *Env) []bool {
	var out []bool
	for k, pc := range w.PartitionBy {
		var ve *tds.ValueExpr
		if k < len(w.PartitionExprs) {
			ve = w.PartitionExprs[k]
		}
		if k < len(pIdx) && nationalOperand(env, ve, pc) {
			if out == nil {
				out = make([]bool, len(pIdx))
			}
			out[k] = true
		}
	}
	return out
}

func partKey(row []any, pIdx []int, exprs []*tds.ValueExpr, idx map[string]int, exact, national []bool, env *Env) (string, error) {
	if len(pIdx) == 0 {
		return "__all__", nil
	}
	parts := make([]any, len(pIdx))
	for i, ci := range pIdx {
		if ci >= 0 {
			parts[i] = row[ci]
			continue
		}
		v, err := evalValue(idx, row, exprs[i], env)
		if err != nil {
			return "", err
		}
		parts[i] = v
	}
	return fold.RowKeyKinds(parts, exact, national), nil
}

// orderMembers stably sorts the partition's row indices by the window ORDER BY.
func orderMembers(members []int, rows [][]any, idx map[string]int, order []tds.OrderItem, env *Env) error {
	if len(order) == 0 {
		return nil
	}
	keys := make([][]any, len(members))
	for i, m := range members {
		k, err := windowOrderKey(rows[m], idx, order, env)
		if err != nil {
			return err
		}
		keys[i] = k
	}
	type pair struct {
		m   int
		key []any
	}
	pairs := make([]pair, len(members))
	for i := range members {
		pairs[i] = pair{members[i], keys[i]}
	}
	sort.SliceStable(pairs, func(a, b int) bool {
		for j, o := range order {
			c := orderCompare(pairs[a].key[j], pairs[b].key[j], o.CaseSensitive, false, env.orderKind(o), env.orderNational(o))
			if c == 0 {
				continue
			}
			if o.Desc {
				return c > 0
			}
			return c < 0
		}
		return false
	})
	for i := range pairs {
		members[i] = pairs[i].m
	}
	return nil
}

func windowOrderKey(row []any, idx map[string]int, order []tds.OrderItem, env *Env) ([]any, error) {
	k := make([]any, len(order))
	for j, o := range order {
		if o.Expr != nil {
			v, err := evalValue(idx, row, o.Expr, env)
			if err != nil {
				return nil, err
			}
			k[j] = v
			continue
		}
		i, ok := resolveCol(idx, o.Column)
		if !ok {
			return nil, fmt.Errorf("exec: unknown ORDER BY column %q in OVER", o.Column)
		}
		k[j] = row[i]
	}
	return k, nil
}

// applyWindow assigns the function value to out[origRowIndex] for each member of an ordered partition.
func applyWindow(w *tds.WindowSpec, args *windowArgs, members []int, rows [][]any, idx map[string]int, env *Env, out []any) error {
	switch w.Func {
	case "ROW_NUMBER":
		for i, m := range members {
			out[m] = int64(i + 1)
		}
	case "RANK", "DENSE_RANK":
		dense := w.Func == "DENSE_RANK"
		rank := int64(1)
		nat := orderNationals(w.OrderBy, env)
		for i, m := range members {
			if i > 0 {
				ka, err := windowOrderKey(rows[members[i-1]], idx, w.OrderBy, env)
				if err != nil {
					return err
				}
				kb, err := windowOrderKey(rows[m], idx, w.OrderBy, env)
				if err != nil {
					return err
				}
				if !keysEqual(ka, kb, w.OrderBy, nat) {
					if dense {
						rank++
					} else {
						rank = int64(i + 1)
					}
				}
			}
			out[m] = rank
		}
	case "PERCENT_RANK", "CUME_DIST":
		total := len(members)
		nat := orderNationals(w.OrderBy, env)
		keys := make([][]any, total)
		for i, m := range members {
			k, err := windowOrderKey(rows[m], idx, w.OrderBy, env)
			if err != nil {
				return err
			}
			keys[i] = k
		}
		for i := 0; i < total; {
			j := i
			for j+1 < total && keysEqual(keys[j+1], keys[i], w.OrderBy, nat) {
				j++
			}
			for t := i; t <= j; t++ {
				if w.Func == "CUME_DIST" {
					out[members[t]] = float64(j+1) / float64(total)
				} else if total <= 1 {
					out[members[t]] = float64(0)
				} else {
					out[members[t]] = float64(i) / float64(total-1)
				}
			}
			i = j + 1
		}
	case "NTILE":
		n := int(args.buckets)
		total := len(members)
		base, rem := total/n, total%n
		bucketSize := func(b int) int {
			if b <= rem {
				return base + 1
			}
			return base
		}
		bucket, left := 1, bucketSize(1)
		for _, m := range members {
			for left == 0 && bucket < n {
				bucket++
				left = bucketSize(bucket)
			}
			out[m] = int64(bucket)
			left--
		}
	case "FIRST_VALUE", "LAST_VALUE":
		first, last, err := frames(w, members, rows, idx, env)
		if err != nil {
			return err
		}
		cells, read := make([]any, len(members)), make([]bool, len(members))
		for i, m := range members {
			at := first[i]
			if w.Func == "LAST_VALUE" {
				at = last[i]
			}
			if first[i] > last[i] {
				out[m] = nil
				continue
			}
			if !read[at] {
				v, err := evalValue(idx, rows[members[at]], w.Args[0], env)
				if err != nil {
					return err
				}
				cells[at], read[at] = v, true
			}
			out[m] = cells[at]
		}
	case "LAG", "LEAD":
		return lagLead(w, args, members, rows, idx, env, out)
	case "PERCENTILE_CONT", "PERCENTILE_DISC":
		return percentileWindow(w, members, rows, idx, env, out)
	case "SUM", "AVG", "COUNT", "COUNT_BIG", "MIN", "MAX", "STDEV", "STDEVP", "VAR", "VARP":
		return aggWindow(w, members, rows, idx, env, out)
	default:
		return fmt.Errorf("exec: unsupported window function %q", w.Func)
	}
	return nil
}

// aggWindow computes a windowed aggregate over the frame of each row: the rows up to the last peer with an ORDER BY and no frame clause, the whole partition without an ORDER BY, else the frame the clause names.
func aggWindow(w *tds.WindowSpec, members []int, rows [][]any, idx map[string]int, env *Env, out []any) error {
	first, last, err := frames(w, members, rows, idx, env)
	if err != nil {
		return err
	}
	countStar := len(w.Args) == 0
	vals := make([]any, len(members))
	if !countStar {
		for i, m := range members {
			v, err := evalValue(idx, rows[m], w.Args[0], env)
			if err != nil {
				return err
			}
			vals[i] = v
		}
	}
	fn := tds.AggSum
	if w.Func == "AVG" {
		fn = tds.AggAvg
	}
	var newAcc func() frameAcc
	switch class := windowSumClass(w, vals, env); {
	case (w.Func == "SUM" || w.Func == "AVG") && decimalCells(vals):
		money := ""
		if len(w.Args) == 1 && env != nil && env.plans != nil {
			money = moneyName(exprType(w.Args[0], env.srcCols, env.srcIdx))
		}
		newAcc = func() frameAcc {
			a := &decimalFrame{fn: fn}
			a.sum.money = money
			return a
		}
	case varWindow(w.Func):
		newAcc = func() frameAcc { return &varFrame{fn: varFuncs[w.Func]} }
	case class != 0:
		newAcc = func() frameAcc { return &wholeFrame{acc: wholeAcc{class: class}, fn: fn} }
	case w.Func == "COUNT" || w.Func == "COUNT_BIG":
		newAcc = func() frameAcc { return &countFrame{star: countStar} }
	case w.Func == "SUM" || w.Func == "AVG":
		newAcc = func() frameAcc { return &floatFrame{avg: w.Func == "AVG"} }
	default:
		national := len(w.Args) > 0 && nationalOperand(env, w.Args[0], "")
		coll := env.windowKind(w)
		newAcc = func() frameAcc { return &extremeFrame{min: w.Func == "MIN", national: national, coll: coll} }
	}
	return runFrames(first, last, vals, newAcc, out, members, env != nil && env.ArithNull)
}

var varFuncs = map[string]tds.AggFunc{"STDEV": tds.AggStdev, "STDEVP": tds.AggStdevp, "VAR": tds.AggVar, "VARP": tds.AggVarp}

func varWindow(name string) bool { _, ok := varFuncs[name]; return ok }

// windowSumClass is the class a SUM or AVG window sums its whole-number argument in, by the argument's static type; 0 for any other call, a count, or a cell that is no whole number.
func windowSumClass(w *tds.WindowSpec, vals []any, env *Env) wholeClass {
	if (w.Func != "SUM" && w.Func != "AVG") || len(w.Args) != 1 || env == nil || env.plans == nil {
		return 0
	}
	for _, v := range vals {
		if _, whole := asWhole(v); v != nil && !whole {
			return 0
		}
	}
	c := sumClass(exprType(w.Args[0], env.srcCols, env.srcIdx))
	if c.moneyName() != "" {
		return 0
	}
	return c
}

// decimalCells says every value of a partition that is not NULL is a decimal and one is: the window then sums them exactly, as the plain aggregate does.
func decimalCells(vals []any) bool {
	found := false
	for _, v := range vals {
		switch v.(type) {
		case nil:
		case sqlvalue.Decimal:
			found = true
		default:
			return false
		}
	}
	return found
}

// percentileWindow computes PERCENTILE_CONT/DISC over a partition and assigns the one result to every row.
func percentileWindow(w *tds.WindowSpec, members []int, rows [][]any, idx map[string]int, env *Env, out []any) error {
	if len(w.WithinGroup) == 0 {
		return fmt.Errorf("exec: %s requires WITHIN GROUP (ORDER BY …)", w.Func)
	}
	oc := w.WithinGroup[0]
	ci, ok := resolveCol(idx, oc.Column)
	if !ok {
		return fmt.Errorf("exec: unknown WITHIN GROUP column %q", oc.Column)
	}
	p, err := percentileFraction(w, env)
	if err != nil {
		return err
	}
	vals := make([]float64, 0, len(members))
	for _, m := range members {
		if v, ok := toFloatOk(rows[m][ci]); ok {
			vals = append(vals, v)
		}
	}
	if oc.Desc {
		sort.Sort(sort.Reverse(sort.Float64Slice(vals)))
	} else {
		sort.Float64s(vals)
	}
	var result any
	if len(vals) > 0 {
		if w.Func == "PERCENTILE_DISC" {
			result = percentileDisc(vals, p)
		} else {
			result = percentileCont(vals, p)
		}
	}
	for _, m := range members {
		out[m] = result
	}
	return nil
}

// percentileFraction reads the constant fraction as a float, as SQL Server does: NULL or outside 0 to 1 is Msg 8727, a column Msg 8726.
func percentileFraction(w *tds.WindowSpec, env *Env) (float64, error) {
	var v any
	if len(w.Args) > 0 {
		if env == nil {
			env = &Env{}
		}
		var err error
		v, err = evalValue(nil, nil, &tds.ValueExpr{Kind: tds.ValCast, Cast: "FLOAT", Left: w.Args[0]}, env)
		var se *sqlError
		if errors.As(err, &se) && se.number == 207 {
			return 0, &sqlError{8726, "Input parameter of " + w.Func + " function must be a constant."}
		}
		if err != nil {
			return 0, err
		}
	}
	p, ok := toFloatOk(v)
	if !ok || !(p >= 0 && p <= 1) {
		return 0, &sqlError{8727, "Input parameter of percentile function is outside of range [0, 1]."}
	}
	return p, nil
}

func percentileDisc(vals []float64, p float64) float64 {
	i := int(math.Ceil(p*float64(len(vals)))) - 1
	if i < 0 {
		i = 0
	}
	if i >= len(vals) {
		i = len(vals) - 1
	}
	return vals[i]
}

func percentileCont(vals []float64, p float64) float64 {
	n := len(vals)
	if n == 1 {
		return vals[0]
	}
	rank := p * float64(n-1)
	lo, hi := int(math.Floor(rank)), int(math.Ceil(rank))
	return vals[lo] + (rank-float64(lo))*(vals[hi]-vals[lo])
}

// orderNationals is for each term of an ORDER BY whether it sorts an nvarchar; nil where none does.
func orderNationals(order []tds.OrderItem, env *Env) []bool {
	var out []bool
	for i, o := range order {
		if env.orderNational(o) {
			if out == nil {
				out = make([]bool, len(order))
			}
			out[i] = true
		}
	}
	return out
}

func keysEqual(a, b []any, order []tds.OrderItem, national []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] == nil || b[i] == nil {
			if a[i] != nil || b[i] != nil {
				return false
			}
			continue
		}
		exact := i < len(order) && order[i].CaseSensitive
		if c, ok := compareCS(a[i], b[i], exact, i < len(national) && national[i]); !ok || c != 0 {
			return false
		}
	}
	return true
}
