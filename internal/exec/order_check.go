// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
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
	msgOrderTwice    = "A column has been specified more than once in the order by list. Columns in the order by list must be unique."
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

// unboundTerm is whether an ORDER BY column goes by a qualifier no source has: over a set operation, no source of its first SELECT.
func unboundTerm(q *tds.Query, env *Env, col string) bool {
	if env.setOp {
		return env.setFirst != nil && unboundQualifier(env.setFirst, &Env{srcCols: env.setSources}, col)
	}
	return unboundQualifier(q, env, col)
}

// firstUnbound is the error for the first column of ve that goes by a qualifier no source has (Msg 4104) or that no source carries (Msg 207).
func firstUnbound(q *tds.Query, env *Env, ve *tds.ValueExpr) error {
	var err error
	walkCols(ve, func(col string) bool {
		switch {
		case unboundQualifier(q, env, col):
			err = &sqlError{4104, "The multi-part identifier \"" + col + "\" could not be bound."}
		case !anySourceColumn(env, col):
			err = nameError(col)
		default:
			return false
		}
		return true
	})
	return err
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
	var seen []orderKeyed
	badAt := map[int]bool{}
	for i, o := range q.OrderBy {
		if items > 0 {
			if err := orderPositionError(o, items); err != nil {
				c.addErr(err)
				outside = true
				if env.setOp {
					c.add(104, msgSetOrder)
				}
				if badAt[o.Ordinal] {
					c.add(169, msgOrderTwice)
				}
				badAt[o.Ordinal] = true
				continue
			}
		}
		if key, at := orderKey(o, q, env, star, idx); key != nil && !unboundTerm(q, env, o.Column) {
			if slices.ContainsFunc(seen, func(k orderKeyed) bool { return sameExpr(k.expr, key) && (k.at < 0 || at < 0 || k.at == at) }) {
				c.add(169, msgOrderTwice)
				continue
			}
			seen = append(seen, orderKeyed{key, at})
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
				walkCols(o.Expr, func(col string) bool {
					if !slices.ContainsFunc(env.setSources, func(sc catalog.Column) bool { return sameColumn(sc.Name, col) }) {
						c.add(207, "Invalid column name '"+bareName(col)+"'.")
					}
					return false
				})
				c.add(104, msgSetOrder)
			case agg:
				if err := firstUnbound(q, env, o.Expr); err != nil {
					c.addErr(err)
					continue
				}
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
				if err := firstUnbound(q, env, o.Expr); err != nil {
					c.addErr(err)
					outside = true
				} else if n := firstUnknownCol(o.Expr, func(col string) bool { return !ambiguousColumn(env, col) }); n != "" {
					c.add(209, "Ambiguous column name '"+bareName(n)+"'.")
					outside = true
				} else if q.Distinct && !selectsExpr(q.Select, o.Expr) {
					outside = true
				}
			}
		case o.Column != "" && o.Ordinal <= 0:
			switch {
			case env.setOp:
				bad := unboundTerm(q, env, o.Column)
				if _, ok := resolveCol(idx, o.Column); !bad && (ok || env.setFromFirst(o.Column) >= 0) {
					break
				}
				switch {
				case bad:
					c.add(4104, "The multi-part identifier \""+o.Column+"\" could not be bound.")
				case !slices.ContainsFunc(env.setSources, func(sc catalog.Column) bool { return sameColumn(sc.Name, o.Column) }):
					c.addErr(nameError(o.Column))
				}
				c.add(104, msgSetOrder)
			case agg:
				if unboundQualifier(q, env, o.Column) {
					c.add(4104, "The multi-part identifier \""+o.Column+"\" could not be bound.")
					continue
				}
				if namedIn(names, o.Column) || groupedColumn(q, o.Column) {
					continue
				}
				if err := orderColumnError(q, env, o.Column); errNumber(err) != 8127 || !bindFailed() {
					c.addErr(err)
				}
			default:
				switch {
				case namedTwice(names, o.Column):
					c.add(209, "Ambiguous column name '"+bareName(o.Column)+"'.")
					outside = true
				case namedIn(names, o.Column):
				case unboundQualifier(q, env, o.Column):
					c.add(4104, "The multi-part identifier \""+o.Column+"\" could not be bound.")
					outside = true
				case !anySourceColumn(env, o.Column):
					c.addErr(nameError(o.Column))
					outside = true
				case ambiguousColumn(env, o.Column):
					c.add(209, "Ambiguous column name '"+bareName(o.Column)+"'.")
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

type orderKeyed struct {
	expr *tds.ValueExpr
	at   int // the select item a position or alias names, or -1
}

// orderKey is what an ORDER BY term sorts by, as a value two terms can be compared by, and the select item it names; nil where it names nothing the statement has.
func orderKey(o tds.OrderItem, q *tds.Query, env *Env, star bool, idx map[string]int) (*tds.ValueExpr, int) {
	known := func(c string) bool { _, ok := resolveCol(idx, c); return ok || anySourceColumn(env, c) }
	col := func(name string) *tds.ValueExpr {
		if !known(name) {
			return nil
		}
		return &tds.ValueExpr{Kind: tds.ValCol, Col: name}
	}
	item := func(i int) *tds.ValueExpr {
		if env.setOp || star {
			if _, proj, err := projectItems(env.srcCols, idx, q.Select); !env.setOp && err == nil && i < len(proj) {
				return col(env.srcCols[proj[i]].Name)
			}
			if env.setOp && i < len(env.srcCols) {
				return col(env.srcCols[i].Name)
			}
			return nil
		}
		if i >= len(q.Select) {
			return nil
		}
		it := q.Select[i]
		switch {
		case it.Expr != nil:
			if firstUnknownCol(it.Expr, known) != "" {
				return nil
			}
			return it.Expr
		case it.Agg == tds.AggNone && it.Window == nil && it.Column != "":
			return col(it.Column)
		}
		return &tds.ValueExpr{Kind: tds.ValFunc, Func: "#item" + strconv.Itoa(i)}
	}
	at := func(i int) int {
		if env.setOp || star {
			return -1
		}
		return i
	}
	switch {
	case o.Expr != nil:
		if firstUnknownCol(o.Expr, known) != "" || !readsColumnOrCall(o.Expr) {
			return nil, -1
		}
		return o.Expr, -1
	case o.Ordinal > 0:
		return item(o.Ordinal - 1), at(o.Ordinal - 1)
	case o.Column != "":
		if !env.setOp && !star {
			for i, it := range q.Select {
				if (it.Alias != "" && strings.EqualFold(it.Alias, o.Column)) || (it.Alias == "" && it.Agg == tds.AggNone && it.Expr == nil && it.Window == nil && it.Column != "" && strings.EqualFold(bareName(it.Column), o.Column)) {
					return item(i), i
				}
			}
		}
		return col(o.Column), -1
	}
	return nil, -1
}

// readsColumnOrCall is whether an expression holds a column or a function call; a variable or an outer column is a literal here, and two of those that read alike are not one term.
func readsColumnOrCall(ve *tds.ValueExpr) bool {
	if ve == nil {
		return false
	}
	if ve.Kind == tds.ValCol || ve.Kind == tds.ValFunc {
		return true
	}
	for _, c := range append([]*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else}, ve.Args...) {
		if readsColumnOrCall(c) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if readsColumnOrCall(w.Match) || readsColumnOrCall(w.Result) {
			return true
		}
	}
	return false
}

// selectsExpr is whether an item of the select list is the expression e.
func selectsExpr(sel []tds.SelectItem, e *tds.ValueExpr) bool {
	for _, it := range sel {
		if it.Expr != nil && sameExpr(it.Expr, e) {
			return true
		}
	}
	return false
}

// setFromFirst is the place in the select list of the first SELECT of a set operation whose item reads the column col, or -1: ORDER BY may name the source of an output column.
func (e *Env) setFromFirst(col string) int {
	if e.setFirst == nil {
		return -1
	}
	for i, it := range e.setFirst.Select {
		if it.Agg == tds.AggNone && it.Expr == nil && it.Window == nil && it.Column != "" && !isStar(it) && sameColumn(it.Column, col) {
			return i
		}
	}
	return -1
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

// InvalidColumnNames is the names of the columns an error says are invalid (the text of Msg 207), and whether every error it stands for is that one.
func InvalidColumnNames(err error) ([]string, bool) {
	var names []string
	for _, e := range SplitErrors(err) {
		name, ok := strings.CutPrefix(e.Error(), "Invalid column name '")
		if !ok {
			return nil, false
		}
		names = append(names, strings.TrimSuffix(name, "'."))
	}
	return names, len(names) > 0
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
