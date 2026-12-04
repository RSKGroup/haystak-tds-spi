// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// sqlErrorList is the errors SQL Server sends for one statement, in order; the first is the statement's error and the rest follow it on the wire.
type sqlErrorList []error

func (l sqlErrorList) Error() string { return l[0].Error() }
func (l sqlErrorList) Unwrap() error { return l[0] }
func (l sqlErrorList) SQLNumber() int {
	var n interface{ SQLNumber() int }
	if errors.As(l[0], &n) {
		return n.SQLNumber()
	}
	return 0
}
func (l sqlErrorList) Following() []error { return l[1:] }

type orderErrors struct{ list []error }

func (c *orderErrors) add(number int, msg string) { c.list = append(c.list, &sqlError{number, msg}) }

func (c *orderErrors) addErr(err error) { c.list = append(c.list, err) }

func (c *orderErrors) result() error {
	switch len(c.list) {
	case 0:
		return nil
	case 1:
		return c.list[0]
	}
	return sqlErrorList(c.list)
}

func errNumber(err error) int {
	var n interface{ SQLNumber() int }
	if errors.As(err, &n) {
		return n.SQLNumber()
	}
	return 0
}

const (
	msgSetOrder      = "ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."
	msgDistinctOrder = "ORDER BY items must appear in the select list if SELECT DISTINCT is specified."
)

// walkCols calls f for every column an expression reads, outside a sub-query, a window and an aggregate call, and stops when f says so.
func walkCols(ve *tds.ValueExpr, f func(string) bool) bool {
	if ve == nil || ve.Kind == tds.ValSubquery || ve.Kind == tds.ValWindow {
		return false
	}
	if ve.Kind == tds.ValFunc && aggFuncFromName(ve.Func) != tds.AggNone {
		return false
	}
	if ve.Kind == tds.ValCol && f(ve.Col) {
		return true
	}
	for _, c := range []*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else} {
		if walkCols(c, f) {
			return true
		}
	}
	for _, a := range ve.Args {
		if walkCols(a, f) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if walkCols(w.Match, f) || walkCols(w.Result, f) || walkCondCols(w.Cond, f) {
			return true
		}
	}
	return false
}

func walkCondCols(e *tds.Expr, f func(string) bool) bool {
	if e == nil {
		return false
	}
	if p := e.Pred; p != nil {
		if p.LeftExpr == nil && p.Column != "" && f(p.Column) {
			return true
		}
		if walkCols(p.LeftExpr, f) {
			return true
		}
		if v, ok := p.Value.(*tds.ValueExpr); ok && walkCols(v, f) {
			return true
		}
	}
	for _, group := range [][]*tds.Expr{e.And, e.Or, {e.Not}} {
		for _, c := range group {
			if walkCondCols(c, f) {
				return true
			}
		}
	}
	return false
}

func firstUnknownCol(ve *tds.ValueExpr, known func(string) bool) string {
	var name string
	walkCols(ve, func(c string) bool {
		if !known(c) {
			name = c
			return true
		}
		return false
	})
	return name
}

func selectHasStar(sel []tds.SelectItem) bool {
	for _, it := range sel {
		if it.Column == "*" || strings.HasSuffix(it.Column, ".*") {
			return true
		}
	}
	return false
}

// orderError is what SQL Server says of an ORDER BY before it reads a row, term by term in the order written: a position outside the select list (108), a name nothing carries (207, 209), a column outside the GROUP BY (8127, only while no earlier term failed), a constant expression (408, which ends the list when it is the first failure and is skipped after one). Over a UNION every term that is not a select-list name or a position in range is followed by Msg 104; under SELECT DISTINCT a term outside the select list adds one Msg 145 at the end.
func orderError(q *tds.Query, env *Env, c *orderErrors) error {
	if len(q.OrderBy) == 0 {
		return c.result()
	}
	agg := isAggregate(q) && !env.setOp
	items := len(q.Select)
	switch {
	case env.setOp:
		items = len(env.srcCols)
	case selectHasStar(q.Select):
		items = 0
		if _, proj, err := projectItems(env.srcCols, indexCols(env.srcCols), q.Select); err == nil {
			items = len(proj)
		}
	}
	names := outputNames(q.Select)
	star := len(q.Select) == 0 || selectHasStar(q.Select)
	idx := indexCols(env.srcCols)
	outside := false
	bindFailed := func() bool { return len(c.list) > 0 }
	for i, o := range q.OrderBy {
		if items > 0 {
			if err := orderPositionError(o, items); err != nil {
				c.addErr(err)
				outside = true
				if env.setOp {
					c.add(104, msgSetOrder)
				}
				continue
			}
		}
		switch {
		case o.Expr != nil:
			if foldsToConstant(o.Expr, env) {
				if !bindFailed() {
					return &sqlError{408, "A constant expression was encountered in the ORDER BY list, position " + strconv.Itoa(i+1) + "."}
				}
				if env.setOp {
					c.add(104, msgSetOrder)
				}
				continue
			}
			switch {
			case env.setOp:
				if n := firstUnknownCol(o.Expr, func(col string) bool { _, ok := resolveCol(idx, col); return ok }); n != "" {
					c.add(207, "Invalid column name '"+bareName(n)+"'.")
				}
				c.add(104, msgSetOrder)
			case agg:
				(&groupCheck{q: q, env: env, c: c, grouping: true}).walk(8127, false).value(o.Expr, false)
				if len(q.GroupExprs) > 0 {
					continue
				}
				if err := ungroupedInValue(q, env, names, o.Expr); err != nil {
					if errNumber(err) != 8127 || !bindFailed() {
						c.addErr(err)
					}
				}
			default:
				if n := firstUnknownCol(o.Expr, func(col string) bool { return anySourceColumn(env, col) }); n != "" {
					c.add(207, "Invalid column name '"+bareName(n)+"'.")
					outside = true
				}
			}
		case o.Column != "" && o.Ordinal <= 0:
			switch {
			case env.setOp:
				if _, ok := resolveCol(idx, o.Column); !ok {
					c.add(207, "Invalid column name '"+bareName(o.Column)+"'.")
					c.add(104, msgSetOrder)
				}
			case agg:
				if namedIn(names, o.Column) || groupedColumn(q, o.Column) {
					continue
				}
				if err := orderColumnError(q, env, o.Column); errNumber(err) != 8127 || !bindFailed() {
					c.addErr(err)
				}
			default:
				switch {
				case namedIn(names, o.Column):
				case !anySourceColumn(env, o.Column):
					c.add(207, "Invalid column name '"+bareName(o.Column)+"'.")
					outside = true
				case q.Distinct && !star && !selected(q.Select, o.Column):
					outside = true
				}
			}
		}
	}
	if q.Distinct && outside && !env.setOp && !agg {
		c.add(145, msgDistinctOrder)
	}
	return c.result()
}

// selected reports whether a plain item of the select list reads col.
func selected(sel []tds.SelectItem, col string) bool {
	for _, it := range sel {
		if it.Agg == tds.AggNone && it.Expr == nil && it.Window == nil && it.Column != "" && sameColumn(it.Column, col) {
			return true
		}
	}
	return false
}

func anySourceColumn(env *Env, col string) bool {
	for _, c := range env.srcCols {
		if sameColumn(c.Name, col) {
			return true
		}
	}
	return false
}

// ErrorList is the errors of one statement as one error: the first, with the others following it on the wire.
func ErrorList(list []error) error {
	switch len(list) {
	case 0:
		return nil
	case 1:
		return list[0]
	}
	return sqlErrorList(list)
}

// SplitErrors is the errors an error stands for, in order.
func SplitErrors(err error) []error {
	if l, ok := err.(sqlErrorList); ok {
		return []error(l)
	}
	return []error{err}
}

// IsNameError is whether err is one of the errors NameSource raises for the names of a source.
func IsNameError(err error) bool { return NameErrorNumber(err) != 0 }

// NameErrorNumber is the number of an error about the names of a source, which is 8155, 8156, 8158 or 8159, and 0 for any other.
func NameErrorNumber(err error) int {
	switch n := errNumber(err); n {
	case 8155, 8156, 8158, 8159:
		return n
	}
	return 0
}
