// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"fmt"
	"math"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func IsAggregate(q *tds.Query) bool { return isAggregate(q) }

// HasDistinctAgg reports whether any select item is a DISTINCT aggregate (COUNT(DISTINCT col)).
func HasDistinctAgg(q *tds.Query) bool {
	for _, it := range q.Select {
		if it.AggDist || hasDistinctCall(it.Expr) {
			return true
		}
	}
	return false
}

func hasDistinctCall(ve *tds.ValueExpr) bool {
	if ve == nil || ve.Kind == tds.ValSubquery {
		return false
	}
	if ve.AggDist || hasDistinctCall(ve.Left) || hasDistinctCall(ve.Right) || hasDistinctCall(ve.Operand) || hasDistinctCall(ve.Else) {
		return true
	}
	for _, a := range ve.Args {
		if hasDistinctCall(a) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if hasDistinctCall(w.Match) || hasDistinctCall(w.Result) {
			return true
		}
	}
	return false
}

func isAggregate(q *tds.Query) bool {
	if len(q.GroupBy) > 0 || len(q.GroupingSets) > 0 || q.Having != nil {
		return true
	}
	for _, it := range q.Select {
		if it.Agg != tds.AggNone || (it.Window == nil && hasAggCall(it.Expr)) || (it.Window != nil && specHasAgg(it.Window)) {
			return true
		}
	}
	return false
}

// hasAggCall reports an aggregate call anywhere inside a scalar expression, such as UPPER(MIN(x)); a
// subquery's own aggregates belong to it.
func hasAggCall(ve *tds.ValueExpr) bool {
	if ve == nil || ve.Kind == tds.ValSubquery {
		return false
	}
	if ve.Kind == tds.ValFunc && aggFuncFromName(ve.Func) != tds.AggNone {
		return true
	}
	if ve.Kind == tds.ValWindow {
		return specHasAgg(ve.Window)
	}
	if hasAggCall(ve.Left) || hasAggCall(ve.Right) || hasAggCall(ve.Operand) || hasAggCall(ve.Else) {
		return true
	}
	for _, a := range ve.Args {
		if hasAggCall(a) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if hasAggCall(w.Match) || hasAggCall(w.Result) || exprHasAggCall(w.Cond) {
			return true
		}
	}
	return false
}

func exprHasAggCall(e *tds.Expr) bool {
	if e == nil {
		return false
	}
	for _, c := range append(append([]*tds.Expr{}, e.And...), e.Or...) {
		if exprHasAggCall(c) {
			return true
		}
	}
	if exprHasAggCall(e.Not) {
		return true
	}
	if e.Pred != nil {
		v, _ := e.Pred.Value.(*tds.ValueExpr)
		return hasAggCall(e.Pred.LeftExpr) || hasAggCall(v)
	}
	return false
}

// bindAggregates copies ve with every aggregate call replaced by its value over group, leaving an
// ordinary expression the row evaluator can finish. An aggregate over an expression evaluates it per row.
func bindAggregates(ve *tds.ValueExpr, idx map[string]int, group [][]any, env *Env) (*tds.ValueExpr, error) {
	if ve != nil && ve.Kind == tds.ValSubquery {
		sub, err := bindGroupSub(ve.Sub, idx, group, env)
		if err != nil || sub == ve.Sub {
			return ve, err
		}
		out := *ve
		out.Sub = sub
		return &out, nil
	}
	if ve == nil {
		return ve, nil
	}
	if lit, ok := env.groupSet().bind(ve); ok {
		return lit, nil
	}
	if ve.Kind == tds.ValFunc {
		if fn := aggFuncFromName(ve.Func); fn != tds.AggNone {
			if len(ve.AggOrder) > 0 {
				var err error
				if group, idx, err = sortedByOrder(group, idx, ve.AggOrder, env); err != nil {
					return nil, err
				}
			}
			arg, argIdx, rows := aggArg(ve.Args), idx, group
			if arg == "" && len(ve.Args) > 0 {
				arg, argIdx = "__arg", map[string]int{"__arg": 0}
				rows = make([][]any, len(group))
				for i, r := range group {
					v, err := evalValue(idx, r, ve.Args[0], env)
					if err != nil {
						return nil, err
					}
					rows[i] = []any{v}
				}
			}
			argNational, argColl := nationalOperand(env, nil, arg), collNone
			if arg == "__arg" {
				argNational = nationalOperand(env, ve.Args[0], "")
			}
			if len(ve.Args) > 0 {
				argColl = env.operandKind(ve.Args[0])
			}
			v, err := computeAgg(fn, arg, aggSep(ve.Args), argIdx, rows, ve.AggDist, uuidOperandOf(env, nil, arg), argNational, argColl, env.aggClass(ve))
			v, err = env.arithNull(v, err)
			if err != nil {
				return nil, err
			}
			lit := &tds.ValueExpr{Kind: tds.ValLit, Lit: v}
			if env == nil || env.plans == nil {
				return lit, nil
			}
			st := aggExprType(ve, env.srcCols, env.srcIdx)
			if _, whole := v.(int64); whole && (st.Kind == types.Int64 || st.Kind == types.Int32) {
				return &tds.ValueExpr{Kind: tds.ValCast, Cast: map[types.Kind]string{types.Int64: "BIGINT", types.Int32: "INT"}[st.Kind], Left: lit}, nil // a whole number keeps its type when its value is small
			}
			if _, dec := v.(sqlvalue.Decimal); dec && moneyName(st) != "" {
				return &tds.ValueExpr{Kind: tds.ValCast, Cast: strings.ToUpper(moneyName(st)), Left: lit}, nil // a money stays a money to the arithmetic around it
			}
			if _, when := v.(time.Time); when && st.Kind == types.Time && st.Name != "" {
				return &tds.ValueExpr{Kind: tds.ValCast, Cast: strings.ToUpper(st.Name), CastLen: st.Scale, Left: lit}, nil // a date stays a date to a CAST or CONVERT
			}
			if _, when := v.(time.Time); when && st.Kind == types.Time {
				lit.LitType = &st // a time a store gave stays a time to the arithmetic around it
			}
			return lit, nil
		}
	}
	out := *ve
	var err error
	if out.Left, err = bindAggregates(ve.Left, idx, group, env); err != nil {
		return nil, err
	}
	if out.Right, err = bindAggregates(ve.Right, idx, group, env); err != nil {
		return nil, err
	}
	if out.Operand, err = bindAggregates(ve.Operand, idx, group, env); err != nil {
		return nil, err
	}
	if out.Else, err = bindAggregates(ve.Else, idx, group, env); err != nil {
		return nil, err
	}
	if ve.Args != nil {
		out.Args = make([]*tds.ValueExpr, len(ve.Args))
		for i, a := range ve.Args {
			if out.Args[i], err = bindAggregates(a, idx, group, env); err != nil {
				return nil, err
			}
		}
	}
	if ve.Whens != nil {
		out.Whens = make([]tds.CaseWhen, len(ve.Whens))
		for i, w := range ve.Whens {
			nw := w
			if nw.Match, err = bindAggregates(w.Match, idx, group, env); err != nil {
				return nil, err
			}
			if nw.Result, err = bindAggregates(w.Result, idx, group, env); err != nil {
				return nil, err
			}
			if nw.Cond, err = bindAggExpr(w.Cond, idx, group, env); err != nil {
				return nil, err
			}
			out.Whens[i] = nw
		}
	}
	return &out, nil
}

func bindAggExpr(e *tds.Expr, idx map[string]int, group [][]any, env *Env) (*tds.Expr, error) {
	if e == nil || !exprHasAggCall(e) && env.groupSet() == nil {
		return e, nil
	}
	out := *e
	var err error
	bindList := func(in []*tds.Expr) ([]*tds.Expr, error) {
		if in == nil {
			return nil, nil
		}
		list := make([]*tds.Expr, len(in))
		for i, c := range in {
			if list[i], err = bindAggExpr(c, idx, group, env); err != nil {
				return nil, err
			}
		}
		return list, nil
	}
	if out.And, err = bindList(e.And); err != nil {
		return nil, err
	}
	if out.Or, err = bindList(e.Or); err != nil {
		return nil, err
	}
	if out.Not, err = bindAggExpr(e.Not, idx, group, env); err != nil {
		return nil, err
	}
	if e.Pred != nil {
		pred := *e.Pred
		if pred.Sub, err = bindGroupSub(e.Pred.Sub, idx, group, env); err != nil {
			return nil, err
		}
		if pred.LeftExpr, err = bindAggregates(e.Pred.LeftExpr, idx, group, env); err != nil {
			return nil, err
		}
		if v, ok := e.Pred.Value.(*tds.ValueExpr); ok {
			if pred.Value, err = bindAggregates(v, idx, group, env); err != nil {
				return nil, err
			}
		}
		out.Pred = &pred
	}
	return &out, nil
}

// aggExprType types a select expression holding aggregates by standing each call in for its result.
func aggExprType(ve *tds.ValueExpr, cols []catalog.Column, idx map[string]int) types.Type {
	var stand func(*tds.ValueExpr) *tds.ValueExpr
	stand = func(v *tds.ValueExpr) *tds.ValueExpr {
		if v == nil || v.Kind != tds.ValFunc {
			if v != nil && (v.Left != nil || v.Right != nil || len(v.Args) > 0) {
				c := *v
				c.Left, c.Right = stand(v.Left), stand(v.Right)
				if v.Args != nil {
					c.Args = make([]*tds.ValueExpr, len(v.Args))
					for i, a := range v.Args {
						c.Args[i] = stand(a)
					}
				}
				return &c
			}
			return v
		}
		switch aggFuncFromName(v.Func) {
		case tds.AggNone:
			c := *v
			c.Args = make([]*tds.ValueExpr, len(v.Args))
			for i, a := range v.Args {
				c.Args[i] = stand(a)
			}
			return &c
		case tds.AggSum, tds.AggAvg:
			if len(v.Args) == 1 {
				switch t := sumType(aggFuncFromName(v.Func), exprType(v.Args[0], cols, idx)); t.Kind {
				case types.Decimal:
					if moneyName(t) != "" {
						return &tds.ValueExpr{Kind: tds.ValCast, Cast: "MONEY", Left: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(0)}}
					}
					zero := sqlvalue.NewDecimal(new(big.Int), t.Precision, t.Scale)
					return &tds.ValueExpr{Kind: tds.ValLit, Lit: float64(0), Dec: &zero}
				case types.Int32:
					return &tds.ValueExpr{Kind: tds.ValCast, Cast: "INT", Left: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(0)}}
				case types.Int64:
					return &tds.ValueExpr{Kind: tds.ValCast, Cast: "BIGINT", Left: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(0)}}
				}
			}
			return &tds.ValueExpr{Kind: tds.ValLit, Lit: float64(0)}
		case tds.AggCountBig, tds.AggApproxCountDistinct:
			return &tds.ValueExpr{Kind: tds.ValCast, Cast: "BIGINT", Left: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(0)}}
		case tds.AggCount, tds.AggChecksumAgg:
			return &tds.ValueExpr{Kind: tds.ValCast, Cast: "INT", Left: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(0)}}
		case tds.AggMin, tds.AggMax:
			if len(v.Args) > 0 && v.Args[0].Kind != tds.ValCol || len(v.Args) > 0 && v.Args[0].Col != "*" {
				return stand(v.Args[0])
			}
			return &tds.ValueExpr{Kind: tds.ValLit, Lit: ""}
		case tds.AggStringAgg:
			return &tds.ValueExpr{Kind: tds.ValLit, Lit: ""}
		default:
			return &tds.ValueExpr{Kind: tds.ValLit, Lit: float64(0)}
		}
	}
	return exprType(stand(ve), cols, idx)
}

type aggregated struct {
	row   []any
	group [][]any
	env   *Env // the evaluator with the grouping set of the group, for its HAVING and ORDER BY
}

func aggregate(cols []catalog.Column, idx map[string]int, rows [][]any, q *tds.Query, env *Env) (tds.Rows, error) {
	outCols, err := groupedOutCols(cols, idx, q)
	if err != nil {
		return nil, err
	}

	universe := make(map[string]bool, len(q.GroupBy))
	for _, g := range q.GroupBy {
		universe[g] = true
	}
	sets := q.GroupingSets
	if len(sets) == 0 {
		sets = [][]string{q.GroupBy}
	}

	classes := aggClasses(cols, idx, q.Select)
	var rowsOut []aggregated
	for _, set := range sets {
		setRows, err := groupOneSet(cols, idx, rows, q.Select, set, universe, q.GroupExprs, q.GroupByCaseSensitive, classes, env)
		if err != nil {
			return nil, err
		}
		rowsOut = append(rowsOut, setRows...)
	}

	outIdx := indexCols(outCols)

	// HAVING is evaluated in the group context: aggregate calls compute over the group, alias and
	// grouped-column references resolve against the aggregated output row.
	if q.Having != nil {
		var kept []aggregated
		having := groupKeysFirst(q.Having)
		for _, ar := range rowsOut {
			ok, err := evalAggExpr(idx, ar.group, outIdx, ar.row, having, ar.env)
			if err != nil {
				return nil, err
			}
			if ok {
				kept = append(kept, ar)
			}
		}
		rowsOut = kept
	}

	if q.Distinct {
		seen := make(map[string]bool, len(rowsOut))
		kept := rowsOut[:0]
		exact := aggExact(q.Select, env)
		for _, ar := range rowsOut {
			if k := fold.RowKeyKinds(ar.row, exact, nationalCols(outCols)); !seen[k] {
				seen[k] = true
				kept = append(kept, ar)
			}
		}
		rowsOut = kept
	}

	for _, o := range q.OrderBy {
		if err := orderPositionError(o, len(outCols)); err != nil {
			return nil, err
		}
	}
	var sortedKeys [][]any
	orderNat := aggOrderNationals(q.OrderBy, outCols, outIdx, env)
	orderKinds := aggOrderKinds(q.OrderBy, q.Select, env)
	if len(q.OrderBy) > 0 {
		keys := make([][]any, len(rowsOut))
		for i, ar := range rowsOut {
			k := make([]any, len(q.OrderBy))
			for j, o := range q.OrderBy {
				kv, err := aggOrderKey(idx, outIdx, ar.group, ar.row, o, ar.env)
				if err != nil {
					return nil, err
				}
				k[j] = kv
			}
			keys[i] = k
		}
		perm := make([]int, len(rowsOut))
		for i := range perm {
			perm[i] = i
		}
		sort.SliceStable(perm, func(a, b int) bool {
			for j, o := range q.OrderBy {
				c := orderCompare(keys[perm[a]][j], keys[perm[b]][j], o.CaseSensitive, uuidOperandOf(env, nil, o.Column), orderKinds[j], orderNat[j])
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
		sorted := make([]aggregated, len(rowsOut))
		sortedKeys = make([][]any, len(rowsOut))
		for i, p := range perm {
			sorted[i] = rowsOut[p]
			sortedKeys[i] = keys[p]
		}
		rowsOut = sorted
	}

	out := make([][]any, len(rowsOut))
	for i, ar := range rowsOut {
		out[i] = ar.row
	}
	limit := effLimit(q, len(out))
	if q.WithTies && sortedKeys != nil {
		limit = withTies(limit, len(out), func(i, j int) bool {
			for t, o := range q.OrderBy {
				if orderCompare(sortedKeys[i][t], sortedKeys[j][t], o.CaseSensitive || orderKinds[t] != collNone, uuidOperandOf(env, nil, o.Column), collNone, orderNat[t]) != 0 { // peers are exact either way
					return false
				}
			}
			return true
		})
	}
	out = paginate(out, q.Offset, limit)
	return &memRows{cols: outCols, data: out}, nil
}

// aggOrderKinds is for each ORDER BY term of a grouped query the order the COLLATE of the select item it names asks (a position or an alias), else the order the term asks.
func aggOrderKinds(order []tds.OrderItem, sel []tds.SelectItem, env *Env) []collKind {
	out := make([]collKind, len(order))
	for k, o := range order {
		out[k] = env.orderKind(o)
		if it, ok := namedItem(o, sel); ok && !o.CaseSensitive && o.Collate == "" {
			out[k] = env.itemKind(it)
		}
	}
	return out
}

// namedItem is the select item an ORDER BY term names by its position or its alias.
func namedItem(o tds.OrderItem, sel []tds.SelectItem) (tds.SelectItem, bool) {
	switch {
	case o.Ordinal > 0 && o.Ordinal <= len(sel):
		return sel[o.Ordinal-1], true
	case o.Ordinal <= 0 && o.Column != "":
		for _, it := range sel {
			if strings.EqualFold(it.Alias, o.Column) {
				return it, true
			}
		}
	}
	return tds.SelectItem{}, false
}

// aggOrderKey resolves one ORDER BY term to its sort value in the aggregate context.
// aggOrderNationals is for each ORDER BY term of a grouped query whether it sorts an nvarchar: a position or a name of the select list by that column's type, any other term by its own.
func aggOrderNationals(order []tds.OrderItem, outCols []catalog.Column, outIdx map[string]int, env *Env) []bool {
	out := make([]bool, len(order))
	for k, o := range order {
		switch {
		case o.Expr != nil:
			out[k] = nationalOperand(env, o.Expr, "")
		case o.Ordinal > 0 && o.Ordinal <= len(outCols):
			out[k] = isNationalType(outCols[o.Ordinal-1].Type)
		default:
			if i, ok := resolveCol(outIdx, o.Column); ok {
				out[k] = isNationalType(outCols[i].Type)
			} else {
				out[k] = nationalOperand(env, nil, o.Column)
			}
		}
	}
	return out
}

func aggOrderKey(origIdx, outIdx map[string]int, group [][]any, outRow []any, o tds.OrderItem, env *Env) (any, error) {
	switch {
	case o.Expr != nil:
		return evalAggValue(origIdx, group, outIdx, outRow, o.Expr, env)
	case o.Ordinal > 0:
		if o.Ordinal <= len(outRow) {
			return outRow[o.Ordinal-1], nil
		}
		return nil, nil
	default:
		if i, ok := resolveCol(outIdx, o.Column); ok {
			return outRow[i], nil
		}
		// A grouped column the select list leaves out still orders the groups; its value is shared by the group.
		if i, ok := resolveCol(origIdx, o.Column); ok && len(group) > 0 {
			return group[0][i], nil
		}
		return nil, nil
	}
}

// aggByName is the aggregate dispatch table; its keys are the wired set AggregateNames reports.
var aggByName = map[string]tds.AggFunc{
	"COUNT":                 tds.AggCount,
	"SUM":                   tds.AggSum,
	"AVG":                   tds.AggAvg,
	"MIN":                   tds.AggMin,
	"MAX":                   tds.AggMax,
	"COUNT_BIG":             tds.AggCountBig,
	"STDEV":                 tds.AggStdev,
	"STDEVP":                tds.AggStdevp,
	"VAR":                   tds.AggVar,
	"VARP":                  tds.AggVarp,
	"STRING_AGG":            tds.AggStringAgg,
	"CHECKSUM_AGG":          tds.AggChecksumAgg,
	"APPROX_COUNT_DISTINCT": tds.AggApproxCountDistinct,
}

func aggFuncFromName(name string) tds.AggFunc {
	if fn, ok := aggByName[strings.ToUpper(name)]; ok {
		return fn
	}
	return tds.AggNone
}

// AggregateNames returns every wired aggregate name, upper-cased and sorted.
func AggregateNames() []string {
	names := make([]string, 0, len(aggByName))
	for name := range aggByName {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func aggArg(args []*tds.ValueExpr) string {
	if len(args) == 0 {
		return "*"
	}
	if args[0].Kind == tds.ValCol {
		return args[0].Col
	}
	return ""
}

// aggSep is the STRING_AGG separator: the literal second argument, or "" if absent.
func aggSep(args []*tds.ValueExpr) string {
	if len(args) >= 2 && args[1].Kind == tds.ValLit {
		if s, ok := args[1].Lit.(string); ok {
			return s
		}
	}
	return ""
}

// evalAggValue evaluates a value expression in the GROUP context: aggregate calls (COUNT/SUM/…) compute
// over the group's rows via origIdx; everything else evaluates against the aggregated output row.
func evalAggValue(origIdx map[string]int, group [][]any, outIdx map[string]int, outRow []any, ve *tds.ValueExpr, env *Env) (any, error) {
	v, _, err := evalAggBound(origIdx, group, outIdx, outRow, ve, env)
	return v, err
}

// evalAggBound is evalAggValue with the expression the group's aggregates were bound into, whose type is that of the aggregate where the call of ve has none.
func evalAggBound(origIdx map[string]int, group [][]any, outIdx map[string]int, outRow []any, ve *tds.ValueExpr, env *Env) (any, *tds.ValueExpr, error) {
	bound, err := bindAggregates(ve, origIdx, group, env)
	if err != nil {
		return nil, nil, err
	}
	if bound.Kind == tds.ValLit {
		return litOf(bound), bound, nil
	}
	idx, row := aggScope(origIdx, group, outIdx, outRow)
	v, err := evalValue(idx, row, bound, env)
	return v, bound, err
}

// aggOperand is bound with the type of the aggregate where bound is the bare decimal it gave, which a literal types as a text or a float.
func aggOperand(orig, bound *tds.ValueExpr, env *Env) *tds.ValueExpr {
	if env == nil {
		return bound
	}
	st := aggExprType(orig, env.srcCols, env.srcIdx)
	if bound.Kind == tds.ValLit && st.Kind == types.Decimal {
		c := *bound
		c.LitType = &st
		return &c
	}
	return bound
}

// aggScope is the row an ORDER BY or HAVING expression reads: the output columns, and behind them the group's first row for a grouped column the select list leaves out.
func aggScope(origIdx map[string]int, group [][]any, outIdx map[string]int, outRow []any) (map[string]int, []any) {
	if len(group) == 0 {
		return outIdx, outRow
	}
	idx := make(map[string]int, len(origIdx)+len(outIdx))
	for name, i := range origIdx {
		idx[name] = len(outRow) + i
	}
	for name, i := range outIdx {
		idx[name] = i
	}
	return idx, append(append(make([]any, 0, len(outRow)+len(group[0])), outRow...), group[0]...)
}

// groupKeysFirst puts the conjuncts of a HAVING that call no aggregate before those that do: SQL Server filters on the grouped columns before it groups, so a group they remove never reaches an aggregate's comparison.
func groupKeysFirst(e *tds.Expr) *tds.Expr {
	if e == nil || len(e.And) < 2 {
		return e
	}
	var keys, aggs []*tds.Expr
	for _, c := range e.And {
		if exprHasAggCall(c) {
			aggs = append(aggs, c)
		} else {
			keys = append(keys, c)
		}
	}
	return &tds.Expr{And: append(keys, aggs...)}
}

func evalAggExpr(origIdx map[string]int, group [][]any, outIdx map[string]int, outRow []any, e *tds.Expr, env *Env) (bool, error) {
	t, err := evalTruth(e, func(p *tds.Predicate) (truth, error) {
		return evalAggPred(origIdx, group, outIdx, outRow, p, env)
	})
	return t == truthTrue, err
}

func evalAggPred(origIdx map[string]int, group [][]any, outIdx map[string]int, outRow []any, p *tds.Predicate, env *Env) (truth, error) {
	if p.Op == tds.OpExists && p.Sub != nil {
		exists := env.existsFn()
		if exists == nil {
			return truthFalse, errNoSubRunner
		}
		scope, row := aggScope(origIdx, group, outIdx, outRow)
		sub, err := bindGroupSub(p.Sub, origIdx, group, env)
		if err != nil {
			return truthFalse, err
		}
		rows, err := exists(row, scope, nil, sub)
		if err != nil {
			return truthFalse, err
		}
		return truthOf(len(rows) > 0), nil
	}
	var v any
	typed := p
	if p.LeftExpr != nil {
		lv, bound, err := evalAggBound(origIdx, group, outIdx, outRow, p.LeftExpr, env)
		if err != nil {
			return truthFalse, err
		}
		v = lv
		if hasAggCall(p.LeftExpr) {
			c := *typed
			c.LeftExpr, typed = aggOperand(p.LeftExpr, bound, env), &c
		}
	} else {
		scope, row := aggScope(origIdx, group, outIdx, outRow)
		i, ok := resolveCol(scope, p.Column)
		if !ok {
			return truthFalse, unknownColumn(scope, p.Column)
		}
		v = row[i]
	}
	switch p.Op {
	case tds.OpIsNull, tds.OpIsNotNull:
		return nullTruth(p.Op, v), nil
	case tds.OpIn, tds.OpAny, tds.OpAll:
		scope, row := aggScope(origIdx, group, outIdx, outRow)
		bound := *p
		var err error
		if bound.Sub, err = bindGroupSub(p.Sub, origIdx, group, env); err != nil {
			return truthFalse, err
		}
		set, err := subValues(scope, row, nil, &bound, env)
		if err != nil {
			return truthFalse, err
		}
		if p.Op == tds.OpIn {
			return inListTruth(env, typed, v, set)
		}
		return quantifiedTruth(env, typed, v, set)
	case tds.OpLike:
		pat := p.Value
		if ve, ok := pat.(*tds.ValueExpr); ok {
			pv, err := evalAggValue(origIdx, group, outIdx, outRow, ve, env)
			if err != nil {
				return truthFalse, err
			}
			pat = pv
		}
		return likeTruth(v, pat, p.CaseSensitive, env.predicateKind(p), windowsCI(p.Collate), p.Escape, env.likeNationalOf(p)), nil
	default:
		rhs := p.Value
		switch r := rhs.(type) {
		case *tds.ValueExpr:
			rv, bound, err := evalAggBound(origIdx, group, outIdx, outRow, r, env)
			if err != nil {
				return truthFalse, err
			}
			rhs = rv
			if hasAggCall(r) {
				c := *typed
				c.Value, typed = aggOperand(r, bound, env), &c
			}
		case tds.ColRef:
			scope, row := aggScope(origIdx, group, outIdx, outRow)
			j, ok := resolveCol(scope, r.Name)
			if !ok {
				return truthFalse, unknownColumn(scope, r.Name)
			}
			rhs = row[j]
		}
		return compareOperands(env, typed, p.Op, v, rhs)
	}
}

// groupedOutCols is aggOutCols for a query that groups by ROLLUP, CUBE, GROUPING SETS, WITH ROLLUP or WITH CUBE, where SQL Server describes as able to hold a NULL a column or a GROUP BY expression that is an item of the select list, whether the data has a NULL or not (a single grouping set included), and any part of an expression that repeats one when there are two sets or more.
func groupedOutCols(cols []catalog.Column, idx map[string]int, q *tds.Query) ([]catalog.Column, error) {
	if len(q.GroupingSets) == 0 {
		return aggOutCols(cols, idx, q.Select)
	}
	typed, sel := cols, q.Select
	if len(q.GroupingSets) > 1 {
		typed = append([]catalog.Column(nil), cols...)
		for _, g := range q.GroupBy {
			if i, ok := resolveCol(idx, g); ok {
				typed[i].Type.NonNull, typed[i].Type.Nullable = false, true
			}
		}
		sel = append([]tds.SelectItem(nil), q.Select...)
		for i, it := range sel {
			if it.Agg == tds.AggNone && it.Expr != nil {
				sel[i].Expr = standGroupExprs(it.Expr, q.GroupExprs)
			}
		}
	}
	out, err := aggOutCols(typed, idx, sel)
	if err != nil {
		return nil, err
	}
	grouped := map[int]bool{}
	for _, g := range q.GroupBy {
		if i, ok := resolveCol(idx, g); ok {
			grouped[i] = true
		}
	}
	for i, it := range q.Select {
		whole := false
		if it.Expr == nil {
			j, ok := resolveCol(idx, it.Column)
			whole = ok && grouped[j]
		} else {
			for _, g := range q.GroupExprs {
				whole = whole || sameExpr(g.Expr, it.Expr)
			}
		}
		if whole {
			out[i].Type.NonNull, out[i].Type.Nullable = false, true
		}
	}
	return out, nil
}

// standGroupExprs is ve with each part that repeats a GROUP BY expression read as the column that stands for it, which a rolled-up row holds NULL in; only the operands, arguments and branches that decide an expression's nullability are walked.
func standGroupExprs(ve *tds.ValueExpr, groups []tds.GroupExpr) *tds.ValueExpr {
	if ve == nil {
		return ve
	}
	for _, g := range groups {
		if sameExpr(g.Expr, ve) {
			return &tds.ValueExpr{Kind: tds.ValCol, Col: g.Name}
		}
	}
	c := *ve
	c.Left, c.Right, c.Else = standGroupExprs(ve.Left, groups), standGroupExprs(ve.Right, groups), standGroupExprs(ve.Else, groups)
	if ve.Args != nil {
		c.Args = make([]*tds.ValueExpr, len(ve.Args))
		for i, a := range ve.Args {
			c.Args[i] = standGroupExprs(a, groups)
		}
	}
	if ve.Whens != nil {
		c.Whens = make([]tds.CaseWhen, len(ve.Whens))
		for i, w := range ve.Whens {
			c.Whens[i] = tds.CaseWhen{Cond: w.Cond, Match: w.Match, Result: standGroupExprs(w.Result, groups)}
		}
	}
	return &c
}

func aggOutCols(cols []catalog.Column, idx map[string]int, sel []tds.SelectItem) ([]catalog.Column, error) {
	var out []catalog.Column
	for _, it := range sel {
		name := it.Alias
		if _, _, ok := groupingFn(it); ok {
			out = append(out, catalog.Column{Name: name, Type: types.Type{Kind: types.Int64}})
			continue
		}
		var typ types.Type
		if it.Agg == tds.AggNone && it.Expr != nil {
			out = append(out, catalog.Column{Name: name, Type: withNonNull(aggExprType(it.Expr, cols, idx), it.Expr, cols, idx)})
			continue
		}
		switch it.Agg {
		case tds.AggNone:
			i, ok := resolveCol(idx, it.Column)
			if !ok {
				return nil, unknownColumn(idx, it.Column)
			}
			typ = cols[i].Type
			if name == "" {
				name = it.Column[strings.LastIndex(it.Column, ".")+1:]
			}
		case tds.AggCount, tds.AggCountBig:
			typ = types.Type{Kind: types.Int32}
			if it.Agg == tds.AggCountBig {
				typ.Kind = types.Int64
			}
		case tds.AggSum, tds.AggAvg, tds.AggStdev, tds.AggStdevp, tds.AggVar, tds.AggVarp:
			typ = types.Type{Kind: types.Float64}
			if i, ok := resolveCol(idx, it.Arg); ok && (it.Agg == tds.AggSum || it.Agg == tds.AggAvg) {
				typ = sumType(it.Agg, cols[i].Type)
			}
		case tds.AggMin, tds.AggMax:
			if i, ok := resolveCol(idx, it.Arg); ok {
				typ = cols[i].Type
			} else {
				typ = types.Type{Kind: types.Float64}
			}
		case tds.AggStringAgg:
			typ = types.Type{Kind: types.String, MaxLen: 4000}
		case tds.AggChecksumAgg, tds.AggApproxCountDistinct:
			typ = types.Type{Kind: types.Int64}
			if it.Agg == tds.AggChecksumAgg {
				typ.Kind = types.Int32
			}
		}
		if it.Agg != tds.AggNone {
			typ.NonNull, typ.Nullable = false, true
		}
		out = append(out, catalog.Column{Name: name, Type: typ})
	}
	return out, nil
}

// groupOneSet aggregates rows over one grouping set; universe columns not in the set roll up to NULL.
func groupOneSet(cols []catalog.Column, idx map[string]int, rows [][]any, sel []tds.SelectItem, set []string, universe map[string]bool, exprs []tds.GroupExpr, caseSensitive []string, classes map[string]wholeClass, env *Env) ([]aggregated, error) {
	setIdx := make([]int, 0, len(set))
	setCols := make(map[string]bool, len(set))
	exact := make([]bool, len(set))
	national := make([]bool, len(set))
	for j, g := range set {
		i, ok := resolveCol(idx, g) // alias.col over a single source's bare column names
		if !ok {
			return nil, unknownColumn(idx, g)
		}
		setIdx = append(setIdx, i)
		national[j] = isNationalType(cols[i].Type)
		setCols[g] = true
		for _, cs := range caseSensitive {
			if cs == g {
				exact[j] = true
			}
		}
	}
	var order []string
	groups := map[string][][]any{}
	for _, row := range rows {
		key := "__all__"
		if len(setIdx) > 0 {
			parts := make([]any, len(setIdx))
			for j, gi := range setIdx {
				parts[j] = row[gi]
			}
			key = fold.RowKeyKinds(parts, exact, national)
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], row)
	}
	if len(setIdx) == 0 && len(order) == 0 {
		order = []string{"__all__"}
	}
	out := make([]aggregated, 0, len(order))
	setEnv := env.forSet(&groupSet{cols: setCols, universe: universe, exprs: exprs})
	for _, k := range order {
		row, err := aggRowSet(idx, sel, groups[k], setCols, universe, classes, setEnv)
		if err != nil {
			return nil, err
		}
		out = append(out, aggregated{row: row, group: groups[k], env: setEnv})
	}
	return out, nil
}

func aggRowSet(idx map[string]int, sel []tds.SelectItem, rows [][]any, setCols, universe map[string]bool, classes map[string]wholeClass, env *Env) ([]any, error) {
	out := make([]any, len(sel))
	for j, it := range sel {
		if _, _, ok := groupingFn(it); ok {
			lit, _ := env.gset.bind(it.Expr)
			out[j] = lit.Lit
			continue
		}
		if it.Agg == tds.AggNone && it.Expr != nil {
			v, err := groupExprValue(idx, rows, it.Expr, setCols, universe, env)
			if err != nil {
				return nil, err
			}
			out[j] = v
			continue
		}
		if it.Agg == tds.AggNone {
			if i, ok := resolveCol(idx, it.Column); ok && len(rows) > 0 {
				if universe[it.Column] && !setCols[it.Column] {
					out[j] = nil // rolled up in this grouping set
				} else {
					out[j] = rows[0][i]
				}
			}
			continue
		}
		aggRows, aggIdx := rows, idx
		if len(it.AggOrder) > 0 {
			var err error
			if aggRows, aggIdx, err = sortedByOrder(rows, idx, it.AggOrder, env); err != nil {
				return nil, err
			}
		}
		v, err := computeAgg(it.Agg, it.Arg, it.Sep, aggIdx, aggRows, it.AggDist, uuidOperandOf(env, nil, it.Arg), nationalOperand(env, nil, it.Arg), env.kindOfCol(it.Arg), classes[it.Arg])
		v, err = env.arithNull(v, err)
		if err != nil {
			return nil, err
		}
		out[j] = v
	}
	return out, nil
}

// groupingFn reports whether a select item is GROUPING(col) / GROUPING_ID(cols), with its column args.
func groupingFn(it tds.SelectItem) ([]string, bool, bool) {
	ve := it.Expr
	if it.Agg != tds.AggNone || ve == nil || ve.Kind != tds.ValFunc {
		return nil, false, false
	}
	name := strings.ToUpper(ve.Func)
	if name != "GROUPING" && name != "GROUPING_ID" {
		return nil, false, false
	}
	cols := make([]string, 0, len(ve.Args))
	for _, a := range ve.Args {
		if a.Kind == tds.ValCol {
			cols = append(cols, a.Col)
		}
	}
	return cols, name == "GROUPING_ID", true
}

// groupingValue is GROUPING(col) (1 when col is rolled up) or GROUPING_ID(c1,…) (a bitmask, c1 the MSB).
func groupingValue(gcols []string, isID bool, setCols map[string]bool) any {
	if !isID {
		if len(gcols) == 0 || setCols[gcols[0]] {
			return int64(0)
		}
		return int64(1)
	}
	var mask int64
	for _, c := range gcols {
		mask <<= 1
		if !setCols[c] {
			mask |= 1
		}
	}
	return mask
}

// distinctKey is the key two values of an aggregate over DISTINCT share when they are one value: a text a COLLATE orders (coll) is told from its other-case spelling, any other is read as a varchar or as an nvarchar.
func distinctKey(v any, national bool, coll collKind) string {
	if s, ok := v.(string); ok && coll != collNone {
		return fold.Pad(s)
	}
	return fmt.Sprintf("%v", fold.ValueKind(v, kindOf(national)))
}

// computeAgg evaluates one aggregate function over a group's rows. arg is the column name ("*" or
// "" for COUNT-all); idx is the pre-aggregation column index.
func computeAgg(fn tds.AggFunc, arg, sep string, idx map[string]int, rows [][]any, distinct, uuid, national bool, coll collKind, class wholeClass) (any, error) {
	if distinct && arg != "" && arg != "*" {
		if i, ok := resolveCol(idx, arg); ok {
			seen := make(map[string]bool, len(rows))
			deduped := make([][]any, 0, len(rows))
			for _, r := range rows {
				if r[i] == nil {
					continue
				}
				k := distinctKey(r[i], national, coll)
				if seen[k] {
					continue
				}
				seen[k] = true
				deduped = append(deduped, r)
			}
			rows = deduped
		}
	}
	switch fn {
	case tds.AggChecksumAgg:
		i, ok := resolveCol(idx, arg)
		if !ok {
			return nil, unknownColumn(idx, arg)
		}
		var acc int64 // XOR is order-independent, matching CHECKSUM_AGG semantics
		seen := false
		for _, r := range rows {
			if n, ok := toInt(r[i]); ok {
				acc ^= n
				seen = true
			}
		}
		if !seen {
			return nil, nil
		}
		return acc, nil
	case tds.AggApproxCountDistinct:
		i, ok := resolveCol(idx, arg)
		if !ok {
			return nil, unknownColumn(idx, arg)
		}
		seen := map[string]bool{}
		for _, r := range rows {
			if r[i] != nil {
				seen[distinctKey(r[i], false, coll)] = true
			}
		}
		return int64(len(seen)), nil
	case tds.AggStringAgg:
		i, ok := resolveCol(idx, arg)
		if !ok {
			return nil, unknownColumn(idx, arg)
		}
		var parts []string
		for _, r := range rows {
			if b, ok := r[i].(bool); ok { // a bit is written 1 or 0
				parts = append(parts, map[bool]string{true: "1", false: "0"}[b])
			} else if r[i] != nil {
				parts = append(parts, fmt.Sprintf("%v", r[i]))
			}
		}
		if len(parts) == 0 {
			return nil, nil
		}
		return strings.Join(parts, sep), nil
	case tds.AggCount, tds.AggCountBig:
		var n int64
		if arg == "*" || arg == "" {
			n = int64(len(rows))
		} else {
			i, ok := resolveCol(idx, arg)
			if !ok {
				return nil, unknownColumn(idx, arg)
			}
			for _, r := range rows {
				if r[i] != nil {
					n++
				}
			}
		}
		return countResult(fn, n)
	case tds.AggStdev, tds.AggStdevp, tds.AggVar, tds.AggVarp:
		i, ok := resolveCol(idx, arg)
		if !ok {
			return nil, unknownColumn(idx, arg)
		}
		var acc varAcc
		for _, r := range rows {
			if r[i] != nil {
				acc.add(toFloat(r[i]))
			}
		}
		return acc.result(fn)
	case tds.AggSum, tds.AggAvg:
		i, ok := resolveCol(idx, arg)
		if !ok {
			return nil, unknownColumn(idx, arg)
		}
		if out, ok, err := sumDecimals(fn, rows, i, class.moneyName()); ok {
			return out, err
		}
		if class != 0 && class.moneyName() == "" {
			acc := wholeAcc{class: class}
			whole := true
			for _, r := range rows {
				if handled, err := acc.add(r[i]); err != nil {
					return nil, err
				} else if !handled {
					whole = false
					break
				}
			}
			if whole && acc.n > 0 {
				return acc.result(fn), nil
			}
		}
		var sum float64
		var cnt int
		finite := true
		for _, r := range rows {
			if r[i] != nil {
				f := toFloat(r[i])
				finite = finite && !math.IsInf(f, 0) && !math.IsNaN(f)
				sum += f
				cnt++
			}
		}
		if cnt == 0 {
			return nil, nil
		}
		if finite && (math.IsInf(sum, 0) || math.IsNaN(sum)) {
			return nil, floatOverflow("float")
		}
		if fn == tds.AggSum {
			return sum, nil
		}
		return sum / float64(cnt), nil
	case tds.AggMin, tds.AggMax:
		i, ok := resolveCol(idx, arg)
		if !ok {
			return nil, unknownColumn(idx, arg)
		}
		var best any
		for _, r := range rows {
			v := r[i]
			if v == nil {
				continue
			}
			if best == nil {
				best = v
				continue
			}
			c, ok := compareKind(v, best, coll, national)
			if uuid {
				c, ok = strings.Compare(guidOrderKey(toStr(v)), guidOrderKey(toStr(best))), true
			}
			if ok {
				if (fn == tds.AggMin && c < 0) || (fn == tds.AggMax && c > 0) {
					best = v
				}
			}
		}
		return best, nil
	}
	return nil, nil
}

// groupExprValue evaluates a select expression for one group: aggregates over the group, column
// references against its first row, with columns rolled up in this grouping set read as NULL.
func groupExprValue(idx map[string]int, group [][]any, ve *tds.ValueExpr, setCols, universe map[string]bool, env *Env) (any, error) {
	bound, err := bindAggregates(ve, idx, group, env)
	if err != nil {
		return nil, err
	}
	if bound.Kind == tds.ValLit {
		return litOf(bound), nil
	}
	width := 0
	for _, i := range idx {
		if i+1 > width {
			width = i + 1
		}
	}
	row := make([]any, width)
	if len(group) > 0 {
		copy(row, group[0])
	}
	for c := range universe {
		if !setCols[c] {
			if i, ok := idx[c]; ok {
				row[i] = nil
			}
		}
	}
	return evalValue(idx, row, bound, env)
}

// countResult is a COUNT, an int that stops at its range as SQL Server stops it (Msg 8115), or a COUNT_BIG.
func countResult(fn tds.AggFunc, n int64) (any, error) {
	if fn == tds.AggCount && n > math.MaxInt32 {
		return nil, overflowOf(wcInt)
	}
	return n, nil
}

// sumType is the type of SUM and AVG over a column: SQL Server keeps a decimal's scale (SUM is numeric(38, s), AVG numeric(38, max(6, s))), sums a tinyint, a smallint and an int as an int and a bigint as a bigint (an AVG of them is cut to a whole number), and any other column sums as a float.
func sumType(fn tds.AggFunc, arg types.Type) types.Type {
	if moneyName(arg) != "" {
		return moneyType("money")
	}
	if c := sumClass(arg); c != 0 {
		return types.Type{Kind: kindOfClass(c)}
	}
	if arg.Kind == types.Decimal && arg.Precision > 0 {
		if fn == tds.AggAvg {
			return decimalType(sqlvalue.MaxPrecision, max(6, arg.Scale))
		}
		return decimalType(sqlvalue.MaxPrecision, arg.Scale)
	}
	return types.Type{Kind: types.Float64}
}

// sumDecimals is SUM or AVG over cells that are all decimals, exactly: the sum at the widest scale, kept to 38 digits (ErrDecimalOverflow past them), and for AVG that sum cut toward zero at scale max(6, s) after the division by the count; ok is false when a cell is no decimal or none is, which the float path answers.
func sumDecimals(fn tds.AggFunc, rows [][]any, i int, money string) (out any, ok bool, err error) {
	acc := decSum{money: money}
	for _, r := range rows {
		switch x := r[i].(type) {
		case nil:
		case sqlvalue.Decimal:
			acc.add(x)
		default:
			return nil, false, nil
		}
	}
	if acc.n == 0 {
		return nil, false, nil
	}
	out, err = acc.result(fn)
	return out, true, err
}

// decSum is a running exact sum of decimals at the widest scale added so far.
type decSum struct {
	sum      *big.Int
	scale, n int
	money    string // the money kind of the cells; "" for a decimal
}

func bigPow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

func (d *decSum) add(x sqlvalue.Decimal) {
	if d.sum == nil {
		d.sum = new(big.Int)
	}
	if x.Scale() > d.scale {
		d.sum.Mul(d.sum, bigPow10(x.Scale()-d.scale))
		d.scale = x.Scale()
	}
	d.sum.Add(d.sum, new(big.Int).Mul(x.Unscaled(), bigPow10(d.scale-x.Scale())))
	d.n++
}

// result is SUM (numeric(38, s)) or AVG (numeric(38, max(6, s)), cut toward zero) of what was added; it leaves the running sum as it was.
func (d *decSum) result(fn tds.AggFunc) (any, error) {
	if d.money != "" {
		return d.moneyResult(fn)
	}
	sum, scale := new(big.Int).Set(d.sum), d.scale
	if fn == tds.AggAvg {
		to := max(6, scale)
		sum.Mul(sum, bigPow10(to-scale))
		sum.Quo(sum, big.NewInt(int64(d.n)))
		scale = to
	}
	if len(new(big.Int).Abs(sum).String()) > sqlvalue.MaxPrecision {
		return nil, sqlvalue.ErrDecimalOverflow
	}
	return sqlvalue.NewDecimal(sum, sqlvalue.MaxPrecision, scale), nil
}

// moneyResult is SUM or AVG of what was added as a money: the sum in units of 0.0001, an AVG cut toward zero, error 8115 where the sum does not fit a money.
func (d *decSum) moneyResult(fn tds.AggFunc) (any, error) {
	sum := new(big.Int).Set(d.sum)
	if d.scale != moneyScale {
		sum = sqlvalue.RoundHalfAway(new(big.Rat).SetFrac(sum, bigPow10(d.scale)), moneyScale)
	}
	if !sum.IsInt64() {
		return nil, overflowExpression("money")
	}
	if fn == tds.AggAvg {
		sum.Quo(sum, big.NewInt(int64(d.n)))
	}
	return moneyValue(sum, "money"), nil
}

// sortedByOrder is the rows of a group in the order of an aggregate's WITHIN GROUP, with each expression term computed into a column of its own.
func sortedByOrder(rows [][]any, idx map[string]int, order []tds.OrderItem, env *Env) ([][]any, map[string]int, error) {
	width := 0
	for _, i := range idx {
		width = max(width, i+1)
	}
	nidx := make(map[string]int, len(idx)+len(order))
	for k, i := range idx {
		nidx[k] = i
	}
	terms := make([]tds.OrderItem, len(order))
	termTypes := map[string]types.Type{}
	for k, o := range order {
		if o.Expr == nil {
			terms[k] = o
			continue
		}
		name := fmt.Sprintf("__aggord%d", k)
		termTypes[name] = env.typeOf(o.Expr)
		nidx[name] = width + k
		env.markKind(name, env.operandKind(o.Expr))
		terms[k] = tds.OrderItem{Column: name, Desc: o.Desc, CaseSensitive: o.CaseSensitive}
	}
	out := make([][]any, len(rows))
	for r, row := range rows {
		nr := make([]any, width+len(order))
		copy(nr, row)
		for k, o := range order {
			if o.Expr == nil {
				continue
			}
			v, err := evalValue(idx, row, o.Expr, env)
			if err != nil {
				return nil, nil, err
			}
			nr[width+k] = v
		}
		out[r] = nr
	}
	sorter := env
	if env != nil && len(termTypes) > 0 {
		e := *env
		base := env.colType
		e.colType = func(name string) (types.Type, bool) {
			if t, ok := termTypes[name]; ok {
				return t, true
			}
			if base == nil {
				return types.Type{}, false
			}
			return base(name)
		}
		sorter = &e
	}
	sort.SliceStable(out, func(i, j int) bool { return less(nidx, out[i], out[j], terms, sorter) })
	return out, nidx, nil
}

// varAcc is STDEV, STDEVP, VAR and VARP as SQL Server computes them: the count, the sum and the sum of squares of the cells in row order, a variance below zero by rounding read as 0, and error 8115 where the sum of squares or the square of the sum passes a float; the float64 keeps the product from fusing into the add.
type varAcc struct {
	n       int64
	sum, sq float64
}

func (a *varAcc) add(f float64) {
	a.n++
	a.sum += f
	a.sq += float64(f * f)
}

func (a *varAcc) result(fn tds.AggFunc) (any, error) {
	sample := fn == tds.AggStdev || fn == tds.AggVar
	if a.n == 0 || sample && a.n < 2 {
		return nil, nil
	}
	squared := a.sum * a.sum
	if math.IsInf(a.sq, 0) || math.IsInf(squared, 0) {
		return nil, floatOverflow("float")
	}
	denom := float64(a.n)
	if sample {
		denom--
	}
	variance := (a.sq - squared/float64(a.n)) / denom
	if variance < 0 {
		variance = 0
	}
	if fn == tds.AggVar || fn == tds.AggVarp {
		return variance, nil
	}
	return math.Sqrt(variance), nil
}
