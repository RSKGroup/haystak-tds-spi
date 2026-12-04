// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

const moneyScale = 4

var moneyUnit = big.NewInt(10000)

// castMoney is v as a money or a smallmoney: a text is read as an amount (a $ sign, commas and a sign in front are allowed), a value is rounded to 4 decimals, and one past the type is the error SQL Server raises for its source type.
func castMoney(ve *tds.ValueExpr, v any, name string, env *Env) (any, bool, error) {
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
	case int:
		return castMoneyFromInt(ve, int64(x), name, env)
	case int64:
		return castMoneyFromInt(ve, x, name, env)
	case sqlvalue.Decimal:
		r := new(big.Rat).SetFrac(x.Unscaled(), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(x.Scale())), nil))
		units = sqlvalue.RoundHalfAway(r, moneyScale)
		if !moneyFits(units, small) {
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
			if small && env.typeOf(ve.Left).Name == "money" {
				return nil, true, &sqlError{237, "There is insufficient result space to convert a money value to smallmoney."}
			}
			return nil, true, &sqlError{232, "Arithmetic overflow error for type " + name + ", value = " + floatText(f) + "."}
		}
	case time.Time:
		src, _ := temporalType(ve.Left, env)
		if src == "datetime" || src == "smalldatetime" {
			return nil, false, nil
		}
		return nil, true, notAllowed(src, name)
	default:
		return nil, false, nil
	}
	return moneyFloat(units), true, nil
}

func castMoneyFromInt(ve *tds.ValueExpr, n int64, name string, env *Env) (any, bool, error) {
	limit := int64(922337203685477)
	if name == "smallmoney" {
		limit = 214748
	}
	if n > limit || n < -limit {
		if name == "smallmoney" && env.intTyped(ve.Left) {
			return nil, true, &sqlError{220, "Arithmetic overflow error for data type smallmoney, value = " + strconv.FormatInt(n, 10) + "."}
		}
		return nil, true, overflowExpression(name)
	}
	return float64(n), true, nil
}

// moneyFloat is units of 0.0001 as the float the gateway carries a money in.
func moneyFloat(units *big.Int) float64 {
	f, _ := new(big.Rat).SetFrac(units, moneyUnit).Float64()
	return f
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
	if strings.Trim(s[i:], " \t\n\v\f\r ") != "" {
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
