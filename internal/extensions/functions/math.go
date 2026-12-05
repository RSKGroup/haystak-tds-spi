// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"errors"
	"math"
	"math/big"
	"math/rand"

	"github.com/RSKGroup/haystak-tds-spi/internal/crmath"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

func init() {
	register("ABS", func(a []any) any {
		if len(a) < 1 {
			return nil
		}
		if d, ok := a[0].(sqlvalue.Decimal); ok {
			return d.Abs()
		}
		if i, ok := a[0].(int64); ok {
			if i < 0 {
				return -i
			}
			return i
		}
		if f, ok := toFloatOk(a[0]); ok {
			if f < 0 {
				return -f
			}
			return f
		}
		return nil
	})
	register("CEILING", func(a []any) any { return mathFn1(a, math.Ceil) })
	register("FLOOR", func(a []any) any { return mathFn1(a, math.Floor) })
	register("SQRT", func(a []any) any { return mathFn1(a, math.Sqrt) })
	register("EXP", func(a []any) any { return mathFn1(a, crmath.Exp) })
	register("LOG10", func(a []any) any { return mathFn1(a, crmath.Log10) })
	register("SIN", func(a []any) any { return mathFn1(a, crmath.Sin) })
	register("COS", func(a []any) any { return mathFn1(a, crmath.Cos) })
	register("TAN", func(a []any) any { return mathFn1(a, crmath.Tan) })
	register("COT", func(a []any) any { return mathFn1(a, func(x float64) float64 { return crmath.Cos(x) / crmath.Sin(x) }) })
	register("ASIN", func(a []any) any { return mathFn1(a, crmath.Asin) })
	register("ACOS", func(a []any) any { return mathFn1(a, crmath.Acos) })
	register("ATAN", func(a []any) any { return mathFn1(a, crmath.Atan) })
	register("DEGREES", func(a []any) any { return mathFn1(a, func(x float64) float64 { return x * (180 / math.Pi) }) })
	register("RADIANS", func(a []any) any { return mathFn1(a, func(x float64) float64 { return x * (math.Pi / 180) }) })
	register("SQUARE", func(a []any) any { return mathFn1(a, func(x float64) float64 { return x * x }) })
	register("PI", func([]any) any { return math.Pi })
	register("POWER", func(a []any) any {
		if d, ok := arg0(a).(sqlvalue.Decimal); ok {
			if y, ok := toFloatOk(arg1(a)); ok {
				out, err := d.Pow(y)
				if errors.Is(err, sqlvalue.ErrDecimalOverflow) {
					return &raised{8115, "Arithmetic overflow error converting float to data type numeric."}
				}
				if err != nil {
					return err
				}
				return out
			}
			return nil
		}
		return mathFn2(a, crmath.Pow)
	})
	register("ATN2", func(a []any) any {
		y, yok := toFloatOk(arg0(a))
		x, xok := toFloatOk(arg1(a))
		if yok && xok && x == 0 && y == 0 {
			return &raised{3623, "An invalid floating point operation occurred."}
		}
		return mathFn2(a, crmath.Atan2)
	})
	register("LOG", func(a []any) any {
		x, ok := toFloatOk(arg0(a))
		if !ok {
			return nil
		}
		if base, ok := toFloatOk(arg1(a)); ok {
			return crmath.Log(x) / crmath.Log(base)
		}
		return crmath.Log(x)
	})
	register("ROUND", func(a []any) any {
		if d, ok := arg0(a).(sqlvalue.Decimal); ok {
			n, ok := argInt(a, 1)
			if len(a) > 1 && !ok {
				return nil
			}
			trunc := false
			if f, ok := argInt(a, 2); ok {
				trunc = f != 0
			}
			out, err := d.Round(int(n), trunc)
			if err != nil {
				return err
			}
			return out
		}
		x, ok := toFloatOk(arg0(a))
		if !ok {
			return nil
		}
		n := int64(0)
		if v, ok := argInt(a, 1); ok {
			n = v
		}
		trunc := false
		if f, ok := argInt(a, 2); ok {
			trunc = f != 0
		}
		return roundFloat(x, n, trunc)
	})
	register("SIGN", func(a []any) any {
		if d, ok := arg0(a).(sqlvalue.Decimal); ok {
			return d.SignDecimal()
		}
		x, ok := toFloatOk(arg0(a))
		if !ok {
			return nil
		}
		switch {
		case x > 0:
			return int64(1)
		case x < 0:
			return int64(-1)
		}
		return int64(0)
	})
	register("RAND", func(a []any) any {
		if s, ok := argInt(a, 0); ok {
			return rand.New(rand.NewSource(s)).Float64()
		}
		return rand.Float64()
	})
}

func mathFn1(a []any, f func(float64) float64) any {
	if x, ok := toFloatOk(arg0(a)); ok {
		return f(x)
	}
	return nil
}

func mathFn2(a []any, f func(x, y float64) float64) any {
	x, ok := toFloatOk(arg0(a))
	y, ok2 := toFloatOk(arg1(a))
	if ok && ok2 {
		return f(x, y)
	}
	return nil
}

func arg0(a []any) any {
	if len(a) > 0 {
		return a[0]
	}
	return nil
}

func arg1(a []any) any {
	if len(a) > 1 {
		return a[1]
	}
	return nil
}

func toFloatOk(v any) (float64, bool) {
	switch x := v.(type) {
	case sqlvalue.Decimal:
		return x.Float64(), true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	case float64:
		return x, true
	case float32:
		return float64(x), true
	}
	return 0, false
}

// roundFloat is ROUND of a float at digits places as SQL Server rounds it: on the exact binary value (5.55 is 5.5499999999999998, so ROUND(5.55, 1) is 5.5), half away from zero, or cut toward zero for a truncate flag; a zero result of a negative number keeps its sign (SQL Server's own rule for the sign of that zero is 1392).
func roundFloat(x float64, digits int64, truncate bool) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) || x == 0 || digits > 330 {
		return x
	}
	if digits < -330 {
		return 0
	}
	scale := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(max(digits, -digits)), nil))
	r := new(big.Rat).SetFloat64(x)
	if digits >= 0 {
		r.Mul(r, scale)
	} else {
		r.Quo(r, scale)
	}
	q := new(big.Int).Quo(r.Num(), r.Denom())
	if !truncate {
		frac := new(big.Rat).Sub(r, new(big.Rat).SetInt(q))
		if frac.Abs(frac).Cmp(big.NewRat(1, 2)) >= 0 {
			q.Add(q, big.NewInt(int64(r.Sign())))
		}
	}
	out := new(big.Rat).SetInt(q)
	if digits >= 0 {
		out.Quo(out, scale)
	} else {
		out.Mul(out, scale)
	}
	f, _ := out.Float64()
	switch {
	case math.IsInf(f, 0):
		return x
	case f == 0 && x < 0:
		return math.Copysign(0, -1)
	}
	return f
}
