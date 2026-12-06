// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"
	"strconv"

	"github.com/RSKGroup/haystak-tds-spi/internal/crmath"
	"github.com/RSKGroup/haystak-tds-spi/internal/textnum"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var mathFuncs = map[string]bool{"ABS": true, "SIGN": true, "CEILING": true, "FLOOR": true, "ROUND": true, "POWER": true, "DEGREES": true, "RADIANS": true}

var errDatediffOverflow error = &sqlError{535, "The datediff function resulted in an overflow. The number of dateparts separating two date/time instances is too large. Try to use datediff with a less precise datepart."}

type mathPlan struct {
	arg, res types.Type
	ok       bool
}

// mathFuncType is the type of ABS, SIGN, CEILING, FLOOR, ROUND, POWER, DEGREES and RADIANS by the type of the first argument: a whole number stays whole (a tinyint and a smallint are an int), a float, a real, a bit and a text are a float, a decimal keeps its digits but for the rule of each function; false for a money, a date and any other type.
func mathFuncType(fn string, at types.Type) (types.Type, bool) {
	if !mathFuncs[fn] {
		return types.Type{}, false
	}
	switch at.Kind {
	case types.Int8, types.Int16, types.Int32:
		return types.Type{Kind: types.Int32}, true
	case types.Int64:
		return types.Type{Kind: types.Int64}, true
	case types.Float64, types.Bool, types.String, types.Unknown:
		return types.Type{Kind: types.Float64}, true
	case types.Decimal:
		if moneyName(at) != "" {
			return types.Type{}, false
		}
		p, s, _, _ := typeDigits(at)
		switch fn {
		case "ABS", "ROUND":
			return decimalType(p, s), true
		case "SIGN":
			if p = max(p, s+1); p > sqlvalue.MaxPrecision {
				s -= p - sqlvalue.MaxPrecision
				p = sqlvalue.MaxPrecision
			}
			return decimalType(p, s), true
		case "CEILING", "FLOOR":
			return decimalType(p, 0), true
		case "POWER":
			return decimalType(sqlvalue.MaxPrecision, s), true
		}
		return decimalType(sqlvalue.MaxPrecision, max(s, 18)), true
	}
	return types.Type{}, false
}

// roundNullLength says a ROUND is given a NULL for its length, which makes it a float whatever its first argument is.
func roundNullLength(ve *tds.ValueExpr) bool {
	return ve.Func == "ROUND" && len(ve.Args) > 1 && isNullLit(ve.Args[1])
}

// negateType is the type of the unary minus of a type: a tinyint is a smallint, any other number keeps its type, a NULL is an int; false for a money, a date and any other type.
func negateType(rt types.Type) (types.Type, bool) {
	switch rt.Kind {
	case types.Int8:
		return types.Type{Kind: types.Int16}, true
	case types.Int16, types.Int32, types.Int64:
		return types.Type{Kind: rt.Kind}, true
	case types.Float64:
		return types.Type{Kind: types.Float64, Name: rt.Name}, true
	case types.Decimal:
		if moneyName(rt) != "" {
			return types.Type{}, false
		}
		p, s, _, _ := typeDigits(rt)
		return decimalType(p, s), true
	case types.Unknown:
		return types.Type{Kind: types.Int32}, true
	}
	return types.Type{}, false
}

func (e *Env) mathPlanOf(ve *tds.ValueExpr) mathPlan {
	if p, ok := e.plans.math.Load(ve); ok {
		return p.(mathPlan)
	}
	at := e.typeOf(ve.Args[0])
	rt, ok := mathFuncType(ve.Func, at)
	if ok && roundNullLength(ve) {
		rt = types.Type{Kind: types.Float64}
	}
	p := mathPlan{at, rt, ok}
	e.plans.math.Store(ve, p)
	return p
}

// mathFunc is ABS, SIGN, CEILING, FLOOR, ROUND, POWER, DEGREES and RADIANS in the type mathFuncType gives; ok is false for any other call or a value that type does not describe, which evalFunc answers as before. The arguments are already evaluated.
func mathFunc(ve *tds.ValueExpr, args []any, env *Env) (any, bool, error) {
	if !mathFuncs[ve.Func] || len(ve.Args) == 0 || len(args) == 0 || env == nil || env.plans == nil {
		return nil, false, nil
	}
	plan := env.mathPlanOf(ve)
	if !plan.ok {
		return nil, false, nil
	}
	for i, a := range args {
		if a == nil && (ve.Func != "ROUND" || i != 2) { // a NULL third argument of ROUND is no truncate
			return nil, true, nil
		}
	}
	switch plan.res.Kind {
	case types.Int32, types.Int64:
		return wholeMath(ve, args, env, plan.res.Kind == types.Int64)
	case types.Float64:
		return floatMath(ve, args, env)
	case types.Decimal:
		return decimalMath(ve, args, env, plan)
	}
	return nil, false, nil
}

// floatOf is a value read as a float: a text as SQL Server reads one (error 8114 for a text that is no number), a bit as 0 or 1; false for any other value that is no number.
func floatOf(v any, ve *tds.ValueExpr, env *Env) (float64, bool, error) {
	switch x := v.(type) {
	case string:
		f, err := textnum.Float(x, "float", env.nationalOf(ve))
		return f, err == nil, err
	case bool:
		if x {
			return 1, true, nil
		}
		return 0, true, nil
	}
	f, ok := toFloatOk(v)
	return f, ok, nil
}

// floatArgs reads a text or a bit argument of SQRT, EXP, LOG, SIN and the other float functions as the float SQL Server reads it as.
func floatArgs(ve *tds.ValueExpr, args []any, env *Env) error {
	if !floatFuncs[ve.Func] || mathFuncs[ve.Func] {
		return nil
	}
	for i, a := range args {
		switch a.(type) {
		case string, bool:
			f, _, err := floatOf(a, ve.Args[i], env)
			if err != nil {
				return err
			}
			args[i] = f
		}
	}
	return nil
}

func wholeMath(ve *tds.ValueExpr, args []any, env *Env, wide bool) (any, bool, error) {
	n, ok := asWhole(args[0])
	if !ok {
		return nil, false, nil
	}
	class, name := wcInt, "int"
	if wide {
		class, name = wcBig, "bigint"
	}
	switch ve.Func {
	case "ABS":
		if n < 0 {
			if n == math.MinInt64 {
				return nil, true, errBigOverflow
			}
			n = -n
		}
	case "SIGN":
		switch {
		case n > 0:
			n = 1
		case n < 0:
			n = -1
		}
	case "ROUND":
		length, truncate, ok := roundArgs(args)
		if !ok {
			return nil, false, nil
		}
		if length < 0 {
			rounded := roundWhole(n, -length, truncate)
			if !rounded.IsInt64() {
				return nil, true, overflowOf(class)
			}
			n = rounded.Int64()
		}
	case "POWER":
		y, ok, err := floatOf(args[1], ve.Args[1], env)
		if err != nil {
			return nil, true, err
		}
		if !ok {
			return nil, false, nil
		}
		f := crmath.Pow(float64(n), y)
		if err := floatFuncError("POWER", []any{float64(n), y}, f); err != nil {
			return nil, true, err
		}
		if n, err = wholeOfFloat(f, name); err != nil {
			return nil, true, err
		}
	case "DEGREES", "RADIANS":
		f, _ := evalFunc(ve.Func, []any{float64(n)}, env).(float64)
		if t := math.Trunc(f); math.IsNaN(f) || t < float64(wholeBounds[class][0]) || t >= float64(wholeBounds[class][1])+1 {
			return nil, true, overflowOf(class)
		}
		n = int64(math.Trunc(f))
	}
	if b := wholeBounds[class]; n < b[0] || n > b[1] {
		return nil, true, overflowOf(class)
	}
	return n, true, nil
}

// roundWhole is n rounded half away from zero (or cut, for ROUND with a truncate flag) at digits places left of the point.
func roundWhole(n int64, digits int, truncate bool) *big.Int {
	if digits > 19 {
		return new(big.Int)
	}
	p := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	q, r := new(big.Int).QuoRem(new(big.Int).Abs(big.NewInt(n)), p, new(big.Int))
	if !truncate && r.Lsh(r, 1).Cmp(p) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	q.Mul(q, p)
	if n < 0 {
		q.Neg(q)
	}
	return q
}

func floatMath(ve *tds.ValueExpr, args []any, env *Env) (any, bool, error) {
	conv := append([]any(nil), args...)
	for i := range conv {
		if i > 0 && ve.Func != "POWER" {
			break
		}
		f, ok, err := floatOf(args[i], ve.Args[i], env)
		if err != nil {
			return nil, true, err
		}
		if !ok {
			return nil, false, nil
		}
		conv[i] = f
	}
	out := evalFunc(ve.Func, conv, env)
	if err, raised := out.(error); raised {
		return nil, true, err
	}
	if err := floatFuncError(ve.Func, conv, out); err != nil {
		return nil, true, err
	}
	f, ok := toFloatOk(out)
	if !ok {
		return nil, false, nil
	}
	if f == 0 && (ve.Func == "CEILING" || ve.Func == "FLOOR") {
		f = 0
	}
	return f, true, nil
}

// decimalValue is a value of a decimal column or expression as the decimal it holds; a backend that hands a whole number or a float for one is read as that number's shortest text.
func decimalValue(v any, p, s int) (sqlvalue.Decimal, bool) {
	if d, ok := v.(sqlvalue.Decimal); ok {
		return d, true
	}
	d, ok := convertDecimal(v, p, s).(sqlvalue.Decimal)
	return d, ok
}

func decimalMath(ve *tds.ValueExpr, args []any, env *Env, plan mathPlan) (any, bool, error) {
	p, s, _, _ := typeDigits(plan.arg)
	d, ok := decimalValue(args[0], p, s)
	if !ok {
		return nil, false, nil
	}
	rt := plan.res
	switch ve.Func {
	case "ABS":
		return d.Abs(), true, nil
	case "SIGN":
		out, err := d.SignDecimal().Cast(rt.Precision, rt.Scale)
		if err != nil {
			return nil, true, &sqlError{8115, "Arithmetic overflow error converting numeric to data type numeric."}
		}
		return out, true, nil
	case "CEILING", "FLOOR":
		den := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d.Scale())), nil)
		q := new(big.Int).Div(d.Unscaled(), den)
		if ve.Func == "CEILING" && new(big.Int).Mul(q, den).Cmp(d.Unscaled()) != 0 {
			q.Add(q, big.NewInt(1))
		}
		out, err := sqlvalue.CastRat(new(big.Rat).SetInt(q), rt.Precision, 0)
		if err != nil {
			return nil, true, &sqlError{8115, "Arithmetic overflow error converting numeric to data type numeric."}
		}
		return out, true, nil
	case "ROUND":
		return decimalFunc(ve.Func, append([]any{d}, args[1:]...), env)
	case "POWER":
		y, ok, err := floatOf(args[1], ve.Args[1], env)
		if err != nil {
			return nil, true, err
		}
		if !ok {
			return nil, false, nil
		}
		return decimalFunc(ve.Func, []any{d, y}, env)
	}
	f, _ := evalFunc(ve.Func, []any{d.Float64()}, env).(float64)
	out, err := sqlvalue.CastRat(new(big.Rat).SetFloat64(f), rt.Precision, rt.Scale)
	if err != nil {
		return nil, true, overflowExpression("numeric")
	}
	return out, true, nil
}

func decimalFunc(fn string, args []any, env *Env) (any, bool, error) {
	out := evalFunc(fn, args, env)
	if err, raised := out.(error); raised {
		return nil, true, err
	}
	return out, true, nil
}

// negateValue is the unary minus of a value in the type of its operand: a whole number past that type (a smallint's -32768, an int's, a bigint's) is error 8115, a decimal keeps its precision and scale, and a float keeps its sign of zero.
func negateValue(ve *tds.ValueExpr, r any, env *Env) (any, bool, error) {
	if !ve.Unary || env == nil || env.plans == nil {
		return nil, false, nil
	}
	switch x := r.(type) {
	case nil:
		return nil, true, nil
	case int64:
		class := max(wcSmall, env.classOf(ve.Right))
		if x == math.MinInt64 {
			return nil, true, errBigOverflow
		}
		if b := wholeBounds[class]; -x < b[0] || -x > b[1] {
			return nil, true, overflowOf(class)
		}
		return -x, true, nil
	case sqlvalue.Decimal:
		return x.Neg(), true, nil
	case float64:
		return -x, true, nil
	}
	return nil, false, nil
}

// bitNotType is the type of ~ x: a bit stays a bit, a whole number keeps its own type, and the NULL with no type is an int.
func bitNotType(rt types.Type) types.Type {
	switch rt.Kind {
	case types.Bool, types.Int8, types.Int16, types.Int32, types.Int64:
		return types.Type{Kind: rt.Kind}
	}
	return types.Type{Kind: types.Int32}
}

// bitNotValue is ~ v for a bit or a whole number of the class given, a tinyint without its sign.
func bitNotValue(v any, class wholeClass) any {
	switch x := v.(type) {
	case bool:
		return !x
	case int64:
		if class == wcTiny {
			return int64(^uint8(x))
		}
		return ^x
	}
	return nil
}

// bitNotClash is the error SQL Server raises at compile for ~ of anything but a bit, a whole number or a NULL: 8117 naming the type.
func bitNotClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValBinary || ve.Op != "~" || ve.Right == nil || env == nil || env.plans == nil {
		return nil
	}
	t := env.typeOf(ve.Right)
	var name string
	switch t.Kind {
	case types.Float64, types.Decimal:
		name = numberTypeName(ve.Right, nil, env)
	case types.String:
		var ok bool
		if name, ok = plainOperandName(ve.Right, env); !ok {
			return nil // an aggregate reads as a text here, and a text the expression does not declare is left to its value
		}
	case types.Bytes:
		name = binaryTypeName(t)
	case types.UUID:
		name = "uniqueidentifier"
	case types.Time:
		name, _ = temporalType(ve.Right, env)
	default:
		return nil
	}
	return &sqlError{8117, "Operand data type " + name + " is invalid for '~' operator."}
}

// negateClash is the error SQL Server raises at compile for the unary minus of a bit, a text, a binary, a uniqueidentifier, a date or a time: 8117 naming the type, and 403 for a text constant.
func negateClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValBinary || !ve.Unary || ve.Op == "~" || ve.Right == nil || env == nil || env.plans == nil {
		return nil
	}
	t := env.typeOf(ve.Right)
	if hasAggCall(ve.Right) {
		t = aggExprType(ve.Right, env.srcCols, env.srcIdx)
	}
	var name string
	switch t.Kind {
	case types.Bool:
		name = "bit"
	case types.String:
		name = "varchar"
		if env.nationalOf(ve.Right) {
			name = "nvarchar"
		}
		if ve.Right.Kind == tds.ValLit && ve.Right.LitType == nil {
			return &sqlError{403, "Invalid operator for data type. Operator equals minus, type equals " + name + "."}
		}
	case types.Bytes:
		name = binaryTypeName(t)
	case types.UUID:
		name = "uniqueidentifier"
	case types.Time:
		name, _ = temporalType(ve.Right, env)
	default:
		return nil
	}
	return &sqlError{8117, "Operand data type " + name + " is invalid for minus operator."}
}

// mathArgClash is the error SQL Server raises at compile for a date, a time or a uniqueidentifier where a float function reads a number (206, and 257 for a datetime or a smalldatetime) and for any argument but the first of ROUND that is not a number (8116).
func mathArgClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValFunc || env == nil || env.plans == nil || (!floatFuncs[ve.Func] && ve.Func != "ROUND") {
		return nil
	}
	order := make([]int, 0, len(ve.Args))
	for i := range ve.Args {
		if ve.Func == "ROUND" && i > 0 {
			order = append(order, i)
		}
	}
	for i := range ve.Args {
		if ve.Func != "ROUND" || i == 0 {
			order = append(order, i)
		}
	}
	for _, i := range order {
		a := ve.Args[i]
		t := env.typeOf(a)
		name := ""
		switch t.Kind {
		case types.UUID:
			name = "uniqueidentifier"
		case types.Time:
			name, _ = temporalType(a, env)
		case types.Bool:
			name = "bit"
		case types.String:
			name = "varchar"
			if env.nationalOf(a) {
				name = "nvarchar"
			}
		}
		numeric := t.Kind == types.Bool || t.Kind == types.String
		switch {
		case name == "":
		case ve.Func == "ROUND" && i > 0:
			return &sqlError{8116, "Argument data type " + name + " is invalid for argument " + strconv.Itoa(i+1) + " of round function."}
		case numeric:
		case name == "datetime" || name == "smalldatetime":
			if table, col, ok := columnTable(a, name, env); ok {
				return &sqlError{260, "Disallowed implicit conversion from data type " + name + " to data type float, table '" + table + "', column '" + col + "'. Use the CONVERT function to run this query."}
			}
			return &sqlError{257, "Implicit conversion from data type " + name + " to float is not allowed. Use the CONVERT function to run this query."}
		default:
			return &sqlError{206, "Operand type clash: " + name + " is incompatible with float"}
		}
	}
	return nil
}

// isMaxValue says an expression is a varchar(max), an nvarchar(max) or a varbinary(max), whose length functions answer a bigint; a varchar(n) is no max up to 8000.
func isMaxValue(arg *tds.ValueExpr, t types.Type) bool {
	switch t.Kind {
	case types.Bytes:
		return t.MaxLen < 0
	case types.String:
		return t.MaxLen <= 0 || t.MaxLen > 8000 || (arg.Kind == tds.ValCast && (arg.Cast == "VARCHAR" || arg.Cast == "NVARCHAR") && arg.CastLen == 0)
	}
	return false
}
