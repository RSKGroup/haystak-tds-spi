// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// sourceFilter is the conjuncts of a statement that read one of its sources alone, which SQL Server runs ahead of a column of that source; own is the lower case names the statement reaches the source by. A statement of one source may leave its columns unqualified, one of several does not.
type sourceFilter struct {
	conj []*tds.Expr
	own  map[string]bool

	// guard holds the rows of the source whose computed columns are read, where every row of it is needed to join but only these come out; the other rows answer NULL in those columns.
	guard []*tds.Expr

	// stmt, pos and alias say which source of which statement this is (pos -1: the FROM) where its rows may be narrowed to those the statement keeps; stmt is nil where they may not.
	stmt  *tds.Query
	pos   int
	alias string
}

func ownNames(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		if n = strings.ToLower(strings.Trim(n, "[]\"` ")); n != "" {
			m[n] = true
		}
	}
	return m
}

// column names a column of the statement as the source names it, where the source answers it as a plain column.
func (f sourceFilter) column(plain map[string]string) func(string) (string, bool) {
	return func(s string) (string, bool) {
		s = strings.Trim(s, "[]\"` ")
		if i := strings.LastIndex(s, "."); i >= 0 {
			if !f.own[strings.ToLower(strings.Trim(s[:i], "[]\"` "))] {
				return "", false
			}
			s = s[i+1:]
		}
		inner, ok := plain[strings.ToLower(strings.Trim(s, "[]\"` "))]
		return inner, ok
	}
}

// whereFilter is the filter of a statement that reads sub alone.
func whereFilter(q *tds.Query) sourceFilter {
	return sourceFilter{conj: flattenAnd(q.Where), own: ownNames(q.FromAlias), stmt: q, pos: -1, alias: q.FromAlias}
}

// nullExtended is whether the source at i (-1: the FROM) can come out of the join as NULLs.
func nullExtended(joins []tds.Join, i int) bool {
	return suppliesNulls(joins, i) || i >= 0 && joins[i].Type == tds.JoinOuterApply
}

// joinFilter is the filter of a statement that joins the source at pos (-1: the FROM): the conjuncts of its WHERE and of the ON of its inner joins that read it alone, those of its own ON where a LEFT join makes it the NULL side, the keys of the rows to its left, which is the semi-join that a table gets, and the keys of the tables an inner join after it keeps (later).
func joinFilter(q *tds.Query, joins []tds.Join, pos int, names []string, cols []catalog.Column, rows [][]any, env *exec.Env, later func(own map[string]bool) []*tds.Expr) sourceFilter {
	f := sourceFilter{own: ownNames(names...), stmt: q, pos: pos}
	if len(names) == 1 {
		f.alias = names[0]
	}
	nulls := nullExtended(q.Joins, pos)
	keep := func(conj []*tds.Expr, rejecting bool) {
		for _, c := range conj {
			if readsOnly(c, f.own) && (!rejecting || exec.RejectsNulls(c, exprCols(c))) {
				f.conj = append(f.conj, c)
			}
		}
	}
	keep(flattenAnd(q.Where), nulls)
	for _, j := range joins {
		if j.Type == tds.JoinInner {
			keep(flattenAnd(j.On), nulls)
		}
	}
	if pos >= 0 && joins[pos].Type == tds.JoinLeft {
		keep(flattenAnd(joins[pos].On), false)
	}
	if pos >= 0 && (joins[pos].Type == tds.JoinInner || joins[pos].Type == tds.JoinLeft) {
		f.conj = append(f.conj, keyFilters(joins[pos].On, f.own, cols, keptRows(cols, rows, leftConj(q, pos), env))...)
	}
	if later != nil && !hasRightOrFull(q) {
		f.conj = append(f.conj, later(f.own)...)
	}
	return f
}

// readsOnly is whether e reads columns qualified by one of own and no sub-select.
func readsOnly(e *tds.Expr, own map[string]bool) bool {
	cols := exprCols(e)
	if len(cols) == 0 || hasSubSelect(e) {
		return false
	}
	for _, c := range cols {
		if !own[strings.ToLower(strings.Trim(qualifierOf(c), "[]\"` "))] {
			return false
		}
	}
	return true
}

func hasSubSelect(e *tds.Expr) bool {
	if e == nil {
		return false
	}
	if p := e.Pred; p != nil {
		if p.Sub != nil || valueHasSub(p.LeftExpr) {
			return true
		}
		switch v := p.Value.(type) {
		case *tds.Query:
			return true
		case *tds.ValueExpr:
			if valueHasSub(v) {
				return true
			}
		}
	}
	for _, c := range e.And {
		if hasSubSelect(c) {
			return true
		}
	}
	for _, c := range e.Or {
		if hasSubSelect(c) {
			return true
		}
	}
	return hasSubSelect(e.Not)
}

func valueHasSub(ve *tds.ValueExpr) bool {
	if ve == nil {
		return false
	}
	if ve.Kind == tds.ValSubquery {
		return true
	}
	for _, c := range append([]*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else}, ve.Args...) {
		if valueHasSub(c) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if hasSubSelect(w.Cond) || valueHasSub(w.Match) || valueHasSub(w.Result) {
			return true
		}
	}
	return false
}

// keyFilters are the `col IN (keys)` of the equalities of on between a column of the source and a column of the rows to its left.
func keyFilters(on *tds.Expr, own map[string]bool, cols []catalog.Column, rows [][]any) []*tds.Expr {
	var out []*tds.Expr
	for _, c := range flattenAnd(on) {
		a, b, ok := columnEquality(c)
		if !ok {
			continue
		}
		mine, other := a, b
		ownA, ownB := own[strings.ToLower(qualifierOf(a))], own[strings.ToLower(qualifierOf(b))]
		switch {
		case ownA && !ownB:
		case ownB && !ownA:
			mine, other = b, a
		default:
			continue
		}
		at := -1
		for i, col := range cols {
			if strings.EqualFold(col.Name, other) {
				at = i
				break
			}
		}
		if at < 0 {
			continue
		}
		vals := distinctColValues(cols, rows, cols[at].Name)
		if len(vals) > semiJoinCap {
			continue
		}
		out = append(out, &tds.Expr{Pred: &tds.Predicate{Column: mine, Op: tds.OpIn, Value: vals}})
	}
	return out
}

// leftConj is the conjuncts of the WHERE that read only the sources to the left of the join at pos: SQL Server runs them before it joins or applies the source at pos. None where a RIGHT or FULL join could make those sources NULL.
func leftConj(q *tds.Query, pos int) []*tds.Expr {
	if hasRightOrFull(q) {
		return nil
	}
	before := ownNames(effAlias(q.FromAlias, q.Table))
	for _, j := range q.Joins[:pos] {
		for n := range ownNames(effAlias(j.Alias, j.Table)) {
			before[n] = true
		}
	}
	var out []*tds.Expr
	for _, c := range flattenAnd(q.Where) {
		if readsOnly(c, before) {
			out = append(out, c)
		}
	}
	return out
}

func hasRightOrFull(q *tds.Query) bool {
	for _, j := range q.Joins {
		if j.Type == tds.JoinRight || j.Type == tds.JoinFull {
			return true
		}
	}
	return false
}

// laterKeys are the `col IN (keys)` of the equalities between a column of the source and a column of a source that a join after it reads, an inner join or a LEFT join that a WHERE conjunct makes one, and the statement filters: only a row of the source that meets a kept row of that one can come out of the join.
func laterKeys(ctx context.Context, b tds.Backend, q *tds.Query, joins []tds.Join, pos int, own map[string]bool, env *exec.Env) []*tds.Expr {
	var out []*tds.Expr
	for k := pos + 1; k < len(joins); k++ {
		j := joins[k]
		if j.Type != tds.JoinInner && j.Type != tds.JoinLeft || j.FromFunc != nil || j.FromValues != nil {
			continue
		}
		alias := effAlias(j.Alias, j.Table)
		names := []string{alias}
		kept := joinFilter(q, joins, k, names, nil, nil, nil, nil).conj
		if j.Type == tds.JoinLeft {
			kept = rejectingConj(q.Where, ownNames(names...))
		}
		if len(kept) == 0 {
			continue
		}
		rcols, rrows, err := joinedRows(ctx, b, q, joins, k, names, kept)
		if err != nil {
			continue
		}
		rcols = qualify(rcols, alias)
		out = append(out, keyFilters(j.On, own, rcols, keptRows(rcols, rrows, kept, env))...)
	}
	return out
}

// rejectingConj is the conjuncts of where that read only the source own names and that no NULL-extended row satisfies.
func rejectingConj(where *tds.Expr, own map[string]bool) []*tds.Expr {
	var out []*tds.Expr
	for _, c := range flattenAnd(where) {
		if readsOnly(c, own) && exec.RejectsNulls(c, exprCols(c)) {
			out = append(out, c)
		}
	}
	return out
}

// joinedRows reads the source joined at k as joinQuery reads it, with the conjuncts as a hint of what to keep.
func joinedRows(ctx context.Context, b tds.Backend, q *tds.Query, joins []tds.Join, k int, names []string, kept []*tds.Expr) ([]catalog.Column, [][]any, error) {
	j := joins[k]
	filter := func() sourceFilter { return sourceFilter{conj: kept, own: ownNames(names...)} }
	switch cte := joinedCTE(q, j); {
	case cte != nil:
		return cteRows(ctx, b, q, j.Table, cte, filter)
	case j.FromSub != nil:
		return sourceRows(ctx, b, q, j.FromSub, filter)
	}
	return scanJoinSide(ctx, b, &tds.Query{Database: j.Database, Schema: j.Schema, Table: j.Table, Written: j.Written, FromAlias: effAlias(j.Alias, j.Table), Where: andAll(nil, kept)})
}

// keptRows is rows without those the conjuncts drop; rows where they cannot be told.
func keptRows(cols []catalog.Column, rows [][]any, conj []*tds.Expr, env *exec.Env) [][]any {
	if len(conj) == 0 {
		return rows
	}
	rs, err := exec.ApplyWith(cols, rows, &tds.Query{Where: andAll(nil, conj)}, env)
	if err != nil {
		return rows
	}
	if _, kept, err := materialize(rs); err == nil {
		return kept
	}
	return rows
}

// lateralLean is what a CROSS or OUTER APPLY source is read with once it has raised on a row: the filter of the statement on its alias, and the left rows the statement keeps, which SQL Server filters before it applies. outer is the statement without the source, whose own select list is no read of its columns.
type lateralLean struct {
	outer  *tds.Query
	filter sourceFilter
	left   []*tds.Expr
	env    *exec.Env

	// upto is the conjuncts of the WHERE that read the sources up to this one, which a row of them and of this one meets before the rest of the joins.
	upto []*tds.Expr
}

func lateralFor(ctx context.Context, b tds.Backend, q *tds.Query, pos int, names []string) *lateralLean {
	env := subEnv(ctx, b, q, true)
	outer := *q
	outer.Joins = append([]tds.Join(nil), q.Joins...)
	outer.Joins[pos].FromSub = nil
	return &lateralLean{outer: &outer, filter: joinFilter(q, q.Joins, pos, names, nil, nil, nil, nil), left: leftConj(q, pos), env: env, upto: leftConj(q, pos+1)}
}

// rejects is whether the statement's own filter on the left rows drops lr, so that the source is never read for it.
func (l *lateralLean) rejects(lcols []catalog.Column, lr []any) bool {
	return len(keptRows(lcols, [][]any{lr}, l.left, l.env)) == 0
}

// placeholder is the rows of the source for the left row lr when every one of them fails the filters of the statement on the sources up to this one: SQL Server computes the columns it selects only where the rows come out, so these are read over the columns the filters read (the others NULL) and the filters drop each of them again. False where one of them passes, which is read as it is.
func (l *lateralLean) placeholder(ctx func() context.Context, b tds.Backend, bound *tds.Query, lcols []catalog.Column, lr []any, alias string) ([]catalog.Column, [][]any, bool) {
	if len(l.upto) == 0 {
		return nil, nil, false
	}
	listed := listedSource(ctx(), b, bound)
	names := sourceNames(listed)
	if names == nil {
		return nil, nil, false
	}
	read := namesRead(&tds.Query{Where: andAll(nil, l.upto)})
	var items []tds.SelectItem
	for i, n := range names {
		if n != "" && read[n] {
			items = append(items, tds.SelectItem{Column: outputName(listed, i)})
		}
	}
	if len(items) == 0 {
		return nil, nil, false
	}
	narrowed, pruned := prunedSource(&tds.Query{Select: items}, listed)
	if !pruned {
		return nil, nil, false
	}
	rcols, rrows, err := runMaterialize(ctx(), b, narrowed)
	if err != nil {
		return nil, nil, false
	}
	all := append(append([]catalog.Column(nil), lcols...), qualify(rcols, alias)...)
	for _, rr := range rrows {
		if len(keptRows(all, [][]any{concatRow(lr, rr)}, l.upto, l.env)) > 0 {
			return nil, nil, false
		}
	}
	return rcols, rrows, true
}
