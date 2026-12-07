// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"fmt"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// A window function is a value (tds.ValWindow) wherever a value is read, so arithmetic, CAST and CASE can wrap it, and a window reads the aggregates of its own query's GROUP BY: the window runs over the grouped rows.

var errWindowPlacement error = &sqlError{4108, "Windowed functions can only appear in the SELECT or ORDER BY clauses."}
var errWindowNested error = &sqlError{4109, "Windowed functions cannot be used in the context of another windowed function or aggregate."}

// rewriteValue returns ve with f applied to each node from the top: where f answers true its result stands for the node and the children are left alone, otherwise the children are rewritten; ve itself comes back when nothing under it changed.
func rewriteValue(ve *tds.ValueExpr, f func(*tds.ValueExpr) (*tds.ValueExpr, bool)) *tds.ValueExpr {
	if ve == nil {
		return nil
	}
	if r, ok := f(ve); ok {
		return r
	}
	l, r, o, e := rewriteValue(ve.Left, f), rewriteValue(ve.Right, f), rewriteValue(ve.Operand, f), rewriteValue(ve.Else, f)
	changed := l != ve.Left || r != ve.Right || o != ve.Operand || e != ve.Else
	var args []*tds.ValueExpr
	if ve.Args != nil {
		args = make([]*tds.ValueExpr, len(ve.Args))
		for i, a := range ve.Args {
			args[i] = rewriteValue(a, f)
			changed = changed || args[i] != a
		}
	}
	var whens []tds.CaseWhen
	if ve.Whens != nil {
		whens = make([]tds.CaseWhen, len(ve.Whens))
		for i, w := range ve.Whens {
			whens[i] = tds.CaseWhen{Cond: rewriteExpr(w.Cond, f), Match: rewriteValue(w.Match, f), Result: rewriteValue(w.Result, f)}
			changed = changed || whens[i] != w
		}
	}
	if !changed {
		return ve
	}
	out := *ve
	out.Left, out.Right, out.Operand, out.Else, out.Args, out.Whens = l, r, o, e, args, whens
	return &out
}

func rewriteExpr(e *tds.Expr, f func(*tds.ValueExpr) (*tds.ValueExpr, bool)) *tds.Expr {
	if e == nil {
		return nil
	}
	changed := false
	list := func(in []*tds.Expr) []*tds.Expr {
		if in == nil {
			return nil
		}
		out := make([]*tds.Expr, len(in))
		for i, c := range in {
			out[i] = rewriteExpr(c, f)
			changed = changed || out[i] != c
		}
		return out
	}
	and, or, not := list(e.And), list(e.Or), rewriteExpr(e.Not, f)
	changed = changed || not != e.Not
	pred := e.Pred
	if pred != nil {
		le := rewriteValue(pred.LeftExpr, f)
		v, isVal := pred.Value.(*tds.ValueExpr)
		var nv *tds.ValueExpr
		if isVal {
			nv = rewriteValue(v, f)
		}
		if le != pred.LeftExpr || (isVal && nv != v) {
			p := *pred
			p.LeftExpr = le
			if isVal {
				p.Value = nv
			}
			pred = &p
			changed = true
		}
	}
	if !changed {
		return e
	}
	out := *e
	out.And, out.Or, out.Not, out.Pred = and, or, not, pred
	return &out
}

// anyValue reports whether visit is true for some node of ve (a window's own arguments are not entered).
func anyValue(ve *tds.ValueExpr, visit func(*tds.ValueExpr) bool) bool {
	found := false
	rewriteValue(ve, func(n *tds.ValueExpr) (*tds.ValueExpr, bool) {
		if found {
			return n, true
		}
		if visit(n) {
			found = true
			return n, true
		}
		return nil, false
	})
	return found
}

func anyExpr(e *tds.Expr, visit func(*tds.ValueExpr) bool) bool {
	found := false
	rewriteExpr(e, func(n *tds.ValueExpr) (*tds.ValueExpr, bool) {
		if found {
			return n, true
		}
		if visit(n) {
			found = true
			return n, true
		}
		return nil, false
	})
	return found
}

func isWindowNode(n *tds.ValueExpr) bool { return n.Kind == tds.ValWindow }

func hasWindow(ve *tds.ValueExpr) bool { return anyValue(ve, isWindowNode) }

// specValues are the expressions a window reads: its arguments and the expression terms of its PARTITION BY, ORDER BY and WITHIN GROUP.
func specValues(w *tds.WindowSpec) []*tds.ValueExpr {
	out := append([]*tds.ValueExpr{}, w.Args...)
	out = append(out, w.PartitionExprs...)
	for _, o := range w.OrderBy {
		out = append(out, o.Expr)
	}
	for _, o := range w.WithinGroup {
		out = append(out, o.Expr)
	}
	return out
}

// specHasAgg reports an aggregate call inside a window's arguments or ordering, as SUM(SUM(x)) OVER () or RANK() OVER (ORDER BY SUM(x)): the window then runs over a grouped query.
func specHasAgg(w *tds.WindowSpec) bool {
	for _, ve := range specValues(w) {
		if hasAggCall(ve) {
			return true
		}
	}
	return false
}

func specHasWindow(w *tds.WindowSpec) bool {
	for _, ve := range specValues(w) {
		if hasWindow(ve) {
			return true
		}
	}
	return false
}

// queryHasWindow reports a window function anywhere in q's select list or ORDER BY.
func queryHasWindow(q *tds.Query) bool {
	for _, it := range q.Select {
		if it.Window != nil || hasWindow(it.Expr) {
			return true
		}
	}
	for _, o := range q.OrderBy {
		if hasWindow(o.Expr) {
			return true
		}
	}
	return false
}

// windowPlacement is the error SQL Server finds at compile: a window function outside the select list and ORDER BY (4108), or inside another window or an aggregate (4109).
func windowPlacement(q *tds.Query) error {
	inAgg := func(n *tds.ValueExpr) bool {
		if n.Kind == tds.ValFunc && aggFuncFromName(n.Func) != tds.AggNone {
			for _, a := range n.Args {
				if hasWindow(a) {
					return true
				}
			}
		}
		return false
	}
	for _, it := range q.Select {
		switch {
		case it.Window != nil:
			if specHasWindow(it.Window) {
				return errWindowNested
			}
		case hasWindow(it.ArgExpr), anyValue(it.Expr, inAgg):
			return errWindowNested
		}
		if it.Expr != nil {
			if err := windowsInSpecs(it.Expr); err != nil {
				return err
			}
		}
	}
	for _, o := range q.OrderBy {
		if anyValue(o.Expr, inAgg) {
			return errWindowNested
		}
		if err := windowsInSpecs(o.Expr); err != nil {
			return err
		}
	}
	if anyExpr(q.Where, isWindowNode) || anyExpr(q.Having, isWindowNode) {
		return errWindowPlacement
	}
	for _, g := range q.GroupExprs {
		if hasWindow(g.Expr) {
			return errWindowPlacement
		}
	}
	return nil
}

// windowsInSpecs raises 4109 for a window whose own arguments or ordering hold a window.
func windowsInSpecs(ve *tds.ValueExpr) error {
	var err error
	anyValue(ve, func(n *tds.ValueExpr) bool {
		if n.Kind == tds.ValWindow && specHasWindow(n.Window) {
			err = errWindowNested
			return true
		}
		return false
	})
	return err
}

type windowDef struct {
	name string
	spec *tds.WindowSpec
}

// windowLift names each window function of a query by a synthetic column, so the rows can carry its value and the expression around it read it like any column.
type windowLift struct{ defs []windowDef }

func (l *windowLift) add(w *tds.WindowSpec) string {
	name := fmt.Sprintf("__win%d", len(l.defs))
	l.defs = append(l.defs, windowDef{name, w})
	return name
}

func (l *windowLift) value(ve *tds.ValueExpr) *tds.ValueExpr {
	return rewriteValue(ve, func(n *tds.ValueExpr) (*tds.ValueExpr, bool) {
		if n.Kind != tds.ValWindow {
			return nil, false
		}
		return &tds.ValueExpr{Kind: tds.ValCol, Col: l.add(n.Window)}, true
	})
}

// aggWindows runs a grouped query that has window functions: the groups and their aggregates are computed first (stage one: the group columns, and each part of the select list and the windows that reads the groups), then the windows and what wraps them run over the grouped rows as over any rows (stage two), with the ORDER BY, TOP and DISTINCT of the query after them.
func aggWindows(cols []catalog.Column, idx map[string]int, rows [][]any, q *tds.Query, env *Env) (tds.Rows, error) {
	h := &hoister{idx: idx}
	sel2 := make([]tds.SelectItem, len(q.Select))
	for k, it := range q.Select {
		switch {
		case it.Window != nil:
			sel2[k] = tds.SelectItem{Window: h.spec(it.Window), Alias: it.Alias}
		case it.Expr != nil && hasWindow(it.Expr):
			sel2[k] = tds.SelectItem{Expr: rewriteValue(it.Expr, h.visit), Alias: it.Alias}
		case it.Agg == tds.AggNone && it.Expr == nil && it.Column != "":
			sel2[k] = it
		default:
			name, err := h.item(cols, it)
			if err != nil {
				return nil, err
			}
			sel2[k] = tds.SelectItem{Column: name.col, Alias: name.alias}
		}
	}
	order2 := append([]tds.OrderItem{}, q.OrderBy...)
	for i, o := range order2 {
		if o.Expr != nil {
			order2[i].Expr = rewriteValue(o.Expr, h.visit)
		}
	}

	q1 := *q
	q1.Select = make([]tds.SelectItem, 0, len(q.GroupBy)+len(h.items))
	for _, g := range q.GroupBy {
		q1.Select = append(q1.Select, tds.SelectItem{Column: g})
	}
	q1.Select = append(q1.Select, h.items...)
	q1.OrderBy, q1.Limit, q1.LimitPct, q1.LimitPercent, q1.LimitTop, q1.WithTies, q1.Offset, q1.Distinct = nil, 0, 0, false, false, false, 0, false

	mCols, mRows, mSel, err := materializeAggArgs(cols, idx, rows, q1.Select, env)
	if err != nil {
		return nil, err
	}
	gCols, gRows, err := materializeGroupExprs(mCols, indexCols(mCols), mRows, q1.GroupExprs, env)
	if err != nil {
		return nil, err
	}
	q1.Select = mSel
	grouped, err := aggregate(gCols, indexCols(gCols), gRows, &q1, env)
	if err != nil {
		return nil, err
	}
	mr, ok := grouped.(*memRows)
	if !ok {
		return nil, fmt.Errorf("exec: grouped rows of an unexpected kind")
	}
	env.hoisted = map[string]collKind{}
	for _, it := range h.items {
		if it.Expr != nil {
			if k := env.operandKind(it.Expr); k != collNone {
				env.hoisted[it.Alias] = k
			}
		}
	}
	q2 := tds.Query{Select: sel2, OrderBy: order2, Distinct: q.Distinct, Limit: q.Limit, LimitPct: q.LimitPct, LimitPercent: q.LimitPercent, LimitTop: q.LimitTop, WithTies: q.WithTies, Offset: q.Offset, Collated: q.Collated}
	return ApplyWith(mr.cols, mr.data, &q2, env)
}

// hoister collects the parts of a grouped query's select list, ORDER BY and windows that stage one must compute for each group.
type hoister struct {
	idx   map[string]int
	items []tds.SelectItem
}

type hoisted struct{ col, alias string }

// item hoists a whole select item that holds no window; the column keeps the name the grouped query would have given it.
func (h *hoister) item(cols []catalog.Column, it tds.SelectItem) (hoisted, error) {
	named, err := aggOutCols(cols, h.idx, []tds.SelectItem{it})
	if err != nil {
		return hoisted{}, err
	}
	c := it
	c.Alias = h.next()
	h.items = append(h.items, c)
	return hoisted{col: c.Alias, alias: named[0].Name}, nil
}

func (h *hoister) next() string { return fmt.Sprintf("__exprh%d", len(h.items)) }

// visit hoists each part of an expression that holds no window and reads the groups (an aggregate, an expression over one), keeps constants and plain columns (the grouping columns, which stage one passes on) where they are, and enters what wraps a window.
func (h *hoister) visit(n *tds.ValueExpr) (*tds.ValueExpr, bool) {
	switch {
	case n.Kind == tds.ValWindow:
		return &tds.ValueExpr{Kind: tds.ValWindow, Window: h.spec(n.Window)}, true
	case hasWindow(n):
		return nil, false
	case isConst(n):
		return n, true
	case n.Kind == tds.ValCol:
		return n, true
	}
	name := h.next()
	h.items = append(h.items, tds.SelectItem{Expr: n, Alias: name})
	return &tds.ValueExpr{Kind: tds.ValCol, Col: name}, true
}

func (h *hoister) spec(w *tds.WindowSpec) *tds.WindowSpec {
	c := *w
	c.Args = make([]*tds.ValueExpr, len(w.Args))
	for i, a := range w.Args {
		c.Args[i] = rewriteValue(a, h.visit)
	}
	if w.PartitionExprs != nil {
		c.PartitionExprs = make([]*tds.ValueExpr, len(w.PartitionExprs))
		for i, e := range w.PartitionExprs {
			if e != nil {
				c.PartitionExprs[i] = rewriteValue(e, h.visit)
			}
		}
	}
	c.OrderBy = h.orders(w.OrderBy)
	c.WithinGroup = h.orders(w.WithinGroup)
	return &c
}

func (h *hoister) orders(in []tds.OrderItem) []tds.OrderItem {
	if in == nil {
		return nil
	}
	out := append([]tds.OrderItem{}, in...)
	for i, o := range out {
		if o.Expr != nil {
			out[i].Expr = rewriteValue(o.Expr, h.visit)
		}
	}
	return out
}
