// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// guidArgRules are the arguments (from 1) of a function that refuse a uniqueidentifier, read from SQL Server 2022: "8116" is an argument the function takes no uniqueidentifier for, any other value is the type the argument is read as and so the second type of error 206.
var guidArgRules = map[string]map[int]string{
	"TRIM": {1: "8116"}, "NCHAR": {1: "int"}, "CHAR": {1: "int"}, "SPACE": {1: "int"}, "RAND": {1: "int"}, "CHOOSE": {1: "int"},
	"STR":  {1: "float", 2: "8116", 3: "8116"},
	"LEFT": {2: "int"}, "RIGHT": {2: "int"}, "REPLICATE": {2: "int"},
	"SUBSTRING": {1: "8116", 2: "8116", 3: "8116"}, "STUFF": {2: "8116", 3: "8116"}, "CHARINDEX": {1: "8116", 3: "8116"},
	"PATINDEX": {2: "8116"}, "TRANSLATE": {2: "8116", 3: "8116"},
	"YEAR": {1: "datetime"}, "MONTH": {1: "datetime"}, "DAY": {1: "datetime"}, "DATEPART": {2: "datetime"}, "DATENAME": {2: "datetime"},
	"DATEADD": {2: "8116", 3: "datetime"}, "DATEDIFF": {2: "datetime", 3: "datetime"}, "DATEDIFF_BIG": {2: "datetime", 3: "datetime"},
	"DATETRUNC": {2: "8116"}, "EOMONTH": {1: "8116", 2: "int"},
	"DATEFROMPARTS":           {1: "int", 2: "int", 3: "int"},
	"TIMEFROMPARTS":           {1: "int", 2: "int", 3: "int", 4: "int", 5: "int"},
	"DATETIMEFROMPARTS":       {1: "int", 2: "int", 3: "int", 4: "int", 5: "int", 6: "int", 7: "int"},
	"DATETIME2FROMPARTS":      {1: "int", 2: "int", 3: "int", 4: "int", 5: "int", 6: "int", 7: "int", 8: "int"},
	"DATETIMEOFFSETFROMPARTS": {1: "int", 2: "int", 3: "int", 4: "int", 5: "int", 6: "int", 7: "int", 8: "int", 9: "int", 10: "int"},
	"SMALLDATETIMEFROMPARTS":  {1: "int", 2: "int", 3: "int", 4: "int", 5: "int"},
	"SWITCHOFFSET":            {1: "datetimeoffset", 2: "smallint"}, "TODATETIMEOFFSET": {1: "datetime2", 2: "smallint"},
	"COMPRESS": {1: "8116"}, "DECOMPRESS": {1: "8116"}, "HASHBYTES": {1: "8116", 2: "8116"}, "STRING_ESCAPE": {1: "8116", 2: "8116"}, "ISJSON": {1: "8116"},
}

// guidFuncClash is the error SQL Server raises at compile for a uniqueidentifier where a function takes none: every argument it refuses outright (8116, naming the argument and the function) comes before one it would have to convert (206), each in the order of the arguments.
func guidFuncClash(ve *tds.ValueExpr, env *Env) error {
	rules, ok := guidArgRules[ve.Func]
	if ve.Kind != tds.ValFunc || !ok || env == nil || env.plans == nil {
		return nil
	}
	var conversion error
	for i, a := range ve.Args {
		rule, ok := rules[i+1]
		if !ok || env.typeOf(a).Kind != types.UUID {
			continue
		}
		if rule == "8116" {
			return &sqlError{8116, "Argument data type uniqueidentifier is invalid for argument " + strconv.Itoa(i+1) + " of " + guidFuncName(ve.Func) + " function."}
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
