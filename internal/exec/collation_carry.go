// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"slices"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/collate"
	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// carrier reads the columns of a source that carry a COLLATE: a column of a derived table or a WITH name answers the COLLATE of the select item it came from, which orders, groups and compares it wherever the statement reads the column, as if the COLLATE were written there.
type carrier struct {
	cols   []catalog.Column
	idx    map[string]int
	labels []string // for each column of cols the COLLATE it carries, "" where none; shorter where the columns after the last that carries one do not
	alias  string   // the name the FROM gives a single source, which qualifies its columns
	err    error    // the first collation conflict a comparison made of the carried COLLATEs ran into
}

// hasIndex is whether the column at i is the one idx names name.
func hasIndex(idx map[string]int, name string, i int) bool {
	j, ok := idx[name]
	return ok && j == i
}

// labelOf is the COLLATE the column called name carries.
func (c *carrier) labelOf(name string) string {
	if i, ok := resolveCol(c.idx, name); ok && i < len(c.labels) {
		return c.labels[i]
	}
	return ""
}

// markCarried notes the order each column of the source asks of its texts, by the names the statement may read it as.
func (e *Env) markCarried(c *carrier) {
	for i, label := range c.labels {
		k := settled(collationOrder(label), isNationalType(c.cols[i].Type))
		name := c.cols[i].Name
		e.markKind(name, k)
		if dot := strings.LastIndex(name, "."); dot >= 0 {
			if short := name[dot+1:]; hasIndex(c.idx, short, i) {
				e.markKind(short, k)
			}
		} else if c.alias != "" {
			e.markKind(c.alias+"."+name, k)
		}
	}
}

// value is ve with the COLLATE of the columns it reads written on them; a condition of a CASE and a window it holds are read the same way.
func (c *carrier) value(ve *tds.ValueExpr) *tds.ValueExpr {
	return rewriteValue(ve, func(n *tds.ValueExpr) (*tds.ValueExpr, bool) {
		switch {
		case n.Kind == tds.ValCol:
			if label := c.labelOf(n.Col); label != "" && n.Collate == "" {
				t := *n
				t.Collate = label
				return &t, true
			}
			return n, true
		case n.Kind == tds.ValCase:
			t := *n
			t.Operand, t.Else = c.value(n.Operand), c.value(n.Else)
			t.Whens = make([]tds.CaseWhen, len(n.Whens))
			for i, w := range n.Whens {
				t.Whens[i] = tds.CaseWhen{Cond: c.expr(w.Cond), Match: c.value(w.Match), Result: c.value(w.Result)}
			}
			return &t, true
		case n.Kind == tds.ValWindow && n.Window != nil:
			t := *n
			t.Window = c.window(n.Window)
			return &t, true
		}
		return nil, false
	})
}

// window is w with the COLLATE of the columns it reads written on them.
func (c *carrier) window(w *tds.WindowSpec) *tds.WindowSpec {
	t := *w
	t.Args = make([]*tds.ValueExpr, len(w.Args))
	for i, a := range w.Args {
		t.Args[i] = c.value(a)
	}
	if w.PartitionExprs != nil {
		t.PartitionExprs = make([]*tds.ValueExpr, len(w.PartitionExprs))
		for i, p := range w.PartitionExprs {
			t.PartitionExprs[i] = c.value(p)
		}
	}
	t.OrderBy = c.order(w.OrderBy)
	return &t
}

// order is the ORDER BY terms with the COLLATE of the column each reads written on it, as the order of the terms and the peers of a rank are told.
func (c *carrier) order(terms []tds.OrderItem) []tds.OrderItem {
	out := slices.Clone(terms)
	for i, o := range out {
		out[i].Expr = c.value(o.Expr)
		label := ""
		switch {
		case o.Collate != "":
			continue
		case out[i].Expr != nil:
			label = collate.Of(out[i].Expr)
		default:
			if label = c.labelOf(o.Column); label != "" {
				out[i].Collate = label
			}
		}
		if fold.CaseSensitive(label) {
			out[i].CaseSensitive = true
		}
	}
	return out
}

// carryQuery is q with the COLLATE of each column of the source written where the column is read: on the operands of its select list, WHERE, GROUP BY, HAVING and ORDER BY. A COLLATE written on the operand stays; q itself is not changed.
func (c *carrier) carryQuery(q *tds.Query) *tds.Query {
	out := *q
	value := c.value
	out.Select = slices.Clone(q.Select)
	for i, it := range out.Select {
		out.Select[i].Expr, out.Select[i].ArgExpr = value(it.Expr), value(it.ArgExpr)
		if it.Window != nil {
			out.Select[i].Window = c.window(it.Window)
		}
	}
	out.Where, out.Having = c.expr(q.Where), c.expr(q.Having)
	exact := func(name, label string) {
		if fold.CaseSensitive(label) {
			out.GroupByCaseSensitive = append(slices.Clone(out.GroupByCaseSensitive), name)
		}
	}
	if q.GroupExprs != nil {
		out.GroupExprs = make([]tds.GroupExpr, len(q.GroupExprs))
		for i, g := range q.GroupExprs {
			out.GroupExprs[i] = tds.GroupExpr{Name: g.Name, Expr: value(g.Expr)}
			exact(g.Name, collate.Of(out.GroupExprs[i].Expr))
		}
	}
	for _, name := range q.GroupBy {
		exact(name, c.labelOf(name))
	}
	out.OrderBy = c.order(q.OrderBy)
	return &out
}

// expr is e with the COLLATE of the columns it compares carried to each comparison.
func (c *carrier) expr(e *tds.Expr) *tds.Expr {
	if e == nil {
		return nil
	}
	out := *e
	list := func(in []*tds.Expr) []*tds.Expr {
		if in == nil {
			return nil
		}
		next := make([]*tds.Expr, len(in))
		for i, x := range in {
			next[i] = c.expr(x)
		}
		return next
	}
	out.And, out.Or, out.Not = list(e.And), list(e.Or), c.expr(e.Not)
	if e.Pred != nil {
		out.Pred = c.pred(e.Pred)
	}
	return &out
}

// pred is p read as written with a COLLATE where one of its operands is a column that carries one: the comparison is then made, as for any COLLATE, by the rules of that collation.
func (c *carrier) pred(p *tds.Predicate) *tds.Predicate {
	out := *p
	out.LeftExpr = c.value(p.LeftExpr)
	var label string
	if out.LeftExpr != nil {
		label = collate.Of(out.LeftExpr)
	} else {
		label = c.labelOf(p.Column)
	}
	switch v := p.Value.(type) {
	case *tds.ValueExpr:
		out.Value = c.value(v)
		if label == "" {
			label = collate.Of(out.Value.(*tds.ValueExpr))
		}
	case tds.ColRef:
		if label == "" {
			label = c.labelOf(v.Name)
		}
	}
	c.conflict(p, out.LeftExpr, out.Value)
	if label != "" && p.Collate == "" {
		out.Collate = label
		out.CaseSensitive = fold.CaseSensitive(label)
	}
	return &out
}

// conflict notes Msg 468 for the two sides of a comparison that read different collations, where one of them is the COLLATE of a column of the source: the other is a COLLATE written on its operand, which is the parser's where both are written. left and right are the operands with the COLLATE of the columns written on them.
func (c *carrier) conflict(p *tds.Predicate, left *tds.ValueExpr, right any) {
	name, ok := ConflictOps[p.Op]
	if !ok || c.err != nil {
		return
	}
	l := collate.Of(left)
	if left == nil {
		l = c.labelOf(p.Column)
	}
	var r string
	switch v := right.(type) {
	case *tds.ValueExpr:
		r = collate.OfOperand(v)
	case tds.ColRef:
		r = c.labelOf(v.Name)
	default:
		r = p.Collate // a COLLATE the pattern of a LIKE was written with
	}
	c.err = Conflict(name, l, r)
}
