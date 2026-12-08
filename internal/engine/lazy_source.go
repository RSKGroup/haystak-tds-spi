// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"reflect"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// rowErrors are the errors the value of a column raises on one row: a divide by zero, an overflow, a conversion that does not fit.
var rowErrors = map[int]bool{220: true, 232: true, 241: true, 242: true, 245: true, 295: true, 512: true, 517: true, 535: true, 3623: true, 8114: true, 8115: true, 8134: true, 9819: true}

func isRowError(err error) bool {
	var r interface{ RowError() }
	if errors.As(err, &r) {
		return true
	}
	var n interface{ SQLNumber() int }
	return errors.As(err, &n) && rowErrors[n.SQLNumber()]
}

// sourceRows reads a source for outer; SQL Server computes a column only where it is read, so a row error is read again over the columns outer names and the rows its filters keep.
func sourceRows(ctx context.Context, b tds.Backend, outer, sub *tds.Query, filter func() sourceFilter) ([]catalog.Column, [][]any, error) {
	cols, data, err := runMaterialize(ctx, b, sub)
	if err == nil || !isRowError(err) {
		return cols, data, err
	}
	if leanDepth(ctx) >= maxLeanDepth {
		return cols, data, err
	}
	f := filter()
	if lean := leanSource(ctx, b, outer, sub, f); lean != nil {
		lcols, ldata, lerr := runMaterialize(deeper(ctx), b, lean)
		if lerr == nil || !isRowError(lerr) {
			return lcols, ldata, lerr
		}
		cols, data, err = lcols, ldata, lerr
	}
	if more, guard := narrowConj(ctx, b, f, sub); more != nil {
		if guard {
			f.guard = more
		} else {
			f.conj = append(append([]*tds.Expr(nil), f.conj...), more...)
		}
		lean, _ := prunedSource(withReads(outer, more), readySource(ctx, b, sub))
		if pushed := pushedSource(lean, f); pushed != nil {
			return runMaterialize(deeper(ctx), b, pushed)
		}
	}
	return cols, data, err
}

// leanKey holds how many sources deep a read of a source again is, which a source that is read again as itself never gets out of.
type leanKey struct{}

const maxLeanDepth = 16

func leanDepth(ctx context.Context) int {
	d, _ := ctx.Value(leanKey{}).(int)
	return d
}

func deeper(ctx context.Context) context.Context {
	return context.WithValue(ctx, leanKey{}, leanDepth(ctx)+1)
}

// leanSource is sub without the computed columns outer never names and with the filters of outer inside it; nil where neither applies.
func leanSource(ctx context.Context, b tds.Backend, outer, sub *tds.Query, f sourceFilter) *tds.Query {
	lean, pruned := prunedSource(outer, readySource(ctx, b, sub))
	if pushed := pushedSource(lean, f); pushed != nil {
		return pushed
	}
	if pruned {
		return lean
	}
	return nil
}

// listedSource is a source written as a star with the columns it answers listed, so that a column nothing reads can be left out; sub where it lists them or they cannot be told.
func listedSource(ctx context.Context, b tds.Backend, sub *tds.Query) *tds.Query {
	if sub.Union != nil {
		return listedArms(ctx, b, sub)
	}
	if len(sub.Select) > 0 || len(sub.Joins) > 0 || sub.Pivot != nil || sub.Unpivot != nil {
		return sub
	}
	cols, _, err := runMaterialize(context.WithValue(ctx, probeKey{}, true), b, sub)
	if err != nil {
		return sub
	}
	items := make([]tds.SelectItem, len(cols))
	for i, c := range cols {
		items[i] = tds.SelectItem{Column: c.Name}
	}
	listed := *sub
	listed.Select = items
	return &listed
}

// readySource is sub listed and written over the tables under the views and derived tables it selects from, so that what it limits and what its arms of a union select are computed after the rows are chosen; sub as it is where that is no change.
func readySource(ctx context.Context, b tds.Backend, sub *tds.Query) *tds.Query {
	listed := listedSource(ctx, b, sub)
	if listed.Union == nil {
		if listed.Limit == 0 && !listed.LimitTop && listed.Offset == 0 {
			return listed
		}
		return flatSource(ctx, b, listed)
	}
	var head, tail *tds.Query
	changed := false
	for a := listed; a != nil; a = a.Union {
		arm := *a
		arm.Union = nil
		if arm.Limit == 0 && !arm.LimitTop && arm.Offset == 0 && len(arm.OrderBy) == 0 {
			if flat := flatSource(ctx, b, &arm); flat != &arm {
				arm = *flat
				changed = true
			}
		}
		arm.SetOp = a.SetOp
		c := arm
		if head == nil {
			head = &c
		} else {
			tail.Union = &c
		}
		tail = &c
	}
	if !changed {
		return listed
	}
	return head
}

// flatSource is sub, a select from a view or a derived table, written as the select of the expressions of its columns over the source of that view or table, as far down as the views go; sub where it cannot.
func flatSource(ctx context.Context, b tds.Backend, sub *tds.Query) *tds.Query {
	flat := sub
	for depth := 0; depth < maxLeanDepth; depth++ {
		cur := flat
		if cur.Table != "" && cur.FromSub == nil && len(cur.Joins) == 0 {
			if body, err := expandJoinedViews(ctx, b, cur); err == nil {
				cur = body
			}
		}
		if cur.FromSub == nil {
			break
		}
		below := *cur
		below.FromSub = listedSource(ctx, b, cur.FromSub)
		next := flattenedSource(&below)
		if next == nil {
			break
		}
		flat = next
	}
	return flat
}

// listedArms is a set operation with each arm written as a star listed, so that the columns of the arms line up by position.
func listedArms(ctx context.Context, b tds.Backend, sub *tds.Query) *tds.Query {
	var head, tail *tds.Query
	changed := false
	for a := sub; a != nil; a = a.Union {
		arm := *a
		arm.Union = nil
		listed := listedSource(ctx, b, &arm)
		changed = changed || listed != &arm
		c := *listed
		if head == nil {
			head = &c
		} else {
			tail.Union = &c
		}
		tail = &c
	}
	if !changed {
		return sub
	}
	return head
}

func prunedSource(outer, sub *tds.Query) (*tds.Query, bool) {
	if outerReadsAll(outer) {
		return sub, false
	}
	refs := namesRead(outer)
	names := sourceNames(sub)
	if names == nil {
		return sub, false
	}
	var head, tail *tds.Query
	changed := false
	for a := sub; a != nil; a = a.Union {
		if a.Union != nil && a.SetOp != tds.SetUnionAll || len(a.Select) != len(names) || a.Distinct {
			return sub, false
		}
		arm := *a
		arm.Union = nil
		keep := namesRead(&tds.Query{OrderBy: a.OrderBy})
		items := append([]tds.SelectItem(nil), a.Select...)
		first := -1
		for i, it := range items {
			if names[i] == "" || refs[names[i]] || keep[names[i]] || orderedBy(a.OrderBy, i) {
				continue
			}
			alias := it.Alias
			if alias == "" {
				alias = bareColumn(it.Column)
			}
			items[i] = tds.SelectItem{Expr: &tds.ValueExpr{Kind: tds.ValLit}, Alias: alias}
			if first < 0 {
				first = i
			}
		}
		arm.Select = items
		if first >= 0 && exec.IsAggregate(a) && !exec.IsAggregate(&arm) {
			arm.Select = append([]tds.SelectItem(nil), items...)
			arm.Select[first] = tds.SelectItem{Agg: tds.AggCount, Arg: "*", Alias: items[first].Alias}
		}
		changed = changed || first >= 0
		if head == nil {
			head = &arm
		} else {
			tail.Union = &arm
		}
		tail = &arm
	}
	if !changed {
		return sub, false
	}
	return head, true
}

func computed(it tds.SelectItem) bool {
	return it.Agg != tds.AggNone || it.Expr != nil || it.Window != nil
}

func hasWindow(ve *tds.ValueExpr) bool {
	if ve == nil {
		return false
	}
	if ve.Kind == tds.ValWindow {
		return true
	}
	for _, c := range append([]*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else}, ve.Args...) {
		if hasWindow(c) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if hasWindow(w.Match) || hasWindow(w.Result) {
			return true
		}
	}
	return false
}

func orderedBy(order []tds.OrderItem, i int) bool {
	for _, o := range order {
		if o.Ordinal == i+1 {
			return true
		}
	}
	return false
}

func outerReadsAll(q *tds.Query) bool {
	if len(q.Select) == 0 || q.Pivot != nil || q.Unpivot != nil {
		return true
	}
	for _, it := range q.Select {
		if strings.Contains(it.Column, "*") && it.Agg == tds.AggNone {
			return true
		}
	}
	return false
}

// sourceNames is the lower case name of each column sub answers; nil where a star or a column list that does not fit hides them.
func sourceNames(sub *tds.Query) []string {
	if len(sub.Select) == 0 {
		return nil
	}
	for _, it := range sub.Select {
		if strings.Contains(it.Column, "*") && it.Agg == tds.AggNone {
			return nil
		}
	}
	names := make([]string, len(sub.Select))
	if len(sub.ColNames) > 0 {
		if len(sub.ColNames) != len(sub.Select) {
			return nil
		}
		for i, n := range sub.ColNames {
			names[i] = strings.ToLower(n)
		}
		return names
	}
	for i, it := range sub.Select {
		switch {
		case it.Alias != "":
			names[i] = strings.ToLower(it.Alias)
		case !computed(it) && it.Column != "":
			names[i] = strings.ToLower(bareColumn(it.Column))
		}
	}
	return names
}

func bareColumn(s string) string {
	s = strings.Trim(s, "[]\"` ")
	if i := strings.LastIndex(s, "."); i >= 0 {
		s = s[i+1:]
	}
	return strings.Trim(s, "[]\"` ")
}

// namesRead is every name outer writes outside its own FROM sources, lower case and cut to its last part; a select item's alias is no read.
func namesRead(q *tds.Query) map[string]bool {
	c := *q
	c.FromSub, c.CTEs, c.CTEOrder, c.Union, c.FromClash = nil, nil, nil, nil, nil
	c.Select = append([]tds.SelectItem(nil), q.Select...)
	for i := range c.Select {
		c.Select[i].Alias = ""
	}
	c.Joins = append([]tds.Join(nil), q.Joins...)
	for i := range c.Joins {
		if c.Joins[i].Type != tds.JoinCrossApply && c.Joins[i].Type != tds.JoinOuterApply {
			c.Joins[i].FromSub = nil
		}
	}
	names := map[string]bool{}
	seen := map[uintptr]bool{}
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.String:
			s := strings.ToLower(v.String())
			names[s] = true
			names[bareColumn(s)] = true
		case reflect.Pointer, reflect.Map:
			if v.IsNil() || seen[v.Pointer()] {
				return
			}
			seen[v.Pointer()] = true
			if v.Kind() == reflect.Pointer {
				walk(v.Elem())
				return
			}
			for it := v.MapRange(); it.Next(); {
				walk(it.Key())
				walk(it.Value())
			}
		case reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				walk(v.Field(i))
			}
		case reflect.Slice, reflect.Array:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		}
	}
	walk(reflect.ValueOf(&c))
	delete(names, "")
	return names
}

// pushedSource is sub with the conjuncts of f that read its plain columns only inside it, so that a computed column is read for the rows the statement keeps; nil where none go in.
func pushedSource(sub *tds.Query, f sourceFilter) *tds.Query {
	if sub.Union != nil {
		return pushedArms(sub, f)
	}
	if len(sub.Joins) > 0 || sub.Pivot != nil || sub.Unpivot != nil || exec.IsAggregate(sub) {
		return nil
	}
	names := sourceNames(sub)
	if names == nil {
		return nil
	}
	for _, it := range sub.Select {
		if it.Window != nil || hasWindow(it.Expr) {
			return nil
		}
	}
	count := map[string]int{}
	for _, n := range names {
		count[n]++
	}
	plain := map[string]string{}
	for i, it := range sub.Select {
		if names[i] != "" && count[names[i]] == 1 && it.Column != "" && !strings.Contains(it.Column, "*") {
			plain[names[i]] = it.Column
		}
	}
	column := f.column(plain)
	var moved, guards []*tds.Expr
	for _, e := range f.conj {
		if m := pushable(e, column); m != nil {
			moved = append(moved, m)
		}
	}
	for _, e := range f.guard {
		if m := pushable(e, column); m != nil {
			guards = append(guards, m)
		}
	}
	if len(guards) > 0 {
		g := *sub
		g.Select = guardedItems(sub.Select, andAll(nil, guards))
		sub = &g
	}
	if sub.Limit != 0 || sub.LimitTop || sub.Offset != 0 {
		return topSource(sub, moved)
	}
	if len(moved) == 0 && len(guards) == 0 {
		return nil
	}
	c := *sub
	if len(moved) > 0 {
		c.Where = andAll(sub.Where, moved)
	}
	return &c
}

// guardedItems are the select items with each computed one read only where guard holds, and NULL on the other rows, which the statement keeps no row of: the rows of a source that a join leaves NULL on one side are all needed to match, and only those the statement keeps are computed.
func guardedItems(items []tds.SelectItem, guard *tds.Expr) []tds.SelectItem {
	out := make([]tds.SelectItem, len(items))
	for i, it := range items {
		if it.Expr != nil && it.Expr.Kind != tds.ValLit {
			it.Expr = &tds.ValueExpr{Kind: tds.ValCase, Whens: []tds.CaseWhen{{Cond: guard, Result: it.Expr}}}
		}
		out[i] = it
	}
	return out
}

// pushedArms is a UNION or UNION ALL of selects with the conjuncts of f inside each arm that is a plain select and answers their columns plainly: a filter commutes with the union, and the statement filters the union again, so an arm that cannot take it is left as it is.
func pushedArms(sub *tds.Query, f sourceFilter) *tds.Query {
	names := sourceNames(sub)
	if names == nil {
		return nil
	}
	count := map[string]int{}
	for _, n := range names {
		count[n]++
	}
	var head, tail *tds.Query
	changed := false
	for a := sub; a != nil; a = a.Union {
		if a.Union != nil && a.SetOp != tds.SetUnion && a.SetOp != tds.SetUnionAll || len(a.Select) != len(names) {
			return nil
		}
		arm := *a
		arm.Union = nil
		if plainArm(a) {
			plain := map[string]string{}
			for i, it := range a.Select {
				if names[i] != "" && count[names[i]] == 1 && it.Column != "" && !strings.Contains(it.Column, "*") {
					plain[names[i]] = it.Column
				}
			}
			column := f.column(plain)
			var moved, guards []*tds.Expr
			for _, e := range f.conj {
				if m := pushable(e, column); m != nil {
					moved = append(moved, m)
				}
			}
			for _, e := range f.guard {
				if m := pushable(e, column); m != nil {
					guards = append(guards, m)
				}
			}
			if len(moved) > 0 {
				arm.Where = andAll(a.Where, moved)
				changed = true
			}
			if len(guards) > 0 {
				arm.Select = guardedItems(a.Select, andAll(nil, guards))
				changed = true
			}
		}
		if head == nil {
			head = &arm
		} else {
			tail.Union = &arm
		}
		tail = &arm
	}
	if !changed {
		return nil
	}
	return head
}

// plainArm is whether a, an arm of a union, is a select that takes a filter on its columns before it answers them: no join, limit, order, aggregate or window. A filter on the columns a DISTINCT arm answers keeps the same rows before and after the distinct.
func plainArm(a *tds.Query) bool {
	if len(a.Joins) > 0 || a.Pivot != nil || a.Unpivot != nil || a.Limit != 0 || a.LimitTop || a.Offset != 0 || len(a.OrderBy) > 0 || exec.IsAggregate(a) {
		return false
	}
	for _, it := range a.Select {
		if it.Window != nil || hasWindow(it.Expr) {
			return false
		}
	}
	return true
}

func andAll(first *tds.Expr, more []*tds.Expr) *tds.Expr {
	all := more
	if first != nil {
		all = append([]*tds.Expr{first}, more...)
	}
	return &tds.Expr{And: all}
}

// topSource is a source with TOP or OFFSET read as SQL Server reads it: the rows the limit keeps are filtered, and then the select list is computed for them. Nil where the limit or the order cannot be moved under the select list.
func topSource(sub *tds.Query, moved []*tds.Expr) *tds.Query {
	if sub.Limit == 0 && sub.Offset == 0 && sub.LimitExpr == nil || sub.Distinct {
		return nil
	}
	deferred := false
	for _, it := range sub.Select {
		deferred = deferred || it.Expr != nil
	}
	if !deferred {
		return nil
	}
	order, ok := orderBelow(sub.Select, sub.OrderBy)
	if !ok {
		return nil
	}
	inner := *sub
	inner.Select, inner.ColNames, inner.OrderBy = nil, nil, order
	lean := &tds.Query{FromSub: &inner, FromAlias: effAlias(sub.FromAlias, sub.Table), Select: sub.Select, AsName: sub.AsName, ColNames: sub.ColNames}
	if len(moved) > 0 {
		lean.Where = andAll(nil, moved)
	}
	return lean
}

// flattenedSource is sub, a select of columns of a view or of a derived table that is a plain select, written as that select with the expressions of the columns it names, so that its limit and its order apply under the select list; nil where it is no such select.
func flattenedSource(sub *tds.Query) *tds.Query {
	v := sub.FromSub
	if v == nil || sub.Table != "" || len(sub.Joins) > 0 || sub.Where != nil || sub.Distinct || sub.Union != nil || sub.Pivot != nil || sub.Unpivot != nil || sub.FromFunc != nil ||
		len(sub.GroupBy) > 0 || sub.Having != nil || len(sub.CTEs) > 0 || exec.IsAggregate(sub) {
		return nil
	}
	if v.Union != nil || v.Pivot != nil || v.Unpivot != nil || v.Distinct || v.Limit != 0 || v.LimitTop || v.Offset != 0 || v.LimitExpr != nil || len(v.OrderBy) > 0 ||
		len(v.GroupBy) > 0 || len(v.GroupingSets) > 0 || v.Having != nil || len(v.ColNames) > 0 || exec.IsAggregate(v) {
		return nil
	}
	names := sourceNames(v)
	if names == nil {
		return nil
	}
	index := map[string]int{}
	for i, n := range names {
		if n == "" {
			continue
		}
		if _, dup := index[n]; dup {
			index[n] = -1
		} else {
			index[n] = i
		}
	}
	for _, it := range v.Select {
		if it.Window != nil || hasWindow(it.Expr) || it.Agg != tds.AggNone {
			return nil
		}
	}
	at := func(column string) (tds.SelectItem, bool) {
		i, ok := index[strings.ToLower(bareColumn(column))]
		if !ok || i < 0 {
			return tds.SelectItem{}, false
		}
		return v.Select[i], true
	}
	items := append([]tds.SelectItem(nil), v.Select...)
	if len(sub.Select) > 0 {
		items = items[:0]
		for _, it := range sub.Select {
			switch {
			case it.Expr != nil && it.Expr.Kind == tds.ValLit && it.Expr.Lit == nil:
				items = append(items, it)
			case it.Column == "" || strings.Contains(it.Column, "*") || computed(it):
				return nil
			default:
				src, ok := at(it.Column)
				if !ok {
					return nil
				}
				if it.Alias != "" {
					src.Alias = it.Alias
				}
				items = append(items, src)
			}
		}
	}
	order := make([]tds.OrderItem, len(sub.OrderBy))
	for i, o := range sub.OrderBy {
		var term tds.OrderItem
		switch {
		case o.Ordinal != 0:
			if o.Ordinal > len(items) {
				return nil
			}
			col, ok := orderColumn(items[o.Ordinal-1])
			if !ok {
				return nil
			}
			term = tds.OrderItem{Column: col, Desc: o.Desc, CaseSensitive: o.CaseSensitive}
		case o.Expr != nil || o.Column == "":
			return nil
		default:
			src, ok := at(o.Column)
			if !ok {
				return nil
			}
			col, ok := orderColumn(src)
			if !ok {
				return nil
			}
			term = tds.OrderItem{Column: col, Desc: o.Desc, CaseSensitive: o.CaseSensitive, Collate: o.Collate}
		}
		order[i] = term
	}
	flat := *v
	flat.Select, flat.OrderBy = items, withoutRepeats(order)
	flat.Limit, flat.LimitPercent, flat.LimitTop, flat.LimitExpr, flat.LimitPct, flat.WithTies, flat.Offset = sub.Limit, sub.LimitPercent, sub.LimitTop, sub.LimitExpr, sub.LimitPct, sub.WithTies, sub.Offset
	flat.AsName, flat.ColNames = sub.AsName, sub.ColNames
	return &flat
}

// orderBelow is order, the ORDER BY of a select of items, written as terms on the columns of the source below the items, where SQL Server sorts before it computes them: a select alias or a position names the column of its item, and an expression (which reads the columns of the source, never an alias) only where it is a column the sort treats as itself (monotoneColumn). False where a term reads an item it cannot map, which SQL Server sorts after it has computed the select list.
func orderBelow(items []tds.SelectItem, order []tds.OrderItem) ([]tds.OrderItem, bool) {
	aliases := map[string]tds.SelectItem{}
	for _, it := range items {
		if it.Alias != "" {
			aliases[strings.ToLower(it.Alias)] = it
		}
	}
	out := make([]tds.OrderItem, len(order))
	for i, o := range order {
		var item *tds.SelectItem
		switch {
		case o.Ordinal != 0:
			if o.Ordinal > len(items) {
				return nil, false
			}
			item = &items[o.Ordinal-1]
		case o.Expr != nil:
			col, ok := monotoneColumn(o.Expr)
			if !ok {
				return nil, false
			}
			o = tds.OrderItem{Column: col, Desc: o.Desc, CaseSensitive: o.CaseSensitive, Collate: o.Collate}
		case o.Column == "":
			return nil, false
		default:
			if it, ok := aliases[strings.ToLower(bareColumn(o.Column))]; ok {
				item = &it
			}
		}
		if item != nil {
			col, ok := orderColumn(*item)
			if !ok {
				return nil, false
			}
			o = tds.OrderItem{Column: col, Desc: o.Desc, CaseSensitive: o.CaseSensitive, Collate: o.Collate}
		}
		out[i] = o
	}
	return withoutRepeats(out), true
}

// withoutRepeats is order without a term that names a column an earlier one names: a second term on the same column orders nothing, and the engine refuses it.
func withoutRepeats(order []tds.OrderItem) []tds.OrderItem {
	seen := map[string]bool{}
	out := make([]tds.OrderItem, 0, len(order))
	for _, o := range order {
		if o.Column != "" && o.Expr == nil && o.Ordinal == 0 {
			k := strings.ToLower(o.Column)
			if seen[k] {
				continue
			}
			seen[k] = true
		}
		out = append(out, o)
	}
	return out
}

// orderColumn is the column a select item orders by where SQL Server sorts before it computes the item: a plain column, or an expression it simplifies to one.
func orderColumn(it tds.SelectItem) (string, bool) {
	switch {
	case it.Agg != tds.AggNone || it.Window != nil:
		return "", false
	case it.Expr != nil:
		return monotoneColumn(it.Expr)
	case it.Column == "" || strings.Contains(it.Column, "*"):
		return "", false
	}
	return it.Column, true
}

// monotoneColumn is the column ve is where SQL Server sorts by the column itself, which it does for a column and for a column with an integer added, taken away or multiplied by a positive integer (Id + 5, Id - 1, 2 * Id) and computes nothing of the select list before the sort; false for any other expression (-Id, Id * 2 + 1, Id / 2, Id % 4, 5 - Id, Id + 0.5), which it computes ahead of the sort together with the columns of the select list.
func monotoneColumn(ve *tds.ValueExpr) (string, bool) {
	switch {
	case ve == nil:
		return "", false
	case ve.Kind == tds.ValCol:
		return ve.Col, ve.Col != ""
	case ve.Kind != tds.ValBinary || ve.Unary || ve.Collate != "":
		return "", false
	}
	col := func(x *tds.ValueExpr) (string, bool) {
		return monotoneBare(x)
	}
	n := func(x *tds.ValueExpr) (int64, bool) {
		if x == nil || x.Kind != tds.ValLit || x.Bound || x.Dec != nil {
			return 0, false
		}
		v, ok := x.Lit.(int64)
		return v, ok
	}
	switch ve.Op {
	case "+":
		if _, ok := n(ve.Right); ok {
			return col(ve.Left)
		}
		if _, ok := n(ve.Left); ok {
			return col(ve.Right)
		}
	case "-":
		if _, ok := n(ve.Right); ok {
			return col(ve.Left)
		}
	case "*":
		if v, ok := n(ve.Right); ok && v > 0 {
			return col(ve.Left)
		}
		if v, ok := n(ve.Left); ok && v > 0 {
			return col(ve.Right)
		}
	}
	return "", false
}

func monotoneBare(x *tds.ValueExpr) (string, bool) {
	if x != nil && x.Kind == tds.ValCol && x.Col != "" {
		return x.Col, true
	}
	return "", false
}

// pushable is e with its columns named as the source names them; nil where e reads more than the plain columns of the source and constants.
func pushable(e *tds.Expr, column func(string) (string, bool)) *tds.Expr {
	switch {
	case e == nil:
		return nil
	case e.Pred != nil:
		p := e.Pred
		if p.Sub != nil {
			return nil
		}
		c := *p
		if p.LeftExpr != nil {
			left, ok := mappedValue(p.LeftExpr, column)
			if !ok {
				return nil
			}
			c.LeftExpr = left
		} else {
			col, ok := column(p.Column)
			if !ok {
				return nil
			}
			c.Column = col
		}
		switch v := p.Value.(type) {
		case *tds.ValueExpr:
			m, ok := mappedValue(v, column)
			if !ok {
				return nil
			}
			c.Value = m
		case tds.ColRef:
			col, ok := column(v.Name)
			if !ok {
				return nil
			}
			c.Value = tds.ColRef{Name: col}
		case *tds.ColRef:
			if v == nil {
				return nil
			}
			col, ok := column(v.Name)
			if !ok {
				return nil
			}
			c.Value = &tds.ColRef{Name: col}
		case *tds.Query:
			return nil
		}
		return &tds.Expr{Pred: &c}
	case len(e.And) > 0:
		var all []*tds.Expr
		for _, c := range e.And {
			m := pushable(c, column)
			if m == nil {
				return nil
			}
			all = append(all, m)
		}
		return &tds.Expr{And: all}
	case len(e.Or) > 0:
		var all []*tds.Expr
		for _, c := range e.Or {
			m := pushable(c, column)
			if m == nil {
				return nil
			}
			all = append(all, m)
		}
		return &tds.Expr{Or: all}
	case e.Not != nil:
		if m := pushable(e.Not, column); m != nil {
			return &tds.Expr{Not: m}
		}
	}
	return nil
}

// mappedValue is ve with each column named as the source names it; false where ve holds a sub-select or a window call, or a column the source does not answer plainly.
func mappedValue(ve *tds.ValueExpr, column func(string) (string, bool)) (*tds.ValueExpr, bool) {
	if ve == nil {
		return nil, true
	}
	if ve.Kind == tds.ValSubquery || ve.Kind == tds.ValWindow {
		return nil, false
	}
	c := *ve
	if ve.Kind == tds.ValCol {
		col, ok := column(ve.Col)
		if !ok {
			return nil, false
		}
		c.Col = col
	}
	var ok bool
	if c.Left, ok = mappedValue(ve.Left, column); !ok {
		return nil, false
	}
	if c.Right, ok = mappedValue(ve.Right, column); !ok {
		return nil, false
	}
	if c.Operand, ok = mappedValue(ve.Operand, column); !ok {
		return nil, false
	}
	if c.Else, ok = mappedValue(ve.Else, column); !ok {
		return nil, false
	}
	if len(ve.Args) > 0 {
		c.Args = make([]*tds.ValueExpr, len(ve.Args))
		for i, a := range ve.Args {
			if c.Args[i], ok = mappedValue(a, column); !ok {
				return nil, false
			}
		}
	}
	if len(ve.Whens) > 0 {
		c.Whens = make([]tds.CaseWhen, len(ve.Whens))
		for i, w := range ve.Whens {
			if w.Cond != nil {
				if c.Whens[i].Cond = pushable(w.Cond, column); c.Whens[i].Cond == nil {
					return nil, false
				}
			}
			if c.Whens[i].Match, ok = mappedValue(w.Match, column); !ok {
				return nil, false
			}
			if c.Whens[i].Result, ok = mappedValue(w.Result, column); !ok {
				return nil, false
			}
		}
	}
	return &c, true
}

// existsSubRows is runSubMaterialize of an EXISTS sub-select, read again without its select list where a row error stopped it: SQL Server computes none of it.
func existsSubRows(ctx context.Context, b tds.Backend, sub *tds.Query) ([][]any, error) {
	if c := collectorFrom(ctx); c != nil {
		c.nested++
		defer func() { c.nested-- }()
	}
	return existsRows(ctx, b, sub)
}

func existsRows(ctx context.Context, b tds.Backend, sub *tds.Query) ([][]any, error) {
	_, data, err := runMaterialize(ctx, b, sub)
	if err == nil || !isRowError(err) {
		return data, err
	}
	lean := existsQuery(sub)
	if lean == nil {
		return data, err
	}
	_, rows, err := runMaterialize(ctx, b, lean)
	return rows, err
}

// existsQuery is sub with a constant for its select list (a COUNT(*) for an aggregate, which answers its row whatever it selects): whether a SELECT has a row depends on neither what it selects nor how it orders. Nil for a set operation and a PIVOT.
func existsQuery(sub *tds.Query) *tds.Query {
	if sub.Union != nil || sub.Pivot != nil || sub.Unpivot != nil || len(sub.Select) == 0 {
		return nil
	}
	c := *sub
	c.Select = []tds.SelectItem{{Expr: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(1)}}}
	if exec.IsAggregate(sub) {
		c.Select = []tds.SelectItem{{Agg: tds.AggCount, Arg: "*"}}
	}
	c.Distinct, c.WithTies, c.OrderBy = false, false, nil
	return &c
}
