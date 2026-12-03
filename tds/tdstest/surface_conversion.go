// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

// The parser-special conversion family and the IIF desugar. TRY_* and TRY_PARSE return NULL on failure.
var conversionCases = []Case{
	{Element: "parser:CAST", SQL: "SELECT CAST('42' AS INT)", Want: []any{42}},
	{Element: "parser:CONVERT", SQL: "SELECT CONVERT(INT,'42')", Want: []any{42}},
	{Element: "parser:TRY_CAST", Name: "TRY_CAST/ok", SQL: "SELECT TRY_CAST('42' AS INT)", Want: []any{42}},
	{Element: "parser:TRY_CAST", Name: "TRY_CAST/fail", SQL: "SELECT TRY_CAST('x' AS INT)", Want: []any{P(isNull)}},
	{Element: "parser:TRY_CONVERT", SQL: "SELECT TRY_CONVERT(INT,'42')", Want: []any{42}},
	{Element: "parser:TRY_CAST", Name: "TRY_CAST/uniqueidentifier-braces-and-tail", SQL: "SELECT TRY_CAST('{f9bf2f19-a21a-47f8-9999-2f0deecb6afe}XX' AS uniqueidentifier)", Want: []any{"F9BF2F19-A21A-47F8-9999-2F0DEECB6AFE"}},
	{Element: "parser:TRY_CAST", Name: "TRY_CAST/uniqueidentifier-fail", SQL: "SELECT TRY_CAST('F9BF2F19-A21A-47F8-9999-2F0DEECB6AFG' AS uniqueidentifier)", Want: []any{P(isNull)}},
	{Element: "parser:PARSE", SQL: "SELECT PARSE('42' AS INT)", Want: []any{42}},
	{Element: "parser:TRY_PARSE", SQL: "SELECT TRY_PARSE('x' AS INT)", Want: []any{P(isNull)}},
	{Element: "parser:CAST", Name: "CAST/date-drops-time", SQL: "SELECT CAST('1980-05-01 10:30' AS date)", Want: []any{dateIs(1980, 5, 1)}},
	{Element: "parser:CAST", Name: "CAST/char-padded", SQL: "SELECT CAST('ab' AS char(5)) + '|'", Want: []any{"ab   |"}},
	{Element: "parser:CAST", Name: "CAST/time", SQL: "SELECT CAST(CAST('2:30 PM' AS time) AS varchar(30))", Want: []any{"14:30:00.0000000"}},
	{Element: "parser:CAST", Name: "CAST/datetimeoffset", SQL: "SELECT CAST(CAST('2026-11-04 10:00:00 +05:30' AS datetimeoffset) AS varchar(40))", Want: []any{"2026-11-04 10:00:00.0000000 +05:30"}},
	{Element: "parser:CAST", Name: "CAST/datetime-default-text", SQL: "SELECT CAST(DATETIMEFROMPARTS(2026, 11, 4, 14, 5, 0, 0) AS varchar(30))", Want: []any{"Nov  4 2026  2:05PM"}},
	{Element: "parser:CAST", Name: "CAST/date-default-text", SQL: "SELECT CAST(DATEFROMPARTS(1980, 5, 1) AS varchar(30))", Want: []any{"1980-05-01"}},
	{Element: "parser:CONVERT", Name: "CONVERT/datetime2-default-text", SQL: "SELECT CONVERT(varchar(30), CAST('2026-11-04 14:30:15.5' AS datetime2))", Want: []any{"2026-11-04 14:30:15.5000000"}},
	{Element: "parser:CAST", Name: "CAST/varchar-default-length", SQL: "SELECT LEN(CAST(REPLICATE('x', 40) AS varchar))", Want: []any{30}},
	{Element: "parser:CONVERT", Name: "CONVERT/nvarchar-default-length", SQL: "SELECT LEN(CONVERT(nvarchar, REPLICATE('x', 40)))", Want: []any{30}},
	{Name: "lang/declared-varchar-length-1", SQL: "DECLARE @x varchar = 'abc' SELECT @x", Want: []any{"a"}},
	{Element: "parser:CAST", Name: "CAST/varchar-length", SQL: "SELECT CAST('abcdef' AS varchar(3))", Want: []any{"abc"}},
	{Element: "parser:CONVERT", Name: "CONVERT/date-style-101", SQL: "SELECT CONVERT(date, '05/01/1980', 101)", Want: []any{dateIs(1980, 5, 1)}},
	{Element: "parser:CONVERT", Name: "CONVERT/date-style-103", SQL: "SELECT CONVERT(date, '01/05/1980', 103)", Want: []any{dateIs(1980, 5, 1)}},
	{Element: "parser:CONVERT", Name: "CONVERT/char-style-23", SQL: "SELECT CONVERT(char(10), DATEFROMPARTS(1980, 5, 1), 23)", Want: []any{"1980-05-01"}},
	{Element: "parser:CONVERT", Name: "CONVERT/char-style-120", SQL: "SELECT CONVERT(char(16), DATETIMEFROMPARTS(2027, 1, 1, 9, 30, 0, 0), 120)", Want: []any{"2027-01-01 09:30"}},
	{Element: "parser:TRY_CONVERT", Name: "TRY_CONVERT/date-style-23", SQL: "SELECT TRY_CONVERT(date, '1980-05-01', 23)", Want: []any{dateIs(1980, 5, 1)}},
	{Element: "parser:TRY_CONVERT", Name: "TRY_CONVERT/date-fail", SQL: "SELECT TRY_CONVERT(date, '02/30/1980', 101)", Want: []any{P(isNull)}},
	{Name: "lang/converted-date-compares-as-date", SQL: "SELECT CASE WHEN TRY_CONVERT(date, '05/01/1980', 101) > TRY_CONVERT(date, '1979-12-31', 23) THEN 1 ELSE 0 END", Want: []any{1}},
	{Element: "parser:IIF", Name: "IIF/true", SQL: "SELECT IIF(5 > 3,'yes','no')", Want: []any{"yes"}},
	{Element: "parser:IIF", Name: "IIF/false", SQL: "SELECT IIF(1 > 2,'yes','no')", Want: []any{"no"}},
	{Name: "conv/cast-to-decimal-that-does-not-fit", SQL: "SELECT CAST(12.345 AS decimal(3,2))", WantError: "Arithmetic overflow error converting numeric to data type numeric."},
	{Name: "conv/cast-an-int-to-a-decimal-that-does-not-fit", SQL: "SELECT CAST(1000 AS decimal(3,2))", WantError: "Arithmetic overflow error converting int to data type numeric."},
	{Name: "conv/convert-to-decimal-that-does-not-fit", SQL: "SELECT CONVERT(decimal(3,2), 12.345)", WantError: "Arithmetic overflow error converting numeric to data type numeric."},
	{Name: "conv/cast-a-text-to-decimal-is-no-number", SQL: "SELECT CAST('abc' AS decimal(3,2))", WantError: "Error converting data type varchar to numeric."},
	{Name: "conv/try-cast-to-decimal-that-does-not-fit-is-null", SQL: "SELECT TRY_CAST(12.345 AS decimal(3,2))", Want: []any{P(isNull)}},
	{Name: "conv/try-convert-to-decimal-that-does-not-fit-is-null", SQL: "SELECT TRY_CONVERT(decimal(3,2), 1000)", Want: []any{P(isNull)}},
	{Name: "conv/cast-to-decimal-rounds-half-away", SQL: "SELECT CAST(12.345 AS decimal(5,2))", Check: checks(wantDecimal(5, 2), firstCol("12.35"))},
}
