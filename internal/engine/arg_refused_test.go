// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func argRefusedBackend(t *testing.T, rows bool) tds.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "ta", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int32}},
		{Name: "v", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 40}},
		{Name: "u", Type: types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 10}},
		{Name: "c", Type: types.Type{Kind: types.String, Name: "char", MaxLen: 10}},
		{Name: "m", Type: types.Type{Kind: types.String, Name: "varchar"}},
		{Name: "n", Type: types.Type{Kind: types.Int32}},
		{Name: "p", Type: types.Type{Kind: types.Decimal, Precision: 10, Scale: 2}},
		{Name: "f", Type: types.Type{Kind: types.Float64}},
		{Name: "r", Type: types.Type{Kind: types.Float64, Name: "real"}},
		{Name: "mo", Type: types.Type{Kind: types.Decimal, Precision: 19, Scale: 4, Name: "money"}},
		{Name: "dd", Type: types.Type{Kind: types.Time, Name: "date"}},
		{Name: "g", Type: types.Type{Kind: types.UUID}},
	}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	if rows {
		row := []any{int64(1), "abc", "abc", "abc", "abc", int64(5), "19.99", float64(0.5), float64(0.5), "5.0000", "2026-03-06", "6F9619FF-8B86-D011-B42D-00C04FC964FF"}
		if _, err := b.Insert(ctx, &tds.Insert{Table: "ta", Rows: [][]any{row}}); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

// A function refuses the types SQL Server reads its arguments no further than, as error 8116 naming the type, the argument and the function, before any row; an argument that is no type the statement declares (a function result, a variable) is read as it was.
func TestAFunctionRefusesTheTypesItTakesNoneOfAsError8116(t *testing.T) {
	const head = "Argument data type "
	cases := []struct{ expr, want string }{
		{"SUBSTRING(CAST(0.1 AS real), 2, 3)", head + "real is invalid for argument 1 of substring function."},
		{"SUBSTRING('abcdef', CAST(0.1 AS real), 3)", head + "real is invalid for argument 2 of substring function."},
		{"SUBSTRING('abcdef', 2, CAST(0.1 AS float))", head + "float is invalid for argument 3 of substring function."},
		{"TRIM(CAST(0.1 AS real))", head + "real is invalid for argument 1 of Trim function."},
		{"TRIM(n)", head + "int is invalid for argument 1 of Trim function."},
		{"SUBSTRING(5, 1, 1)", head + "int is invalid for argument 1 of substring function."},
		{"SUBSTRING(5000000000, 1, 1)", head + "numeric is invalid for argument 1 of substring function."},
		{"SUBSTRING(-5000000000, 1, 1)", head + "numeric is invalid for argument 1 of substring function."},
		{"SUBSTRING(-5, 1, 1)", head + "int is invalid for argument 1 of substring function."},
		{"SUBSTRING(1.5, 1, 1)", head + "numeric is invalid for argument 1 of substring function."},
		{"SUBSTRING(1.5e0, 1, 1)", head + "float is invalid for argument 1 of substring function."},
		{"SUBSTRING(p, 1, 1)", head + "decimal is invalid for argument 1 of substring function."},
		{"SUBSTRING(CAST(5 AS numeric(5,2)), 1, 1)", head + "numeric is invalid for argument 1 of substring function."},
		{"SUBSTRING(mo, 1, 1)", head + "money is invalid for argument 1 of substring function."},
		{"SUBSTRING(CAST(5 AS smallint), 1, 1)", head + "smallint is invalid for argument 1 of substring function."},
		{"SUBSTRING(CAST(5 AS bit), 1, 1)", head + "bit is invalid for argument 1 of substring function."},
		{"SUBSTRING(dd, 1, 1)", head + "date is invalid for argument 1 of substring function."},
		{"SUBSTRING(CAST('12:00' AS time), 1, 1)", head + "time is invalid for argument 1 of substring function."},
		{"SUBSTRING(g, 1, 1)", head + "uniqueidentifier is invalid for argument 1 of substring function."},
		{"SUBSTRING(v, f, 1)", head + "float is invalid for argument 2 of substring function."},
		{"SUBSTRING(v, r, 1)", head + "real is invalid for argument 2 of substring function."},
		{"SUBSTRING(v, mo, 1)", head + "money is invalid for argument 2 of substring function."},
		{"SUBSTRING(v, 1, dd)", head + "date is invalid for argument 3 of substring function."},
		{"SUBSTRING(v, 1, v)", head + "varchar is invalid for argument 3 of substring function."},
		{"SUBSTRING(v, 1, u)", head + "nvarchar is invalid for argument 3 of substring function."},
		{"SUBSTRING(v, c, 1)", head + "char is invalid for argument 2 of substring function."},
		{"SUBSTRING(v, m, 1)", head + "varchar(max) is invalid for argument 2 of substring function."},
		{"SUBSTRING('abc', '2', 1)", head + "varchar is invalid for argument 2 of substring function."},
		{"SUBSTRING('abc', N'2', 1)", head + "nvarchar is invalid for argument 2 of substring function."},
		{"SUBSTRING('abc', CAST('2' AS varchar(max)), 1)", head + "varchar(max) is invalid for argument 2 of substring function."},
		{"SUBSTRING('abc', CAST('2' AS nchar(3)), 1)", head + "nchar is invalid for argument 2 of substring function."},
		{"SUBSTRING('abc', CAST(2 AS varbinary(4)), 1)", head + "varbinary is invalid for argument 2 of substring function."},
		{"SUBSTRING('abc', CAST(2 AS binary(2)), 1)", head + "binary is invalid for argument 2 of substring function."},
		{"SUBSTRING('abc', CAST(2 AS varbinary(max)), 1)", head + "varbinary(max) is invalid for argument 2 of substring function."},
		{"DATEADD(day, CAST(1 AS varbinary(4)), dd)", head + "varbinary is invalid for argument 2 of dateadd function."},
		{"DATEADD(day, CAST(1 AS varbinary(max)), dd)", head + "varbinary(max) is invalid for argument 2 of dateadd function."},
		{"DATEADD(day, CAST(1 AS binary(2)), dd)", head + "binary is invalid for argument 2 of dateadd function."},
		{"STUFF(v, CAST(1 AS varbinary(4)), 1, 'x')", head + "varbinary is invalid for argument 2 of stuff function."},
		{"STUFF(v, 1, CAST(1 AS varbinary(max)), 'x')", head + "varbinary(max) is invalid for argument 3 of stuff function."},
		{"CHARINDEX('a', v, CAST(1 AS varbinary(4)))", head + "varbinary is invalid for argument 3 of charindex function."},
		{"SUBSTRING(DATETIMEFROMPARTS(2026, 11, 4, 14, 5, 0, 0), 8, 4)", head + "datetime is invalid for argument 1 of substring function."},
		{"PATINDEX('%2026%', DATETIMEFROMPARTS(2026, 11, 4, 14, 5, 0, 0))", head + "datetime is invalid for argument 2 of patindex function."},
		{"TRIM(LEN(v))", head + "int is invalid for argument 1 of Trim function."},
		{"TRIM(ABS(f))", head + "float is invalid for argument 1 of Trim function."},
		{"TRIM(YEAR(dd))", head + "int is invalid for argument 1 of Trim function."},
		{"TRIM(ABS(p))", head + "decimal is invalid for argument 1 of Trim function."},
		{"SUBSTRING(v, ROUND(f, 0), 1)", head + "float is invalid for argument 2 of substring function."},
		{"SUBSTRING(v, 1, CEILING(f))", head + "float is invalid for argument 3 of substring function."},
		{"CHARINDEX('a', v, SQUARE(n))", head + "float is invalid for argument 3 of charindex function."},
		{"STUFF(v, SQRT(n), 1, 'x')", head + "float is invalid for argument 2 of stuff function."},
		{"EOMONTH(DATEDIFF(day, dd, dd))", head + "int is invalid for argument 1 of eomonth function."},
		{"DATETRUNC(month, LEN(v))", head + "int is invalid for argument 2 of datetrunc function."},
		{"STR(1.5, DATEADD(day, 1, dd))", head + "date is invalid for argument 2 of str function."},
		{"SQRT(CAST(2 AS varbinary(max)))", "Operand type clash: varbinary(max) is incompatible with float"},
		{"CAST(2 AS varbinary(max)) + 'a'", "The data types varbinary(max) and varchar are incompatible in the add operator."},
		{"SUBSTRING(CAST(NULL AS int), 1, 1)", head + "int is invalid for argument 1 of substring function."},
		{"SUBSTRING(NULL, 1, 1)", head + "NULL is invalid for argument 1 of substring function."},
		{"SUBSTRING(5, CAST(1 AS float), 1)", head + "int is invalid for argument 1 of substring function."},
		{"STUFF(v, f, 1, 'x')", head + "float is invalid for argument 2 of stuff function."},
		{"STUFF(v, 1, mo, 'x')", head + "money is invalid for argument 3 of stuff function."},
		{"CHARINDEX(n, v)", head + "int is invalid for argument 1 of charindex function."},
		{"CHARINDEX('a', v, f)", head + "float is invalid for argument 3 of charindex function."},
		{"PATINDEX('%a%', n)", head + "int is invalid for argument 2 of patindex function."},
		{"PATINDEX('%a%', NULL)", head + "NULL is invalid for argument 2 of patindex function."},
		{"TRANSLATE(v, n, 'b')", head + "int is invalid for argument 2 of translate function."},
		{"TRANSLATE(v, 'a', f)", head + "float is invalid for argument 3 of translate function."},
		{"STRING_ESCAPE(n, 'json')", head + "int is invalid for argument 1 of string_escape function."},
		{"STRING_ESCAPE(v, NULL)", head + "NULL is invalid for argument 2 of string_escape function."},
		{"COMPRESS(n)", head + "int is invalid for argument 1 of Compress function."},
		{"DECOMPRESS(v)", head + "varchar is invalid for argument 1 of Decompress function."},
		{"DECOMPRESS(r)", head + "real is invalid for argument 1 of Decompress function."},
		{"HASHBYTES('SHA1', n)", head + "int is invalid for argument 2 of hashbytes function."},
		{"HASHBYTES('SHA1', NULL)", head + "NULL is invalid for argument 2 of hashbytes function."},
		{"HASHBYTES(NULL, 'abc')", head + "NULL is invalid for argument 1 of hashbytes function."},
		{"HASHBYTES(n, 'abc')", head + "int is invalid for argument 1 of hashbytes function."},
		{"ISJSON(n)", head + "int is invalid for argument 1 of isjson function."},
		{"STR(1.5, p)", head + "decimal is invalid for argument 2 of str function."},
		{"STR(1.5, 8, 1.5)", head + "numeric is invalid for argument 3 of str function."},
		{"STR(1.5, 8, v)", head + "varchar is invalid for argument 3 of str function."},
		{"STR(1.5, CAST(8 AS bit))", head + "bit is invalid for argument 2 of str function."},
		{"DATEADD(day, '1', dd)", head + "varchar is invalid for argument 2 of dateadd function."},
		{"DATEADD(day, dd, dd)", head + "date is invalid for argument 2 of dateadd function."},
		{"DATEADD(day, CAST(1 AS bit), dd)", head + "bit is invalid for argument 2 of dateadd function."},
		{"DATETRUNC(month, n)", head + "int is invalid for argument 2 of datetrunc function."},
		{"DATETRUNC(month, f)", head + "float is invalid for argument 2 of datetrunc function."},
		{"EOMONTH(n)", head + "int is invalid for argument 1 of eomonth function."},
		{"EOMONTH(CAST('12:00' AS time))", head + "time is invalid for argument 1 of eomonth function."},
		{"STR(g, CAST(1 AS float))", head + "float is invalid for argument 2 of str function."},
		{"ISNUMERIC(dd)", head + "date is invalid for argument 1 of isnumeric function."},
		{"ISNUMERIC(CAST('12:00' AS time))", head + "time is invalid for argument 1 of isnumeric function."},
		{"ISNUMERIC(CAST('2026-03-06' AS datetime2))", head + "datetime2 is invalid for argument 1 of isnumeric function."},
		{"ISNUMERIC(CAST('2026-03-06' AS datetimeoffset))", head + "datetimeoffset is invalid for argument 1 of isnumeric function."},
		{"SUBSTRING(CAST(1 AS float), g, 1)", head + "float is invalid for argument 1 of substring function."},
	}
	for _, rows := range []bool{false, true} {
		b := argRefusedBackend(t, rows)
		for _, c := range cases {
			_, _, err := runAllRows(b, "SELECT "+c.expr+" FROM ta")
			if err == nil || err.Error() != c.want {
				t.Errorf("rows %v, %s: got %v, want %q", rows, c.expr, err, c.want)
			}
		}
	}
}

// The types a function does read stay answered: a text where a text is searched, a decimal or a whole number where a count is taken, a float or a money for the number of a DATEADD, a date for DATETRUNC and EOMONTH, an argument whose type the statement does not declare, and a NULL where only the first argument of SUBSTRING refuses it.
func TestAFunctionStillReadsTheTypesItTakes(t *testing.T) {
	cases := []string{
		"SUBSTRING(v, CAST(2 AS tinyint), n)",
		"SUBSTRING(v, CAST(2 AS decimal(5,0)), CAST(1 AS bigint))",
		"SUBSTRING(v, 1.0, 2)",
		"SUBSTRING(v, 2, NULL)",
		"SUBSTRING(v, NULL, 2)",
		"SUBSTRING(v, LEN(v), n)",
		"SUBSTRING(v, ABS(n), CEILING(p))",
		"SUBSTRING(v, LEN(v), CHARINDEX('a', v))",
		"SUBSTRING(v, YEAR(dd), 1)",
		"CHARINDEX('a', v, LEN(v))",
		"TRIM(UPPER(v))",
		"TRIM(CONCAT(n, v))",
		"TRIM(FORMAT(n, '0'))",
		"TRIM(STR(f))",
		"DATEADD(day, LEN(v), dd)",
		"DATEADD(day, ABS(p), dd)",
		"DATEADD(day, ABS(f), dd)",
		"DATETRUNC(month, DATEADD(day, 1, dd))",
		"EOMONTH(DATEADD(day, 1, dd))",
		"SUBSTRING(v, ROUND(1.5, 0), 1)",
		"SUBSTRING(v, ABS(-1.5), 1)",
		"SUBSTRING(v, CEILING(1.2), 1)",
		"SUBSTRING(v, POWER(2, 1), 1)",
		"SUBSTRING(v, 2 * 1.0, 1)",
		"SUBSTRING(v, LEN(v) / 2.0, 1)",
		"SUBSTRING(v, COALESCE(NULL, 2), 1)",
		"SUBSTRING(v, CASE WHEN n > 1 THEN 1 ELSE 2 END, 1)",
		"SUBSTRING(v, (SELECT 1), 1)",
		"SUBSTRING(v, n % 3 + 1, 1)",
		"SUBSTRING(v, p / 10, 1)",
		"SUBSTRING(v, n * 1.5, 1)",
		"SUBSTRING(v, TRY_CONVERT(decimal(5,2), 2), 1)",
		"SUBSTRING(v, IIF(n > 1, 2, 1), 1)",
		"SUBSTRING(v, DATEPART(month, dd), 1)",
		"SUBSTRING(u, 1, 2)",
		"SUBSTRING(m, 1, 2)",
		"SUBSTRING(CAST(5 AS varchar(5)), 1, 1)",
		"SUBSTRING(UPPER(v), 1, 1)",
		"TRIM(v)",
		"TRIM(u)",
		"TRIM(NULL)",
		"TRIM(CONVERT(varchar(10), f))",
		"CHARINDEX(u, v)",
		"CHARINDEX('a', v, 2)",
		"CHARINDEX('a', v, NULL)",
		"PATINDEX('%a%', v)",
		"PATINDEX(NULL, v)",
		"STUFF(v, 1, 1, 'x')",
		"STUFF(v, 1, 1, n)",
		"TRANSLATE(v, 'a', 'b')",
		"STRING_ESCAPE(v, 'json')",
		"STRING_ESCAPE(NULL, 'json')",
		"COMPRESS(v)",
		"HASHBYTES('SHA1', v)",
		"ISJSON(v)",
		"STR(r, 8, 1)",
		"STR(1.5, n, n)",
		"STR(1.5, CAST(8 AS tinyint), CAST(1 AS bigint))",
		"DATEADD(day, 1, dd)",
		"DATEADD(day, p, dd)",
		"DATEADD(day, f, dd)",
		"DATEADD(day, r, dd)",
		"DATEADD(day, mo, dd)",
		"DATEADD(day, CAST(1 AS bigint), dd)",
		"DATETRUNC(month, dd)",
		"DATETRUNC(month, CAST('2026-03-06' AS datetime2))",
		"EOMONTH(dd)",
		"EOMONTH(CAST('2026-03-06' AS datetime))",
		"EOMONTH(dd, 1)",
		"ISNUMERIC(v)",
		"ISNUMERIC(n)",
		"ISNUMERIC(CAST('2026-03-06' AS datetime))",
		"ISNUMERIC(CAST('2026-03-06' AS smalldatetime))",
		"ISNUMERIC(g)",
	}
	for _, rows := range []bool{false, true} {
		b := argRefusedBackend(t, rows)
		for _, expr := range cases {
			if _, _, err := runAllRows(b, "SELECT "+expr+" FROM ta"); err != nil {
				t.Errorf("rows %v, %s: %v", rows, expr, err)
			}
		}
	}
}
