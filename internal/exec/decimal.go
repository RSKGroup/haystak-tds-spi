// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A decimal literal, a CAST to decimal and the arithmetic over them are held as sqlvalue.Decimal, so a scale and a rounding SQL Server keeps are kept; a decimal beside a float, and every number a store hands over, stays a float64 as it was.

func litOf(ve *tds.ValueExpr) any {
	if ve.Dec != nil {
		return *ve.Dec
	}
	return ve.Lit
}

func isDecimal(v any) bool { _, ok := v.(sqlvalue.Decimal); return ok }

// wholePrecision is the precision SQL Server reads a whole number operand with beside a decimal: the digits of a literal, the width of the column's type, an int for any other expression and a bigint where it does not fit one.
func wholePrecision(ve *tds.ValueExpr, n int64, env *Env) int {
	if ve != nil && (ve.Kind == tds.ValLit || negatedLiteral(ve)) {
		return max(len(strconv.FormatInt(absInt(n), 10)), 1)
	}
	if ve != nil && ve.Kind == tds.ValCol && env != nil && env.colType != nil {
		if t, ok := env.colType(ve.Col); ok {
			switch t.Kind {
			case types.Int8:
				return 3
			case types.Int16:
				return 5
			case types.Int32:
				return 10
			case types.Int64:
				return 19
			}
		}
	}
	if n >= math.MinInt32 && n <= math.MaxInt32 {
		return 10
	}
	return 19
}

func absInt(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// decimalOperand reads one side of an operator as a decimal: a decimal as it is, a whole number as the decimal SQL Server reads it as; false for any other value, which keeps the float arithmetic.
func decimalOperand(v any, ve *tds.ValueExpr, env *Env) (sqlvalue.Decimal, bool) {
	switch x := v.(type) {
	case sqlvalue.Decimal:
		return x, true
	case int64:
		return sqlvalue.WholeDecimal(x, wholePrecision(ve, x, env)), true
	}
	return sqlvalue.Decimal{}, false
}

// decimalBinary is a op b where one side is a decimal and the other a decimal or a whole number; ok is false for any other pair, and a result SQL Server stops with an error for (8115, 8134) is NULL, as the gateway answers a division of whole numbers by zero.
func decimalBinary(op string, l, r any, left, right *tds.ValueExpr, env *Env) (any, bool) {
	if !isDecimal(l) && !isDecimal(r) {
		return nil, false
	}
	a, aok := decimalOperand(l, left, env)
	b, bok := decimalOperand(r, right, env)
	if !aok || !bok {
		return nil, false
	}
	out, ok, err := sqlvalue.Arith(op, a, b)
	if !ok {
		return nil, false
	}
	if err != nil {
		return nil, true
	}
	return out, true
}

// convertDecimal is CAST(v AS decimal(prec, scale)): the value rounded half away from zero to the scale; nil for a value that is no number and for one that does not fit.
func convertDecimal(v any, prec, scale int) any {
	var r *big.Rat
	switch x := v.(type) {
	case sqlvalue.Decimal:
		d, err := x.Cast(prec, scale)
		if err != nil {
			return nil
		}
		return d
	case int64:
		r = new(big.Rat).SetInt64(x)
	case int:
		r = new(big.Rat).SetInt64(int64(x))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
		r = new(big.Rat).SetFloat64(x)
		if short, ok := new(big.Rat).SetString(strconv.FormatFloat(x, 'f', -1, 64)); ok {
			r = short
		}
	case string:
		var ok bool
		if r, ok = new(big.Rat).SetString(strings.TrimSpace(x)); !ok || strings.ContainsAny(x, "/") {
			return nil
		}
	case bool:
		r = new(big.Rat)
		if x {
			r.SetInt64(1)
		}
	default:
		return nil
	}
	d, err := sqlvalue.CastRat(r, prec, scale)
	if err != nil {
		return nil
	}
	return d
}

// decimalKind says a ValueExpr's cast target is a decimal.
func decimalKind(typ string) bool { return typ == "DECIMAL" || typ == "NUMERIC" }

// decimalType is numeric(prec, scale) as a column type.
func decimalType(prec, scale int) types.Type {
	return types.Type{Kind: types.Decimal, Precision: prec, Scale: scale}
}

// decimalDigits is the precision and scale of an expression whose type is exact: a decimal literal or column, a CAST to a decimal, a whole number (read as its type), and what + - * / % and ROUND, ABS, SIGN and POWER make of them; false for anything else. decimal is false when the expression is a whole number.
func decimalDigits(ve *tds.ValueExpr, t func(*tds.ValueExpr) types.Type) (prec, scale int, decimal, ok bool) {
	switch ve.Kind {
	case tds.ValLit:
		if ve.Dec != nil {
			return ve.Dec.Precision(), ve.Dec.Scale(), true, true
		}
		if n, isInt := ve.Lit.(int64); isInt {
			return max(len(strconv.FormatInt(absInt(n), 10)), 1), 0, false, true
		}
	case tds.ValCol, tds.ValCase:
		return typeDigits(t(ve))
	case tds.ValCast:
		if decimalKind(ve.Cast) {
			return ve.CastPrec, ve.CastScale, true, true
		}
		return typeDigits(t(ve))
	case tds.ValBinary:
		if negatedLiteral(ve) {
			return decimalDigits(ve.Right, t)
		}
		lp, ls, ld, lok := decimalDigits(ve.Left, t)
		rp, rs, rd, rok := decimalDigits(ve.Right, t)
		if !lok || !rok {
			return 0, 0, false, false
		}
		if !ld && !rd {
			return 0, 0, false, false
		}
		p, s, ok := sqlvalue.ResultType(ve.Op, lp, ls, rp, rs)
		return p, s, true, ok
	case tds.ValFunc:
		if len(ve.Args) == 0 {
			return 0, 0, false, false
		}
		p, s, d, ok := decimalDigits(ve.Args[0], t)
		if !ok || !d {
			return 0, 0, false, false
		}
		switch ve.Func {
		case "ROUND", "ABS":
			return p, s, true, true
		case "SIGN":
			return max(p, s+1), s, true, true
		case "POWER":
			return sqlvalue.MaxPrecision, s, true, true
		}
	}
	return 0, 0, false, false
}

func typeDigits(t types.Type) (prec, scale int, decimal, ok bool) {
	switch t.Kind {
	case types.Decimal:
		p := t.Precision
		if p == 0 {
			p = 18
		}
		return p, t.Scale, true, true
	case types.Int8:
		return 3, 0, false, true
	case types.Int16:
		return 5, 0, false, true
	case types.Int32:
		return 10, 0, false, true
	case types.Int64:
		return 19, 0, false, true
	}
	return 0, 0, false, false
}

// cmpDecimal orders a decimal against a decimal or a whole number exactly and against a float as a float; ok is false for any other pair, which compareCS orders as it did.
func cmpDecimal(a, b any) (int, bool) {
	ad, aok := a.(sqlvalue.Decimal)
	bd, bok := b.(sqlvalue.Decimal)
	switch {
	case aok && bok:
		return ad.Cmp(bd), true
	case aok:
		return cmpDecimalWith(ad, b, 1)
	case bok:
		return cmpDecimalWith(bd, a, -1)
	}
	return 0, false
}

func cmpDecimalWith(d sqlvalue.Decimal, other any, sign int) (int, bool) {
	switch o := other.(type) {
	case int64:
		return sign * d.Cmp(sqlvalue.WholeDecimal(o, 19)), true
	case float64:
		return sign * cmpFloat(d.Float64(), o), true
	}
	return 0, false
}

// negatedLiteral is the minus of a whole-number literal, which the parser writes as 0 - n and SQL Server reads as the constant it is.
func negatedLiteral(ve *tds.ValueExpr) bool {
	if ve.Kind != tds.ValBinary || ve.Op != "-" || ve.Left == nil || ve.Right == nil {
		return false
	}
	zero, zok := ve.Left.Lit.(int64)
	_, rok := ve.Right.Lit.(int64)
	return ve.Left.Kind == tds.ValLit && ve.Right.Kind == tds.ValLit && zok && zero == 0 && rok
}

// tzoffsetOfAColumn refuses DATEPART and DATENAME of tzoffset over anything that reads a column: a stored datetimeoffset holds UTC and not its source's offset, so an answer of 0 would be wrong against a source that stores one.
func tzoffsetOfAColumn(ve *tds.ValueExpr) error {
	if (ve.Func != "DATEPART" && ve.Func != "DATENAME") || len(ve.Args) != 2 || ve.Args[0].Kind != tds.ValLit {
		return nil
	}
	word, _ := ve.Args[0].Lit.(string)
	if part, ok := sqlvalue.DatePartName(word); !ok || part != "tzoffset" || !readsColumn(ve.Args[1]) {
		return nil
	}
	return &sqlError{9810, "The datepart tzoffset of a stored column is not answered: the column holds UTC and not the offset of its source, so 0 would be wrong where the source stores one."}
}

func readsColumn(ve *tds.ValueExpr) bool {
	if ve == nil {
		return false
	}
	if ve.Kind == tds.ValCol {
		return true
	}
	if readsColumn(ve.Left) || readsColumn(ve.Right) || readsColumn(ve.Operand) || readsColumn(ve.Else) {
		return true
	}
	for _, a := range ve.Args {
		if readsColumn(a) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if readsColumn(w.Match) || readsColumn(w.Result) {
			return true
		}
	}
	return false
}
