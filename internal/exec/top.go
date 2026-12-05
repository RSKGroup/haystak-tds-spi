// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// TopCount is what a TOP expression stands for once its sub-selects are read: the count of rows, or for PERCENT the percent and the count of rows it is at least. outer names the column a sub-select left in it reads from the query that holds the TOP, which Msg 4115 refuses as it does any column of that query.
func TopCount(ve *tds.ValueExpr, percent bool, outer func(*tds.Query) string) (int, float64, error) {
	if name := undeclaredVariable(ve); name != "" {
		return 0, 0, nameError(name)
	}
	var col string
	agg := anyValue(ve, func(n *tds.ValueExpr) bool {
		switch {
		case n.Kind == tds.ValCol && col == "":
			col = bareName(n.Col)
		case n.Kind == tds.ValSubquery && col == "":
			col = bareName(outer(n.Sub))
		case n.Kind == tds.ValFunc && aggFuncFromName(n.Func) != tds.AggNone:
			return true
		}
		return false
	})
	switch {
	case col != "":
		return 0, 0, &sqlError{4115, "The reference to column \"" + col + "\" is not allowed in an argument to a TOP, OFFSET, or FETCH clause. Only references to columns at an outer scope or standalone expressions and subqueries are allowed here."}
	case agg:
		return 0, 0, &sqlError{162, "Invalid expression in a TOP or OFFSET clause."}
	}
	v, err := evalValue(nil, nil, ve, &Env{})
	if err != nil {
		return 0, 0, err
	}
	if v == nil {
		if percent || anyValue(ve, func(n *tds.ValueExpr) bool { return n.Kind == tds.ValLit && n.LitType != nil }) {
			return 0, 0, &sqlError{1014, "A TOP or FETCH clause contains an invalid value."}
		}
		return 0, 0, &sqlError{1060, "The number of rows provided for a TOP or FETCH clauses row count parameter must be an integer."}
	}
	if percent {
		return topPercent(ve, v)
	}
	n, ok := topWhole(ve, v)
	switch {
	case !ok:
		return 0, 0, &sqlError{1060, "The number of rows provided for a TOP or FETCH clauses row count parameter must be an integer."}
	case n < 0:
		return 0, 0, &sqlError{127, "A TOP N or FETCH rowcount value may not be negative."}
	}
	return int(n), 0, nil
}

// topWhole is the count of rows v is when the expression has a whole-number type, or is a whole number written out.
func topWhole(ve *tds.ValueExpr, v any) (int64, bool) {
	if d, ok := v.(sqlvalue.Decimal); ok && ve.Kind == tds.ValLit && d.Scale() == 0 {
		return int64(d.Float64()), true
	}
	switch exprType(ve, nil, nil).Kind {
	case types.Int8, types.Int16, types.Int32, types.Int64:
		if n, ok := v.(int64); ok {
			return n, true
		}
	}
	return 0, false
}

func topPercent(ve *tds.ValueExpr, v any) (int, float64, error) {
	var p float64
	switch x := v.(type) {
	case int64:
		p = float64(x)
	case float64:
		p = x
	case sqlvalue.Decimal:
		p = x.Float64()
	case bool:
		if x {
			p = 1
		}
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return 0, 0, &sqlError{8114, "Error converting data type varchar to float."}
		}
		p = f
	default:
		name := "varbinary"
		if ve.Kind == tds.ValCast {
			name = strings.ToLower(ve.Cast)
		}
		return 0, 0, &sqlError{206, "Operand type clash: " + name + " is incompatible with float"}
	}
	if p < 0 || p > 100 || math.IsNaN(p) {
		return 0, 0, &sqlError{1031, "Percent values must be between 0 and 100."}
	}
	return int(math.Ceil(p)), p, nil
}

// undeclaredVariable is the first variable of a TOP count that no DECLARE made, which SQL Server binds before it looks at a column: the batch layer writes the value of every variable it knows, so one left as a name is unknown.
func undeclaredVariable(ve *tds.ValueExpr) string {
	var name string
	anyValue(ve, func(n *tds.ValueExpr) bool {
		switch {
		case n.Kind == tds.ValCol && strings.HasPrefix(n.Col, "@"):
			name = n.Col
		case n.Kind == tds.ValSubquery && n.Sub != nil:
			name = undeclaredInSelect(n.Sub)
		}
		return name != ""
	})
	return name
}

func undeclaredInSelect(q *tds.Query) string {
	for _, it := range q.Select {
		if strings.HasPrefix(it.Column, "@") {
			return it.Column
		}
		if it.Expr != nil {
			if name := undeclaredVariable(it.Expr); name != "" {
				return name
			}
		}
	}
	return ""
}
