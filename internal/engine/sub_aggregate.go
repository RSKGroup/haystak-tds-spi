// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// outerAggregate tells whether a sub-select holds an aggregate over columns of q alone, which SQL Server runs over the rows of q (1567). A column is q's where it goes by a qualifier of a source of q, or where a sub-select with no source of its own reads it by a bare name.
func outerAggregate(q *tds.Query) exec.SubAggFn {
	quals := sourceQuals(q, true)
	return func(sub *tds.Query) bool {
		found := false
		binder{resolve: func(col string) (any, bool) {
			return nil, qualifierOf(col) == "" || quals[strings.ToLower(qualifierOf(col))]
		}, group: func(call *tds.ValueExpr) *tds.ValueExpr {
			found = true
			return call
		}}.query(sub, nil)
		return found
	}
}

// withSubAggregate is q as an aggregate query where a sub-select in its select list or ORDER BY holds an aggregate over columns of q alone: SQL Server runs that aggregate over the rows of q, so q answers one row, as a HAVING that holds makes it.
func withSubAggregate(q *tds.Query) *tds.Query {
	if exec.IsAggregate(q) {
		return q
	}
	holds := outerAggregate(q)
	found := false
	for _, it := range q.Select {
		found = found || valueSubs(it.Expr, holds)
	}
	for _, o := range q.OrderBy {
		found = found || valueSubs(o.Expr, holds)
	}
	if !found {
		return q
	}
	yes := true
	c := *q
	c.Having = &tds.Expr{Const: &yes}
	return &c
}

// valueSubs is whether f holds of a sub-select anywhere in ve.
func valueSubs(ve *tds.ValueExpr, f func(*tds.Query) bool) bool {
	if ve == nil {
		return false
	}
	if ve.Kind == tds.ValSubquery && f(ve.Sub) {
		return true
	}
	for _, c := range append([]*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else}, ve.Args...) {
		if valueSubs(c, f) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if valueSubs(w.Match, f) || valueSubs(w.Result, f) || condSubs(w.Cond, f) {
			return true
		}
	}
	return false
}

// condSubs is valueSubs for a condition.
func condSubs(e *tds.Expr, f func(*tds.Query) bool) bool {
	if e == nil {
		return false
	}
	if p := e.Pred; p != nil {
		if f(p.Sub) || valueSubs(p.LeftExpr, f) {
			return true
		}
		if v, ok := p.Value.(*tds.ValueExpr); ok && valueSubs(v, f) {
			return true
		}
	}
	for _, group := range [][]*tds.Expr{e.And, e.Or, {e.Not}} {
		for _, c := range group {
			if condSubs(c, f) {
				return true
			}
		}
	}
	return false
}
