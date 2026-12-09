// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// narrowKey marks a read of a statement over the columns of one source it filters on, which is not narrowed again.
type narrowKey struct{}

func narrowing(ctx context.Context) bool {
	n, _ := ctx.Value(narrowKey{}).(bool)
	return n
}

// maxNarrowDepth is how many sources deep a read of a source again is where a statement is still narrowed: a source read again as itself repeats the same read, and each of its levels would read the statement twice.
const maxNarrowDepth = 3

// tupleCap is how many distinct rows of the columns a statement filters a source by are written out as one OR of ANDs; more are written as a list per column, which keeps more rows of the source than the statement does.
const tupleCap = 64

// narrowConj are the conjuncts that keep of the source the rows its columns have a filter, a limit or a join of the statement keep, for a statement whose filters and limit no conjunct of its own writes as one on the source (a sub-select, an OR across sources, the NULL side of an outer join, a TOP). SQL Server computes the columns it selects only for the rows that come out of the filters, the joins and the limit, so the statement is run over the columns it reads there alone (the other columns of the source as NULL), and the rows of those columns that come out keep the rows of the source. Nil where the statement is no plain read of its source, where a column it reads there raises itself, and where too many rows come out.
func narrowConj(ctx context.Context, b tds.Backend, f sourceFilter, sub *tds.Query) (conj []*tds.Expr, guard bool) {
	q := f.stmt
	if q == nil || narrowing(ctx) || leanDepth(ctx) >= maxNarrowDepth || q.LimitPercent || f.alias == "" {
		return nil, false
	}
	if f.pos >= 0 && (f.pos >= len(q.Joins) || q.Joins[f.pos].FromSub == nil) {
		return nil, false
	}
	nq := *q
	nq.Select, nq.Distinct, nq.AsName, nq.ColNames = nil, false, "", nil
	nq.GroupBy, nq.GroupExprs, nq.GroupingSets, nq.GroupByCaseSensitive, nq.Having = nil, nil, nil, nil, nil
	nq.OrderBy, nq.Limit, nq.LimitPercent, nq.LimitTop, nq.LimitExpr, nq.LimitPct, nq.WithTies, nq.Offset = narrowOrder(q)
	nq.FromSub, nq.Joins = q.FromSub, append([]tds.Join(nil), q.Joins...)
	read := namesRead(&nq)
	for _, n := range []string{"newid", "rand"} {
		if read[n] {
			return nil, false
		}
	}
	listed := readySource(ctx, b, sub)
	names := sourceNames(listed)
	var cols []string
	var items []tds.SelectItem
	take := func(want func(i int, n string) bool) {
		for i, n := range names {
			if n != "" && want(i, n) {
				cols = append(cols, outputName(listed, i))
				items = append(items, tds.SelectItem{Column: f.alias + "." + cols[len(cols)-1]})
			}
		}
	}
	take(func(_ int, n string) bool { return read[n] })
	if len(cols) == 0 {
		// Nothing outside the select list reads the source (a TOP over it, a count of its rows): the rows are told apart by its plain columns, which compute nothing that raises.
		take(func(i int, _ string) bool { return !computed(listed.Select[i]) })
	}
	if len(cols) == 0 {
		return nil, false
	}
	narrowed, _ := prunedSource(&tds.Query{Select: items}, listed)
	nq.Select = items
	if f.pos < 0 {
		nq.FromSub = narrowed
	} else {
		nq.Joins[f.pos].FromSub = narrowed
	}
	_, data, err := runMaterialize(context.WithValue(context.WithValue(ctx, narrowKey{}, true), collectKey{}, (*nameCollector)(nil)), b, &nq)
	if err != nil {
		return nil, false
	}
	return tupleConj(cols, data), nullExtended(q.Joins, f.pos) || nq.Offset > 0
}

// withReads is outer reading the columns of conj as well, so that a source pruned for it keeps the columns the rows it narrows are told apart by.
func withReads(outer *tds.Query, conj []*tds.Expr) *tds.Query {
	if outerReadsAll(outer) {
		return outer
	}
	wide := *outer
	wide.Select = append([]tds.SelectItem(nil), outer.Select...)
	for _, e := range conj {
		for _, c := range exprCols(e) {
			wide.Select = append(wide.Select, tds.SelectItem{Column: c})
		}
	}
	return &wide
}

// outputName is the name the column at i of the source answers, as the source writes it.
func outputName(sub *tds.Query, i int) string {
	if i < len(sub.ColNames) {
		return sub.ColNames[i]
	}
	it := sub.Select[i]
	if it.Alias != "" {
		return it.Alias
	}
	return bareColumn(it.Column)
}

// narrowOrder is the ORDER BY and the limit of q where they decide which rows of the join come out: the rows that SQL Server computes the select list for. None where q groups, aggregates, takes distinct rows or a window, where an ordering term reads an aggregate or a column that cannot be told, or a limit is no number written out, which leaves the narrowed statement without a limit and so with rows the statement drops.
func narrowOrder(q *tds.Query) (order []tds.OrderItem, limit int, percent, top bool, expr *tds.ValueExpr, pct float64, ties bool, offset int) {
	if q.Limit == 0 && !q.LimitTop && q.Offset == 0 || q.LimitExpr != nil || q.Distinct || exec.IsAggregate(q) {
		return
	}
	for _, it := range q.Select {
		if it.Window != nil || hasWindow(it.Expr) {
			return
		}
	}
	order, ok := orderBelow(q.Select, q.OrderBy)
	if !ok {
		return nil, 0, false, false, nil, 0, false, 0
	}
	return order, q.Limit, q.LimitPercent, q.LimitTop, nil, q.LimitPct, q.WithTies, q.Offset
}

// tupleConj is the conjuncts that keep the rows of a source whose columns cols hold one of the tuples. An empty tuple list keeps no row.
func tupleConj(cols []string, data [][]any) []*tds.Expr {
	seen := map[string]bool{}
	var tuples [][]any
	for _, r := range data {
		if len(r) < len(cols) {
			return nil
		}
		k := fmt.Sprintf("%#v", r[:len(cols)])
		if !seen[k] {
			seen[k] = true
			tuples = append(tuples, r[:len(cols)])
		}
	}
	if len(tuples) > semiJoinCap {
		return nil
	}
	if len(tuples) == 0 {
		return []*tds.Expr{{Pred: &tds.Predicate{Column: cols[0], Op: tds.OpIn, Value: []any{}}}}
	}
	if len(cols) > 1 && len(tuples) <= tupleCap {
		var either []*tds.Expr
		for _, t := range tuples {
			var all []*tds.Expr
			for i, c := range cols {
				all = append(all, equalTo(c, t[i]))
			}
			either = append(either, &tds.Expr{And: all})
		}
		return []*tds.Expr{{Or: either}}
	}
	var out []*tds.Expr
	for i, c := range cols {
		var vals []any
		hasNull := false
		seenVal := map[string]bool{}
		for _, t := range tuples {
			if t[i] == nil {
				hasNull = true
				continue
			}
			if k := fmt.Sprintf("%#v", t[i]); !seenVal[k] {
				seenVal[k] = true
				vals = append(vals, t[i])
			}
		}
		out = append(out, memberOf(c, vals, hasNull))
	}
	return out
}

func equalTo(col string, v any) *tds.Expr {
	if v == nil {
		return &tds.Expr{Pred: &tds.Predicate{Column: col, Op: tds.OpIsNull}}
	}
	return &tds.Expr{Pred: &tds.Predicate{Column: col, Op: tds.OpEq, Value: v}}
}

func memberOf(col string, vals []any, hasNull bool) *tds.Expr {
	in := &tds.Expr{Pred: &tds.Predicate{Column: col, Op: tds.OpIn, Value: vals}}
	if !hasNull {
		return in
	}
	null := &tds.Expr{Pred: &tds.Predicate{Column: col, Op: tds.OpIsNull}}
	if len(vals) == 0 {
		return null
	}
	return &tds.Expr{Or: []*tds.Expr{in, null}}
}
