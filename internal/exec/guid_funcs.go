// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// guidArgRules are the arguments (from 1) of a function that read a uniqueidentifier as a type it has no conversion to, read from SQL Server 2022: the value is the type the argument is read as and so the second type of error 206; the arguments that take no uniqueidentifier at all are error 8116 in argRefused.
var guidArgRules = map[string]map[int]string{
	"NCHAR": {1: "int"}, "CHAR": {1: "int"}, "SPACE": {1: "int"}, "RAND": {1: "int"}, "CHOOSE": {1: "int"},
	"STR":  {1: "float"},
	"LEFT": {2: "int"}, "RIGHT": {2: "int"}, "REPLICATE": {2: "int"},
	"YEAR": {1: "datetime"}, "MONTH": {1: "datetime"}, "DAY": {1: "datetime"}, "DATEPART": {2: "datetime"}, "DATENAME": {2: "datetime"},
	"DATEADD": {3: "datetime"}, "DATEDIFF": {2: "datetime", 3: "datetime"}, "DATEDIFF_BIG": {2: "datetime", 3: "datetime"},
	"EOMONTH":                 {2: "int"},
	"DATEFROMPARTS":           {1: "int", 2: "int", 3: "int"},
	"TIMEFROMPARTS":           {1: "int", 2: "int", 3: "int", 4: "int", 5: "int"},
	"DATETIMEFROMPARTS":       {1: "int", 2: "int", 3: "int", 4: "int", 5: "int", 6: "int", 7: "int"},
	"DATETIME2FROMPARTS":      {1: "int", 2: "int", 3: "int", 4: "int", 5: "int", 6: "int", 7: "int", 8: "int"},
	"DATETIMEOFFSETFROMPARTS": {1: "int", 2: "int", 3: "int", 4: "int", 5: "int", 6: "int", 7: "int", 8: "int", 9: "int", 10: "int"},
	"SMALLDATETIMEFROMPARTS":  {1: "int", 2: "int", 3: "int", 4: "int", 5: "int"},
	"SWITCHOFFSET":            {1: "datetimeoffset", 2: "smallint"}, "TODATETIMEOFFSET": {1: "datetime2", 2: "smallint"},
}

// guidFuncClash is the error SQL Server raises at compile for a uniqueidentifier where a function takes none, and for the other types a function refuses (argRefusal): every argument it refuses outright (8116, naming the argument and the function) comes before one it would have to convert (206), each in the order of the arguments.
func guidFuncClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValFunc || env == nil || env.plans == nil {
		return nil
	}
	if err := argRefusal(ve, env); err != nil {
		return err
	}
	rules := guidArgRules[ve.Func]
	var conversion error
	for i, a := range ve.Args {
		rule, ok := rules[i+1]
		if !ok || env.typeOf(a).Kind != types.UUID {
			continue
		}
		if conversion == nil {
			conversion = &sqlError{206, "Operand type clash: uniqueidentifier is incompatible with " + rule}
		}
	}
	return conversion
}

// guidFuncName is the name SQL Server gives a function in error 8116: lower case, and a capital for the three that it writes so.
func guidFuncName(fn string) string {
	switch fn {
	case "TRIM", "COMPRESS", "DECOMPRESS":
		return fn[:1] + strings.ToLower(fn[1:])
	}
	return strings.ToLower(fn)
}
