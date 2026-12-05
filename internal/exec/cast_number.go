// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/textnum"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// castNumber is CAST, CONVERT and TRY_CAST of v to a number type, with the error SQL Server raises for a value that is no number or does not fit; handled is false for a target or a kind of value it does not read, which keeps the older answer.
func castNumber(ve *tds.ValueExpr, v any, env *Env) (out any, handled bool, err error) {
	if t, ok := v.(time.Time); ok {
		if out, handled, err := castTimeNumber(ve, t, env); handled {
			return out, true, err
		}
	}
	switch ve.Cast {
	case "INT":
		return castWhole(ve, v, "int", env)
	case "SMALLINT":
		return castWhole(ve, v, "smallint", env)
	case "TINYINT":
		return castWhole(ve, v, "tinyint", env)
	case "BIGINT":
		return castWhole(ve, v, "bigint", env)
	case "BIT":
		return castBit(ve, v, env)
	case "FLOAT":
		return castFloat(ve, v, "float", env)
	case "REAL":
		return castFloat(ve, v, "real", env)
	case "MONEY":
		return castMoney(ve, v, "money", env)
	case "SMALLMONEY":
		return castMoney(ve, v, "smallmoney", env)
	}
	return nil, false, nil
}

var castBounds = map[string][2]int64{
	"int":      {math.MinInt32, math.MaxInt32},
	"smallint": {math.MinInt16, math.MaxInt16},
	"tinyint":  {0, math.MaxUint8},
	"bigint":   {math.MinInt64, math.MaxInt64},
}

// castWhole is v as the whole number type name: a text is read as a number, a decimal and a float are cut toward zero, a value past the type is error 220 (an int-typed source cast to a smallint or tinyint), 232 (a float) or 8115.
func castWhole(ve *tds.ValueExpr, v any, name string, env *Env) (any, bool, error) {
	bounds := castBounds[name]
	switch x := v.(type) {
	case string:
		n, err := textnum.Whole(x, name, env.nationalOf(ve.Left))
		return n, true, err
	case bool:
		return boolToInt(x), true, nil
	case int:
		return castWholeFromInt(ve, int64(x), name, bounds, env)
	case int64:
		return castWholeFromInt(ve, x, name, bounds, env)
	case sqlvalue.Decimal:
		r := new(big.Rat).SetFrac(x.Unscaled(), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(x.Scale())), nil))
		q := sqlvalue.ScaleRat(r, 0, true)
		if !q.IsInt64() || q.Int64() < bounds[0] || q.Int64() > bounds[1] {
			return nil, true, overflowExpression(name)
		}
		return q.Int64(), true, nil
	case float64:
		n, err := wholeOfFloat(x, name)
		if err != nil {
			return nil, true, err
		}
		return n, true, nil
	}
	return nil, false, nil
}

// wholeOfFloat is a float cut toward zero to the whole number type name: error 232 for a value past the type (8115 for a bigint).
func wholeOfFloat(x float64, name string) (int64, error) {
	bounds := castBounds[name]
	t := math.Trunc(x)
	if math.IsNaN(x) || t < float64(bounds[0]) || t >= float64(bounds[1])+1 {
		if name == "bigint" {
			return 0, overflowExpression(name)
		}
		return 0, &sqlError{232, "Arithmetic overflow error for type " + name + ", value = " + floatText(x) + "."}
	}
	return int64(t), nil
}

// castFloat is v as a float or a real: a text is read as a number, and a real is the float32 nearest the value, error 232 past the range of a real and a zero (kept with its sign) where it is too small.
func castFloat(ve *tds.ValueExpr, v any, name string, env *Env) (any, bool, error) {
	var f float64
	switch x := v.(type) {
	case string:
		n, err := textnum.Float(x, name, env.nationalOf(ve.Left))
		return n, true, err
	case bool:
		f = float64(boolToInt(x))
	case int:
		f = float64(x)
	case int64:
		f = float64(x)
	case sqlvalue.Decimal:
		f = x.Float64()
	case float64:
		f = x
	default:
		return nil, false, nil
	}
	if name == "real" && !math.IsInf(f, 0) {
		g := float32(f)
		if math.IsInf(float64(g), 0) {
			return nil, true, &sqlError{232, "Arithmetic overflow error for type real, value = " + floatText(f) + "."}
		}
		return float64(g), true, nil
	}
	return f, true, nil
}

// floatName is the name of a float type in an error: real for a real, float for the rest.
func floatName(t types.Type) string {
	if strings.EqualFold(t.Name, "real") {
		return "real"
	}
	return "float"
}

// floatText is a float as SQL Server writes it in error 232: its 17 significant digits (a tie goes down), cut to 6 decimals (a tie goes up), zeros where there are none.
func floatText(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return strconv.FormatFloat(x, 'f', 6, 64)
	}
	mant, exp, _ := strings.Cut(strconv.FormatFloat(math.Abs(x), 'e', 40, 64), "e")
	e, _ := strconv.Atoi(exp)
	all := strings.Replace(mant, ".", "", 1)
	n, _ := new(big.Int).SetString(all[:17], 10)
	if all[17] > '5' || all[17] == '5' && strings.Trim(all[18:], "0") != "" {
		n.Add(n, big.NewInt(1))
	}
	scale := 16 - e
	if scale > 6 {
		cut := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale-6)), nil)
		q, r := new(big.Int).QuoRem(n, cut, new(big.Int))
		if r.Lsh(r, 1).Cmp(cut) >= 0 {
			q.Add(q, big.NewInt(1))
		}
		n, scale = q, 6
	}
	n.Mul(n, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(6-scale)), nil))
	out := sqlvalue.FormatExact(n, 6)
	if x < 0 {
		out = "-" + out
	}
	return out
}

// castBit is v as a bit: a text is read as a number (or true and false) and anything but 0 is 1, whatever its size.
func castBit(ve *tds.ValueExpr, v any, env *Env) (any, bool, error) {
	switch x := v.(type) {
	case string:
		n, err := textnum.Whole(x, "bit", env.nationalOf(ve.Left))
		return n != 0, true, err
	case bool:
		return x, true, nil
	case int:
		return x != 0, true, nil
	case int64:
		return x != 0, true, nil
	case sqlvalue.Decimal:
		return x.Unscaled().Sign() != 0, true, nil
	case float64:
		return x != 0, true, nil
	}
	return nil, false, nil
}

func castWholeFromInt(ve *tds.ValueExpr, n int64, name string, bounds [2]int64, env *Env) (any, bool, error) {
	if n >= bounds[0] && n <= bounds[1] {
		return n, true, nil
	}
	if (name == "smallint" || name == "tinyint") && env.intTyped(ve.Left) {
		return nil, true, &sqlError{220, "Arithmetic overflow error for data type " + name + ", value = " + strconv.FormatInt(n, 10) + "."}
	}
	return nil, true, overflowExpression(name)
}

func overflowExpression(name string) error {
	return &sqlError{8115, "Arithmetic overflow error converting expression to data type " + name + "."}
}

// intTyped says the expression is a tinyint, a smallint or an int, which a cast past a smallint or tinyint reports as error 220, where a bigint or a numeric is 8115.
func (e *Env) intTyped(ve *tds.ValueExpr) bool {
	switch e.typeOf(ve).Kind {
	case types.Int8, types.Int16, types.Int32:
		return true
	}
	return false
}

// nationalOf says the expression is an nvarchar, an nchar or an ntext.
func (e *Env) nationalOf(ve *tds.ValueExpr) bool {
	if isNationalType(e.typeOf(ve)) {
		return true
	}
	return nationalText([]*tds.ValueExpr{ve}, e.typeOf)
}

// typeOf is the type of an expression over the columns the evaluator reads; the type of a literal or a cast where it has none.
func (e *Env) typeOf(ve *tds.ValueExpr) types.Type {
	if e == nil {
		return exprType(ve, nil, nil)
	}
	if e.memo != nil {
		return exprTypeIn(e.memo, ve, e.srcCols, e.srcIdx)
	}
	return exprType(ve, e.srcCols, e.srcIdx)
}
