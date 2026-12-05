// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const (
	numbersRefused = "int dec flt mny"
	datesRefused   = "dat tim"
	beyondText     = "flt mny bit dat tim txt bin uid"
	noTextArg      = numbersRefused + " bit " + datesRefused + " uid"
)

// argRefused are the arguments (from 1) of a function that SQL Server refuses at compile for a type with error 8116, read from SQL Server 2022: the groups of types refused are int (tinyint to bigint), dec (decimal, numeric), flt (float, real), mny (money, smallmoney), bit, dat (the dates but time), tim (time), txt (varchar, nvarchar, char, nchar), bin (varbinary, binary) and uid (uniqueidentifier).
var argRefused = map[string]map[int]string{
	"SUBSTRING":     {1: noTextArg, 2: beyondText, 3: beyondText},
	"TRIM":          {1: noTextArg},
	"STUFF":         {2: beyondText, 3: beyondText},
	"CHARINDEX":     {1: noTextArg, 3: beyondText},
	"PATINDEX":      {2: noTextArg + " bin"},
	"TRANSLATE":     {2: noTextArg + " bin", 3: noTextArg + " bin"},
	"STRING_ESCAPE": {1: noTextArg + " bin", 2: noTextArg + " bin"},
	"COMPRESS":      {1: noTextArg},
	"DECOMPRESS":    {1: noTextArg + " txt"},
	"HASHBYTES":     {1: noTextArg + " bin", 2: noTextArg},
	"ISJSON":        {1: noTextArg + " bin"},
	"STR":           {2: "dec flt mny bit dat tim txt bin uid", 3: "dec flt mny bit dat tim txt bin uid"},
	"DATEADD":       {2: "bit dat tim txt bin uid"},
	"DATETRUNC":     {2: numbersRefused + " bit bin uid"},
	"EOMONTH":       {1: numbersRefused + " bit tim bin uid"},
	"ISNUMERIC":     {1: "=date =time =datetime2 =datetimeoffset"},
}

// argRefusedNull are the arguments an untyped NULL is refused for, which is error 8116 naming NULL.
var argRefusedNull = map[string][]int{
	"SUBSTRING": {1}, "PATINDEX": {2}, "STRING_ESCAPE": {2}, "HASHBYTES": {1, 2},
}

var typeGroup = map[string]string{
	"tinyint": "int", "smallint": "int", "int": "int", "bigint": "int", "decimal": "dec", "numeric": "dec", "float": "flt", "real": "flt",
	"money": "mny", "smallmoney": "mny", "bit": "bit", "date": "dat", "datetime": "dat", "datetime2": "dat", "smalldatetime": "dat",
	"datetimeoffset": "dat", "time": "tim", "varchar": "txt", "nvarchar": "txt", "char": "txt", "nchar": "txt", "varbinary": "bin",
	"binary": "bin", "uniqueidentifier": "uid",
}

// declaredArgName is the SQL type of an argument that the expression itself declares (a literal, a cast, a stored column or a text function); "" for any other, so an argument whose type the engine only infers is read as it was before.
func declaredArgName(a *tds.ValueExpr, env *Env) string {
	if env.typeOf(a).Kind == types.UUID {
		return "uniqueidentifier"
	}
	switch a.Kind {
	case tds.ValLit, tds.ValCast, tds.ValCol, tds.ValFunc:
	default:
		return ""
	}
	if name, ok := plainOperandName(a, env); ok {
		return sizedName(a, name, env)
	}
	if a.Kind == tds.ValFunc {
		return ""
	}
	return guidSourceName(a, env)
}

// sizedName is the name of a text or binary that declares no length: SQL Server names a MAX one with its length.
func sizedName(a *tds.ValueExpr, name string, env *Env) string {
	switch name {
	case "varchar", "nvarchar", "varbinary":
	default:
		return name
	}
	switch a.Kind {
	case tds.ValCast:
		if a.CastLen == 0 && !a.Parse {
			return name + "(max)"
		}
	case tds.ValCol:
		if t := exprType(a, env.srcCols, env.srcIdx); t.Name != "" && t.MaxLen <= 0 {
			return name + "(max)"
		}
	}
	return name
}

// argRefusal is the error 8116 of the first argument of a function SQL Server refuses a type for, ahead of any argument it would only convert.
func argRefusal(ve *tds.ValueExpr, env *Env) error {
	if ve.Func == "CHECKSUM" || ve.Func == "BINARY_CHECKSUM" {
		return checksumNullArgs(ve)
	}
	rules := argRefused[ve.Func]
	nulls := argRefusedNull[ve.Func]
	if rules == nil && nulls == nil {
		return nil
	}
	for i, a := range ve.Args {
		name := ""
		switch {
		case isNullLiteral(a):
			for _, n := range nulls {
				if n == i+1 {
					name = "NULL"
				}
			}
		case rules[i+1] != "":
			name = declaredArgName(a, env)
			kind := strings.TrimSuffix(name, "(max)")
			if !strings.Contains(" "+rules[i+1]+" ", " "+typeGroup[kind]+" ") && !strings.Contains(" "+rules[i+1]+" ", " ="+kind+" ") || kind == "" {
				name = ""
			}
		}
		if name != "" {
			return &sqlError{8116, "Argument data type " + name + " is invalid for argument " + strconv.Itoa(i+1) + " of " + guidFuncName(ve.Func) + " function."}
		}
	}
	return nil
}
