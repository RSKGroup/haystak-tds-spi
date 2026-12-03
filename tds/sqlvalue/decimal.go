// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// MaxPrecision is the most digits a decimal holds.
const MaxPrecision = 38

// numberedError is a SQL Server error that carries its number, which a gateway sends to its client.
type numberedError struct {
	number int
	text   string
}

func (e *numberedError) Error() string  { return e.text }
func (e *numberedError) SQLNumber() int { return e.number }

// ErrDecimalOverflow is SQL Server's error 8115: a decimal result does not fit the precision of its type.
var ErrDecimalOverflow error = &numberedError{8115, "Arithmetic overflow error converting expression to data type numeric."}

// ErrDivideByZero is SQL Server's error 8134.
var ErrDivideByZero error = &numberedError{8134, "Divide by zero error encountered."}

// Decimal is an exact decimal number with the precision and scale of its SQL Server type, such as numeric(4,3); the zero value is 0 as numeric(1,0).
// A Decimal never changes: every operation answers a new one.
type Decimal struct {
	unscaled *big.Int
	prec     int
	scale    int
}

// NewDecimal is the number unscaled / 10^scale held as numeric(prec, scale); prec is raised to hold the digits it has.
func NewDecimal(unscaled *big.Int, prec, scale int) Decimal {
	u := new(big.Int).Set(unscaled)
	return Decimal{unscaled: u, prec: max(prec, len(new(big.Int).Abs(u).String()), scale, 1), scale: scale}
}

// ParseDecimal reads text of an optional sign, digits and at most one decimal point as SQL Server types a numeric literal: its precision is the digits that count and its scale the digits after the point; false for any other text, an exponent and more than 38 digits included.
func ParseDecimal(text string) (Decimal, bool) {
	m, scale, ok := plainDecimal(strings.TrimSpace(text))
	if !ok {
		return Decimal{}, false
	}
	digits := len(new(big.Int).Abs(m).String())
	if max(digits, scale) > MaxPrecision {
		return Decimal{}, false
	}
	return Decimal{unscaled: m, prec: max(digits, scale, 1), scale: scale}, true
}

// DecimalOf reads exact decimal text as a value of numeric(prec, scale): a text with fewer digits after the point is padded, a text with more keeps them, and its type widens to hold them.
func DecimalOf(text string, prec, scale int) (Decimal, bool) {
	m, s, ok := plainDecimal(strings.TrimSpace(text))
	if !ok {
		return Decimal{}, false
	}
	if s < scale {
		m.Mul(m, pow10(scale-s))
		s = scale
	} else if s > scale {
		prec += s - scale
	}
	return NewDecimal(m, prec, s), true
}

// ParseExact reads an optionally signed run of digits with at most one decimal point as its digits and the count of them after the point; false for any other text.
func ParseExact(text string) (unscaled *big.Int, scale int, ok bool) {
	return plainDecimal(text)
}

// WholeDecimal is a whole number as the decimal(prec, 0) SQL Server reads it as beside a decimal.
func WholeDecimal(n int64, prec int) Decimal {
	return NewDecimal(big.NewInt(n), prec, 0)
}

// Precision is the digits its type holds.
func (d Decimal) Precision() int { return max(d.prec, 1) }

// Scale is the digits after the point.
func (d Decimal) Scale() int { return d.scale }

// Unscaled is the digits as a whole number: the value times 10^Scale.
func (d Decimal) Unscaled() *big.Int { return new(big.Int).Set(d.zero()) }

// Sign is -1, 0 or 1.
func (d Decimal) Sign() int {
	if d.unscaled == nil {
		return 0
	}
	return d.unscaled.Sign()
}

// Float64 is the nearest float64.
func (d Decimal) Float64() float64 {
	f, _ := d.rat().Float64()
	return f
}

// Cmp compares the values of two decimals, whatever their scales: -1, 0 or 1.
func (d Decimal) Cmp(o Decimal) int { return d.rat().Cmp(o.rat()) }

// String is the decimal as SQL Server prints it: every digit of its scale.
func (d Decimal) String() string {
	if d.unscaled == nil {
		return FormatExact(new(big.Int), d.scale)
	}
	return FormatExact(d.unscaled, d.scale)
}

func (d Decimal) rat() *big.Rat {
	if d.unscaled == nil {
		return new(big.Rat)
	}
	return new(big.Rat).SetFrac(d.unscaled, pow10(d.scale))
}

// Neg is -d in its own type.
func (d Decimal) Neg() Decimal {
	if d.unscaled == nil {
		return d
	}
	return Decimal{unscaled: new(big.Int).Neg(d.unscaled), prec: d.prec, scale: d.scale}
}

// Abs is the absolute value in its own type.
func (d Decimal) Abs() Decimal {
	if d.unscaled == nil {
		return d
	}
	return Decimal{unscaled: new(big.Int).Abs(d.unscaled), prec: d.prec, scale: d.scale}
}

// SignDecimal is SIGN(d): -1, 0 or 1 written at the scale of d, in a type that holds the 1.
func (d Decimal) SignDecimal() Decimal {
	one := new(big.Int).Mul(big.NewInt(int64(d.Sign())), pow10(d.scale))
	return Decimal{unscaled: one, prec: max(d.Precision(), d.scale+1), scale: d.scale}
}

// Round is ROUND(d, length) or, with truncate, ROUND(d, length, 1): the digits past length places are dropped, a tie going away from zero, and a negative length rounds left of the point; the result keeps the type of d, and one that does not fit it is ErrDecimalOverflow.
func (d Decimal) Round(length int, truncate bool) (Decimal, error) {
	if length >= d.scale {
		return d, nil
	}
	if d.unscaled == nil {
		return d, nil
	}
	if length < -MaxPrecision {
		return Decimal{unscaled: new(big.Int), prec: d.prec, scale: d.scale}, nil
	}
	step := pow10(d.scale - length)
	q, r := new(big.Int).QuoRem(d.unscaled, step, new(big.Int))
	if !truncate && new(big.Int).Lsh(new(big.Int).Abs(r), 1).Cmp(step) >= 0 {
		if d.unscaled.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	q.Mul(q, step)
	return fitted(q, d.prec, d.scale)
}

// Cast is CAST(d AS numeric(prec, scale)): rounded half away from zero to the scale, and ErrDecimalOverflow where it does not fit the precision.
func (d Decimal) Cast(prec, scale int) (Decimal, error) {
	return CastRat(d.rat(), prec, scale)
}

// CastRat is a number converted to numeric(prec, scale) as SQL Server converts it: rounded half away from zero, ErrDecimalOverflow where it does not fit.
func CastRat(r *big.Rat, prec, scale int) (Decimal, error) {
	return fitted(RoundHalfAway(r, scale), prec, scale)
}

// Pow is POWER(d, y) in the type SQL Server gives it, numeric(38, scale of d), the value computed in floating point and rounded half away from zero to the scale.
func (d Decimal) Pow(y float64) (Decimal, error) {
	f := math.Pow(d.Float64(), y)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return Decimal{}, ErrDecimalOverflow
	}
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(f, 'f', -1, 64))
	if !ok {
		return Decimal{}, ErrDecimalOverflow
	}
	return CastRat(r, MaxPrecision, d.scale)
}

// fitted is unscaled as numeric(prec, scale), or ErrDecimalOverflow where it needs more than prec digits.
func fitted(unscaled *big.Int, prec, scale int) (Decimal, error) {
	if new(big.Int).Abs(unscaled).Cmp(pow10(max(prec, 1))) >= 0 {
		return Decimal{}, ErrDecimalOverflow
	}
	return Decimal{unscaled: unscaled, prec: prec, scale: scale}, nil
}

// ResultType is the precision and scale of op ("+", "-", "*", "/" or "%") over numeric(p1, s1) and numeric(p2, s2) as SQL Server gives them, cut to 38 digits by taking digits off the scale, never below six where it had six; false for any other operator.
func ResultType(op string, p1, s1, p2, s2 int) (prec, scale int, ok bool) {
	switch op {
	case "+", "-":
		scale = max(s1, s2)
		whole := max(p1-s1, p2-s2)
		if prec = whole + scale + 1; prec > MaxPrecision {
			scale, prec = min(scale, max(0, MaxPrecision-whole)), MaxPrecision
		}
	case "*":
		prec, scale = cutDecimal(p1+p2+1, s1+s2)
	case "/":
		scale = max(6, s1+p2+1)
		prec, scale = cutDecimal(p1-s1+s2+scale, scale)
	case "%":
		scale = max(s1, s2)
		prec = min(min(p1-s1, p2-s2)+scale, MaxPrecision)
	default:
		return 0, 0, false
	}
	return prec, scale, true
}

func cutDecimal(p, s int) (int, int) {
	if p > MaxPrecision {
		return MaxPrecision, max(s-(p-MaxPrecision), min(s, 6))
	}
	return p, s
}

// Arith is a op b computed exactly and answered in the type SQL Server gives it: a sum, a difference and a product are rounded half away from zero to the scale of the type and a quotient is cut at it; ErrDecimalOverflow where the result does not fit, ErrDivideByZero for a zero divisor, and ok is false for an operator it does not know.
func Arith(op string, a, b Decimal) (Decimal, bool, error) {
	prec, scale, ok := ResultType(op, a.Precision(), a.scale, b.Precision(), b.scale)
	if !ok {
		return Decimal{}, false, nil
	}
	x, y := a.rat(), b.rat()
	var v *big.Rat
	switch op {
	case "+":
		v = new(big.Rat).Add(x, y)
	case "-":
		v = new(big.Rat).Sub(x, y)
	case "*":
		v = new(big.Rat).Mul(x, y)
	case "/":
		if y.Sign() == 0 {
			return Decimal{}, true, ErrDivideByZero
		}
		v = new(big.Rat).Quo(x, y)
	default:
		if y.Sign() == 0 {
			return Decimal{}, true, ErrDivideByZero
		}
		v = remainder(a, b, scale)
	}
	d, err := fitted(ScaleRat(v, scale, op == "/"), prec, scale)
	return d, true, err
}

// remainder is a % b at the wider of the two scales, with the sign of a.
func remainder(a, b Decimal, scale int) *big.Rat {
	x := new(big.Int).Mul(a.zero(), pow10(scale-a.scale))
	y := new(big.Int).Mul(b.zero(), pow10(scale-b.scale))
	return new(big.Rat).SetFrac(new(big.Int).Rem(x, y), pow10(scale))
}

func (d Decimal) zero() *big.Int {
	if d.unscaled == nil {
		return new(big.Int)
	}
	return d.unscaled
}

// ScaleRat is v in units of 10^-scale, cut toward zero where truncate is set, else rounded half away from zero.
func ScaleRat(v *big.Rat, scale int, truncate bool) *big.Int {
	n := new(big.Int).Mul(v.Num(), pow10(scale))
	d := v.Denom()
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	if !truncate && new(big.Int).Lsh(r.Abs(r), 1).Cmp(d) >= 0 {
		if n.Sign() < 0 {
			return q.Sub(q, big.NewInt(1))
		}
		return q.Add(q, big.NewInt(1))
	}
	return q
}

// RoundHalfAway is r times 10^scale rounded to a whole number, a tie going away from zero.
func RoundHalfAway(r *big.Rat, scale int) *big.Int {
	return ScaleRat(r, scale, false)
}

// FormatExact writes unscaled / 10^scale with every digit of the scale.
func FormatExact(x *big.Int, scale int) string {
	s := new(big.Int).Abs(x).String()
	if scale > 0 {
		if len(s) <= scale {
			s = strings.Repeat("0", scale-len(s)+1) + s
		}
		s = s[:len(s)-scale] + "." + s[len(s)-scale:]
	}
	if x.Sign() < 0 {
		s = "-" + s
	}
	return s
}

// plainDecimal reads an optionally signed run of digits with at most one decimal point.
func plainDecimal(s string) (*big.Int, int, bool) {
	digits, scale, seenDot, n := make([]byte, 0, len(s)), 0, false, 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case (c == '-' || c == '+') && i == 0:
			if c == '-' {
				digits = append(digits, c)
			}
		case c == '.' && !seenDot:
			seenDot = true
		case c >= '0' && c <= '9':
			digits = append(digits, c)
			n++
			if seenDot {
				scale++
			}
		default:
			return nil, 0, false
		}
	}
	if n == 0 {
		return nil, 0, false
	}
	m, ok := new(big.Int).SetString(string(digits), 10)
	return m, scale, ok
}

func pow10(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}
