// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A hex literal is a varbinary of its bytes (at least one byte long), and a cast to a binary or a varbinary has the length it names; each type is SQL Server 2022's for the same statement.
func TestAHexLiteralIsAVarbinaryOfItsBytes(t *testing.T) {
	cases := []struct {
		expr, name string
		maxLen     int
	}{
		{"0x10", "varbinary", 1},
		{"0x", "varbinary", 1},
		{"0x0", "varbinary", 1},
		{"0xabc", "varbinary", 2},
		{"0X1F", "varbinary", 1},
		{"0x0000000000000000000000000000000000000001", "varbinary", 20},
		{"0x10 + 0x20", "varbinary", 2},
		{"0x10 + 0x20 + 0x30", "varbinary", 3},
		{"CAST(0x10 AS varbinary(4)) + CAST(0x20 AS binary(3))", "varbinary", 7},
		{"CAST(0x10 AS binary(4)) + CAST(0x20 AS binary(3))", "binary", 7},
		{"CAST(0x10 AS varbinary(8000)) + CAST(0x20 AS varbinary(8000))", "varbinary", 8000},
		{"CAST(0x10 AS varbinary(max)) + 0x20", "varbinary", -1},
		{"CAST(0x10 AS binary(4))", "binary", 4},
		{"CAST(1 AS varbinary(2))", "varbinary", 2},
		{"SUBSTRING(0x414243, 2, 1)", "varbinary", 1},
		{"SUBSTRING(0x414243, 2, 5)", "varbinary", 3},
		{"ISNULL(CAST(NULL AS varbinary(1)), 0x2000)", "varbinary", 1},
		{"COALESCE(CAST(NULL AS varbinary(4)), 0x2000)", "varbinary", 4},
		{"CASE WHEN 1 = 0 THEN 0x10 ELSE 0x2000 END", "varbinary", 2},
		{"CASE WHEN @@SPID = 0 THEN CAST(0x10 AS binary(4)) ELSE 0x20 END", "varbinary", 4},
	}
	for _, c := range cases {
		rs, err := queryText("SELECT " + c.expr)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		col := rs.Columns()[0]
		collect(t, rs)
		if col.Type.Kind != types.Bytes || col.Type.Name != c.name || col.Type.MaxLen != c.maxLen {
			t.Errorf("%s: type kind %v %s(%d), want %s(%d)", c.expr, col.Type.Kind, col.Type.Name, col.Type.MaxLen, c.name, c.maxLen)
		}
	}
}

func binaryRowsText(rows [][]any) string {
	var out []string
	for _, r := range rows {
		var cells []string
		for _, v := range r {
			cells = append(cells, printed(v))
		}
		out = append(out, strings.Join(cells, "|"))
	}
	return strings.Join(out, " ; ")
}

// Binaries that are columns, in WHERE, ORDER BY, GROUP BY, DISTINCT, joins and windows, beside numbers and in functions; each answer is SQL Server 2022's for the same statement.
var binaryStatementCases = []struct{ sql, want string }{
	{"SELECT CONVERT(varchar(20), b, 1) AS h, b + 1 AS n FROM (VALUES (0x01), (0x0100), (CAST(NULL AS varbinary(4)))) v(b)", "0x01|2 ; 0x0100|257 ; NULL|NULL"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x10), (0x1000), (0x0F), (0x1001)) v(b) ORDER BY b, h", "0x0F ; 0x10 ; 0x1000 ; 0x1001"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x10), (0x1000), (0x0F), (0x1001)) v(b) WHERE b = 0x10 ORDER BY h", "0x10 ; 0x1000"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x10), (0x1000), (0x0F), (0x1001)) v(b) WHERE b > 0x10 ORDER BY h", "0x1001"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x10), (0x1000), (0x0F), (0x1001)) v(b) WHERE b BETWEEN 0x10 AND 0x1000 ORDER BY h", "0x10 ; 0x1000"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x10), (0x1000), (0x0F), (0x1001)) v(b) WHERE b IN (0x0F, 0x1001) ORDER BY h", "0x0F ; 0x1001"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x10), (0x1000), (0x0F), (0x1001)) v(b) WHERE b = 16 ORDER BY h", "0x10"},
	{"SELECT COUNT(*) AS c FROM (VALUES (0x10), (0x10), (0x0F)) v(b) GROUP BY b ORDER BY c", "1 ; 2"},
	{"SELECT COUNT(*) AS c FROM (VALUES (0x10), (0x1000), (0x0F)) v(b) GROUP BY b ORDER BY c", "1 ; 2"},
	{"SELECT CONVERT(varchar(20), MAX(b), 1) AS mx, CONVERT(varchar(20), MIN(b), 1) AS mn, COUNT(b) AS c FROM (VALUES (0x10), (0x1000), (0x0F)) v(b)", "0x10|0x0F|3"},
	{"SELECT DISTINCT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x10), (0x10), (0x0F)) v(b) ORDER BY h", "0x0F ; 0x10"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x10), (0x20)) v(b) UNION ALL SELECT CONVERT(varchar(20), 0x3000, 1)", "0x10 ; 0x20 ; 0x3000"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h, DATALENGTH(b) AS d FROM (SELECT 0x10 AS b UNION ALL SELECT 0x2000) u ORDER BY h", "0x10|1 ; 0x2000|2"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h, a FROM (VALUES (0x41, 1)) v(b, a)", "0x41|1"},
	{"SELECT CONVERT(varchar(20), b + 0x01, 1) AS h FROM (VALUES (0x10)) v(b)", "0x1001"},
	{"SELECT CONVERT(varchar(20), b, 2) AS h FROM (VALUES (0xAB)) v(b)", "AB"},
	{"SELECT CAST(b AS int) AS i, CAST(b AS bigint) AS l, CAST(b AS varchar(10)) AS t FROM (VALUES (0x414243)) v(b)", "4276803|4276803|ABC"},
	{"SELECT CASE WHEN b = 0x10 THEN 'a' WHEN b > 0x10 THEN 'b' ELSE 'c' END AS k FROM (VALUES (0x10), (0x11), (0x0F), (CAST(NULL AS varbinary(2)))) v(b) ORDER BY k", "a ; b ; c ; c"},
	{"SELECT CONVERT(varchar(20), ISNULL(b, 0x99), 1) AS h FROM (VALUES (0x10), (CAST(NULL AS varbinary(1)))) v(b) ORDER BY h", "0x10 ; 0x99"},
	{"SELECT LEN(b) AS l, DATALENGTH(b) AS d FROM (VALUES (0x4142), (0x), (0x2020)) v(b) ORDER BY d, l", "0|0 ; 0|2 ; 2|2"},
	{"SELECT CONVERT(varchar(20), SUBSTRING(b, 2, 2), 1) AS s FROM (VALUES (0x01020304)) v(b)", "0x0203"},
	{"SELECT TOP 1 CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x01), (0x02)) v(b) ORDER BY b DESC", "0x02"},
	{"SELECT COUNT(*) AS c FROM (VALUES (0x10), (0x20), (0x30)) v(b) WHERE b >= 0x20", "2"},
	{"SELECT COUNT(*) AS c FROM (VALUES (0x10), (0x20), (0x30)) v(b) WHERE b <> 0x20", "2"},
	{"SELECT COUNT(*) AS c FROM (VALUES (0x10), (0x20), (0x30)) v(b) WHERE b + 0 > 16", "2"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x10), (0x20)) v(b) WHERE b IN (0x20, 0x30) ORDER BY h", "0x20"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x10), (0x20)) v(b) WHERE b NOT IN (0x20, 0x30) ORDER BY h", "0x10"},
	{"SELECT CONVERT(varchar(20), x.b + y.b, 1) AS h FROM (VALUES (0x10)) x(b) CROSS JOIN (VALUES (0x20)) y(b)", "0x1020"},
	{"SELECT CONVERT(varchar(20), x.b, 1) AS h FROM (VALUES (0x10), (0x20)) x(b) INNER JOIN (VALUES (0x20), (0x30)) y(b) ON x.b = y.b", "0x20"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h, ROW_NUMBER() OVER (ORDER BY b DESC) AS r FROM (VALUES (0x10), (0x20), (0x30)) v(b) ORDER BY r", "0x30|1 ; 0x20|2 ; 0x10|3"},
	{"SELECT COUNT(*) AS c FROM (SELECT DISTINCT b FROM (VALUES (0x10), (0x1000), (0x0F)) v(b)) d", "2"},
	{"SELECT COUNT(DISTINCT b) AS c FROM (VALUES (0x10), (0x1000), (0x0F)) v(b)", "2"},
	{"SELECT COUNT(*) AS c FROM (SELECT b FROM (VALUES (0x10)) v(b) UNION SELECT b FROM (VALUES (0x1000)) w(b)) u", "1"},
	{"SELECT COUNT(*) AS c FROM (SELECT b FROM (VALUES (0x10), (0x20)) v(b) EXCEPT SELECT b FROM (VALUES (0x1000)) w(b)) u", "1"},
	{"SELECT COUNT(*) AS c FROM (VALUES (0x10), (0x1000)) v(b) WHERE b IN (0x10)", "2"},
	{"SELECT COUNT(*) AS c FROM (VALUES (0x10), (0x1000)) v(b) WHERE b NOT IN (0x10)", "0"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (0x10), (0x1000), (0x0F)) v(b) ORDER BY b DESC, h DESC", "0x1000 ; 0x10 ; 0x0F"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h, COUNT(*) OVER (PARTITION BY b) AS c FROM (VALUES (0x10), (0x1000), (0x0F)) v(b) ORDER BY h", "0x0F|1 ; 0x10|2 ; 0x1000|2"},
	{"SELECT x FROM (VALUES (CAST(5 AS int))) v(x) WHERE x + 0x10 > 0", "5"},
	{"SELECT x + 0x10 AS s, 0x10 + x AS t, x - 0x01 AS u, x * 0x02 AS w FROM (VALUES (CAST(5 AS int)), (CAST(NULL AS int))) v(x)", "21|21|4|10 ; NULL|NULL|NULL|NULL"},
	{"SELECT x + 0x10 AS s FROM (VALUES (CAST(5 AS bigint))) v(x)", "21"},
	{"SELECT x + 0x10 AS s FROM (VALUES (CAST(5 AS tinyint))) v(x)", "21"},
	{"SELECT x + 0x10 AS s FROM (VALUES (CAST(5 AS money))) v(x)", "5.0016"},
	{"SELECT CONVERT(varchar(20), x, 1) AS h FROM (VALUES (CAST(0x0A AS binary(4)))) v(x)", "0x0A000000"},
	{"SELECT CONVERT(varchar(20), x + 0x01, 1) AS h FROM (VALUES (CAST(0x0A AS binary(4)))) v(x)", "0x0A00000001"},
	{"SELECT DATALENGTH(x) AS d FROM (VALUES (CAST(0x0A AS binary(4)))) v(x)", "4"},
	{"SELECT DATALENGTH(x) AS d, DATALENGTH(y) AS e FROM (VALUES (CAST(5 AS int), CAST(5 AS bigint))) v(x, y)", "4|8"},
	{"SELECT DATALENGTH(x) AS d FROM (VALUES (CAST(NULL AS varbinary(4)))) v(x)", "NULL"},
	{"SELECT CASE WHEN x = 0xFFFFFFFF THEN 1 ELSE 0 END AS k FROM (VALUES (CAST(-1 AS bigint)), (CAST(4294967295 AS bigint)), (CAST(1 AS bigint))) v(x)", "0 ; 1 ; 0"},
	{"SELECT CASE WHEN 0xFFFFFFFF = x THEN 1 ELSE 0 END AS k FROM (VALUES (CAST(-1 AS bigint)), (CAST(4294967295 AS bigint)), (CAST(1 AS bigint))) v(x)", "0 ; 1 ; 0"},
	{"SELECT CASE WHEN x = 0xFFFF THEN 1 ELSE 0 END AS k FROM (VALUES (CAST(-1 AS smallint)), (CAST(1 AS smallint))) v(x)", "1 ; 0"},
	{"SELECT CASE WHEN x = 0xFFFFFFFF THEN 1 ELSE 0 END AS k FROM (VALUES (CAST(-1 AS int)), (CAST(1 AS int))) v(x)", "1 ; 0"},
	{"SELECT CASE WHEN x = 0xFF THEN 1 ELSE 0 END AS k FROM (VALUES (CAST(255 AS tinyint)), (CAST(1 AS tinyint))) v(x)", "1 ; 0"},
	{"SELECT x FROM (VALUES (CAST(-1 AS bigint)), (CAST(4294967295 AS bigint)), (CAST(1 AS bigint))) v(x) WHERE x IN (0xFFFFFFFF, 0x01) ORDER BY x", "1 ; 4294967295"},
	{"SELECT x FROM (VALUES (CAST(-1 AS bigint)), (CAST(4294967295 AS bigint)), (CAST(1 AS bigint))) v(x) WHERE x NOT IN (0xFFFFFFFF, 0x01) ORDER BY x", "-1"},
	{"SELECT CASE WHEN NULLIF(CAST(-1 AS bigint), 0xFFFFFFFF) IS NULL THEN 1 ELSE 0 END AS k", "0"},
	{"SELECT CASE WHEN NULLIF(0xB2D05E00, CAST(3000000000 AS bigint)) IS NULL THEN 1 ELSE 0 END AS k", "1"},
	{"SELECT CASE WHEN NULLIF(0xFFFFFFFF, CAST(-1 AS int)) IS NULL THEN 1 ELSE 0 END AS k", "1"},
	{"SELECT CONVERT(varchar(20), b, 1) AS h FROM (VALUES (CAST(0xB2D05E00 AS varbinary(4)))) v(b) INNER JOIN (VALUES (CAST(3000000000 AS bigint))) w(x) ON b = x", "0xB2D05E00"},
	{"SELECT UNICODE(CAST(0x4D01 AS nvarchar(5))) AS u", "333"},
	{"SELECT CONVERT(varchar(20), ISNULL(CAST(NULL AS varbinary(1)), 0x2000), 1) AS h", "0x20"},
	{"SELECT CONVERT(varchar(20), ISNULL(CAST(NULL AS varbinary(4)), 0x2000), 1) AS h", "0x2000"},
	{"SELECT CONVERT(varchar(20), SUBSTRING(0x414243, 3, 5), 1) AS h", "0x43"},
	{"SELECT CONVERT(varchar(20), SUBSTRING(0x414243, 4, 1), 1) AS h", "0x"},
	{"SELECT CONVERT(varchar(20), SUBSTRING(0x414243, 0, 2), 1) AS h", "0x41"},
	{"SELECT CASE WHEN 0x0110 = y THEN 'y' ELSE 'n' END AS k FROM (VALUES (CAST(16 AS tinyint))) v(y)", "y"},
	{"SELECT CASE WHEN y = 0x0110 THEN 'y' ELSE 'n' END AS k FROM (VALUES (CAST(16 AS tinyint))) v(y)", "y"},
	{"SELECT CASE WHEN 0x0110 > y THEN 'y' ELSE 'n' END AS k FROM (VALUES (CAST(16 AS tinyint))) v(y)", "n"},
	{"SELECT CASE WHEN 0x0110 = CAST(y AS tinyint) THEN 'y' ELSE 'n' END AS k FROM (VALUES (16)) v(y)", "y"},
	{"SELECT CASE WHEN 0x0110 = CAST(y AS smallint) THEN 'y' ELSE 'n' END AS k FROM (VALUES (16)) v(y)", "n"},
	{"SELECT CASE WHEN 0x8000 = CAST(y AS smallint) THEN 'y' ELSE 'n' END AS k FROM (VALUES (-32768)) v(y)", "y"},
}

func TestBinaryColumnsAnswerAsSQLServerDoes(t *testing.T) {
	for _, c := range binaryStatementCases {
		rs, err := queryText(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := binaryRowsText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// Each error carries the number SQL Server raises it with, which a client reads before the text.
func TestABinaryOperandErrorCarriesSQLServersNumber(t *testing.T) {
	cases := []struct {
		sql string
		num int
	}{
		{"SELECT -0x10", 403},
		{"SELECT -(0x10)", 403},
		{"SELECT 0x10 + 'a'", 402},
		{"SELECT 0x10 + CAST(1 AS bit)", 402},
		{"SELECT 0x10 & 0x01", 402},
		{"SELECT CAST(1 AS bit) * 0x0A", 8117},
		{"SELECT 0x0A * 'a'", 8117},
		{"SELECT 0x0A + 1.5", 8114},
		{"SELECT 0x0A + 1.5e0", 206},
		{"SELECT 0x0A + CAST('2026-03-06' AS date)", 402},
		{"SELECT CASE WHEN 0x10 = 16e0 THEN 1 ELSE 0 END", 206},
		{"SELECT CASE WHEN 0x10 = 16.0 THEN 1 ELSE 0 END", 8114},
		{"SELECT CASE WHEN 0x10 = CAST('2026-03-06' AS date) THEN 1 ELSE 0 END", 402},
		{"SELECT CASE WHEN CAST(16 AS real) = 0x10 THEN 1 ELSE 0 END", 206},
		{"SELECT 0x7FFFFFFFFFFFFFFF + CAST(1 AS bigint)", 8115},
		{"SELECT CAST(250 AS tinyint) + 0x10", 8115},
		{"SELECT CAST(1 AS money) / 0x00", 8134},
		{"SELECT 0x10 / 0", 8134},
		{"SELECT CASE WHEN 0xFF = CAST(-1 AS tinyint) THEN 1 ELSE 0 END", 220},
		{"SELECT CAST(0x4142 AS float)", 529},
		{"SELECT CAST(0x4142 AS text)", 529},
		{"SELECT CAST(0x4142 AS time)", 241},
		{"SELECT CAST(0x4142 AS datetimeoffset)", 241},
		{"SELECT CAST(0x4142 AS decimal)", 8114},
		{"SELECT CAST(0x7FFFFFFF00000000 AS datetime)", 210},
		{"SELECT CONVERT(varchar(10), 0x4142, 3)", 9809},
		{"SELECT SUBSTRING(0x414243, 2, -1)", 536},
		{"SELECT SUBSTRING(0x414243, 0x02, 1)", 8116},
		{"SELECT FORMAT(0x10, 'N')", 8116},
		{"SELECT PATINDEX('%B%', 0x414243)", 8116},
		{"SELECT CHARINDEX(0x42, 'ABC')", 257},
		{"SELECT ABS(0x10)", 206},
		{"SELECT POWER(2, 0x10)", 206},
		{"SELECT ROUND(2.5, 0x01)", 8116},
		{"SELECT STR(5, 0x05)", 8116},
	}
	for _, c := range cases {
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.num {
			t.Errorf("%s: error %v, want Msg %d", c.sql, err, c.num)
		}
	}
}

// An error that SQL Server raises when it compiles the statement is raised though no row reaches it.
func TestABinaryTypeClashIsRaisedWithoutARow(t *testing.T) {
	for _, c := range []struct {
		sql string
		num int
	}{
		{"SELECT 0x10 + 'a' FROM (VALUES (1)) v(x) WHERE 1 = 0", 402},
		{"SELECT ABS(0x10) FROM (VALUES (1)) v(x) WHERE 1 = 0", 206},
	} {
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.num {
			t.Errorf("%s: error %v, want Msg %d", c.sql, err, c.num)
		}
	}
}
