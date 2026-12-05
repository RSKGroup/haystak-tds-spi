// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func init() {
	datetimeCases = append(datetimeCases, fromPartsSurfaceCases...)
	stringCases = append(stringCases, isNumericSurfaceCases...)
}

// The surface cases of ISNUMERIC (1391): the answer for a number, a word, a currency, an exponent and a NULL, the type, and the error 8116 of a date.
var isNumericSurfaceCases = []Case{
	{Element: "func:ISNUMERIC", SQL: "SELECT ISNUMERIC('123')", Want: []any{1}},
	{Element: "func:ISNUMERIC", Name: "ISNUMERIC/a-word-is-0", SQL: "SELECT ISNUMERIC('abc')", Want: []any{0}},
	{Element: "func:ISNUMERIC", Name: "ISNUMERIC/a-currency-with-a-comma-is-1", SQL: "SELECT ISNUMERIC('$1,000')", Want: []any{1}},
	{Element: "func:ISNUMERIC", Name: "ISNUMERIC/an-exponent-is-1", SQL: "SELECT ISNUMERIC('1e5')", Want: []any{1}},
	{Element: "func:ISNUMERIC", Name: "ISNUMERIC/an-empty-text-is-0", SQL: "SELECT ISNUMERIC('')", Want: []any{0}},
	{Element: "func:ISNUMERIC", Name: "ISNUMERIC/NULL-is-0", SQL: "SELECT ISNUMERIC(NULL)", Want: []any{0}},
	{Element: "func:ISNUMERIC", Name: "ISNUMERIC/is-an-int", SQL: "SELECT ISNUMERIC('1')", Check: wantType(types.Int32, ""), Want: []any{1}},
	{Element: "func:ISNUMERIC", Name: "ISNUMERIC/a-date-is-8116", SQL: "SELECT ISNUMERIC(CAST('2026-03-06' AS date))", WantError: "Argument data type date is invalid for argument 1 of isnumeric function."},
}

// The surface cases of the date and time construction functions (1376): the value, the type and the error 289 of each.
var fromPartsSurfaceCases = []Case{
	{Element: "func:TIMEFROMPARTS", SQL: "SELECT CAST(TIMEFROMPARTS(10, 5, 3, 250, 3) AS varchar(30))", Want: []any{"10:05:03.250"}},
	{Element: "func:TIMEFROMPARTS", Name: "TIMEFROMPARTS/type", SQL: "SELECT TIMEFROMPARTS(10, 5, 3, 250, 3)", Check: wantTime("time", 3)},
	{Element: "func:TIMEFROMPARTS", Name: "TIMEFROMPARTS/hour-past-the-day-is-289", SQL: "SELECT TIMEFROMPARTS(25, 0, 0, 0, 0)", WantError: "Cannot construct data type time, some of the arguments have values which are not valid."},
	{Element: "func:DATETIME2FROMPARTS", SQL: "SELECT CAST(DATETIME2FROMPARTS(2026, 3, 6, 10, 5, 3, 250, 3) AS varchar(40))", Want: []any{"2026-03-06 10:05:03.250"}},
	{Element: "func:DATETIME2FROMPARTS", Name: "DATETIME2FROMPARTS/type", SQL: "SELECT DATETIME2FROMPARTS(2026, 3, 6, 10, 5, 3, 250, 3)", Check: wantTime("datetime2", 3)},
	{Element: "func:DATETIME2FROMPARTS", Name: "DATETIME2FROMPARTS/month-past-the-year-is-289", SQL: "SELECT DATETIME2FROMPARTS(2026, 13, 6, 10, 5, 3, 250, 3)", WantError: "Cannot construct data type datetime2, some of the arguments have values which are not valid."},
	{Element: "func:SMALLDATETIMEFROMPARTS", SQL: "SELECT CAST(SMALLDATETIMEFROMPARTS(2026, 3, 6, 10, 5) AS varchar(40))", Want: []any{"Mar  6 2026 10:05AM"}},
	{Element: "func:SMALLDATETIMEFROMPARTS", Name: "SMALLDATETIMEFROMPARTS/type", SQL: "SELECT SMALLDATETIMEFROMPARTS(2026, 3, 6, 10, 5)", Check: wantTime("smalldatetime", 0)},
	{Element: "func:SMALLDATETIMEFROMPARTS", Name: "SMALLDATETIMEFROMPARTS/hour-past-the-day-is-289", SQL: "SELECT SMALLDATETIMEFROMPARTS(2026, 3, 6, 24, 5)", WantError: "Cannot construct data type smalldatetime, some of the arguments have values which are not valid."},
	{Element: "func:DATETIMEOFFSETFROMPARTS", SQL: "SELECT CAST(DATETIMEOFFSETFROMPARTS(2026, 3, 6, 10, 5, 3, 250, 1, 0, 3) AS varchar(40))", Want: []any{"2026-03-06 10:05:03.250 +01:00"}},
	{Element: "func:DATETIMEOFFSETFROMPARTS", Name: "DATETIMEOFFSETFROMPARTS/type", SQL: "SELECT DATETIMEOFFSETFROMPARTS(2026, 3, 6, 10, 5, 3, 250, 1, 0, 3)", Check: wantTime("datetimeoffset", 3)},
	{Element: "func:DATETIMEOFFSETFROMPARTS", Name: "DATETIMEOFFSETFROMPARTS/offset-hours-past-the-range-is-289", SQL: "SELECT DATETIMEOFFSETFROMPARTS(2026, 3, 6, 10, 5, 3, 250, 15, 0, 3)", WantError: "Cannot construct data type datetimeoffset, some of the arguments have values which are not valid."},
}

func init() {
	logicalCases = append(logicalCases, textExpressionSurfaceCases...)
}

// A text that is an expression beside a typed branch is read as that type (1379).
var textExpressionSurfaceCases = []Case{
	{Element: "func:COALESCE", Name: "COALESCE/a-string-function-beside-an-int-is-an-int", SQL: "SELECT COALESCE(CAST(NULL AS int), LTRIM(' 12'))", Check: checks(wantType(types.Int32, ""), firstCol("12"))},
	{Element: "func:COALESCE", Name: "COALESCE/a-sum-of-texts-beside-an-int-is-an-int", SQL: "SELECT COALESCE(CAST(NULL AS int), '1' + '2')", Check: checks(wantType(types.Int32, ""), firstCol("12"))},
	{Element: "func:COALESCE", Name: "COALESCE/a-string-function-beside-a-date-is-a-date", SQL: "SELECT COALESCE(CAST(NULL AS date), LTRIM('2026-03-07'))", Check: wantTime("date", 0)},
	{Element: "func:COALESCE", Name: "COALESCE/a-string-function-beside-a-time-is-a-time", SQL: "SELECT COALESCE(CAST(NULL AS time), LEFT('10:30:00', 8))", Check: wantTime("time", 7)},
	{Element: "func:COALESCE", Name: "COALESCE/a-string-function-beside-a-datetime2-is-a-datetime2", SQL: "SELECT COALESCE(CAST(NULL AS datetime2(3)), LEFT('2026-03-07 10:00:00.123', 23))", Check: wantTime("datetime2", 3)},
	{Element: "func:COALESCE", Name: "COALESCE/a-string-function-beside-a-decimal-is-a-decimal", SQL: "SELECT COALESCE(CAST(NULL AS decimal(5,2)), CONCAT('1', '.5'))", Check: checks(wantDecimal(5, 2), firstCol("1.50"))},
	{Element: "func:ISNULL", Name: "ISNULL/a-string-function-beside-an-int-is-an-int", SQL: "SELECT ISNULL(CAST(NULL AS int), RTRIM('7 '))", Check: checks(wantType(types.Int32, ""), firstCol("7"))},
}

func init() {
	logicalCases = append(logicalCases, timeMixSurfaceCases...)
}

// A CASE, COALESCE or ISNULL of date and time types answers the highest type at the largest scale, and a time beside a date is error 206 (1381).
var timeMixSurfaceCases = []Case{
	{Element: "func:COALESCE", Name: "COALESCE/a-date-beside-a-datetime-is-a-datetime", SQL: "SELECT COALESCE(CAST(NULL AS date), CAST('2026-03-07 10:30:40.123' AS datetime))", Check: wantTime("datetime", 0)},
	{Element: "func:COALESCE", Name: "COALESCE/a-time-beside-a-datetime2-is-the-larger-scale", SQL: "SELECT COALESCE(CAST(NULL AS time(3)), CAST('2026-03-08 10:30:40.1234567' AS datetime2(7)))", Check: wantTime("datetime2", 7)},
	{Element: "func:COALESCE", Name: "COALESCE/a-datetime-beside-a-datetimeoffset-is-a-datetimeoffset", SQL: "SELECT COALESCE(CAST(NULL AS datetime), CAST('2026-03-09 10:30:40.12 +02:00' AS datetimeoffset(2)))", Check: wantTime("datetimeoffset", 3)},
	{Element: "func:COALESCE", Name: "COALESCE/a-time-beside-a-date-is-206", SQL: "SELECT COALESCE(CAST('10:30' AS time), CAST('2026-03-06' AS date))", WantError: "Operand type clash: time is incompatible with date"},
	{Element: "func:ISNULL", Name: "ISNULL/a-datetime-is-read-as-the-date", SQL: "SELECT ISNULL(CAST(NULL AS date), CAST('2026-03-07 10:30:40.123' AS datetime))", Check: checks(wantTime("date", 0), firstCol("2026-03-07 00:00:00 +0000 UTC"))},
	{Element: "func:ISNULL", Name: "ISNULL/a-time-beside-a-date-is-206", SQL: "SELECT ISNULL(CAST('10:30' AS time), CAST('2026-03-06' AS date))", WantError: "Operand type clash: date is incompatible with time"},
}

func init() {
	logicalCases = append(logicalCases, textLengthSurfaceCases...)
}

// The text of a CASE, COALESCE, CHOOSE or ISNULL is as long as SQL Server makes it, and no client reads past the length of its column (1437).
var textLengthSurfaceCases = []Case{
	{Element: "func:COALESCE", Name: "COALESCE/a-longer-branch-than-the-first-is-answered-whole", SQL: "SELECT COALESCE(CAST(NULL AS varchar(3)), 'abcdef')", Want: []any{"abcdef"}},
	{Element: "func:COALESCE", Name: "COALESCE/a-longer-sized-branch-than-the-first-is-answered-whole", SQL: "SELECT COALESCE(CAST(NULL AS varchar(3)), CAST('abcdef' AS varchar(10)))", Want: []any{"abcdef"}},
	{Name: "CASE/a-longer-last-branch-than-the-first-is-answered-whole", SQL: "SELECT CASE WHEN 1 = 2 THEN CAST('a' AS varchar(3)) WHEN 1 = 2 THEN CAST('a' AS varchar(5)) ELSE CAST('abcdefgh' AS varchar(9)) END", Want: []any{"abcdefgh"}},
	{Element: "func:CHOOSE", Name: "CHOOSE/a-longer-branch-than-the-first-is-answered-whole", SQL: "SELECT CHOOSE(2, CAST('a' AS varchar(3)), 'abcdef')", Want: []any{"abcdef"}},
	{Element: "func:ISNULL", Name: "ISNULL/the-replacement-is-cut-to-the-first-argument", SQL: "SELECT ISNULL(CAST(NULL AS varchar(3)), 'abcdef')", Want: []any{"abc"}},
	{Element: "func:ISNULL", Name: "ISNULL/a-replacement-within-the-first-argument-is-whole", SQL: "SELECT ISNULL(CAST(NULL AS varchar(10)), 'abcdef')", Want: []any{"abcdef"}},
	{Element: "func:UPPER", Name: "UPPER/a-text-past-255-characters-is-answered-whole", SQL: "SELECT UPPER(REPLICATE('x', 300))", Want: []any{strings.Repeat("X", 300)}},
}

func init() {
	logicalCases = append(logicalCases, guidFuncSurfaceCases...)
}

// A uniqueidentifier given to a function that takes none is error 206 or 8116 at compile (1385).
var guidFuncSurfaceCases = []Case{
	{Element: "func:SUBSTRING", Name: "SUBSTRING/a-uniqueidentifier-is-8116", SQL: "SELECT SUBSTRING(CAST('6F9619FF-8B86-D011-B42D-00C04FC964FF' AS uniqueidentifier), 1, 8)", WantError: "Argument data type uniqueidentifier is invalid for argument 1 of substring function."},
	{Element: "func:YEAR", Name: "YEAR/a-uniqueidentifier-is-206", SQL: "SELECT YEAR(CAST('6F9619FF-8B86-D011-B42D-00C04FC964FF' AS uniqueidentifier))", WantError: "Operand type clash: uniqueidentifier is incompatible with datetime"},
	{Element: "func:CHAR", Name: "CHAR/a-uniqueidentifier-is-206", SQL: "SELECT CHAR(CAST('6F9619FF-8B86-D011-B42D-00C04FC964FF' AS uniqueidentifier))", WantError: "Operand type clash: uniqueidentifier is incompatible with int"},
	{Element: "func:HASHBYTES", Name: "HASHBYTES/a-uniqueidentifier-is-8116", SQL: "SELECT HASHBYTES('MD5', CAST('6F9619FF-8B86-D011-B42D-00C04FC964FF' AS uniqueidentifier))", WantError: "Argument data type uniqueidentifier is invalid for argument 2 of hashbytes function."},
	{Element: "func:DATEADD", Name: "DATEADD/a-uniqueidentifier-amount-is-8116", SQL: "SELECT DATEADD(day, CAST('6F9619FF-8B86-D011-B42D-00C04FC964FF' AS uniqueidentifier), GETDATE())", WantError: "Argument data type uniqueidentifier is invalid for argument 2 of dateadd function."},
	{Element: "func:UPPER", Name: "UPPER/a-uniqueidentifier-is-answered", SQL: "SELECT UPPER(CAST('6f9619ff-8b86-d011-b42d-00c04fc964ff' AS uniqueidentifier))", Want: []any{"6F9619FF-8B86-D011-B42D-00C04FC964FF"}},
}

func init() {
	logicalCases = append(logicalCases, guidBranchSurfaceCases...)
}

// A uniqueidentifier outranks a text in a CASE, COALESCE, ISNULL or UNION and is error 206 beside a number or a date (1386).
var guidBranchSurfaceCases = []Case{
	{Element: "func:COALESCE", Name: "COALESCE/a-uniqueidentifier-beside-an-int-is-206", SQL: "SELECT COALESCE(CAST(NULL AS uniqueidentifier), 1)", WantError: "Operand type clash: uniqueidentifier is incompatible with int"},
	{Element: "func:COALESCE", Name: "COALESCE/a-text-beside-a-uniqueidentifier-is-one", SQL: "SELECT COALESCE('6f9619ff-8b86-d011-b42d-00c04fc964ff', CAST(NULL AS uniqueidentifier))", Check: wantType(types.UUID, "")},
	{Element: "func:ISNULL", Name: "ISNULL/a-text-replacing-a-uniqueidentifier-is-8169", SQL: "SELECT ISNULL(CAST(NULL AS uniqueidentifier), 'abc')", WantError: "Conversion failed when converting from a character string to uniqueidentifier."},
	{Element: "func:ISNULL", Name: "ISNULL/an-int-replacing-a-uniqueidentifier-names-the-int-first", SQL: "SELECT ISNULL(CAST(NULL AS uniqueidentifier), 1)", WantError: "Operand type clash: int is incompatible with uniqueidentifier"},
	{Name: "CASE/a-text-branch-beside-a-uniqueidentifier-is-read-when-chosen", SQL: "SELECT CASE WHEN 1 = 2 THEN CAST(NULL AS uniqueidentifier) ELSE 'abc' END", WantError: "Conversion failed when converting from a character string to uniqueidentifier."},
	{Name: "UNION/a-uniqueidentifier-beside-an-int-is-206", SQL: "SELECT CAST(NULL AS uniqueidentifier) UNION ALL SELECT 1", WantError: "Operand type clash: uniqueidentifier is incompatible with int"},
	{Name: "UNION/a-text-arm-beside-a-uniqueidentifier-is-read-as-one", SQL: "SELECT '6f9619ff-8b86-d011-b42d-00c04fc964ff' UNION ALL SELECT CAST(NULL AS uniqueidentifier)", Check: wantType(types.UUID, "")}, {Element: "func:NULLIF", Name: "NULLIF/a-uniqueidentifier-beside-an-int-is-206", SQL: "SELECT NULLIF(CAST('6F9619FF-8B86-D011-B42D-00C04FC964FF' AS uniqueidentifier), 2)", WantError: "Operand type clash: uniqueidentifier is incompatible with tinyint"},
	{Element: "func:NULLIF", Name: "NULLIF/a-date-beside-a-uniqueidentifier-names-the-date-first", SQL: "SELECT NULLIF(CAST('2026-03-06' AS date), CAST('6F9619FF-8B86-D011-B42D-00C04FC964FF' AS uniqueidentifier))", WantError: "Operand type clash: date is incompatible with uniqueidentifier"},
	{Element: "func:NULLIF", Name: "NULLIF/a-text-that-is-no-guid-beside-a-uniqueidentifier-is-8169", SQL: "SELECT NULLIF(CAST('6F9619FF-8B86-D011-B42D-00C04FC964FF' AS uniqueidentifier), 'abc')", WantError: "Conversion failed when converting from a character string to uniqueidentifier."},
	{Name: "CASE/a-uniqueidentifier-compared-with-an-int-is-206", SQL: "SELECT CASE WHEN CAST('6F9619FF-8B86-D011-B42D-00C04FC964FF' AS uniqueidentifier) = CAST(1 AS int) THEN 1 ELSE 0 END", WantError: "Operand type clash: uniqueidentifier is incompatible with int"},
}
