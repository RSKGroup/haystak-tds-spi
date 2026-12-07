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
	lean := leanSource(ctx, b, outer, sub, filter())
	if lean == nil {
		return cols, data, err
	}
	return runMaterialize(deeper(ctx), b, lean)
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
	lean, pruned := prunedSource(outer, listedSource(ctx, b, sub))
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
	if len(sub.Select) > 0 || sub.Union != nil || len(sub.Joins) > 0 || sub.Pivot != nil || sub.Unpivot != nil {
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
	if sub.Union != nil || len(sub.Joins) > 0 || sub.Pivot != nil || sub.Unpivot != nil || exec.IsAggregate(sub) {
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
	var moved []*tds.Expr
	for _, e := range f.conj {
		if m := pushable(e, column); m != nil {
			moved = append(moved, m)
		}
	}
	if sub.Limit != 0 || sub.LimitTop || sub.Offset != 0 {
		return topSource(sub, moved)
	}
	if len(moved) == 0 {
		return nil
	}
	c := *sub
	c.Where = andAll(sub.Where, moved)
	return &c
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
	aliases := map[string]bool{}
	for _, it := range sub.Select {
		aliases[strings.ToLower(it.Alias)] = true
	}
	for _, o := range sub.OrderBy {
		if o.Column == "" || aliases[strings.ToLower(bareColumn(o.Column))] {
			return nil
		}
	}
	deferred := false
	for _, it := range sub.Select {
		deferred = deferred || it.Expr != nil
	}
	if !deferred {
		return nil
	}
	inner := *sub
	inner.Select, inner.ColNames = nil, nil
	lean := &tds.Query{FromSub: &inner, FromAlias: effAlias(sub.FromAlias, sub.Table), Select: sub.Select, AsName: sub.AsName, ColNames: sub.ColNames}
	if len(moved) > 0 {
		lean.Where = andAll(nil, moved)
	}
	return lean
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
