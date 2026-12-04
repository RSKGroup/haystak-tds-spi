// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const decimalRows = "(VALUES (1, 1.50),(2, 2.50),(3, 2.50),(4, 10.25),(5, NULL)) AS v(id, d)"

// A decimal literal is held exactly, and everything that reads a value reads it as it read the float it was: each answer is SQL Server 2022's for the same statement over the same VALUES.
var decimalConsumerCases = []struct{ sql, want string }{
	{"SELECT SUM(d), COUNT(d), MIN(d), MAX(d) FROM D", "16.75|4|1.50|10.25"},
	{"SELECT id FROM D WHERE d > 2 ORDER BY d DESC, id", "4 ; 2 ; 3"},
	{"SELECT DISTINCT d FROM D ORDER BY d", "NULL ; 1.50 ; 2.50 ; 10.25"},
	{"SELECT d, COUNT(*) AS c FROM D GROUP BY d ORDER BY d", "NULL|1 ; 1.50|1 ; 2.50|2 ; 10.25|1"},
	{"SELECT id FROM D WHERE d = 2.5 ORDER BY id", "2 ; 3"},
	{"SELECT id FROM D WHERE d BETWEEN 2 AND 3 ORDER BY id", "2 ; 3"},
	{"SELECT id FROM D WHERE d IN (2.5, 1.5) ORDER BY id", "1 ; 2 ; 3"},
	{"SELECT id, d * 2 AS x FROM D ORDER BY id", "1|3.00 ; 2|5.00 ; 3|5.00 ; 4|20.50 ; 5|NULL"},
	{"SELECT id, CASE WHEN d > 2 THEN d ELSE 0.00 END AS x FROM D ORDER BY id", "1|0.00 ; 2|2.50 ; 3|2.50 ; 4|10.25 ; 5|0.00"},
	{"SELECT id, d + (SELECT MAX(d) FROM D) AS x FROM D ORDER BY id", "1|11.75 ; 2|12.75 ; 3|12.75 ; 4|20.50 ; 5|NULL"},
	{"SELECT id, ROUND(d / 3, 2) AS x FROM D ORDER BY id", "1|0.500000 ; 2|0.830000 ; 3|0.830000 ; 4|3.420000 ; 5|NULL"},
	{"SELECT id, CAST(d AS int) AS x, CAST(d AS varchar(10)) AS y FROM D ORDER BY id", "1|1|1.50 ; 2|2|2.50 ; 3|2|2.50 ; 4|10|10.25 ; 5|NULL|NULL"},
	{"SELECT amount * 1.5 FROM sales ORDER BY amount", "7.5 ; 15.0 ; 30.0 ; 45.0"},
	{"SELECT id, d / (id * 1.0) AS x FROM D ORDER BY id", "1|1.5000000000000000 ; 2|1.2500000000000000 ; 3|0.8333333333333333 ; 4|2.5625000000000000 ; 5|NULL"},
	{"SELECT TOP 2 id FROM D ORDER BY d * -1, id", "5 ; 4"},
	{"SELECT id, ISNULL(d, 0.00) AS x, COALESCE(d, 9.99) AS y FROM D ORDER BY id", "1|1.50|1.50 ; 2|2.50|2.50 ; 3|2.50|2.50 ; 4|10.25|10.25 ; 5|0.00|9.99"},
	{"SELECT id FROM D WHERE d * 2 > 5.00 ORDER BY id", "4"},
	{"SELECT x.s FROM (SELECT d * 2 AS s FROM D) x WHERE x.s IS NOT NULL ORDER BY x.s", "3.00 ; 5.00 ; 5.00 ; 20.50"},
	{"SELECT id, d + 0.5 AS x FROM D WHERE d IS NOT NULL ORDER BY d + 0.5 DESC, id", "4|10.75 ; 2|3.00 ; 3|3.00 ; 1|2.00"},
}

func TestADecimalLiteralKeepsItsScaleThroughEveryReader(t *testing.T) {
	for _, c := range decimalConsumerCases {
		sql := strings.ReplaceAll(c.sql, "FROM D", "FROM "+decimalRows)
		rs, err := queryText(sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestADecimalExpressionIsADecimalColumn(t *testing.T) {
	cases := []struct {
		sql         string
		prec, scale int
	}{
		{"SELECT 2.675", 4, 3},
		{"SELECT -2.50", 3, 2},
		{"SELECT 5 / 2.0", 8, 6},
		{"SELECT 10 * 2.50", 6, 2},
		{"SELECT CAST(2.345 AS decimal(10,2))", 10, 2},
		{"SELECT CAST(2.5 AS decimal)", 18, 0},
		{"SELECT ROUND(2.675, 2)", 4, 3},
		{"SELECT ABS(-2.50)", 3, 2},
		{"SELECT SIGN(0.50)", 3, 2},
		{"SELECT POWER(2.5, 2)", 38, 1},
		{"SELECT 2.50 + 1", 4, 2},
		{"SELECT amount * 1.5 FROM sales", 22, 1},
	}
	for _, c := range cases {
		rs, err := engine.Query(context.Background(), inmem.New(), c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		col := rs.Columns()[0].Type
		if col.Kind != types.Decimal || col.Precision != c.prec || col.Scale != c.scale {
			t.Errorf("%s: column is kind %v numeric(%d,%d), want numeric(%d,%d)", c.sql, col.Kind, col.Precision, col.Scale, c.prec, c.scale)
		}
		for _, row := range collect(t, rs) {
			if _, ok := row[0].(sqlvalue.Decimal); !ok && row[0] != nil {
				t.Errorf("%s: the cell is %#v, want a decimal", c.sql, row[0])
			}
		}
	}
}

func TestADecimalBesideAFloatOrATextStaysAFloat(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT 2.50 * CAST(2 AS float)", "5"},
		{"SELECT CAST(2 AS float) + 0.5", "2.5"},
	}
	for _, c := range cases {
		if got := rowText(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %s, want %s", c.sql, got, c.want)
		}
	}
}

// Each error is SQL Server 2022's for the same statement: 8115 where a decimal result does not fit its type, 8134 for a zero divisor.
func TestADecimalThatSQLServerCannotHoldRaisesItsError(t *testing.T) {
	cases := []struct {
		sql    string
		number int
		text   string
	}{
		{"SELECT ROUND(9.99, 1)", 8115, "Arithmetic overflow error converting expression to data type numeric."},
		{"SELECT ROUND(0.5, 0)", 8115, "Arithmetic overflow error converting expression to data type numeric."},
		{"SELECT 5.5 / 0.0", 8134, "Divide by zero error encountered."},
		{"SELECT 5.5 % 0.0", 8134, "Divide by zero error encountered."},
		{"SELECT 5.5 / (1 - 1)", 8134, "Divide by zero error encountered."},
		{"SELECT 5 / 0.0", 8134, "Divide by zero error encountered."},
		{"SELECT x % y FROM (VALUES (CAST(5.5 AS decimal(5,1)), CAST(0 AS decimal(5,1)))) v(x, y)", 8134, "Divide by zero error encountered."},
		{"SELECT x / 0.0 FROM (VALUES (CAST(5.5 AS decimal(5,1)))) v(x)", 8134, "Divide by zero error encountered."},
		{"SELECT 9999999999999999999999999999999999999.0 * 2.5", 8115, "Arithmetic overflow error converting expression to data type numeric."},
		{"SELECT POWER(99999999.9, 9)", 8115, "Arithmetic overflow error converting float to data type numeric."},
		{"SELECT SUM(x) FROM (VALUES (CAST('99999999999999999999999999999999999999' AS decimal(38,0))), (CAST(1 AS decimal(38,0)))) v(x)", 8115, "Arithmetic overflow error converting expression to data type numeric."},
		{"SELECT CAST(12.345 AS decimal(3,2))", 8115, "Arithmetic overflow error converting numeric to data type numeric."},
		{"SELECT CAST(1000 AS decimal(3,2))", 8115, "Arithmetic overflow error converting int to data type numeric."},
		{"SELECT CAST('abc' AS decimal(3,2))", 8114, "Error converting data type varchar to numeric."},
		{"SELECT CAST(CAST(1 AS bit) AS decimal(1,1))", 8115, "Arithmetic overflow error converting tinyint to data type numeric."},
		{"SELECT CAST('1000' AS decimal(3,2))", 8115, "Arithmetic overflow error converting varchar to data type numeric."},
	}
	for _, c := range cases {
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s: error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

// A NULL operand answers NULL before any error, as SQL Server does.
func TestADecimalErrorIsNotRaisedForANull(t *testing.T) {
	for _, sql := range []string{
		"SELECT x / y FROM (VALUES (CAST(5.5 AS decimal(5,1)), CAST(NULL AS decimal(5,1)))) v(x, y)",
		"SELECT x / 0.0 FROM (VALUES (CAST(NULL AS decimal(5,1)))) v(x)",
		"SELECT CAST(CAST(NULL AS decimal(5,1)) AS decimal(3,2))",
		"SELECT AVG(x) FROM (VALUES (CAST(1 AS decimal(5,1)))) v(x) WHERE x > 5",
	} {
		if rows := qry(t, sql); rows[0][0] != nil {
			t.Errorf("%s = %#v, want NULL", sql, rows[0][0])
		}
	}
}

func TestADecimalLiteralPastTheLimitsOfADecimalIsError1007(t *testing.T) {
	_, err := runToError("SELECT 123456789012345678901234567890.1234567890 + 1")
	var num interface{ SQLNumber() int }
	want := "The number '123456789012345678901234567890.1234567890' is out of the range for numeric representation (maximum precision 38)."
	if err == nil || !errors.As(err, &num) || num.SQLNumber() != 1007 || err.Error() != want {
		t.Errorf("a literal of 40 digits: error %v, want Msg 1007 %s", err, want)
	}
}
