// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A float or a real beside a number under + - * / stops where SQL Server stops it (8134 for a zero divisor, 8115 for a result past the type), and a float or a real on either side of % is an error SQL Server finds from the operand types.

func floatOverflow(name string) error {
	return &sqlError{8115, "Arithmetic overflow error converting expression to data type " + name + "."}
}

func isFloatFunc(name string) bool {
	switch name {
	case "SQRT", "EXP", "LOG", "LOG10", "SIN", "COS", "TAN", "ASIN", "ACOS", "ATAN", "ATN2", "COT", "PI", "RAND", "SQUARE":
		return true
	}
	return false
}

// floatOperandName is "float" or "real" for an operand the expression itself declares to be one (a float literal, a cast, a float column, a float function, an arithmetic that has one), and "" for anything else.
func floatOperandName(ve *tds.ValueExpr, env *Env) string {
	if ve == nil {
		return ""
	}
	switch ve.Kind {
	case tds.ValLit:
		if ve.LitType != nil {
			if ve.LitType.Kind == types.Float64 {
				switch strings.ToLower(ve.LitType.Name) {
				case "", "float":
					return "float"
				case "real":
					return "real"
				}
			}
			return ""
		}
		if _, isFloat := ve.Lit.(float64); isFloat && ve.Dec == nil {
			return "float"
		}
	case tds.ValCast:
		switch strings.ToUpper(ve.Cast) {
		case "FLOAT":
			return "float"
		case "REAL":
			return "real"
		}
	case tds.ValCol:
		if env != nil && env.colType != nil {
			if t, ok := env.colType(ve.Col); ok && t.Kind == types.Float64 {
				switch strings.ToLower(t.Name) {
				case "", "float", "double":
					return "float"
				case "real":
					return "real"
				}
			}
		}
	case tds.ValFunc:
		switch {
		case isFloatFunc(ve.Func):
			return "float"
		case (ve.Func == "ROUND" || ve.Func == "FLOOR" || ve.Func == "CEILING" || ve.Func == "ABS" || ve.Func == "SIGN" || ve.Func == "POWER" || ve.Func == "DEGREES" || ve.Func == "RADIANS") && len(ve.Args) > 0:
			return floatOperandName(ve.Args[0], env)
		}
	case tds.ValBinary:
		switch ve.Op {
		case "+", "-", "*", "/":
			l, r := floatOperandName(ve.Left, env), floatOperandName(ve.Right, env)
			switch {
			case l == "float" || r == "float":
				return "float"
			case l == "real" || r == "real":
				return "real"
			}
		}
	}
	return ""
}

// moduloOperandName is the SQL type of the operand that is not a float, as error 402 names it; false where the engine cannot say.
func moduloOperandName(ve *tds.ValueExpr, env *Env) (string, bool) {
	if isNullLiteral(ve) {
		return "NULL", true
	}
	if name, ok := plainOperandName(ve, env); ok {
		return name, true
	}
	if isNumberType(exprType(ve, env.srcCols, env.srcIdx).Kind) {
		return numberTypeName(ve, nil, env), true
	}
	return "", false
}

// moduloClash is the error of a % with a float or a real operand: 8117 for two of them, 402 naming both types for one of them beside any other type.
func moduloClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValBinary || ve.Op != "%" || env == nil || env.plans == nil || ve.Left == nil || ve.Right == nil {
		return nil
	}
	ln, rn := floatOperandName(ve.Left, env), floatOperandName(ve.Right, env)
	switch {
	case ln != "" && rn != "":
		return &sqlError{8117, "Operand data type " + ln + " is invalid for modulo operator."}
	case ln != "":
		if other, ok := moduloOperandName(ve.Right, env); ok {
			return &sqlError{402, "The data types " + ln + " and " + other + " are incompatible in the modulo operator."}
		}
	case rn != "":
		if other, ok := moduloOperandName(ve.Left, env); ok {
			return &sqlError{402, "The data types " + other + " and " + rn + " are incompatible in the modulo operator."}
		}
	}
	return nil
}

// floatArithmetic is a op b for + - * / where one side is a float: ok is false for any other pair.
func floatArithmetic(ve *tds.ValueExpr, l, r any, env *Env) (any, bool, error) {
	_, lf := l.(float64)
	_, rf := r.(float64)
	if !lf && !rf {
		return nil, false, nil
	}
	a, aok := toFloatOk(l)
	b, bok := toFloatOk(r)
	if !aok || !bok {
		return nil, false, nil
	}
	var out float64
	switch ve.Op {
	case "+":
		out = a + b
	case "-":
		out = a - b
	case "*":
		out = a * b
	case "/":
		if b == 0 {
			return nil, true, sqlvalue.ErrDivideByZero
		}
		out = a / b
	default:
		return nil, false, nil
	}
	if math.IsInf(a, 0) || math.IsInf(b, 0) {
		return out, true, nil
	}
	name, ln, rn := "float", floatOperandName(ve.Left, env), floatOperandName(ve.Right, env)
	if ln != "float" && rn != "float" && (ln == "real" || rn == "real") {
		name = "real"
	}
	if math.IsInf(out, 0) || name == "real" && math.Abs(out) > math.MaxFloat32 {
		return nil, true, floatOverflow(name)
	}
	return out, true, nil
}

var errFloatDomain error = &sqlError{3623, "An invalid floating point operation occurred."}

// floatFuncError is the error SQL Server raises for a float function whose finite arguments give no finite result: 8115 for EXP, SQUARE and POWER past a double, 8134 for POWER of zero to a negative power, 3623 for a result that is no number.
func floatFuncError(name string, args []any, out any) error {
	f, ok := out.(float64)
	if !ok || (!math.IsInf(f, 0) && !math.IsNaN(f)) {
		return nil
	}
	for _, a := range args {
		if v, num := toFloatOk(a); num && (math.IsInf(v, 0) || math.IsNaN(v)) {
			return nil
		}
	}
	switch name {
	case "EXP", "SQUARE":
		return floatOverflow("float")
	case "POWER":
		if base, _ := toFloatOk(args[0]); base == 0 {
			return sqlvalue.ErrDivideByZero
		}
		if math.IsInf(f, 0) {
			return floatOverflow("float")
		}
		return errFloatDomain
	case "LOG", "LOG10", "SQRT", "ASIN", "ACOS", "COT":
		return errFloatDomain
	}
	return nil
}
