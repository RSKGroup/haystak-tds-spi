// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import "github.com/RSKGroup/haystak-tds-spi/tds/types"

func init() {
	conversionCases = append(conversionCases, valueSurfaceCases...)
	formatCases = append(formatCases, formatSurfaceCases...)
}

// The surface cases of release 1.9.40.5's values, types and functions (the 1298 and later units of the SQL gateway's value rules).
var valueSurfaceCases = []Case{
	{Element: "parser:CAST", Name: "CAST/datetime-to-float-is-days", SQL: "SELECT CAST(CAST('2026-03-06 12:00' AS datetime) AS float)", Want: []any{46085.5}},
	{Element: "parser:CAST", Name: "CAST/datetime-to-float-type", SQL: "SELECT CAST(CAST('2026-03-06 12:00' AS datetime) AS float)", Check: wantType(types.Float64, "")},
	{Element: "parser:CAST", Name: "CAST/datetime-to-int-rounds-noon-up", SQL: "SELECT CAST(CAST('2026-03-06 12:00' AS datetime) AS int)", Want: []any{46086}},
	{Element: "parser:CAST", Name: "CAST/datetime-to-int-type", SQL: "SELECT CAST(CAST('2026-03-06 12:00' AS datetime) AS int)", Check: wantType(types.Int32, "")},
	{Element: "parser:CAST", Name: "CAST/smalldatetime-to-decimal", SQL: "SELECT CAST(CAST('2026-03-06 12:00' AS smalldatetime) AS decimal(12,4))", Want: []any{"46085.5000"}},
	{Element: "parser:CAST", Name: "CAST/datetime-to-tinyint-past-the-type", SQL: "SELECT CAST(CAST('2026-03-06 12:00' AS datetime) AS tinyint)", WantError: "Arithmetic overflow error converting expression to data type tinyint."},
	{Element: "parser:CAST", Name: "CAST/datetime-to-decimal-that-does-not-fit", SQL: "SELECT CAST(CAST('2026-03-06 12:00' AS datetime) AS decimal(5,1))", WantError: "Arithmetic overflow error converting datetime to data type numeric."},
	{Element: "parser:CAST", Name: "CAST/date-to-int-is-529", SQL: "SELECT CAST(CAST('2026-03-06' AS date) AS int)", WantError: "Explicit conversion from data type date to int is not allowed."},
	{Element: "parser:CAST", Name: "CAST/NULL-datetime2-to-float-is-529", SQL: "SELECT CAST(CAST(NULL AS datetime2) AS float)", WantError: "Explicit conversion from data type datetime2 to float is not allowed."},
	{Element: "parser:CAST", Name: "datetime-plus-a-bit-type", SQL: "SELECT CAST('2026-03-06 12:00' AS datetime) + CAST(1 AS bit)", Check: wantType(types.Time, "datetime")},
	{Element: "parser:CAST", Name: "datetime-plus-a-number-past-the-range", SQL: "SELECT CAST('2026-03-06 12:00' AS datetime) + 4000000", WantError: "Arithmetic overflow error converting expression to data type datetime."},
	{Element: "parser:CAST", Name: "smalldatetime-minus-a-number-past-the-range", SQL: "SELECT CAST('2026-03-06 12:00' AS smalldatetime) - 800000", WantError: "Arithmetic overflow error converting expression to data type smalldatetime."},
}

var formatSurfaceCases = []Case{
	{Element: "func:FORMAT", Name: "FORMAT/culture-number", SQL: "SELECT FORMAT(-1234567.891, 'N2', 'de-DE')", Want: []any{"-1.234.567,89"}},
	{Element: "func:FORMAT", Name: "FORMAT/culture-currency", SQL: "SELECT FORMAT(1234.5, 'C', 'ja-JP')", Want: []any{"\u00a51,235"}},
	{Element: "func:FORMAT", Name: "FORMAT/culture-group-sizes", SQL: "SELECT FORMAT(1234567.891, 'N2', 'en-IN')", Want: []any{"12,34,567.89"}},
	{Element: "func:FORMAT", Name: "FORMAT/culture-long-date", SQL: "SELECT FORMAT(CAST('2026-03-06' AS date), 'D', 'de-DE')", Want: []any{"Freitag, 6. M\u00e4rz 2026"}},
	{Element: "func:FORMAT", Name: "FORMAT/culture-genitive-month", SQL: "SELECT FORMAT(CAST('2026-03-06' AS date), 'dd MMMM', 'ru-RU')", Want: []any{"06 \u043c\u0430\u0440\u0442\u0430"}},
	{Element: "func:FORMAT", Name: "FORMAT/culture-not-supported", SQL: "SELECT FORMAT(1, 'N', 'de_DE')", WantError: "The culture parameter 'de_DE' provided in the function call is not supported."},
	{Element: "func:FORMAT", Name: "FORMAT/placeholders-separated-by-text", SQL: "SELECT FORMAT(123456789, '(###) ###-####')", Want: []any{"(12) 345-6789"}},
	{Element: "func:FORMAT", Name: "FORMAT/varchar-is-8116", SQL: "SELECT FORMAT('1234.5', 'N2')", WantError: "Argument data type varchar is invalid for argument 1 of format function."},
	{Element: "func:FORMAT", Name: "FORMAT/negative-smallint-as-hex", SQL: "SELECT FORMAT(CAST(-1 AS smallint), 'X')", Want: []any{"FFFF"}},
	{Element: "func:FORMAT", Name: "FORMAT/time-as-timespan", SQL: "SELECT FORMAT(CAST('01:02:03' AS time(0)), 'hh\\:mm')", Want: []any{"01:02"}},
	{Element: "func:FORMAT", Name: "FORMAT/type", SQL: "SELECT FORMAT(1, 'N2', 'de-DE')", Check: wantType(types.String, "")},
}
