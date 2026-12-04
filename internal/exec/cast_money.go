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
)

const moneyScale = 4

var moneyUnit = big.NewInt(10000)

// castMoney is v as a money or a smallmoney: a text is read as an amount (a $ sign, commas and a sign in front are allowed), a value is rounded to 4 decimals, and one past the type is the error SQL Server raises for its source type.
func castMoney(ve *tds.ValueExpr, v any, name string, env *Env) (any, bool, error) {
	units, handled, err := moneyFromValue(ve, v, name, env)
	if !handled || err != nil {
		return nil, handled, err
	}
	return moneyValue(units, name), true, nil
}

// moneyFromValue is v, the value of ve.Left, in units of 0.0001 of the money type name; handled is false for a kind of value it does not read.
func moneyFromValue(ve *tds.ValueExpr, v any, name string, env *Env) (*big.Int, bool, error) {
	small := name == "smallmoney"
	var units *big.Int
	switch x := v.(type) {
	case string:
		u, ok := moneyText(x)
		if !ok {
			return nil, true, moneySyntax(small)
		}
		if !moneyFits(u, small) {
			return nil, true, moneyTextOverflow(small)
		}
		units = u
	case bool:
		units = big.NewInt(int64(boolToInt(x)) * 10000)
	case []byte:
		return binaryMoneyUnits(x, small), true, nil
	case int:
		return moneyFromInt(ve, int64(x), name, env)
	case int64:
		return moneyFromInt(ve, x, name, env)
	case sqlvalue.Decimal:
		units = sqlvalue.RoundHalfAway(ratOf(x), moneyScale)
		if !moneyFits(units, small) {
			if small && moneyName(env.typeOf(ve.Left)) == "money" {
				return nil, true, &sqlError{237, "There is insufficient result space to convert a money value to smallmoney."}
			}
			return nil, true, &sqlError{8115, "Arithmetic overflow error converting numeric to data type " + name + "."}
		}
	case float64:
		f := x
		if floatOperandName(ve.Left, env) == "real" {
			f = float64(float32(x))
		}
		if r := new(big.Rat); r.SetFloat64(f) != nil {
			units = sqlvalue.RoundHalfAway(r, moneyScale)
		}
		if units == nil || !moneyFits(units, small) {
			return nil, true, &sqlError{232, "Arithmetic overflow error for type " + name + ", value = " + floatText(f) + "."}
		}
	case time.Time:
		src, _ := temporalType(ve.Left, env)
		if src == "datetime" || src == "smalldatetime" {
			units = daysUnits(x)
			if !moneyFits(units, small) {
				return nil, true, overflowExpression(name)
			}
			return units, true, nil
		}
		return nil, true, notAllowed(src, name)
	default:
		return nil, false, nil
	}
	return units, true, nil
}

// daysUnits is the days since 1900-01-01 a datetime counts, to 4 decimals, in units of 0.0001.
func daysUnits(t time.Time) *big.Int {
	base := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	ns := new(big.Int).SetInt64(t.Sub(base).Nanoseconds())
	return sqlvalue.RoundHalfAway(new(big.Rat).SetFrac(ns, big.NewInt(86400e9)), moneyScale)
}

func moneyFromInt(ve *tds.ValueExpr, n int64, name string, env *Env) (*big.Int, bool, error) {
	units, err := moneyIntUnits(n, name, env.intTyped(ve.Left))
	return units, true, err
}

// moneyIntUnits is a whole number as units of 0.0001 of a money or a smallmoney; a smallmoney's overflow of an int-typed number names the value, any other the expression.
func moneyIntUnits(n int64, name string, intTyped bool) (*big.Int, error) {
	limit := int64(922337203685477)
	if name == "smallmoney" {
		limit = 214748
	}
	if n > limit || n < -limit {
		if name == "smallmoney" && intTyped {
			return nil, &sqlError{220, "Arithmetic overflow error for data type smallmoney, value = " + strconv.FormatInt(n, 10) + "."}
		}
		return nil, overflowExpression(name)
	}
	return new(big.Int).Mul(big.NewInt(n), moneyUnit), nil
}

// moneyFits says units of 0.0001 are in the range of a money (a bigint of them) or a smallmoney (an int of them).
func moneyFits(units *big.Int, small bool) bool {
	if small {
		return units.IsInt64() && units.Int64() >= math.MinInt32 && units.Int64() <= math.MaxInt32
	}
	return units.IsInt64()
}

func moneySyntax(small bool) error {
	if small {
		return &sqlError{293, "Cannot convert char value to smallmoney. The char value has incorrect syntax."}
	}
	return &sqlError{235, "Cannot convert a char value to money. The char value has incorrect syntax."}
}

func moneyTextOverflow(small bool) error {
	if small {
		return &sqlError{294, "The conversion from char data type to smallmoney data type resulted in a smallmoney overflow error."}
	}
	return overflowExpression("money")
}

// moneyText reads a text as a money amount in units of 0.0001, rounded half away from zero: spaces first, then a sign and a $ in either order (spaces between), then digits with commas anywhere and one point, then only white space; a text with no digits is 0.
func moneyText(s string) (*big.Int, bool) {
	var signed, neg, dollar bool
	i := 0
prefix:
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case c == ' ':
		case (c == '+' || c == '-') && !signed:
			signed, neg = true, c == '-'
		case c == '$' && !dollar:
			dollar = true
		default:
			break prefix
		}
	}
	var whole, frac strings.Builder
	point := false
digits:
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			if point {
				frac.WriteByte(c)
			} else {
				whole.WriteByte(c)
			}
		case c == ',':
		case c == '.' && !point:
			point = true
		default:
			break digits
		}
	}
	if strings.TrimFunc(s[i:], textnum.IsSpace) != "" {
		return nil, false
	}
	f := frac.String()
	for len(f) < moneyScale+1 {
		f += "0"
	}
	units, _ := new(big.Int).SetString("0"+whole.String()+f[:moneyScale], 10)
	if f[moneyScale] >= '5' {
		units.Add(units, big.NewInt(1))
	}
	if neg {
		units.Neg(units)
	}
	return units, true
}
