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
	{Element: "func:ATN2", Name: "ATN2/zero-and-zero-is-3623", SQL: "SELECT ATN2(0, 0)", WantError: "An invalid floating point operation occurred."},
	{Element: "func:ATN2", Name: "ATN2/zero-and-zero-money-is-3623", SQL: "SELECT ATN2(CAST(0 AS money), CAST(0 AS money))", WantError: "An invalid floating point operation occurred."},
	{Element: "func:DATEADD", Name: "DATEADD/second-of-a-date-is-9810", SQL: "SELECT DATEADD(second, 1, CAST('2026-03-06' AS date))", WantError: "The datepart second is not supported by date function dateadd for data type date."},
	{Element: "func:DATEADD", Name: "DATEADD/day-of-a-time-is-9810", SQL: "SELECT DATEADD(day, 1, CAST('10:00:00' AS time))", WantError: "The datepart day is not supported by date function dateadd for data type time."},
	{Element: "func:DATEADD", Name: "DATEADD/tzoffset-of-a-datetimeoffset-is-9810", SQL: "SELECT DATEADD(tzoffset, 1, CAST('2026-03-06 10:00 +01:00' AS datetimeoffset))", WantError: "The datepart tzoffset is not supported by date function dateadd for data type datetimeoffset."},
	{Element: "func:DATEADD", Name: "DATEADD/an-unknown-part-keeps-its-spelling-in-155", SQL: "SELECT DATEADD(MINUTES, 5, CAST('2026-03-06 10:00' AS datetime))", WantError: "'MINUTES' is not a recognized dateadd option."},
	{Element: "func:DATEADD", Name: "DATEADD/a-NULL-amount-is-8116", SQL: "SELECT DATEADD(day, NULL, CAST('2026-03-06' AS date))", WantError: "Argument data type NULL is invalid for argument 2 of dateadd function."},
	{Element: "func:DATEADD", Name: "DATEADD/a-date-keeps-the-date-parts", SQL: "SELECT CONVERT(varchar(10), DATEADD(month, 1, CAST('2026-03-06' AS date)), 120)", Want: []any{"2026-04-06"}},
	{Name: "modulo/an-int-by-a-bit", SQL: "SELECT 7 % CAST(1 AS bit)", Want: []any{0}},
	{Name: "modulo/a-bit-by-a-decimal", SQL: "SELECT CAST(1 AS bit) % CAST(2 AS decimal(5,1))", Want: []any{"1.0"}, Check: wantDecimal(5, 1)},
	{Name: "modulo/a-decimal-by-a-bit", SQL: "SELECT CAST(7.5 AS decimal(5,1)) % CAST(1 AS bit)", Want: []any{"0.5"}, Check: wantDecimal(5, 1)},
	{Name: "modulo/a-decimal-by-a-tinyint", SQL: "SELECT CAST(7.5 AS decimal(5,1)) % CAST(2 AS tinyint)", Want: []any{"1.5"}, Check: wantDecimal(4, 1)},
	{Name: "modulo/a-text-by-an-int", SQL: "SELECT '7' % 2", Want: []any{1}},
	{Name: "modulo/a-text-that-is-no-number-is-245", SQL: "SELECT 'a' % 2", WantError: "Conversion failed when converting the varchar value 'a' to data type int."},
	{Name: "modulo/a-text-by-a-text-is-402", SQL: "SELECT '7' % '2'", WantError: "The data types varchar and varchar are incompatible in the modulo operator."},
	{Name: "modulo/a-bit-by-a-bit-is-402", SQL: "SELECT CAST(1 AS bit) % CAST(1 AS bit)", WantError: "The data types bit and bit are incompatible in the modulo operator."},
	{Name: "modulo/a-date-by-an-int-is-402", SQL: "SELECT CAST('2026-03-06' AS date) % 2", WantError: "The data types date and int are incompatible in the modulo operator."},
	{Name: "modulo/a-date-by-a-date-is-8117", SQL: "SELECT CAST('2026-03-06' AS date) % CAST('2026-03-06' AS date)", WantError: "Operand data type date is invalid for modulo operator."},
	{Name: "modulo/a-money-by-a-binary-is-402", SQL: "SELECT CAST(7 AS money) % CAST(0x10 AS varbinary(4))", WantError: "The data types money and varbinary are incompatible in the modulo operator."},
	{Name: "modulo/a-money-is-a-money", SQL: "SELECT CAST(7 AS money) % 2", Want: []any{"1.0000"}, Check: wantType(types.Decimal, "money")},
	{Name: "modulo/a-smallmoney-is-a-smallmoney", SQL: "SELECT CAST(7 AS smallmoney) % 2", Check: wantType(types.Decimal, "smallmoney")},
	{Name: "modulo/a-tinyint-by-a-tinyint-is-a-tinyint", SQL: "SELECT CAST(7 AS tinyint) % CAST(2 AS tinyint)", Check: wantType(types.Int8, "")},
	{Name: "modulo/a-smallint-by-a-smallint-is-a-smallint", SQL: "SELECT CAST(7 AS smallint) % CAST(2 AS smallint)", Check: wantType(types.Int16, "")},
	{Name: "modulo/an-int-by-a-bigint-is-a-bigint", SQL: "SELECT CAST(7 AS int) % CAST(2 AS bigint)", Check: wantType(types.Int64, "")},
	{Name: "modulo/a-bit-by-a-tinyint-is-a-tinyint", SQL: "SELECT CAST(1 AS bit) % CAST(2 AS tinyint)", Check: wantType(types.Int8, "")},
	{Name: "modulo/a-text-by-a-smallint-is-a-smallint", SQL: "SELECT '7' % CAST(2 AS smallint)", Check: wantType(types.Int16, "")},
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
