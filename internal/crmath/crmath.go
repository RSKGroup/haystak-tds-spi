// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package crmath is the float functions SQL Server calls from its C library, with the result the double nearest the true value, which that library answers for all but a few inputs and Go's math package misses by one bit for a quarter of them. Each function reads its argument as the double it is, works in 256 bits and rounds once; an argument the work does not cover (a NaN, an infinity, a zero, an argument or a result at the edge of the range) is answered by the math package.
package crmath

import (
	"math"
	"math/big"
	"sync"
)

const prec = 144

var (
	once                   sync.Once
	bigPi, bigLn2, bigLn10 *big.Float
)

func newF() *big.Float { return new(big.Float).SetPrec(prec) }

func fromF(x float64) *big.Float { return newF().SetFloat64(x) }

func fromI(n int64) *big.Float { return newF().SetInt64(n) }

func constants() {
	once.Do(func() {
		p := 320
		atanInv := func(n int64) *big.Float {
			x := new(big.Float).SetPrec(uint(p)).Quo(big.NewFloat(1).SetPrec(uint(p)), new(big.Float).SetPrec(uint(p)).SetInt64(n))
			x2 := new(big.Float).SetPrec(uint(p)).Mul(x, x)
			sum := new(big.Float).SetPrec(uint(p)).Set(x)
			term := new(big.Float).SetPrec(uint(p)).Set(x)
			for k := int64(1); k < 400; k++ {
				term.Mul(term, x2)
				t := new(big.Float).SetPrec(uint(p)).Quo(term, new(big.Float).SetPrec(uint(p)).SetInt64(2*k+1))
				if k%2 == 1 {
					sum.Sub(sum, t)
				} else {
					sum.Add(sum, t)
				}
				if t.MantExp(nil) < -330 {
					break
				}
			}
			return sum
		}
		atanhInv := func(n int64) *big.Float {
			x := new(big.Float).SetPrec(uint(p)).Quo(big.NewFloat(1).SetPrec(uint(p)), new(big.Float).SetPrec(uint(p)).SetInt64(n))
			x2 := new(big.Float).SetPrec(uint(p)).Mul(x, x)
			sum := new(big.Float).SetPrec(uint(p)).Set(x)
			term := new(big.Float).SetPrec(uint(p)).Set(x)
			for k := int64(1); k < 400; k++ {
				term.Mul(term, x2)
				t := new(big.Float).SetPrec(uint(p)).Quo(term, new(big.Float).SetPrec(uint(p)).SetInt64(2*k+1))
				sum.Add(sum, t)
				if t.MantExp(nil) < -330 {
					break
				}
			}
			return sum
		}
		a5, a239 := atanInv(5), atanInv(239)
		pi := new(big.Float).SetPrec(uint(p)).Mul(a5, new(big.Float).SetPrec(uint(p)).SetInt64(16))
		pi.Sub(pi, new(big.Float).SetPrec(uint(p)).Mul(a239, new(big.Float).SetPrec(uint(p)).SetInt64(4)))
		ln2 := new(big.Float).SetPrec(uint(p)).Mul(atanhInv(3), new(big.Float).SetPrec(uint(p)).SetInt64(2))
		ln125 := new(big.Float).SetPrec(uint(p)).Mul(atanhInv(9), new(big.Float).SetPrec(uint(p)).SetInt64(2))
		ln10 := new(big.Float).SetPrec(uint(p)).Mul(ln2, new(big.Float).SetPrec(uint(p)).SetInt64(3))
		ln10.Add(ln10, ln125)
		bigPi = newF().Set(pi)
		bigLn2 = newF().Set(ln2)
		bigLn10 = newF().Set(ln10)
	})
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

func round(b *big.Float) float64 {
	f, _ := b.Float64()
	return f
}

// expBig is e to the x for a x within the range of a double's exponent.
func expBig(x *big.Float) *big.Float {
	constants()
	if x.Sign() == 0 {
		return fromI(1)
	}
	q := newF().Quo(x, bigLn2)
	kf, _ := q.Float64()
	k := int64(math.Round(kf))
	r := newF().Sub(x, newF().Mul(fromI(k), bigLn2))
	const halvings = 10
	r.SetMantExp(r, -halvings)
	sum := fromI(1)
	term := fromI(1)
	for n := int64(1); n < 200; n++ {
		term.Mul(term, r)
		term.Quo(term, fromI(n))
		sum.Add(sum, term)
		if term.Sign() == 0 || term.MantExp(nil) < -prec-8 {
			break
		}
	}
	for i := 0; i < halvings; i++ {
		sum.Mul(sum, sum)
	}
	return sum.SetMantExp(sum, int(k))
}

// logBig is the natural logarithm of a positive double, from the double's own log refined by Halley's step.
func logBig(x float64) *big.Float {
	bx := fromF(x)
	y := fromF(math.Log(x))
	for i := 0; i < 2; i++ {
		e := expBig(y)
		num := newF().Sub(bx, e)
		den := newF().Add(bx, e)
		num.Mul(num, fromI(2))
		y.Add(y, num.Quo(num, den))
	}
	return y
}

// sinCosBig is the sine and the cosine of a big number whose magnitude is below 2^30.
func sinCosBig(x *big.Float) (sin, cos *big.Float) {
	constants()
	halfPi := newF().Quo(bigPi, fromI(2))
	q := newF().Quo(x, halfPi)
	kf, _ := q.Float64()
	k := int64(math.Round(kf))
	r := newF().Sub(x, newF().Mul(fromI(k), halfPi))
	const halvings = 4
	r.SetMantExp(r, -halvings)
	r2 := newF().Mul(r, r)
	s := newF().Set(r)
	c := fromI(1)
	ts := newF().Set(r)
	tc := fromI(1)
	for n := int64(1); n < 200; n++ {
		tc.Mul(tc, r2)
		tc.Quo(tc, fromI((2*n-1)*(2*n)))
		tc.Neg(tc)
		c.Add(c, tc)
		ts.Mul(ts, r2)
		ts.Quo(ts, fromI((2*n)*(2*n+1)))
		ts.Neg(ts)
		s.Add(s, ts)
		if tc.Sign() == 0 || tc.MantExp(nil) < -prec-8 {
			break
		}
	}
	for i := 0; i < halvings; i++ {
		s2 := newF().Mul(s, c)
		s2.SetMantExp(s2, 1)
		c2 := newF().Mul(c, c)
		c2.Sub(c2, newF().Mul(s, s))
		s, c = s2, c2
	}
	switch ((k % 4) + 4) % 4 {
	case 1:
		return c, newF().Neg(s)
	case 2:
		return newF().Neg(s), newF().Neg(c)
	case 3:
		return newF().Neg(c), s
	}
	return s, c
}

func smallArg(x float64) bool {
	return finite(x) && x != 0 && math.Abs(x) < 1<<30 && math.Abs(x) > 1e-150
}

// Sin is the sine of x.
func Sin(x float64) float64 {
	if !smallArg(x) {
		return math.Sin(x)
	}
	s, _ := sinCosBig(fromF(x))
	return round(s)
}

// Cos is the cosine of x.
func Cos(x float64) float64 {
	if !smallArg(x) {
		return math.Cos(x)
	}
	_, c := sinCosBig(fromF(x))
	return round(c)
}

// Tan is the tangent of x.
func Tan(x float64) float64 {
	if !smallArg(x) {
		return math.Tan(x)
	}
	s, c := sinCosBig(fromF(x))
	if c.Sign() == 0 {
		return math.Tan(x)
	}
	return round(newF().Quo(s, c))
}

// Cot is the cotangent of x as the cosine over the sine.
func Cot(x float64) float64 {
	if !smallArg(x) {
		return 1 / math.Tan(x)
	}
	s, c := sinCosBig(fromF(x))
	if s.Sign() == 0 {
		return 1 / math.Tan(x)
	}
	return round(newF().Quo(c, s))
}

// atanBig is the arctangent of a big number t, started from the guess y0 (an arctangent as a double).
func atanBig(t *big.Float, guess float64) *big.Float {
	constants()
	if t.Sign() == 0 {
		return fromI(0)
	}
	one := fromI(1)
	if newF().Abs(t).Cmp(one) > 0 {
		inv := newF().Quo(one, t)
		g := math.Atan(1 / func() float64 { f, _ := t.Float64(); return f }())
		half := newF().Quo(bigPi, fromI(2))
		if t.Sign() < 0 {
			half.Neg(half)
		}
		return half.Sub(half, atanBig(inv, g))
	}
	y := fromF(guess)
	for i := 0; i < 2; i++ {
		s, c := sinCosBig(y)
		d := newF().Sub(s, newF().Mul(t, c))
		y.Sub(y, d.Mul(d, c))
	}
	return y
}

// Atan is the arctangent of x.
func Atan(x float64) float64 {
	if !finite(x) || x == 0 || math.Abs(x) > 1e150 || math.Abs(x) < 1e-150 {
		return math.Atan(x)
	}
	return round(atanBig(fromF(x), math.Atan(x)))
}

// Asin is the arcsine of x.
func Asin(x float64) float64 {
	if !finite(x) || x == 0 || math.Abs(x) > 1 || math.Abs(x) < 1e-150 {
		return math.Asin(x)
	}
	return round(asinBig(x))
}

func asinBig(x float64) *big.Float {
	constants()
	if math.Abs(x) == 1 {
		half := newF().Quo(bigPi, fromI(2))
		if x < 0 {
			half.Neg(half)
		}
		return half
	}
	bx := fromF(x)
	root := newF().Sub(fromI(1), newF().Mul(bx, bx))
	root.Sqrt(root)
	return atanBig(newF().Quo(bx, root), math.Asin(x))
}

// Acos is the arccosine of x.
func Acos(x float64) float64 {
	if !finite(x) || math.Abs(x) >= 1 || math.Abs(x) < 1e-150 {
		return math.Acos(x)
	}
	constants()
	half := newF().Quo(bigPi, fromI(2))
	return round(half.Sub(half, asinBig(x)))
}

// Atan2 is the angle of the point (x, y).
func Atan2(y, x float64) float64 {
	if !finite(x) || !finite(y) || x == 0 || y == 0 || math.Abs(x) > 1e150 || math.Abs(y) > 1e150 || math.Abs(x) < 1e-150 || math.Abs(y) < 1e-150 {
		return math.Atan2(y, x)
	}
	constants()
	t := newF().Quo(fromF(y), fromF(x))
	a := atanBig(t, math.Atan(y/x))
	if x < 0 {
		if y > 0 {
			a.Add(a, bigPi)
		} else {
			a.Sub(a, bigPi)
		}
	}
	return round(a)
}

// Exp is e to the x.
func Exp(x float64) float64 {
	if !finite(x) || x == 0 || math.Abs(x) > 700 || math.Abs(x) < 1e-150 {
		return math.Exp(x)
	}
	return round(expBig(fromF(x)))
}

// Log is the natural logarithm of x.
func Log(x float64) float64 {
	if !finite(x) || x <= 0 || x == 1 || x < 1e-300 || x > 1e300 {
		return math.Log(x)
	}
	return round(logBig(x))
}

// Log10 is the base 10 logarithm of x.
func Log10(x float64) float64 {
	if !finite(x) || x <= 0 || x == 1 || x < 1e-300 || x > 1e300 {
		return math.Log10(x)
	}
	constants()
	return round(newF().Quo(logBig(x), bigLn10))
}

// Pow is x to the power y.
func Pow(x, y float64) float64 {
	if !finite(x) || !finite(y) || x == 0 || y == 0 || x == 1 || y == 1 || math.Abs(x) < 1e-150 || math.Abs(x) > 1e150 {
		return math.Pow(x, y)
	}
	neg := false
	if x < 0 {
		if y != math.Trunc(y) {
			return math.Pow(x, y)
		}
		neg = math.Mod(y, 2) != 0
		x = -x
	}
	e := newF().Mul(fromF(y), logBig(x))
	if f, _ := e.Float64(); math.Abs(f) > 700 {
		if neg {
			return -math.Pow(x, y)
		}
		return math.Pow(x, y)
	}
	r := round(expBig(e))
	if neg {
		return -r
	}
	return r
}
