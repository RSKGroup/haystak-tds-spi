// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// Each type is SQL Server 2022's SQL_VARIANT_PROPERTY BaseType, Precision and Scale of the same expression: a CASE and a COALESCE give every branch the highest of their types (a decimal beside a whole number takes the larger scale and the larger count of digits before the point, and past 38 digits keeps those digits and gives up scale), an ISNULL the type of its first argument (SQL Server folds a constant CAST(NULL AS int) beside a decimal to one digit, which a column does not, so that one is left out).
var commonTypeCases = []struct {
	expr        string
	kind        types.Kind
	prec, scale int
}{
	{"CASE WHEN 1 = 1 THEN CAST(1.5 AS decimal(10,2)) ELSE 0 END", types.Decimal, 10, 2},
	{"CASE WHEN 1 = 1 THEN CAST(1.5 AS decimal(10,2)) ELSE CAST(2 AS int) END", types.Decimal, 12, 2},
	{"CASE WHEN 1 = 1 THEN CAST(1.5 AS decimal(10,2)) ELSE CAST(2 AS bigint) END", types.Decimal, 21, 2},
	{"CASE WHEN 1 = 1 THEN 1 ELSE 2.5 END", types.Decimal, 2, 1},
	{"CASE WHEN 1 = 1 THEN 12 ELSE 2.5 END", types.Decimal, 3, 1},
	{"CASE WHEN 1 = 1 THEN 1 ELSE 12345.678 END", types.Decimal, 8, 3},
	{"CASE WHEN 1 = 1 THEN CAST(1.5 AS decimal(10,2)) ELSE CAST(2.123 AS decimal(12,5)) END", types.Decimal, 13, 5},
	{"CASE WHEN 1 = 1 THEN CAST(2.123 AS decimal(12,5)) ELSE CAST(1.5 AS decimal(10,2)) END", types.Decimal, 13, 5},
	{"CASE WHEN 1 = 1 THEN 1 WHEN 2 = 2 THEN 2.5 ELSE 3.125 END", types.Decimal, 4, 3},
	{"CASE WHEN 1 = 1 THEN CAST(1.5 AS decimal(38,10)) ELSE CAST(2.123 AS decimal(38,2)) END", types.Decimal, 38, 2},
	{"CASE WHEN 1 = 1 THEN CAST(1.5 AS decimal(30,20)) ELSE CAST(2.123 AS decimal(30,2)) END", types.Decimal, 38, 10},
	{"CASE WHEN 1 = 1 THEN CAST(1.5 AS decimal(36,30)) ELSE CAST(2.123 AS decimal(36,2)) END", types.Decimal, 38, 4},
	{"CASE WHEN 1 = 1 THEN CAST(1.5555 AS decimal(38,4)) ELSE CAST(2.123456 AS decimal(38,0)) END", types.Decimal, 38, 0},
	{"CASE WHEN 1 = 1 THEN CAST(1.5 AS decimal(10,2)) ELSE CAST(2.5 AS float) END", types.Float64, 0, 0},
	{"CASE WHEN 1 = 1 THEN 1 ELSE CAST(2.5 AS float) END", types.Float64, 0, 0},
	{"CASE WHEN 1 = 1 THEN ROUND(CAST(1.555 AS decimal(10,3)), 2) ELSE 0 END", types.Decimal, 10, 3},
	{"CASE WHEN 1 = 1 THEN 1 ELSE CAST(2 AS decimal(5,0)) / 3 END", types.Decimal, 11, 6},
	{"CASE WHEN 1 = 1 THEN CASE WHEN 1 = 1 THEN 1 ELSE 2.5 END ELSE 3.125 END", types.Decimal, 4, 3},
	{"IIF(1 = 1, CAST(1.5 AS decimal(10,2)), 0)", types.Decimal, 10, 2},
	{"IIF(1 = 1, 1, 2.5)", types.Decimal, 2, 1},
	{"CASE WHEN 1 = 2 THEN CAST(1.5 AS decimal(10,2)) ELSE 0 END", types.Decimal, 10, 2},
	{"CASE WHEN 1 = 2 THEN CAST(1.5 AS decimal(10,2)) ELSE CAST(2 AS int) END", types.Decimal, 12, 2},
	{"CASE WHEN 1 = 2 THEN CAST(1.5 AS decimal(10,2)) ELSE CAST(2 AS bigint) END", types.Decimal, 21, 2},
	{"CASE WHEN 1 = 2 THEN 1 ELSE 2.5 END", types.Decimal, 2, 1},
	{"CASE WHEN 1 = 2 THEN 12 ELSE 2.5 END", types.Decimal, 3, 1},
	{"CASE WHEN 1 = 2 THEN 1 ELSE 12345.678 END", types.Decimal, 8, 3},
	{"CASE WHEN 1 = 2 THEN CAST(1.5 AS decimal(10,2)) ELSE CAST(2.123 AS decimal(12,5)) END", types.Decimal, 13, 5},
	{"CASE WHEN 1 = 2 THEN CAST(2.123 AS decimal(12,5)) ELSE CAST(1.5 AS decimal(10,2)) END", types.Decimal, 13, 5},
	{"CASE WHEN 1 = 2 THEN 1 WHEN 2 = 2 THEN 2.5 ELSE 3.125 END", types.Decimal, 4, 3},
	{"CASE WHEN 1 = 2 THEN CAST(1.5 AS decimal(38,10)) ELSE CAST(2.123 AS decimal(38,2)) END", types.Decimal, 38, 2},
	{"CASE WHEN 1 = 2 THEN CAST(1.5 AS decimal(30,20)) ELSE CAST(2.123 AS decimal(30,2)) END", types.Decimal, 38, 10},
	{"CASE WHEN 1 = 2 THEN CAST(1.5 AS decimal(36,30)) ELSE CAST(2.123 AS decimal(36,2)) END", types.Decimal, 38, 4},
	{"CASE WHEN 1 = 2 THEN CAST(1.5555 AS decimal(38,4)) ELSE CAST(2.123456 AS decimal(38,0)) END", types.Decimal, 38, 0},
	{"CASE WHEN 1 = 2 THEN CAST(1.5 AS decimal(10,2)) ELSE CAST(2.5 AS float) END", types.Float64, 0, 0},
	{"CASE WHEN 1 = 2 THEN 1 ELSE CAST(2.5 AS float) END", types.Float64, 0, 0},
	{"CASE WHEN 1 = 2 THEN ROUND(CAST(1.555 AS decimal(10,3)), 2) ELSE 0 END", types.Decimal, 10, 3},
	{"CASE WHEN 1 = 2 THEN 1 ELSE CAST(2 AS decimal(5,0)) / 3 END", types.Decimal, 11, 6},
	{"CASE WHEN 1 = 2 THEN CASE WHEN 1 = 1 THEN 1 ELSE 2.5 END ELSE 3.125 END", types.Decimal, 4, 3},
	{"IIF(1 = 2, CAST(1.5 AS decimal(10,2)), 0)", types.Decimal, 10, 2},
	{"IIF(1 = 2, 1, 2.5)", types.Decimal, 2, 1},
	{"CASE 2 WHEN 1 THEN CAST(1.5 AS decimal(10,2)) WHEN 2 THEN 7 ELSE 0 END", types.Decimal, 10, 2},
	{"CASE 3 WHEN 1 THEN CAST(1.5 AS decimal(10,2)) WHEN 2 THEN 7 ELSE 0 END", types.Decimal, 10, 2},
	{"CASE WHEN 1 = 2 THEN NULL ELSE 2.5 END", types.Decimal, 2, 1},
	{"CASE WHEN 1 = 2 THEN CAST(NULL AS decimal(10,3)) ELSE 7 END", types.Decimal, 10, 3},
	{"CASE WHEN 1 = 1 THEN CAST(1 AS int) ELSE CAST(5000000000 AS bigint) END", types.Int64, 0, 0},
	{"CASE WHEN 1 = 1 THEN 1 ELSE 2.5 END * 2", types.Decimal, 4, 1},
	{"CASE WHEN 1 = 1 THEN 1 ELSE 2.50 END + CAST(1 AS decimal(5,2))", types.Decimal, 6, 2},
	{"COALESCE(CAST(NULL AS decimal(10,2)), 0)", types.Decimal, 10, 2},
	{"COALESCE(CAST(NULL AS decimal(10,2)), CAST(0 AS int))", types.Decimal, 12, 2},
	{"COALESCE(CAST(3 AS int), 2.5)", types.Decimal, 11, 1},
	{"COALESCE(CAST(NULL AS bigint), 2.5)", types.Decimal, 20, 1},
	{"COALESCE(NULL, NULL, CAST(7 AS int), 2.50)", types.Decimal, 12, 2},
	{"COALESCE(CAST(NULL AS decimal(10,2)), CAST(2.123 AS decimal(12,5)))", types.Decimal, 13, 5},
	{"COALESCE(CAST(1.5 AS decimal(10,2)), CAST(2.123 AS decimal(12,5)))", types.Decimal, 13, 5},
	{"COALESCE(CAST(NULL AS int), CAST(2.5 AS float))", types.Float64, 0, 0},
	{"COALESCE(CAST(4 AS int), CAST(2.5 AS float))", types.Float64, 0, 0},
	{"COALESCE(CAST(NULL AS decimal(38,10)), CAST(2.123 AS decimal(38,2)))", types.Decimal, 38, 2},
	{"COALESCE(NULL, 2.5)", types.Decimal, 2, 1},
	{"ISNULL(CAST(NULL AS decimal(10,3)), 0)", types.Decimal, 10, 3},
	{"ISNULL(CAST(1.5 AS decimal(10,3)), 0)", types.Decimal, 10, 3},
	{"ISNULL(CAST(NULL AS decimal(10,3)), CAST(1.5 AS decimal(10,5)))", types.Decimal, 10, 3},
	{"ISNULL(CAST(NULL AS decimal(5,2)), CAST(2.555 AS decimal(5,3)))", types.Decimal, 5, 2},
	{"ISNULL(CAST(NULL AS decimal(5,2)), CAST(-2.555 AS decimal(5,3)))", types.Decimal, 5, 2},
	{"ISNULL(CAST(NULL AS decimal(10,2)), CAST(7 AS int))", types.Decimal, 10, 2},
	{"ISNULL(NULL, 2.5)", types.Decimal, 2, 1},
	{"ISNULL(CAST(NULL AS int), 2.5)", types.Int32, 0, 0},
	{"ISNULL(CAST(NULL AS int), -2.9)", types.Int32, 0, 0},
	{"ISNULL(CAST(NULL AS bigint), 5)", types.Int64, 0, 0},
	{"ISNULL(CAST(NULL AS float), 2.5)", types.Float64, 0, 0},
	{"ISNULL(CAST(NULL AS float), CAST(1 AS decimal(3,1)))", types.Float64, 0, 0},
	{"ISNULL(CAST(5 AS int), 2.5)", types.Int32, 0, 0},
	{"NULLIF(CAST(2.5 AS decimal(10,2)), 0)", types.Decimal, 10, 2},
	{"NULLIF(CAST(5 AS int), 2.5)", types.Int32, 0, 0},
}

func TestACaseOrCoalesceHasTheTypeSQLServerGivesIt(t *testing.T) {
	for _, c := range commonTypeCases {
		rs, err := queryText("SELECT " + c.expr)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		got := rs.Columns()[0].Type
		collect(t, rs)
		if got.Kind != c.kind || (c.kind == types.Decimal && (got.Precision != c.prec || got.Scale != c.scale)) {
			t.Errorf("%s: kind %v (%d,%d), want kind %v (%d,%d)", c.expr, got.Kind, got.Precision, got.Scale, c.kind, c.prec, c.scale)
		}
	}
}

// Each answer is SQL Server 2022's for the same statement over the same rows (the decimal columns of decimalColumnRows).
var commonTypeRowCases = []struct{ sql, want string }{
	{"SELECT id, ISNULL(mn, 0) AS a, COALESCE(mn, 0) AS b, CASE WHEN mn IS NULL THEN 0 ELSE mn END AS c, CASE WHEN id = 2 THEN price ELSE 0 END AS d FROM D ORDER BY id", "1|-2.500|-2.500|-2.500|0.00 ; 2|0.000|0.000|0.000|5.01 ; 3|7.125|7.125|7.125|0.00"},
	{"SELECT id, CASE WHEN price > 5 THEN price ELSE 0 END AS c, ISNULL(mn, 0) AS i, COALESCE(mn, price) AS k FROM D ORDER BY id", "1|19.99|-2.500|-2.500 ; 2|5.01|0.000|5.010 ; 3|0.00|7.125|7.125"},
	{"SELECT id, ISNULL(mn, price) AS a, ISNULL(price, mn) AS b, COALESCE(price, mn) AS c, CASE WHEN id = 2 THEN mn ELSE price END AS d FROM D ORDER BY id", "1|-2.500|19.99|19.990|19.990 ; 2|5.010|5.01|5.010|NULL ; 3|7.125|0.50|0.500|0.500"},
	{"SELECT id, CASE WHEN n > 6 THEN n ELSE price END AS a, COALESCE(NULL, n, price) AS b, ISNULL(NULL, price) AS c FROM D ORDER BY id", "1|19.99|5.00|19.99 ; 2|7.00|7.00|5.01 ; 3|9.00|9.00|0.50"},
	{"SELECT SUM(CASE WHEN id > 1 THEN price ELSE 0 END) AS s, AVG(CASE WHEN id > 1 THEN price ELSE 0 END) AS a, MIN(CASE WHEN id > 1 THEN price ELSE 0 END) AS mi, MAX(CASE WHEN id > 1 THEN price ELSE 0 END) AS ma FROM D", "5.51|1.836666|0.00|5.01"},
	{"SELECT SUM(ISNULL(mn, 0)) AS s, AVG(COALESCE(mn, 0)) AS a FROM D", "4.625|1.541666"},
	{"SELECT CASE WHEN id = 1 THEN 'a' ELSE 'b' END AS g, SUM(CASE WHEN n > 5 THEN price ELSE 0 END) AS s FROM D GROUP BY CASE WHEN id = 1 THEN 'a' ELSE 'b' END ORDER BY g", "a|0.00 ; b|5.51"},
	{"SELECT id FROM D WHERE ISNULL(mn, 0) > 0 ORDER BY id", "3"},
	{"SELECT id FROM D WHERE CASE WHEN id = 2 THEN price ELSE 0 END > 1 ORDER BY id", "2"},
	{"SELECT id FROM D ORDER BY ISNULL(mn, 99), id", "1 ; 3 ; 2"},
	{"SELECT id, x FROM (SELECT id, ISNULL(mn, 0) AS x FROM D) q ORDER BY id", "1|-2.500 ; 2|0.000 ; 3|7.125"},
	{"SELECT id, x * 2 AS y, CAST(x AS varchar(20)) AS z FROM (SELECT id, CASE WHEN id = 2 THEN 1 ELSE price END AS x FROM D) q ORDER BY id", "1|39.98|19.99 ; 2|2.00|1.00 ; 3|1.00|0.50"},
	{"SELECT id, ISNULL(n, price) AS a, ISNULL(CASE WHEN id = 2 THEN NULL ELSE n END, price) AS b FROM D ORDER BY id", "1|5|5 ; 2|7|5 ; 3|9|9"},
	{"SELECT id, IIF(n > 6, price, 0) AS a, IIF(n > 6, 1, price) AS b FROM D ORDER BY id", "1|0.00|19.99 ; 2|5.01|1.00 ; 3|0.50|1.00"},
	{"SELECT id, price + CASE WHEN id = 2 THEN 1 ELSE 0.5 END AS a, ISNULL(mn, 0) * 2 AS b FROM D ORDER BY id", "1|20.49|-5.000 ; 2|6.01|0.000 ; 3|1.00|14.250"},
	{"SELECT x FROM (SELECT CASE WHEN id = 1 THEN 1 ELSE 2.5 END AS x FROM D) q UNION ALL SELECT 3", "1.0 ; 2.5 ; 2.5 ; 3.0"},
	{"SELECT id, CAST(ISNULL(mn, 0) AS varchar(20)) AS a, CONVERT(varchar(20), CASE WHEN id = 3 THEN price ELSE n END) AS b FROM D ORDER BY id", "1|-2.500|5.00 ; 2|0.000|7.00 ; 3|7.125|0.50"},
	{"SELECT DISTINCT CASE WHEN n > 5 THEN 1 ELSE 2.5 END AS x FROM D ORDER BY x", "1.0 ; 2.5"},
	{"SELECT id, NULLIF(price, 0.5) AS a, NULLIF(n, 7) AS b, NULLIF(n, 7.5) AS c FROM D ORDER BY id", "1|19.99|5|5 ; 2|5.01|NULL|7 ; 3|NULL|9|9"},
	{"SELECT id, CASE WHEN id = 1 THEN CAST(1.5 AS float) ELSE price END AS a, CASE WHEN id = 1 THEN n ELSE price END AS b FROM D ORDER BY id", "1|1.5|5.00 ; 2|5.01|5.01 ; 3|0.5|0.50"},
	{"SELECT id, CASE n WHEN 5 THEN price WHEN 7 THEN n ELSE 0 END AS a FROM D ORDER BY id", "1|19.99 ; 2|7.00 ; 3|0.00"},
	{"SELECT id, COALESCE(NULLIF(n, 7), mn, 0) AS a FROM D ORDER BY id", "1|5.000 ; 2|0.000 ; 3|9.000"},
}

func TestAChosenBranchHasTheCommonTypeOverRows(t *testing.T) {
	for _, c := range commonTypeRowCases {
		rs, err := queryText(strings.ReplaceAll(c.sql, "FROM D", "FROM "+decimalColumnRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// Each error is SQL Server 2022's for the same statement: an ISNULL converts its replacement to the type of its first argument, and one that does not fit raises 8115 and a text that is no number 8114.
func TestAnIsnullReplacementThatDoesNotFitItsFirstArgumentIsAnError(t *testing.T) {
	cases := []struct {
		sql    string
		number int
		text   string
	}{
		{"SELECT ISNULL(CAST(NULL AS decimal(3,2)), 1000)", 8115, "Arithmetic overflow error converting int to data type numeric."},
		{"SELECT ISNULL(CAST(NULL AS decimal(3,2)), CAST(1000 AS bigint))", 8115, "Arithmetic overflow error converting bigint to data type numeric."},
		{"SELECT ISNULL(CAST(NULL AS decimal(3,2)), 5000000000)", 8115, "Arithmetic overflow error converting numeric to data type numeric."},
		{"SELECT ISNULL(CAST(NULL AS decimal(3,2)), 2147483648)", 8115, "Arithmetic overflow error converting numeric to data type numeric."},
		{"SELECT ISNULL(CAST(NULL AS decimal(3,2)), CAST(10.5 AS decimal(10,2)))", 8115, "Arithmetic overflow error converting numeric to data type numeric."},
		{"SELECT ISNULL(CAST(NULL AS decimal(3,2)), CAST(1000.5 AS float))", 8115, "Arithmetic overflow error converting float to data type numeric."},
		{"SELECT ISNULL(CAST(NULL AS decimal(5,2)), 'x')", 8114, "Error converting data type varchar to numeric."},
		{"SELECT ISNULL(CAST(NULL AS decimal(3,2)), '1000')", 8115, "Arithmetic overflow error converting varchar to data type numeric."},
		{"SELECT ISNULL(CAST(NULL AS int), CAST(5000000000 AS bigint))", 8115, "Arithmetic overflow error converting expression to data type int."},
		{"SELECT ISNULL(CAST(NULL AS int), 5000000000.5)", 8115, "Arithmetic overflow error converting expression to data type int."},
		{"SELECT ISNULL(CAST(NULL AS bigint), 99999999999999999999.5)", 8115, "Arithmetic overflow error converting expression to data type bigint."},
		{"SELECT x FROM (VALUES (CAST(NULL AS decimal(3,2))), (CAST(1.5 AS decimal(3,2)))) v(x) CROSS JOIN (VALUES (1000)) w(y) WHERE ISNULL(x, y) > 0", 8115, "Arithmetic overflow error converting int to data type numeric."},
	}
	for _, c := range cases {
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s: error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

// A replacement that fits is converted, and the first argument is never touched: no error where the first argument has a value.
func TestAnIsnullThatNeedsNoReplacementRaisesNothing(t *testing.T) {
	for sql, want := range map[string]string{
		"SELECT ISNULL(CAST(1.25 AS decimal(3,2)), 1000)":                         "1.25",
		"SELECT ISNULL(CAST(5 AS int), CAST(5000000000 AS bigint))":               "5",
		"SELECT ISNULL(CAST(NULL AS decimal(3,2)), CAST(9.99 AS float))":          "9.99",
		"SELECT ISNULL(CAST(NULL AS decimal(3,2)), CAST(NULL AS bigint))":         "NULL",
		"SELECT COALESCE(CAST(NULL AS decimal(3,2)), CAST(NULL AS decimal(5,1)))": "NULL",
	} {
		if got := rowText(qry(t, sql)); got != want {
			t.Errorf("%s = %s, want %s", sql, got, want)
		}
	}
}

// The aggregate of a CASE over a decimal column is a decimal, as SQL Server types it: SUM is numeric(38,s) and AVG numeric(38,max(6,s)), where the whole number branch made the cells mixed and the sum a float.
func TestAnAggregateOfACaseOverADecimalIsADecimal(t *testing.T) {
	cases := []struct {
		sql         string
		prec, scale int
	}{
		{"SELECT SUM(CASE WHEN id > 1 THEN price ELSE 0 END) FROM D", 38, 2},
		{"SELECT AVG(CASE WHEN id > 1 THEN price ELSE 0 END) FROM D", 38, 6},
		{"SELECT MAX(CASE WHEN id > 1 THEN price ELSE 0 END) FROM D", 10, 2},
		{"SELECT SUM(ISNULL(mn, 0)) FROM D", 38, 3},
		{"SELECT SUM(COALESCE(mn, 0)) FROM D", 38, 3},
		{"SELECT SUM(CASE WHEN id > 1 THEN price ELSE 0.0000 END) FROM D", 38, 4},
		{"SELECT SUM(CASE WHEN id = 1 THEN 0 ELSE price END) FROM D", 38, 2},
		{"SELECT SUM(IIF(id = 1, 0, mn)) FROM D", 38, 3},
		{"SELECT SUM(ISNULL(CASE WHEN id = 1 THEN NULL ELSE mn END, 0)) FROM D", 38, 3},
	}
	for _, c := range cases {
		rs, err := queryText(strings.ReplaceAll(c.sql, "FROM D", "FROM "+decimalColumnRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		got := rs.Columns()[0].Type
		collect(t, rs)
		if got.Kind != types.Decimal || got.Precision != c.prec || got.Scale != c.scale {
			t.Errorf("%s: kind %v (%d,%d), want decimal (%d,%d)", c.sql, got.Kind, got.Precision, got.Scale, c.prec, c.scale)
		}
	}
}
