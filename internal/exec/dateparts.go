// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// DATEADD, DATEPART, DATENAME and DATETRUNC take only the dateparts their date can hold, each function its own set; the part is checked when the statement is read, the type when a value reaches the call.

func isTimePart(part string) bool {
	switch part {
	case "hour", "minute", "second", "millisecond", "microsecond", "nanosecond":
		return true
	}
	return false
}

// fractionFits is whether a type that keeps scale digits of a second can be cut at a millisecond (3 digits) or a microsecond (6).
func fractionFits(part string, scale int) bool {
	return (part != "millisecond" || scale >= 3) && (part != "microsecond" || scale >= 6)
}

// datePartAllows is whether a date of type typ and fraction scale holds the part for the function fn (lower case).
func datePartAllows(fn, typ, part string, scale int) bool {
	switch fn {
	case "dateadd":
		switch {
		case part == "tzoffset" || part == "iso_week":
			return false
		case typ == "date":
			return !isTimePart(part)
		case typ == "time":
			return isTimePart(part)
		case typ == "datetime" || typ == "smalldatetime":
			return part != "microsecond" && part != "nanosecond"
		}
	case "datepart", "datename":
		switch typ {
		case "date":
			return !isTimePart(part) && part != "tzoffset"
		case "time":
			return isTimePart(part)
		case "datetime", "smalldatetime":
			return part != "tzoffset"
		}
	case "datetrunc":
		if part == "weekday" || part == "tzoffset" {
			return false
		}
		switch typ {
		case "date":
			return !isTimePart(part)
		case "time":
			return isTimePart(part) && part != "nanosecond" && fractionFits(part, scale)
		case "datetime":
			return part != "microsecond" && part != "nanosecond"
		case "smalldatetime":
			return part != "millisecond" && part != "microsecond" && part != "nanosecond"
		}
		return part != "nanosecond" && fractionFits(part, scale)
	}
	return true
}

// datePartCall is the function's name as SQL Server's messages spell it and the position of its date, for a call of a function that names a datepart first; ok is false for any other expression.
func datePartCall(ve *tds.ValueExpr) (fn string, dateAt int, ok bool) {
	if ve.Kind != tds.ValFunc || len(ve.Args) == 0 || ve.Args[0].Kind != tds.ValLit {
		return "", 0, false
	}
	switch {
	case ve.Func == "DATEADD" && len(ve.Args) == 3:
		return "dateadd", 2, true
	case (ve.Func == "DATEPART" || ve.Func == "DATENAME" || ve.Func == "DATETRUNC") && len(ve.Args) == 2:
		return strings.ToLower(ve.Func), 1, true
	}
	return "", 0, false
}

// dateAddClash is error 155 for a datepart SQL Server does not know, spelled as it was written, and error 8116 for a NULL amount of DATEADD.
func dateAddClash(ve *tds.ValueExpr) error {
	if err := datePartUnknown(ve); err != nil {
		return err
	}
	fn, _, ok := datePartCall(ve)
	if !ok {
		return nil
	}
	spelling, _ := ve.Args[0].Lit.(string)
	if _, ok := sqlvalue.DatePartName(spelling); !ok {
		if ve.Args[0].Cast != "" {
			spelling = ve.Args[0].Cast
		}
		return &sqlError{155, "'" + spelling + "' is not a recognized " + fn + " option."}
	}
	if fn == "dateadd" && isNullLiteral(ve.Args[1]) {
		return &sqlError{8116, "Argument data type NULL is invalid for argument 2 of dateadd function."}
	}
	return nil
}

// datePartUnknown is error 155 for a datepart no date function knows, as the statement spelled it; it reads DATEDIFF and DATEDIFF_BIG too, which datePartCall does not.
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

// datePartType is the SQL type a date function reads its date as: the type of a date or a time, a datetime for a number or a text (a datetime2 for the text of DATEPART, DATENAME and DATETRUNC); "" where the engine cannot say.
func datePartType(fn string, date *tds.ValueExpr, env *Env) string {
	if env == nil || env.plans == nil {
		return ""
	}
	if name := timeName(date, env); name != "" {
		return name
	}
	if name, ok := plainOperandName(date, env); ok && name != "uniqueidentifier" && name != "binary" && name != "varbinary" {
		if fn != "dateadd" && (name == "varchar" || name == "nvarchar" || name == "char" || name == "nchar") {
			return "datetime2"
		}
		return "datetime"
	}
	switch exprType(date, env.srcCols, env.srcIdx).Kind {
	case types.Int8, types.Int16, types.Int32, types.Int64, types.Float64, types.Decimal:
		if fn != "datetrunc" {
			return "datetime"
		}
	}
	return ""
}

// datePartScale is the digits of a second the date of a date function keeps: a text is a datetime2(7).
func datePartScale(date *tds.ValueExpr, env *Env) int {
	if timeName(date, env) == "" {
		return 7
	}
	_, scale := temporalType(date, env)
	return scale
}

// datePartShown is the type error 9810 names: DATEPART and DATENAME name the type of a column as it is, and a constant of a smalldatetime or of a number as a datetime.
func datePartShown(fn, typ string, date *tds.ValueExpr, env *Env) string {
	if fn != "datepart" && fn != "datename" {
		return typ
	}
	if !readsColumn(date) {
		if typ == "smalldatetime" {
			return "datetime"
		}
		return typ
	}
	if t := exprType(date, env.srcCols, env.srcIdx); numberKind(t) {
		return armNumberName(t, date)
	}
	return typ
}

// moneyAmount is a money or a smallmoney amount of DATEADD as the whole number SQL Server reads it as: rounded half away from zero, and error 237 past an int.
func moneyAmount(ve *tds.ValueExpr, v any, env *Env) (any, error) {
	d, isDecimal := v.(sqlvalue.Decimal)
	if !isDecimal || env == nil {
		return v, nil
	}
	name := moneyName(exprType(ve, env.srcCols, env.srcIdx))
	if name == "" {
		return v, nil
	}
	return moneyToWhole(d, name, "int")
}

// datePartError is error 232 or 8115 for an amount past an int (a NULL date does not spare it) and error 9810 for a datepart the date a value reaches a date function in cannot hold; a NULL date is NULL.
func datePartError(ve *tds.ValueExpr, args []any, env *Env) error {
	fn, at, ok := datePartCall(ve)
	if !ok || len(args) != len(ve.Args) {
		return nil
	}
	if fn == "dateadd" {
		if err := intOverflow(args[1]); err != nil {
			return err
		}
	}
	if args[at] == nil {
		return nil
	}
	spelling, _ := ve.Args[0].Lit.(string)
	part, ok := sqlvalue.DatePartName(spelling)
	if !ok {
		return nil
	}
	typ := datePartType(fn, ve.Args[at], env)
	if typ == "" || datePartAllows(fn, typ, part, datePartScale(ve.Args[at], env)) {
		return nil
	}
	return &sqlError{9810, "The datepart " + part + " is not supported by date function " + fn + " for data type " + datePartShown(fn, typ, ve.Args[at], env) + "."}
}

// intOverflow is the error of a number no int holds: a float is error 232 with its digits, any other number error 8115.
func intOverflow(v any) error {
	switch x := v.(type) {
	case int64:
		if x > math.MaxInt32 || x < math.MinInt32 {
			return overflowTo("int")
		}
	case float64:
		if x >= 2147483648 || x <= -2147483649 {
			return &sqlError{232, "Arithmetic overflow error for type int, value = " + floatText(x) + "."}
		}
	case sqlvalue.Decimal:
		if n, whole := dateAddAmount(x); !whole || n > math.MaxInt32 || n < math.MinInt32 {
			return overflowTo("int")
		}
	}
	return nil
}

// dateAddOverflow is error 517 for a result outside the type; state 1 is a datetime and a smalldatetime whose calendar left years 1 to 9999, 2 a smalldatetime whose minute left the type, 3 any other type.
func dateAddOverflow(typ string, state uint8) error {
	return withState(&sqlError{517, "Adding a value to a '" + typ + "' column caused an overflow."}, state)
}

// addFraction is t plus n milliseconds, microseconds or nanoseconds: the amount is counted in the 100 ns a datetime2 holds (a nanosecond count rounded half away from zero) and the sum is rounded half up to the scale of its type.
func addFraction(t time.Time, part string, n int64, scale int) (time.Time, bool) {
	var hundreds int64
	switch part {
	case "millisecond":
		hundreds = n * 10000
	case "microsecond":
		hundreds = n * 10
	case "nanosecond":
		hundreds = (n + 50*min(max(n, -1), 1)) / 100
	default:
		return t, false
	}
	quantum := int64(math.Pow10(7 - scale))
	rounded := hundreds + quantum/2
	rounded -= ((rounded % quantum) + quantum) % quantum
	return t.Add(time.Duration(rounded * 100)), true
}

// dateAddText reads a text date of DATEADD as SQL Server does, as a datetime: error 241 or 242 for a text none holds, and the 1/300 s ticks of its type.
func dateAddText(ve *tds.ValueExpr, args []any, env *Env) error {
	text, isText := args[2].(string)
	if !isText {
		return nil
	}
	out, err := castDate(&tds.ValueExpr{Kind: tds.ValCast, Cast: "DATETIME", Left: ve.Args[2]}, text, 0, env)
	args[2] = out
	return err
}

// dateTextArgs reads each text date of YEAR, MONTH, DAY, DATEPART, DATENAME, DATEDIFF, DATEDIFF_BIG, EOMONTH and DATETRUNC as SQL Server does, as a datetime2: error 241 for a text no date reads. The value is left as it is.
func dateTextArgs(ve *tds.ValueExpr, args []any, env *Env) error {
	var at []int
	switch ve.Func {
	case "YEAR", "MONTH", "DAY", "EOMONTH":
		at = []int{0}
	case "DATEPART", "DATENAME", "DATETRUNC":
		at = []int{1}
	case "DATEDIFF", "DATEDIFF_BIG":
		at = []int{1, 2}
	}
	for _, i := range at {
		if i >= len(args) {
			continue
		}
		text, isText := args[i].(string)
		if !isText {
			continue
		}
		if _, err := castDate(&tds.ValueExpr{Kind: tds.ValCast, Cast: "DATETIME2", Left: ve.Args[i]}, text, 0, env); err != nil {
			return err
		}
	}
	return nil
}

// dateAddResult gives the result of DATEADD the range and the rounding of its type: a datetime is kept in 1/300 s ticks and a smalldatetime in minutes, a datetime2 and a datetimeoffset in their own scale, and a result outside the type is error 517.
func dateAddResult(ve *tds.ValueExpr, args []any, out any, env *Env) (any, error) {
	fn, at, ok := datePartCall(ve)
	if !ok || fn != "dateadd" || len(args) != 3 || args[1] == nil || args[2] == nil {
		return out, nil
	}
	date, isTime := args[2].(time.Time)
	typ := exprType(ve.Args[at], env.srcCols, env.srcIdx)
	name, _ := temporalType(ve.Args[at], env)
	if typ.Kind == types.String {
		typ, name = types.Type{Kind: types.Time}, "datetime"
	}
	if !isTime || typ.Kind != types.Time {
		return out, nil
	}
	spelling, _ := ve.Args[0].Lit.(string)
	part, _ := sqlvalue.DatePartName(spelling)
	result, isResult := out.(time.Time)
	n, whole := dateAddAmount(args[1])
	switch name {
	case "datetime", "smalldatetime":
		small := name == "smalldatetime"
		ticks, exact := tickSum(date, part, n)
		if !whole || !exact {
			if !isResult {
				if whole {
					return nil, dateAddOverflow(name, 1)
				}
				return out, nil
			}
			ticks = datetimeTicks(result)
		}
		res, err := ticksTime(ticks, small)
		switch {
		case err != nil && small && !result.Before(datetimeMin):
			return nil, dateAddOverflow(name, 2)
		case err != nil:
			return nil, dateAddOverflow(name, 1)
		}
		return res, nil
	case "date":
		if !isResult && whole {
			return nil, dateAddOverflow(name, 3)
		}
	case "time":
		if whole && n == math.MinInt32 && (part == "microsecond" || part == "nanosecond") {
			return nil, dateAddOverflow(name, 3)
		}
		if res, ok := addToTime(date, part, n, timeScale(typ)); whole && ok {
			return res, nil
		}
	case "datetime2", "datetimeoffset":
		if whole && n == math.MinInt32 {
			return nil, dateAddOverflow(name, 3)
		}
		if res, ok := addFraction(date, part, n, timeScale(typ)); whole && ok {
			if res.Year() < 1 || res.Year() > 9999 {
				return nil, dateAddOverflow(name, 3)
			}
			return res, nil
		}
		if !isResult && whole {
			return nil, dateAddOverflow(name, 3)
		}
	}
	return out, nil
}

// tickSum is a datetime plus n hours, minutes, seconds or milliseconds counted in 1/300 s ticks, the amount rounded half away from zero to a tick as SQL Server rounds it; ok is false for any other part.
func tickSum(date time.Time, part string, n int64) (int64, bool) {
	perTenth := map[string]int64{"millisecond": 3, "second": 3000, "minute": 180000, "hour": 10800000}[part]
	if perTenth == 0 {
		return 0, false
	}
	tenths := n * perTenth
	return datetimeTicks(date) + (tenths+5*min(max(tenths, -1), 1))/10, true
}

// addToTime is a time plus n of a part, which only moves the clock: the amount is cut to the day first, so an amount of any size is the same as its remainder.
func addToTime(t time.Time, part string, n int64, scale int) (time.Time, bool) {
	perDay := map[string]int64{"hour": 24, "minute": 1440, "second": 86400, "millisecond": 86400000, "microsecond": 86400000000, "nanosecond": 86400000000000}[part]
	unit := map[string]time.Duration{"hour": time.Hour, "minute": time.Minute, "second": time.Second}[part]
	switch {
	case perDay == 0:
		return t, false
	case unit != 0:
		return t.Add(time.Duration(n%perDay) * unit), true
	}
	return addFraction(t, part, n%perDay, scale)
}

// dateAddAmount is the whole number of units DATEADD adds: a whole number as it is, a float or a decimal cut toward zero.
func dateAddAmount(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case float64:
		return int64(x), true
	case sqlvalue.Decimal:
		if q := new(big.Int).Quo(x.Unscaled(), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(x.Scale())), nil)); q.IsInt64() {
			return q.Int64(), true
		}
	}
	return 0, false
}
