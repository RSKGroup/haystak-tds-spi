// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A real is a float64 that holds a float32 exactly: a CAST to real, the arithmetic of reals, a column of the type, a branch converted to it and a set operation's arm round to float32, and the wire sends four bytes.

func isRealType(t types.Type) bool {
	return t.Kind == types.Float64 && strings.EqualFold(t.Name, "real")
}

func toReal(f float64) float64 { return float64(float32(f)) }

// roundTo is a float as the float32 it holds where the type is a real, as it was for any other.
func roundTo(t types.Type, f float64) float64 {
	if isRealType(t) {
		if g := toReal(f); !math.IsInf(g, 0) {
			return g
		}
	}
	return f
}

func (e *Env) isReal(ve *tds.ValueExpr) bool { return ve != nil && isRealType(e.typeOf(ve)) }

func (e *Env) isFloatType(ve *tds.ValueExpr) bool {
	return ve != nil && e.typeOf(ve).Kind == types.Float64
}

// realArithmetic says + - * / of two types is a real: a real beside a real, a whole number, a decimal, a money or a text, never beside a float.
func realArithmetic(l, r types.Type) bool {
	if !isRealType(l) && !isRealType(r) {
		return false
	}
	return (isRealType(l) || l.Kind != types.Float64) && (isRealType(r) || r.Kind != types.Float64)
}

// realRows is data with each cell of a real column held as the float32 it is; a row that changes is copied first, and so is the list of rows, so a backend's own rows are never written.
func realRows(cols []catalog.Column, data [][]any) [][]any {
	var real []int
	for ci, c := range cols {
		if isRealType(c.Type) {
			real = append(real, ci)
		}
	}
	if len(real) == 0 {
		return data
	}
	var out [][]any
	for ri, row := range data {
		var cp []any
		for _, ci := range real {
			if ci >= len(row) {
				continue
			}
			var f float64
			switch x := row[ci].(type) {
			case float64:
				f = x
			case float32:
				f = float64(x)
			default:
				continue
			}
			g := toReal(f)
			if _, double := row[ci].(float64); double && (g == f || math.IsNaN(f)) || math.IsInf(g, 0) && !math.IsInf(f, 0) {
				continue
			}
			if cp == nil {
				cp = slices.Clone(row)
			}
			cp[ci] = g
		}
		if cp != nil {
			if out == nil {
				out = slices.Clone(data)
			}
			out[ri] = cp
		}
	}
	if out == nil {
		return data
	}
	return out
}

// RealCells is data with each cell of a real column held as the float32 it is.
func RealCells(cols []catalog.Column, data [][]any) [][]any { return realRows(cols, data) }

// realOperands reads the two sides of a comparison where one is a real as SQL Server does: the real is its float32, and a whole number, a decimal or a money beside it is converted to a real, where a float beside it stays a float.
func realOperands(env *Env, p *tds.Predicate, l, r any) (any, any) {
	lt := env.predType(p.LeftExpr, p.Column)
	rt := rightTypeOf(env, p)
	lr, rr := isRealType(lt), isRealType(rt)
	switch {
	case lr && rr:
		return realValue(l), realValue(r)
	case lr:
		return realValue(l), realBeside(r, rt)
	case rr:
		return realBeside(l, lt), realValue(r)
	}
	return l, r
}

// realValue is a float64 as the float32 it holds.
func realValue(v any) any {
	if f, ok := v.(float64); ok {
		if g := toReal(f); !math.IsInf(g, 0) || math.IsInf(f, 0) {
			return g
		}
	}
	return v
}

// realBeside is a value that sits beside a real, converted to a real unless the type of its side is a float; a bare number, whose type the predicate does not keep, is read as the decimal or whole number it was written as.
func realBeside(v any, t types.Type) any {
	if t.Kind == types.Float64 {
		return v
	}
	switch x := v.(type) {
	case float64:
		return realValue(x)
	case int64:
		return toReal(float64(x))
	case int:
		return toReal(float64(x))
	case sqlvalue.Decimal:
		return toReal(x.Float64())
	}
	return v
}

// realIn is the operand and the list of an IN read as SQL Server reads them beside a real: the operand is its float32 and each number of the list is converted to a real.
func realIn(env *Env, p *tds.Predicate, v any, list []any) (any, []any) {
	lt := env.predType(p.LeftExpr, p.Column)
	st, _ := subListType(env, p)
	switch {
	case isRealType(lt):
		out := make([]any, len(list))
		for i, item := range list {
			if isRealType(st) {
				out[i] = realValue(item)
			} else {
				out[i] = realBeside(item, st)
			}
		}
		return realValue(v), out
	case isRealType(st):
		return realBeside(v, lt), list
	}
	return v, list
}

// realText is a real or a float as CAST and CONVERT write it as text: style 1 is eight digits, 2 is sixteen and 3 seventeen, each in scientific form, 126 is 1 for a real and 2 for a float, and any other style is 0, six significant digits as C writes %g with a three-digit exponent; ok is false for a number that has no text.
func realText(x float64, style int, real bool) (string, bool) {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return "", false
	}
	if style == 126 && !real {
		style = 2
	}
	switch style {
	case 1, 126:
		return threeDigitExponent(strconv.FormatFloat(x, 'e', 7, 64)), true
	case 2:
		return threeDigitExponent(strconv.FormatFloat(x, 'e', 15, 64)), true
	case 3:
		return threeDigitExponent(strconv.FormatFloat(x, 'e', 16, 64)), true
	}
	return threeDigitExponent(strconv.FormatFloat(x, 'g', 6, 64)), true
}

// threeDigitExponent writes the exponent of a number in scientific form with at least three digits, as the C library SQL Server runs on does.
func threeDigitExponent(s string) string {
	i := strings.IndexByte(s, 'e')
	if i < 0 {
		return s
	}
	exp := s[i+2:]
	for len(exp) < 3 {
		exp = "0" + exp
	}
	return s[:i+2] + exp
}

// realDecimal is a real or a float as numeric(prec, scale), the exact value of its double rounded half away from zero; nil where it does not fit.
func realDecimal(f float64, prec, scale int) any {
	r := new(big.Rat)
	if math.IsNaN(f) || math.IsInf(f, 0) || r.SetFloat64(f) == nil {
		return nil
	}
	d, err := sqlvalue.CastRat(r, prec, scale)
	if err != nil {
		return nil
	}
	return d
}
