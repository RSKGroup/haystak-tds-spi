// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"
	"strings"
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// moneyConvert is CAST, CONVERT and TRY_CAST of a money or a smallmoney to a whole number or a text; handled is false for any other target, which the general paths read as a decimal.
func moneyConvert(ve *tds.ValueExpr, v any, style int, env *Env) (any, bool, error) {
	d, isDecimal := v.(sqlvalue.Decimal)
	if !isDecimal {
		return nil, false, nil
	}
	from := moneyName(env.typeOf(ve.Left))
	if from == "" {
		return nil, false, nil
	}
	switch ve.Cast {
	case "INT", "SMALLINT", "TINYINT", "BIGINT":
		out, err := moneyToWhole(d, from, strings.ToLower(ve.Cast))
		return out, true, err
	case "VARCHAR", "NVARCHAR", "CHAR", "NCHAR":
		out, err := moneyToText(d, from, ve, style)
		return out, true, err
	case "TEXT", "NTEXT":
		return nil, true, notAllowed(from, strings.ToLower(ve.Cast))
	}
	return nil, false, nil
}

// moneyToWhole is a money or a smallmoney converted to a whole number type: rounded half away from zero; one that does not fit is error 237 for a money whose own 8-byte value is past an int, else 232 for a tinyint with the money's value and 220 for a smallint with its 8-byte value, and 8115 for a smallmoney to a tinyint and 220 for it to a smallint with the rounded number.
func moneyToWhole(d sqlvalue.Decimal, from, to string) (any, error) {
	units := d.Unscaled()
	n := sqlvalue.RoundHalfAway(new(big.Rat).SetFrac(units, moneyUnit), 0)
	bounds := castBounds[to]
	if n.IsInt64() && n.Int64() >= bounds[0] && n.Int64() <= bounds[1] {
		return n.Int64(), nil
	}
	switch {
	case from == "smallmoney" && to == "tinyint":
		return nil, overflowExpression(to)
	case from == "smallmoney":
		return nil, withState(&sqlError{220, "Arithmetic overflow error for data type " + to + ", value = " + n.String() + "."}, 5)
	case !units.IsInt64() || units.Int64() < math.MinInt32 || units.Int64() > math.MaxInt32:
		return nil, &sqlError{237, "There is insufficient result space to convert a money value to " + to + "."}
	case to == "tinyint":
		return nil, withState(&sqlError{232, "Arithmetic overflow error for type tinyint, value = " + floatText(d.Float64()) + "."}, 11)
	}
	return nil, withState(&sqlError{220, "Arithmetic overflow error for data type " + to + ", value = " + units.String() + "."}, 7)
}

// moneyToText is a money or a smallmoney written as CONVERT writes it: style 0 (and none) with 2 decimals and no commas, style 2 and 126 with 4 decimals and no commas, any other style with commas and 2 decimals; a char or nchar is right-justified to its length, and a text too short for it is error 234.
func moneyToText(d sqlvalue.Decimal, from string, ve *tds.ValueExpr, style int) (any, error) {
	text := moneyText4(d.Unscaled(), style)
	national := ve.Cast == "NVARCHAR" || ve.Cast == "NCHAR"
	length := ve.CastLen
	fixed := ve.Cast == "CHAR" || ve.Cast == "NCHAR"
	n := utf8.RuneCountInString(text)
	if length > 0 && n > length {
		target := "varchar"
		if national {
			target = "nvarchar"
		}
		return nil, &sqlError{234, "There is insufficient result space to convert a " + from + " value to " + target + "."}
	}
	if fixed && length > n {
		text = strings.Repeat(" ", length-n) + text
	}
	return text, nil
}

// moneyText4 is units of 0.0001 as the text of a style: the sign of the amount is kept on a zero that rounds away.
func moneyText4(units *big.Int, style int) string {
	switch style {
	case 2, 126:
		return sqlvalue.FormatExact(units, moneyScale)
	}
	cents := sqlvalue.RoundHalfAway(new(big.Rat).SetFrac(units, big.NewInt(100)), 0)
	text := sqlvalue.FormatExact(new(big.Int).Abs(cents), 2)
	if style != 0 && style != sqlvalue.NoStyle {
		text = groupThousands(text)
	}
	if units.Sign() < 0 {
		text = "-" + text
	}
	return text
}

// groupThousands puts a comma between each three digits of the whole part of a number written as digits, a point and decimals.
func groupThousands(s string) string {
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if frac != "" {
		b.WriteByte('.')
		b.WriteString(frac)
	}
	return b.String()
}
