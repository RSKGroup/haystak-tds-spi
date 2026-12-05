// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/crmath"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A money and a smallmoney are a sqlvalue.Decimal of 4 decimals (precision 19 and 10) whose static type names them (types.Type.Name "money" or "smallmoney" on a Decimal), so arithmetic, aggregates, text and casts follow their own rules where the value alone would read as a decimal.

// moneyName is "money" or "smallmoney" for the type of a money, else "".
func moneyName(t types.Type) string {
	if t.Kind != types.Decimal {
		return ""
	}
	switch strings.ToLower(t.Name) {
	case "money":
		return "money"
	case "smallmoney":
		return "smallmoney"
	}
	return ""
}

// moneyType is the type of a money or a smallmoney.
func moneyType(name string) types.Type {
	if name == "smallmoney" {
		return types.Type{Kind: types.Decimal, Precision: 10, Scale: moneyScale, Name: "smallmoney"}
	}
	return types.Type{Kind: types.Decimal, Precision: 19, Scale: moneyScale, Name: "money"}
}

// moneyValue is units of 0.0001 as the value of a money or a smallmoney.
func moneyValue(units *big.Int, name string) sqlvalue.Decimal {
	return sqlvalue.NewDecimal(units, moneyType(name).Precision, moneyScale)
}

// moneyUnits is a value of a money column in units of 0.0001; false for a value that is no number.
func moneyUnits(v any) (*big.Int, bool) {
	switch x := v.(type) {
	case sqlvalue.Decimal:
		if x.Scale() == moneyScale {
			return x.Unscaled(), true
		}
		return sqlvalue.RoundHalfAway(ratOf(x), moneyScale), true
	case float64:
		r := new(big.Rat)
		if math.IsNaN(x) || math.IsInf(x, 0) || r.SetFloat64(x) == nil {
			return nil, false
		}
		return sqlvalue.RoundHalfAway(r, moneyScale), true
	case int64:
		return new(big.Int).Mul(big.NewInt(x), moneyUnit), true
	}
	return nil, false
}

func ratOf(d sqlvalue.Decimal) *big.Rat {
	return new(big.Rat).SetFrac(d.Unscaled(), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d.Scale())), nil))
}

// moneyPartner says a type is one a money meets as a money: a whole number, a bit, a text, a binary or another money.
func moneyPartner(t types.Type) bool {
	switch t.Kind {
	case types.Int8, types.Int16, types.Int32, types.Int64, types.Bool, types.String, types.Unknown, types.Bytes:
		return true
	}
	return moneyName(t) != ""
}

// moneyBinaryType is the type of a op b where one side is a money and the other a money, a whole number, a bit or a text: a money, or a smallmoney where no side is a money; false for any other pair, which a decimal or a float rule answers.
func moneyBinaryType(op string, lt, rt types.Type) (types.Type, bool) {
	ln, rn := moneyName(lt), moneyName(rt)
	if ln == "" && rn == "" || !moneyPartner(lt) || !moneyPartner(rt) {
		return types.Type{}, false
	}
	switch op {
	case "+", "-", "*", "/":
	case "%":
		if lt.Kind == types.Bytes || rt.Kind == types.Bytes {
			return types.Type{}, false
		}
	default:
		return types.Type{}, false
	}
	if ln == "money" || rn == "money" {
		return moneyType("money"), true
	}
	return moneyType("smallmoney"), true
}

// moneySide is the type of one side of an operation with a money, where an expression that is a float (a float function, whose type is not known and is a text by default) is a float.
func moneySide(ve *tds.ValueExpr, t types.Type) types.Type {
	if t.Kind != types.Float64 && moneyName(t) == "" && floatOperandName(ve, nil) != "" {
		return types.Type{Kind: types.Float64}
	}
	return t
}

// moneyFunctionType is the type of ABS, ROUND, FLOOR, CEILING, SIGN, POWER, DEGREES and RADIANS of a money or a smallmoney: a money.
func moneyFunctionType(fn string, arg types.Type) (types.Type, bool) {
	switch fn {
	case "ABS", "ROUND", "FLOOR", "CEILING", "SIGN", "POWER", "DEGREES", "RADIANS":
		if moneyName(arg) != "" {
			return moneyType("money"), true
		}
	}
	return types.Type{}, false
}

// moneyPlans is what the evaluator works out once for a money operation.
type moneyPlan struct {
	name string
	ok   bool
}

// moneyOp is the money an operation answers, by its static type; ok is false where neither side is a money or the pair has another rule.
func (e *Env) moneyOp(ve *tds.ValueExpr) (string, bool) {
	if e == nil || e.plans == nil {
		t, ok := moneyBinaryType(ve.Op, moneySide(ve.Left, exprType(ve.Left, nil, nil)), moneySide(ve.Right, exprType(ve.Right, nil, nil)))
		return moneyName(t), ok
	}
	if p, ok := e.plans.money.Load(ve); ok {
		return p.(moneyPlan).name, p.(moneyPlan).ok
	}
	t, ok := moneyBinaryType(ve.Op, moneySide(ve.Left, e.typeOf(ve.Left)), moneySide(ve.Right, e.typeOf(ve.Right)))
	e.plans.money.Store(ve, moneyPlan{moneyName(t), ok})
	return moneyName(t), ok
}

func moneyRange(units *big.Int, name string) error {
	if !moneyFits(units, name == "smallmoney") {
		return overflowExpression(name)
	}
	return nil
}

// moneyOperand is one side of a money operation in units of 0.0001, converted to the type name the operation answers in; a whole number, a bit and a text are read as SQL Server converts them to that type.
func moneyOperand(v any, side *tds.ValueExpr, name string, env *Env) (*big.Int, error) {
	if moneyName(env.typeOf(side)) != "" {
		if u, ok := moneyUnits(v); ok {
			return u, nil
		}
	}
	src := &tds.ValueExpr{Kind: tds.ValCast, Left: side, Cast: strings.ToUpper(name)}
	u, _, err := moneyFromValue(src, v, name, env)
	return u, err
}

// moneyArithmetic is a op b where one side is a money or a smallmoney and the other a money, a whole number, a bit or a text: the answer is a money in units of 0.0001, a product rounded half away from zero and a quotient cut toward zero, error 8115 past the type and 8134 for a zero divisor; ok is false for any other pair.
func moneyArithmetic(ve *tds.ValueExpr, l, r any, env *Env) (any, bool, error) {
	name, ok := env.moneyOp(ve)
	if !ok {
		return nil, false, nil
	}
	if ve.Op == "%" {
		if err := moneyModuloClash(ve, env); err != nil {
			return nil, true, err
		}
	}
	if l == nil || r == nil {
		return nil, true, nil
	}
	a, err := moneyOperand(l, ve.Left, name, env)
	if err != nil {
		return nil, true, err
	}
	b, err := moneyOperand(r, ve.Right, name, env)
	if err != nil {
		return nil, true, err
	}
	out := new(big.Int)
	switch ve.Op {
	case "+":
		out.Add(a, b)
	case "-":
		out.Sub(a, b)
	case "*":
		out = sqlvalue.RoundHalfAway(new(big.Rat).SetFrac(new(big.Int).Mul(a, b), moneyUnit), 0)
	case "/":
		if b.Sign() == 0 {
			return nil, true, sqlvalue.ErrDivideByZero
		}
		out.Quo(new(big.Int).Mul(a, moneyUnit), b)
	case "%":
		if b.Sign() == 0 {
			return nil, true, sqlvalue.ErrDivideByZero
		}
		out.Rem(a, b)
	}
	if err := moneyRange(out, name); err != nil {
		return nil, true, err
	}
	return moneyValue(out, name), true, nil
}

// moneyModuloClash is the error of a % with a text beside a money: 402 naming both types.
func moneyModuloClash(ve *tds.ValueExpr, env *Env) error {
	lt, rt := env.typeOf(ve.Left), env.typeOf(ve.Right)
	if lt.Kind != types.String && rt.Kind != types.String {
		return nil
	}
	return &sqlError{402, "The data types " + moduloTypeName(lt, ve.Left, env) + " and " + moduloTypeName(rt, ve.Right, env) + " are incompatible in the modulo operator."}
}

func moduloTypeName(t types.Type, ve *tds.ValueExpr, env *Env) string {
	if n := moneyName(t); n != "" {
		return n
	}
	if t.Kind == types.String {
		if env.nationalOf(ve) {
			return "nvarchar"
		}
		return "varchar"
	}
	return numberTypeName(ve, nil, env)
}

// moneyFunc is ABS, ROUND, FLOOR, CEILING, SIGN, POWER, DEGREES and RADIANS of a money or a smallmoney, which answer a money; POWER is worked in a float and the others that are not exact are too, so a result past a money is the error of its float; ok is false for any other call. The arguments are already evaluated.
func moneyFunc(ve *tds.ValueExpr, args []any, env *Env) (any, bool, error) {
	if len(ve.Args) == 0 || len(args) == 0 {
		return nil, false, nil
	}
	if _, ok := moneyFunctionType(ve.Func, env.typeOf(ve.Args[0])); !ok {
		return nil, false, nil
	}
	if args[0] == nil {
		return nil, true, nil
	}
	u, ok := moneyUnits(args[0])
	if !ok {
		return nil, false, nil
	}
	out := new(big.Int)
	switch ve.Func {
	case "ABS":
		out.Abs(u)
	case "SIGN":
		out.Mul(big.NewInt(int64(u.Sign())), moneyUnit)
	case "FLOOR", "CEILING":
		q, m := new(big.Int).DivMod(u, moneyUnit, new(big.Int))
		if ve.Func == "CEILING" && m.Sign() != 0 {
			q.Add(q, big.NewInt(1))
		}
		out.Mul(q, moneyUnit)
	case "ROUND":
		n, truncate, ok := roundArgs(args)
		if !ok {
			return nil, true, nil
		}
		d, err := moneyValue(u, "money").Round(n, truncate)
		if err != nil {
			return nil, true, overflowExpression("money")
		}
		out = d.Unscaled()
	case "POWER":
		y, ok := toFloatOk(args[1])
		if !ok {
			return nil, true, nil
		}
		x := moneyValue(u, "money").Float64()
		f := crmath.Pow(x, y)
		if err := floatFuncError("POWER", []any{x, y}, f); err != nil {
			return nil, true, err
		}
		v, err := convertMoney(f, "money", false)
		if err != nil {
			return nil, true, err
		}
		return v, true, nil
	case "DEGREES", "RADIANS":
		x := moneyValue(u, "money").Float64()
		if ve.Func == "DEGREES" {
			x *= 180 / math.Pi
		} else {
			x *= math.Pi / 180
		}
		o, ok := moneyUnits(x)
		if !ok {
			return nil, true, overflowExpression("money")
		}
		out = o
	}
	if err := moneyRange(out, "money"); err != nil {
		return nil, true, err
	}
	return moneyValue(out, "money"), true, nil
}

// roundArgs reads the length and the truncate flag of a ROUND call; ok is false for a length that is NULL.
func roundArgs(args []any) (length int, truncate, ok bool) {
	if len(args) > 1 {
		n, isInt := toInt(args[1])
		if !isInt {
			return 0, false, false
		}
		length = int(n)
	}
	if len(args) > 2 {
		if f, isInt := toInt(args[2]); isInt {
			truncate = f != 0
		}
	}
	return length, truncate, true
}

// convertMoney is v converted to a money or a smallmoney the way SQL Server converts the branch of a CASE or a set operation to it; a value that is already a money is kept.
func convertMoney(v any, name string, intTyped bool) (any, error) {
	switch x := v.(type) {
	case float64:
		u, ok := moneyUnits(x)
		if !ok || !moneyFits(u, name == "smallmoney") {
			return nil, &sqlError{232, "Arithmetic overflow error for type " + name + ", value = " + floatText(x) + "."}
		}
		return moneyValue(u, name), nil
	case int64:
		u, err := moneyIntUnits(x, name, intTyped)
		if err != nil {
			return nil, err
		}
		return moneyValue(u, name), nil
	}
	src := &tds.ValueExpr{Kind: tds.ValLit}
	u, handled, err := moneyFromValue(src, v, name, nil)
	if err != nil {
		return nil, err
	}
	if !handled {
		return v, nil
	}
	return moneyValue(u, name), nil
}

// chosenIntTyped says the branch a CASE, COALESCE or ISNULL answered is typed as an int, a smallint or a tinyint, which is what names the value in the error of a number past a smallmoney.
func (e *Env) chosenIntTyped(idx map[string]int, row []any, ve *tds.ValueExpr, branch *tds.ValueExpr) bool {
	if branch != nil {
		return e.intTyped(branch)
	}
	args := ve.Args
	if ve.Func == "CHOOSE" && len(args) > 1 {
		if v, err := evalValue(idx, row, args[0], e); err == nil {
			if n, isInt := toInt(v); isInt && n >= 1 && int(n) < len(args) {
				return e.intTyped(args[n])
			}
		}
		return false
	}
	for _, a := range args {
		if v, err := evalValue(idx, row, a, e); err == nil && v != nil {
			return e.intTyped(a)
		}
	}
	return false
}

// moneyTextOperands reads the text of a comparison of a money with a text as a money of the money's own type, so a text that is no amount is error 235 or 293 and one past the type 294 or 8115; any other pair is returned as it was.
func moneyTextOperands(env *Env, p *tds.Predicate, l, r any) (any, any, error) {
	ls, lText := l.(string)
	rs, rText := r.(string)
	_, lDec := l.(sqlvalue.Decimal)
	_, rDec := r.(sqlvalue.Decimal)
	rightType := func() types.Type {
		switch x := p.Value.(type) {
		case *tds.ValueExpr:
			return env.predType(x, "")
		case tds.ColRef:
			return env.predType(nil, x.Name)
		}
		return types.Type{}
	}
	switch {
	case lText && rDec:
		if name := moneyName(rightType()); name != "" {
			v, err := convertMoney(ls, name, false)
			return v, r, err
		}
	case rText && lDec:
		if name := moneyName(env.predType(p.LeftExpr, p.Column)); name != "" {
			v, err := convertMoney(rs, name, false)
			return l, v, err
		}
	}
	return l, r, nil
}

// predType is the static type of one side of a predicate: its expression, or its column where it has none.
func (e *Env) predType(ve *tds.ValueExpr, col string) types.Type {
	if ve != nil {
		return e.typeOf(ve)
	}
	if e != nil && e.colType != nil {
		if t, ok := e.colType(col); ok {
			return t
		}
	}
	return types.Type{}
}
