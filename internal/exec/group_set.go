// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// groupSet is the grouping set a group row stands for: the columns the set groups by, every column of any set of the statement and the GROUP BY expressions.
type groupSet struct {
	cols, universe map[string]bool
	exprs          []tds.GroupExpr
}

// forSet is e with the grouping set a group row stands for; a nil e is an empty evaluator.
func (e *Env) forSet(gs *groupSet) *Env {
	var c Env
	if e != nil {
		c = *e
	}
	c.gset = gs
	return &c
}

func (e *Env) groupSet() *groupSet {
	if e == nil {
		return nil
	}
	return e.gset
}

// bind is the literal a GROUPING or GROUPING_ID call, or a GROUP BY expression this set rolls up (NULL), stands for in its group; ok is false for any other expression, and for no set.
func (g *groupSet) bind(ve *tds.ValueExpr) (*tds.ValueExpr, bool) {
	if g == nil || ve == nil {
		return nil, false
	}
	if ve.Kind == tds.ValFunc {
		if name := strings.ToUpper(ve.Func); name == "GROUPING" || name == "GROUPING_ID" {
			return &tds.ValueExpr{Kind: tds.ValLit, Lit: groupingValue(g.argColumns(ve.Args), name == "GROUPING_ID", g.cols)}, true
		}
	}
	for _, ge := range g.exprs {
		if g.universe[ge.Name] && !g.cols[ge.Name] && sameExpr(ge.Expr, ve) {
			return &tds.ValueExpr{Kind: tds.ValLit}, true
		}
	}
	return nil, false
}

// argColumns names the column each GROUPING argument stands for: a column, or the synthetic column of the GROUP BY expression it repeats.
func (g *groupSet) argColumns(args []*tds.ValueExpr) []string {
	cols := make([]string, 0, len(args))
	for _, a := range args {
		if a.Kind == tds.ValCol {
			cols = append(cols, a.Col)
			continue
		}
		for _, ge := range g.exprs {
			if sameExpr(ge.Expr, a) {
				cols = append(cols, ge.Name)
				break
			}
		}
	}
	return cols
}
