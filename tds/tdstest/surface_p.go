// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import "github.com/RSKGroup/haystak-tds-spi/tds/types"

func init() {
	conversionCases = append(conversionCases, valueSurfaceCases...)
	formatCases = append(formatCases, formatSurfaceCases...)
	conversionCases = append(conversionCases, parseSurfaceCases...)
	conversionCases = append(conversionCases, guidSurfaceCases...)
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
	{Name: "null-only/coalesce-of-two-NULL-is-4127", SQL: "SELECT COALESCE(NULL, NULL)", WantError: "At least one of the arguments to COALESCE must be an expression that is not the NULL constant."},
	{Name: "null-only/case-of-NULL-is-8133", SQL: "SELECT CASE WHEN 1 = 1 THEN NULL END", WantError: "At least one of the result expressions in a CASE specification must be an expression other than the NULL constant."},
	{Name: "null-only/a-NULL-variable-has-its-declared-type", SQL: "DECLARE @v varchar(5) = NULL SELECT COALESCE(@v, @v)", Check: wantType(types.String, "")},
	{Name: "null-only/a-NULL-int-variable-in-a-case", SQL: "DECLARE @v int = NULL SELECT CASE WHEN 1 = 1 THEN @v ELSE NULL END", Check: wantType(types.Int32, "")},
	{Name: "case/date-beside-a-text-is-a-date", SQL: "SELECT CASE WHEN 1 = 1 THEN CAST('2026-03-06' AS date) ELSE 'abc' END", Check: wantType(types.Time, "date")},
	{Name: "case/date-beside-a-text-that-is-no-date-is-241", SQL: "SELECT CASE WHEN 1 = 2 THEN CAST('2026-03-06' AS date) ELSE 'abc' END", WantError: "Conversion failed when converting date and/or time from character string."},
	{Name: "case/a-text-beside-a-date-is-read-as-a-date", SQL: "SELECT CONVERT(varchar(30), CASE WHEN 1 = 2 THEN CAST('2026-03-06' AS date) ELSE '2026-03-07 10:30:00' END, 121)", Want: []any{"2026-03-07"}},
	{Name: "case/int-beside-a-text-that-is-no-int-is-245", SQL: "SELECT COALESCE(CAST(NULL AS int), '1.5')", WantError: "Conversion failed when converting the varchar value '1.5' to data type int."},
	{Name: "case/decimal-beside-a-text-trims-the-text", SQL: "SELECT COALESCE(CAST(NULL AS decimal(5,2)), ' 1.5 ')", Want: []any{"1.50"}, Check: wantDecimal(5, 2)},
	{Name: "case/decimal-beside-a-text-that-is-no-number-is-8114", SQL: "SELECT COALESCE(CAST(NULL AS decimal(5,2)), '1.5x')", WantError: "Error converting data type varchar to numeric."},
	{Name: "case/decimal-beside-a-sign-only-text-is-8115", SQL: "SELECT COALESCE(CAST(NULL AS decimal(5,2)), '+')", WantError: "Arithmetic overflow error converting varchar to data type numeric."},
	{Name: "isnull/a-short-varchar-beside-a-number-that-does-not-fit", SQL: "SELECT ISNULL(CAST(NULL AS varchar(2)), 123456)", Want: []any{"*"}},
	{Name: "setop/datetime-union-a-number-is-days", SQL: "SELECT CONVERT(varchar(30), x, 121) FROM (SELECT CAST('2026-03-06 10:00' AS datetime) AS x UNION ALL SELECT 1) t ORDER BY 1", Check: firstCol("1900-01-02 00:00:00.000", "2026-03-06 10:00:00.000")},
	{Name: "setop/datetime-union-a-number-type", SQL: "SELECT CAST('2026-03-06 10:00' AS datetime) UNION ALL SELECT 1", Check: wantType(types.Time, "datetime")},
	{Name: "setop/smalldatetime-union-a-number-type", SQL: "SELECT CAST('2026-03-06 10:00' AS smalldatetime) UNION ALL SELECT 2", Check: wantType(types.Time, "smalldatetime")},
	{Name: "setop/date-union-a-number-is-206", SQL: "SELECT CAST('2026-03-06' AS date) UNION ALL SELECT 1", WantError: "Operand type clash: int is incompatible with date"},
	{Name: "setop/datetime2-union-a-number-is-206", SQL: "SELECT CAST('2026-03-06 10:00' AS datetime2) UNION ALL SELECT 1", WantError: "Operand type clash: int is incompatible with datetime2"},
	{Name: "setop/a-number-union-a-time-is-206", SQL: "SELECT 1 UNION ALL SELECT CAST('10:00' AS time)", WantError: "Operand type clash: int is incompatible with time"},
	{Name: "setop/date-union-a-text-that-is-no-date-is-241", SQL: "SELECT CAST('2026-03-06' AS date) UNION ALL SELECT 'abc'", WantError: "Conversion failed when converting date and/or time from character string."},
	{Name: "case/a-stored-time-beside-a-text-reads-the-text", SQL: "SELECT CONVERT(varchar(30), CASE WHEN id = 99 THEN made ELSE '2020-01-02 10:30' END, 121) FROM items", Want: []any{"2020-01-02 10:30:00.000"}},
	{Name: "setop/a-stored-time-union-a-number-is-days", SQL: "SELECT CONVERT(varchar(30), x, 121) FROM (SELECT made AS x FROM items UNION ALL SELECT 1) t ORDER BY 1", Check: firstCol("1900-01-02 00:00:00.000", "2026-06-10 00:00:00.000")},
	{Name: "setop/date-union-a-datetime-text-is-a-date", SQL: "SELECT CONVERT(varchar(30), x, 121) FROM (SELECT CAST('2026-03-06' AS date) AS x UNION ALL SELECT '2026-03-07 10:30:00') t ORDER BY 1", Check: firstCol("2026-03-06", "2026-03-07")},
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

var parseSurfaceCases = []Case{
	{Element: "parser:PARSE", Name: "PARSE/culture-decimal", SQL: "SELECT PARSE('1.234,56' AS decimal(10,2) USING 'de-DE')", Want: []any{"1234.56"}, Check: wantDecimal(10, 2)},
	{Element: "parser:PARSE", Name: "PARSE/culture-date-day-first", SQL: "SELECT CONVERT(varchar(30), PARSE('06/03/2026' AS date USING 'en-GB'), 121)", Want: []any{"2026-03-06"}},
	{Element: "parser:PARSE", Name: "PARSE/culture-long-date", SQL: "SELECT CONVERT(varchar(30), PARSE('Freitag, 6. M' + NCHAR(228) + 'rz 2026' AS date USING 'de-DE'), 121)", Want: []any{"2026-03-06"}},
	{Element: "parser:PARSE", Name: "PARSE/culture-with-a-clock", SQL: "SELECT CONVERT(varchar(30), PARSE('3/6/2026 10:30 PM' AS datetime2(0) USING 'en-US'), 121)", Want: []any{"2026-03-06 22:30:00"}},
	{Element: "parser:PARSE", Name: "PARSE/not-supported-culture-is-9818", SQL: "SELECT PARSE('1' AS int USING 'de_DE')", WantError: "The culture parameter 'de_DE' provided in the function call is not supported."},
	{Element: "parser:PARSE", Name: "PARSE/NULL-culture-is-9818", SQL: "SELECT PARSE('1' AS int USING NULL)", WantError: "The culture parameter 'NULL' provided in the function call is not supported."},
	{Element: "parser:PARSE", Name: "PARSE/failure-names-the-culture", SQL: "SELECT PARSE('abc' AS int USING 'de-DE')", WantError: "Error converting string value 'abc' into data type int using culture 'de-DE'."},
	{Element: "parser:PARSE", Name: "PARSE/culture-is-a-number-is-8116", SQL: "SELECT PARSE('1' AS int USING 5)", WantError: "Argument data type int is invalid for argument 2 of parse function."},
	{Element: "parser:PARSE", Name: "PARSE/a-hex-literal-is-a-varbinary", SQL: "SELECT PARSE(0x01 AS int)", WantError: "Argument data type varbinary is invalid for argument 1 of parse function."},
	{Element: "parser:CAST", Name: "CAST/a-month-and-a-year-is-the-first-of-it", SQL: "SELECT CONVERT(varchar(30), CAST('Mar 2026' AS date), 121)", Want: []any{"2026-03-01"}},
	{Element: "parser:CAST", Name: "CAST/an-ISO-date-with-a-Z-is-a-date", SQL: "SELECT CONVERT(varchar(30), CAST('2026-03-06Z' AS date), 121)", Want: []any{"2026-03-06"}},
	{Element: "parser:CAST", Name: "CAST/an-ISO-datetime-with-a-Z-keeps-its-time", SQL: "SELECT CONVERT(varchar(30), CAST('2026-03-06T10:00:00Z' AS datetime), 121)", Want: []any{"2026-03-06 10:00:00.000"}},
	{Element: "parser:CAST", Name: "CAST/a-datetime-text-with-an-offset-is-241", SQL: "SELECT CAST('2026-03-06T10:00:00+02:00' AS datetime)", WantError: "Conversion failed when converting date and/or time from character string."},
	{Element: "parser:CAST", Name: "CAST/an-ISO-datetime-with-no-seconds-and-a-Z-is-241", SQL: "SELECT CAST('2026-03-06T10:00Z' AS datetime2)", WantError: "Conversion failed when converting date and/or time from character string."},
}

var guidSurfaceCases = []Case{
	{Element: "parser:CAST", Name: "CAST/a-text-as-uniqueidentifier-is-typed", SQL: "SELECT CAST('6f9619ff-8b86-d011-b42d-00c04fc964ff' AS uniqueidentifier)", Check: wantType(types.UUID, "")},
	{Element: "parser:CAST", Name: "CAST/a-text-as-uniqueidentifier-is-read-upper-case", SQL: "SELECT CAST('6f9619ff-8b86-d011-b42d-00c04fc964ff' AS uniqueidentifier)", Want: []any{"6F9619FF-8B86-D011-B42D-00C04FC964FF"}},
	{Element: "parser:CAST", Name: "CAST/uniqueidentifier-keeps-its-type-through-a-derived-table", SQL: "SELECT g FROM (SELECT CAST('6f9619ff-8b86-d011-b42d-00c04fc964ff' AS uniqueidentifier) AS g) AS t", Check: wantType(types.UUID, "")},
	{Element: "parser:CAST", Name: "CAST/uniqueidentifier-to-int-is-529", SQL: "SELECT CAST(CAST('6f9619ff-8b86-d011-b42d-00c04fc964ff' AS uniqueidentifier) AS int)", WantError: "Explicit conversion from data type uniqueidentifier to int is not allowed."},
	{Element: "parser:CAST", Name: "CAST/uniqueidentifier-to-datetime2-is-529", SQL: "SELECT CAST(CAST('6f9619ff-8b86-d011-b42d-00c04fc964ff' AS uniqueidentifier) AS datetime2(3))", WantError: "Explicit conversion from data type uniqueidentifier to datetime2 is not allowed."},
	{Element: "parser:CAST", Name: "CAST/NULL-uniqueidentifier-to-float-is-529", SQL: "SELECT CAST(CAST(NULL AS uniqueidentifier) AS float)", WantError: "Explicit conversion from data type uniqueidentifier to float is not allowed."},
	{Element: "parser:CAST", Name: "CAST/NULL-int-to-uniqueidentifier-is-529", SQL: "SELECT CAST(CAST(NULL AS int) AS uniqueidentifier)", WantError: "Explicit conversion from data type int to uniqueidentifier is not allowed."},
	{Element: "parser:CAST", Name: "CAST/stored-uniqueidentifier-to-int-is-529", SQL: "SELECT CAST(ref AS int) FROM items", WantError: "Explicit conversion from data type uniqueidentifier to int is not allowed."},
	{Element: "parser:CAST", Name: "CAST/stored-uniqueidentifier-to-int-is-529-with-no-rows", SQL: "SELECT CAST(ref AS int) FROM items WHERE 1 = 0", WantError: "Explicit conversion from data type uniqueidentifier to int is not allowed."},
	{Element: "parser:TRY_CAST", Name: "TRY_CAST/stored-uniqueidentifier-to-bigint-is-still-529", SQL: "SELECT TRY_CAST(ref AS bigint) FROM items", WantError: "Explicit conversion from data type uniqueidentifier to bigint is not allowed."},
	{Element: "parser:CONVERT", Name: "CONVERT/stored-uniqueidentifier-to-date-is-529", SQL: "SELECT CONVERT(date, ref) FROM items", WantError: "Explicit conversion from data type uniqueidentifier to date is not allowed."},
	{Element: "parser:CAST", Name: "CAST/stored-uniqueidentifier-to-varchar-fits", SQL: "SELECT CAST(ref AS varchar(36)) FROM items", Want: []any{"12345678-1234-1234-1234-123456789ABC"}},
	{Element: "parser:CAST", Name: "CAST/stored-uniqueidentifier-to-varchar-10-is-8170", SQL: "SELECT CAST(ref AS varchar(10)) FROM items", WantError: "Insufficient result space to convert uniqueidentifier value to char."},
	{Element: "parser:CAST", Name: "CAST/stored-uniqueidentifier-to-nvarchar-10-is-8115", SQL: "SELECT CAST(ref AS nvarchar(10)) FROM items", WantError: "Arithmetic overflow error converting expression to data type nvarchar."},
	{Name: "uniqueidentifier/plus-an-int-is-206", SQL: "SELECT ref + 1 FROM items", WantError: "Operand type clash: uniqueidentifier is incompatible with int"},
	{Name: "uniqueidentifier/plus-a-text-is-402", SQL: "SELECT ref + 'x' FROM items", WantError: "The data types uniqueidentifier and varchar are incompatible in the add operator."},
	{Name: "uniqueidentifier/times-a-date-is-8117", SQL: "SELECT CAST('2026-03-06' AS date) * ref FROM items", WantError: "Operand data type date is invalid for multiply operator."},
}
