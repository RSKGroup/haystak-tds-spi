// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strconv"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/culture"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// FORMAT takes a number, a date or a time, a text pattern and an optional text culture; any other type is error 8116 at compile, a culture SQL Server does not take is error 9818 when the call runs.

func formatArgError(i int, name string) error {
	return &sqlError{8116, "Argument data type " + name + " is invalid for argument " + strconv.Itoa(i+1) + " of format function."}
}

func isNullConstant(ve *tds.ValueExpr) bool { return isNullLiteral(ve) }

// formatTypeName is the SQL name of an expression FORMAT takes no value of in its first argument, "" for one it does.
func formatTypeName(ve *tds.ValueExpr, env *Env) string {
	if isNullConstant(ve) {
		return "NULL"
	}
	name, ok := plainOperandName(ve, env)
	if !ok {
		return ""
	}
	if ve.Kind == tds.ValCast && ve.CastLen == 0 && (name == "varchar" || name == "nvarchar" || name == "varbinary") {
		name += "(max)"
	}
	return name
}

// formatTextName is the name of an expression that is not a text where FORMAT takes one (its pattern or its culture), "" for a text or what the engine cannot type.
func formatTextName(ve *tds.ValueExpr, env *Env) string {
	if isNullConstant(ve) {
		return "NULL"
	}
	if name := timeName(ve, env); name != "" {
		return name
	}
	if t := env.typeOf(ve); isNumberType(t.Kind) {
		return numberTypeName(ve, nil, env)
	}
	if name, ok := plainOperandName(ve, env); ok && (name == "bit" || name == "uniqueidentifier" || strings.Contains(name, "binary")) {
		return name
	}
	return ""
}

// formatClash is the error SQL Server finds in a FORMAT call from the argument types alone: 189 for a wrong number of arguments, 8116 for a type that is no number or date, or no text where a text goes.
func formatClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValFunc || ve.Func != "FORMAT" || env == nil || env.plans == nil {
		return nil
	}
	if len(ve.Args) < 2 || len(ve.Args) > 3 {
		return &sqlError{189, "The format function requires 2 to 3 arguments."}
	}
	if name := formatTypeName(ve.Args[0], env); name != "" {
		return formatArgError(0, name)
	}
	if name := formatTextName(ve.Args[1], env); name != "" {
		return formatArgError(1, name)
	}
	if len(ve.Args) == 3 && !isNullConstant(ve.Args[2]) {
		if name := formatTextName(ve.Args[2], env); name != "" {
			return formatArgError(2, name)
		}
	}
	return nil
}

// formatArgument is the first argument of FORMAT with the type the value alone does not tell: the width of a whole number, a time, a datetimeoffset.
func formatArgument(ve *tds.ValueExpr, v any, env *Env) any {
	t := env.typeOf(ve)
	switch x := v.(type) {
	case int64:
		bits := map[types.Kind]int{types.Int8: 8, types.Int16: 16, types.Int32: 32, types.Int64: 64}[t.Kind]
		return functions.Whole{V: x, Bits: bits}
	case float64:
		if isRealType(t) {
			return float32(x)
		}
	case time.Time:
		name, _ := temporalType(ve, env)
		switch name {
		case "time":
			return functions.TimeOfDay{T: x}
		case "datetimeoffset":
			return functions.Moment{T: x, Zone: true}
		}
		return functions.Moment{T: x}
	}
	return v
}

// formatCall is FORMAT with its types: a text where a number or a date goes is error 8116, a culture SQL Server refuses is error 9818 even when the value is NULL.
func formatCall(ve *tds.ValueExpr, args []any, env *Env) (any, error) {
	for i, a := range args {
		if _, ok := a.([]byte); ok && i < len(ve.Args) {
			return nil, formatArgError(i, binaryTypeName(env.typeOf(ve.Args[i])))
		}
	}
	c := culture.Default()
	if len(args) > 2 {
		if args[2] == nil {
			return nil, &sqlError{9818, "The culture parameter 'NULL' provided in the function call is not supported."}
		}
		name := toStr(args[2])
		var ok bool
		if c, ok = culture.Lookup(name); !ok {
			return nil, &sqlError{9818, "The culture parameter '" + name + "' provided in the function call is not supported."}
		}
	}
	if len(args) < 2 || args[0] == nil {
		return nil, nil
	}
	_, text := args[0].(string)
	if _, bit := args[0].(bool); bit || text {
		name, ok := plainOperandName(ve.Args[0], env)
		switch t := env.typeOf(ve.Args[0]); {
		case t.Kind == types.UUID, ve.Args[0].Kind == tds.ValFunc && (ve.Args[0].Func == "NEWID" || ve.Args[0].Func == "NEWSEQUENTIALID"):
			name = "uniqueidentifier"
		case bit:
			name = "bit"
		case !ok:
			name = "varchar"
		}
		return nil, formatArgError(0, name)
	}
	f := ""
	if args[1] != nil {
		f = toStr(args[1])
	}
	out := functions.FormatValue(formatArgument(ve.Args[0], args[0], env), f, c)
	if out == nil {
		return nil, nil
	}
	return out, nil
}
