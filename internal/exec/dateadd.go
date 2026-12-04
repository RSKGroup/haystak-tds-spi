// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// DATEADD takes only the dateparts its date can hold: a date no hour, minute or second, a time none of the date parts, and no type tzoffset or iso_week; the part is checked when the statement is read, the type when a value reaches it.

func isTimePart(part string) bool {
	switch part {
	case "hour", "minute", "second", "millisecond", "microsecond", "nanosecond":
		return true
	}
	return false
}

func dateAddAllows(typ, part string) bool {
	switch {
	case part == "tzoffset" || part == "iso_week":
		return false
	case typ == "date":
		return !isTimePart(part)
	case typ == "time":
		return isTimePart(part)
	}
	return true
}

func isDateAdd(ve *tds.ValueExpr) bool {
	return ve.Kind == tds.ValFunc && ve.Func == "DATEADD" && len(ve.Args) == 3 && ve.Args[0].Kind == tds.ValLit
}

// dateAddClash is error 155 for a datepart SQL Server does not know, spelled as it was written, and error 8116 for a NULL amount.
func dateAddClash(ve *tds.ValueExpr) error {
	if err := datePartUnknown(ve); err != nil {
		return err
	}
	if !isDateAdd(ve) {
		return nil
	}
	spelling, _ := ve.Args[0].Lit.(string)
	if _, ok := sqlvalue.DatePartName(spelling); !ok {
		if ve.Args[0].Cast != "" {
			spelling = ve.Args[0].Cast
		}
		return &sqlError{155, "'" + spelling + "' is not a recognized dateadd option."}
	}
	if isNullLiteral(ve.Args[1]) {
		return &sqlError{8116, "Argument data type NULL is invalid for argument 2 of dateadd function."}
	}
	return nil
}

// datePartUnknown is error 155 for a datepart no date function knows, as the statement spelled it.
func datePartUnknown(ve *tds.ValueExpr) error {
	if ve.Kind != tds.ValFunc || len(ve.Args) == 0 || ve.Args[0].Kind != tds.ValLit || ve.Args[0].Cast == "" {
		return nil
	}
	switch ve.Func {
	case "DATEADD", "DATEDIFF", "DATEDIFF_BIG", "DATEPART", "DATENAME", "DATETRUNC":
	default:
		return nil
	}
	if spelling, _ := ve.Args[0].Lit.(string); spelling != "" {
		if _, ok := sqlvalue.DatePartName(spelling); !ok {
			return &sqlError{155, "'" + ve.Args[0].Cast + "' is not a recognized " + strings.ToLower(ve.Func) + " option."}
		}
	}
	return nil
}

// dateAddType is the SQL type DATEADD reads its date as: the type of a date or a time, a datetime for a text; "" where the engine cannot say.
func dateAddType(date *tds.ValueExpr, env *Env) string {
	if env == nil || env.plans == nil {
		return ""
	}
	if name := timeName(date, env); name != "" {
		return name
	}
	if name, ok := plainOperandName(date, env); ok && name != "bit" && name != "uniqueidentifier" && name != "binary" && name != "varbinary" {
		return "datetime"
	}
	return ""
}

// dateAddPart is error 9810 for a datepart the date a value reaches DATEADD in cannot hold; a NULL date is NULL.
func dateAddPart(ve *tds.ValueExpr, args []any, env *Env) error {
	if !isDateAdd(ve) || len(args) != 3 || args[2] == nil {
		return nil
	}
	spelling, _ := ve.Args[0].Lit.(string)
	part, ok := sqlvalue.DatePartName(spelling)
	if !ok {
		return nil
	}
	if typ := dateAddType(ve.Args[2], env); typ != "" && !dateAddAllows(typ, part) {
		return &sqlError{9810, "The datepart " + part + " is not supported by date function dateadd for data type " + typ + "."}
	}
	return nil
}
