// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// fromParts is each FROMPARTS function with the number of its arguments, the type it builds and the place of its scale (the last argument; -1 where the type has none).
var fromParts = map[string]struct {
	args  int
	typ   string
	scale int
}{
	"DATEFROMPARTS":           {3, "date", -1},
	"DATETIMEFROMPARTS":       {7, "datetime", -1},
	"SMALLDATETIMEFROMPARTS":  {5, "smalldatetime", -1},
	"TIMEFROMPARTS":           {5, "time", 4},
	"DATETIME2FROMPARTS":      {8, "datetime2", 7},
	"DATETIMEOFFSETFROMPARTS": {10, "datetimeoffset", 9},
}

// intConstant is the value of a scale argument SQL Server accepts: an int that reads no column and no variable.
func intConstant(ve *tds.ValueExpr, env *Env) (int64, bool) {
	if readsColumn(ve) || hasBoundValue(ve) || exprType(ve, env.srcCols, env.srcIdx).Kind != types.Int32 {
		return 0, false
	}
	v, err := evalValue(nil, nil, ve, env)
	n, ok := v.(int64)
	return n, err == nil && ok
}

func hasBoundValue(ve *tds.ValueExpr) bool {
	if ve == nil {
		return false
	}
	if ve.Kind == tds.ValLit && ve.Bound {
		return true
	}
	for _, c := range append([]*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else}, ve.Args...) {
		if hasBoundValue(c) {
			return true
		}
	}
	return false
}

// fromPartsClash is the compile-time error of a call of a FROMPARTS function: error 174 for the wrong number of arguments, 10760 for a scale that is not an integer constant and 1002 for one outside 0 to 7 (SQL Server names line 1 for a literal and line 0 for an expression).
func fromPartsClash(ve *tds.ValueExpr, env *Env) error {
	f, ok := fromParts[ve.Func]
	if ve.Kind != tds.ValFunc || !ok {
		return nil
	}
	if len(ve.Args) != f.args {
		return &sqlError{174, "The " + strings.ToLower(ve.Func) + " function requires " + strconv.Itoa(f.args) + " argument(s)."}
	}
	if err := guidFuncClash(ve, env); err != nil {
		return err
	}
	if f.scale < 0 {
		return nil
	}
	arg := ve.Args[f.scale]
	n, ok := intConstant(arg, env)
	if !ok {
		return &sqlError{10760, "Scale argument is not valid. Valid expressions for data type " + f.typ + " scale argument are integer constants and integer constant expressions."}
	}
	if n < 0 || n > 7 {
		line := "0"
		if arg.Kind == tds.ValLit {
			line = "1"
		}
		return &sqlError{1002, "Line " + line + ": Specified scale " + strconv.FormatInt(n, 10) + " is invalid."}
	}
	return nil
}

// fromPartsArgError is the error of an argument of a FROMPARTS function that no int holds; nil for any other call.
func fromPartsArgError(ve *tds.ValueExpr, args []any) error {
	if _, ok := fromParts[ve.Func]; !ok {
		return nil
	}
	for _, a := range args {
		if err := intOverflow(a); err != nil {
			return err
		}
	}
	return nil
}

// fromPartsType is the type a FROMPARTS function builds, with the scale it names.
func fromPartsType(ve *tds.ValueExpr, env *Env) (name string, scale int, ok bool) {
	f, found := fromParts[ve.Func]
	if !found || len(ve.Args) != f.args {
		return "", 0, false
	}
	scale = 3
	switch f.typ {
	case "date", "smalldatetime":
		scale = 0
	case "time", "datetime2", "datetimeoffset":
		n, isConst := int64(0), false
		if arg := ve.Args[f.scale]; env != nil {
			n, isConst = intConstant(arg, env)
		} else if lit, isLit := arg.Lit.(int64); isLit && arg.Kind == tds.ValLit {
			n, isConst = lit, true
		}
		if !isConst || n < 0 || n > 7 {
			n = 7
		}
		scale = int(n)
	}
	return f.typ, scale, true
}
