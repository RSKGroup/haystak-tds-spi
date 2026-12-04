// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func bareName(s string) string {
	if i := strings.LastIndex(s, "."); i >= 0 {
		return s[i+1:]
	}
	return s
}

func qualifierOf(s string) string {
	if i := strings.LastIndex(s, "."); i >= 0 {
		return s[:i]
	}
	return ""
}

// sameColumn names one column twice: the bare names agree, and the qualifiers agree where both are written.
func sameColumn(a, b string) bool {
	if !strings.EqualFold(bareName(a), bareName(b)) {
		return false
	}
	qa, qb := qualifierOf(a), qualifierOf(b)
	return qa == "" || qb == "" || strings.EqualFold(qa, qb)
}

// outputNames are the names an ORDER BY term may use for the select list: an alias, or the column a plain item reads.
func outputNames(sel []tds.SelectItem) []string {
	var out []string
	for _, it := range sel {
		switch {
		case it.Alias != "":
			out = append(out, it.Alias)
		case it.Agg == tds.AggNone && it.Expr == nil && it.Window == nil && it.Column != "":
			out = append(out, bareName(it.Column))
		}
	}
	return out
}

func namedIn(names []string, col string) bool {
	for _, n := range names {
		if strings.EqualFold(n, col) {
			return true
		}
	}
	return false
}

func groupedColumn(q *tds.Query, col string) bool {
	for _, g := range q.GroupBy {
		if sameColumn(g, col) {
			return true
		}
	}
	return false
}

// PushableOrderBy reports whether a backend may answer the aggregate q itself: its ORDER BY holds only positions, select-list names and GROUP BY columns. A position outside the select list is Msg 108, raised before the backend is asked; any other term is left to the executor, which raises SQL Server's error for it.
func PushableOrderBy(q *tds.Query) (bool, error) {
	names := outputNames(q.Select)
	for _, o := range q.OrderBy {
		if len(q.Select) > 0 {
			if err := orderPositionError(o, len(q.Select)); err != nil {
				return false, err
			}
		}
		switch {
		case o.Expr != nil:
			return false, nil
		case o.Column != "" && o.Ordinal <= 0:
			if !namedIn(names, o.Column) && !groupedColumn(q, o.Column) {
				return false, nil
			}
		}
	}
	return true, nil
}

// aggOrderError raises, term by term, what SQL Server raises for the ORDER BY of a grouped query: 108, 8127, 207 or 209. A select-list name read inside an expression stays an output column, as the gateway has always read it.
func aggOrderError(q *tds.Query, env *Env) error {
	if len(q.OrderBy) == 0 {
		return nil
	}
	names := outputNames(q.Select)
	for i, o := range q.OrderBy {
		if err := orderTermError(o, i, len(q.Select), env); err != nil {
			return err
		}
		switch {
		case o.Expr != nil:
			if len(q.GroupExprs) > 0 {
				continue
			}
			if err := ungroupedInValue(q, env, names, o.Expr); err != nil {
				return err
			}
		case o.Column != "" && o.Ordinal <= 0:
			if namedIn(names, o.Column) || groupedColumn(q, o.Column) {
				continue
			}
			return orderColumnError(q, env, o.Column)
		}
	}
	return nil
}

func orderColumnError(q *tds.Query, env *Env, col string) error {
	var hits []string
	for _, c := range env.srcCols {
		if sameColumn(c.Name, col) {
			hits = append(hits, c.Name)
		}
	}
	switch len(hits) {
	case 0:
		return &sqlError{207, "Invalid column name '" + bareName(col) + "'."}
	case 1:
		name := hits[0]
		if qualifierOf(name) == "" {
			qual := q.FromAlias
			if qual == "" {
				qual = q.Table
			}
			if qual != "" {
				name = qual + "." + name
			}
		}
		return &sqlError{8127, "Column \"" + name + "\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."}
	}
	return &sqlError{209, "Ambiguous column name '" + bareName(col) + "'."}
}

// ungroupedInValue finds the first column read outside an aggregate call, a window and a sub-query that is not a GROUP BY column.
func ungroupedInValue(q *tds.Query, env *Env, names []string, ve *tds.ValueExpr) error {
	if ve == nil || ve.Kind == tds.ValSubquery || ve.Kind == tds.ValWindow {
		return nil
	}
	if ve.Kind == tds.ValFunc && aggFuncFromName(ve.Func) != tds.AggNone {
		return nil
	}
	if ve.Kind == tds.ValCol && !groupedColumn(q, ve.Col) && !namedIn(names, ve.Col) {
		return orderColumnError(q, env, ve.Col)
	}
	for _, c := range []*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else} {
		if err := ungroupedInValue(q, env, names, c); err != nil {
			return err
		}
	}
	for _, a := range ve.Args {
		if err := ungroupedInValue(q, env, names, a); err != nil {
			return err
		}
	}
	for _, w := range ve.Whens {
		if err := ungroupedInValue(q, env, names, w.Match); err != nil {
			return err
		}
		if err := ungroupedInValue(q, env, names, w.Result); err != nil {
			return err
		}
		if err := ungroupedInCond(q, env, names, w.Cond); err != nil {
			return err
		}
	}
	return nil
}

func ungroupedInCond(q *tds.Query, env *Env, names []string, e *tds.Expr) error {
	if e == nil {
		return nil
	}
	if p := e.Pred; p != nil {
		if p.LeftExpr == nil && p.Column != "" && !groupedColumn(q, p.Column) && !namedIn(names, p.Column) {
			return orderColumnError(q, env, p.Column)
		}
		if err := ungroupedInValue(q, env, names, p.LeftExpr); err != nil {
			return err
		}
		if v, ok := p.Value.(*tds.ValueExpr); ok {
			if err := ungroupedInValue(q, env, names, v); err != nil {
				return err
			}
		}
	}
	for _, group := range [][]*tds.Expr{e.And, e.Or, {e.Not}} {
		for _, c := range group {
			if err := ungroupedInCond(q, env, names, c); err != nil {
				return err
			}
		}
	}
	return nil
}
