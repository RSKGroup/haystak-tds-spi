// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// Two whole numbers operate in the wider of their types; a result outside it is 8115 and a zero divisor 8134.

type wholeClass int

const (
	wcTiny wholeClass = iota + 1
	wcSmall
	wcInt
	wcBig
	wcMoney
	wcSmallMoney
)

var wholeBounds = map[wholeClass][2]int64{
	wcTiny:  {0, 255},
	wcSmall: {math.MinInt16, math.MaxInt16},
	wcInt:   {math.MinInt32, math.MaxInt32},
	wcBig:   {math.MinInt64, math.MaxInt64},
}

var wholeNames = map[wholeClass]string{wcTiny: "tinyint", wcSmall: "smallint", wcInt: "int", wcBig: "bigint"}

func classOfKind(k types.Kind) (wholeClass, bool) {
	switch k {
	case types.Int8:
		return wcTiny, true
	case types.Int16:
		return wcSmall, true
	case types.Int32:
		return wcInt, true
	case types.Int64:
		return wcBig, true
	}
	return 0, false
}

func kindOfClass(c wholeClass) types.Kind {
	switch c {
	case wcTiny:
		return types.Int8
	case wcSmall:
		return types.Int16
	case wcInt:
		return types.Int32
	}
	return types.Int64
}

// wholeClassOf is classOfKind, and for % a bit and a text too, which take the class of the whole number beside them (the smallest, tinyint, beside none).
func wholeClassOf(op string, k types.Kind) (wholeClass, bool) {
	if c, ok := classOfKind(k); ok {
		return c, true
	}
	if op == "%" && (k == types.Bool || k == types.String) {
		return wcTiny, true
	}
	return 0, false
}

// literalValue is the number an integer literal stands for; false for any other expression.
func literalValue(ve *tds.ValueExpr) (int64, bool) {
	if ve.Kind != tds.ValLit || ve.LitType != nil {
		return 0, false
	}
	n, ok := ve.Lit.(int64)
	return n, ok && ve.Dec == nil
}

// classOf is the class SQL Server gives a whole-number operand: a literal by its value (an int where it fits one, else a bigint here), anything else by its static type, and a bigint where the engine cannot tell.
func (e *Env) classOf(ve *tds.ValueExpr) wholeClass {
	if n, ok := literalValue(ve); ok {
		if n >= math.MinInt32 && n <= math.MaxInt32 {
			return wcInt
		}
		return wcBig
	}
	if e == nil || e.plans == nil {
		return wcBig
	}
	if c, ok := e.plans.ops.Load(ve); ok {
		return c.(wholeClass)
	}
	class := wcBig
	if k := exprType(ve, e.srcCols, e.srcIdx).Kind; k == types.Bool {
		class = wcTiny
	} else if c, ok := classOfKind(k); ok {
		class = c
	}
	e.plans.ops.Store(ve, class)
	return class
}

// wholeArithmetic is a op b for two whole numbers; ok is false for any other pair or operator, which evalBinary answers as before.
func wholeArithmetic(ve *tds.ValueExpr, l, r any, env *Env) (out any, ok bool, err error) {
	switch ve.Op {
	case "+", "-", "*", "/", "%":
	default:
		return nil, false, nil
	}
	a, aok := l.(int64)
	b, bok := r.(int64)
	if !aok || !bok {
		return nil, false, nil
	}
	class := max(env.classOf(ve.Left), env.classOf(ve.Right))
	n, err := wholeOp(ve.Op, a, b)
	if err != nil {
		return nil, true, err
	}
	if bounds := wholeBounds[class]; n < bounds[0] || n > bounds[1] || (ve.Op == "%" && b == -1 && a == bounds[0]) {
		return nil, true, overflowOf(class)
	}
	return n, true, nil
}

// sumClass is the class SQL Server sums and averages a type in: an int for a tinyint, a smallint and an int, a bigint for a bigint, a money for a money and a smallmoney; 0 for any other type.
func sumClass(t types.Type) wholeClass {
	switch moneyName(t) {
	case "money":
		return wcMoney
	case "smallmoney":
		return wcSmallMoney
	}
	switch t.Kind {
	case types.Int8, types.Int16, types.Int32:
		return wcInt
	case types.Int64:
		return wcBig
	}
	return 0
}

// aggClasses is the sum class of each aggregate argument column of a select list, by the column's type.
func aggClasses(cols []catalog.Column, idx map[string]int, sel []tds.SelectItem) map[string]wholeClass {
	out := map[string]wholeClass{}
	for _, it := range sel {
		if it.Agg != tds.AggSum && it.Agg != tds.AggAvg {
			continue
		}
		if i, ok := resolveCol(idx, it.Arg); ok {
			out[it.Arg] = sumClass(cols[i].Type)
		}
	}
	return out
}

// aggClass is the sum class of the argument of an aggregate call inside an expression, by its static type; 0 where the engine has no types to read.
func (e *Env) aggClass(ve *tds.ValueExpr) wholeClass {
	if e == nil || e.plans == nil || len(ve.Args) != 1 {
		return 0
	}
	return sumClass(exprType(ve.Args[0], e.srcCols, e.srcIdx))
}

// wholeAcc is a running SUM of whole numbers in the type of its class: a sum that leaves the type is Msg 8115, and an AVG is that sum cut toward zero by the count.
type wholeAcc struct {
	class wholeClass
	sum   int64
	n     int64
}

// asWhole reads a cell of an integer column as the int64 the engine computes in, whichever integer type a backend wrote it in.
func asWhole(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case int32:
		return int64(x), true
	case int16:
		return int64(x), true
	case int8:
		return int64(x), true
	case uint32:
		return int64(x), true
	case uint16:
		return int64(x), true
	case uint8:
		return int64(x), true
	}
	return 0, false
}

// add takes one cell; handled is false for a cell that is no whole number, which sends the aggregate to the float path.
func (w *wholeAcc) add(v any) (handled bool, err error) {
	if v == nil {
		return true, nil
	}
	if x, whole := asWhole(v); whole {
		s := w.sum + x
		if b := wholeBounds[w.class]; (x > 0 && s < w.sum) || (x < 0 && s > w.sum) || s < b[0] || s > b[1] {
			return true, overflowOf(w.class)
		}
		w.sum = s
		w.n++
		return true, nil
	}
	return false, nil
}

func (w *wholeAcc) result(fn tds.AggFunc) any {
	if fn == tds.AggAvg {
		return w.sum / w.n
	}
	return w.sum
}

// absOverflow is Msg 8115 for the ABS of the minimum of an int or a bigint, whose absolute value does not fit the type; a smallint and a tinyint widen to an int.
func absOverflow(ve *tds.ValueExpr, args []any, env *Env) error {
	if len(ve.Args) != 1 {
		return nil
	}
	n, _ := args[0].(int64)
	if class := env.classOf(ve.Args[0]); class >= wcInt && n == wholeBounds[class][0] {
		return overflowOf(class)
	}
	return nil
}

var errBigOverflow = &sqlError{8115, "Arithmetic overflow error converting expression to data type bigint."}

func overflowOf(c wholeClass) error {
	if c == wcBig {
		return errBigOverflow
	}
	return &sqlError{8115, "Arithmetic overflow error converting expression to data type " + wholeNames[c] + "."}
}

// wholeOfDecimal is the whole number a decimal holds exactly, its fraction cut toward zero; false where it does not fit an int64.
func wholeOfDecimal(d sqlvalue.Decimal) (int64, bool) {
	q := sqlvalue.ScaleRat(new(big.Rat).SetFrac(d.Unscaled(), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d.Scale())), nil)), 0, true)
	return q.Int64(), q.IsInt64()
}

// wholeOp is a op b in 64 bits: errBigOverflow where it does not fit and 8134 for a zero divisor.
func wholeOp(op string, a, b int64) (int64, error) {
	switch op {
	case "+":
		s := a + b
		if (a > 0 && b > 0 && s < 0) || (a < 0 && b < 0 && s >= 0) {
			return 0, errBigOverflow
		}
		return s, nil
	case "-":
		s := a - b
		if (a >= 0 && b < 0 && s < 0) || (a < 0 && b > 0 && s >= 0) {
			return 0, errBigOverflow
		}
		return s, nil
	case "*":
		if a == 0 || b == 0 {
			return 0, nil
		}
		p := a * b
		if p/b != a || (b == -1 && a == math.MinInt64) {
			return 0, errBigOverflow
		}
		return p, nil
	case "/":
		if b == 0 {
			return 0, sqlvalue.ErrDivideByZero
		}
		if a == math.MinInt64 && b == -1 {
			return 0, errBigOverflow
		}
		return a / b, nil
	}
	if b == 0 {
		return 0, sqlvalue.ErrDivideByZero
	}
	if b == -1 {
		return 0, nil
	}
	return a % b, nil
}

// moneyName is the money type a sum class stands for, "" for any other class.
func (c wholeClass) moneyName() string {
	switch c {
	case wcMoney:
		return "money"
	case wcSmallMoney:
		return "smallmoney"
	}
	return ""
}
