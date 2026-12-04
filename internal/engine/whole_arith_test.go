// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// Each error is SQL Server 2022's for the same statement: two whole numbers operate in the wider of their types, a result outside it is 8115 and a zero divisor 8134.
var wholeErrorCases = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT 1 / 0", 8134, "Divide by zero error encountered."},
	{"SELECT 1 % 0", 8134, "Divide by zero error encountered."},
	{"SELECT CAST(1 AS bigint) / 0", 8134, "Divide by zero error encountered."},
	{"SELECT CAST(7 AS int) / CAST(0 AS int)", 8134, "Divide by zero error encountered."},
	{"SELECT 7 % CAST(0 AS bigint)", 8134, "Divide by zero error encountered."},
	{"SELECT CAST(7 AS tinyint) / CAST(0 AS tinyint)", 8134, "Divide by zero error encountered."},
	{"SELECT 0 / 0", 8134, "Divide by zero error encountered."},
	{"SELECT -5 / 0", 8134, "Divide by zero error encountered."},
	{"SELECT 5000000000 / 0", 8134, "Divide by zero error encountered."},
	{"SELECT 5000000000 % 0", 8134, "Divide by zero error encountered."},
	{"SELECT 2147483647 + 1", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT CAST(2147483647 AS int) + 1", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT 1 + CAST(2147483647 AS int)", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT -2147483648 - 1", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT CAST(-2147483648 AS int) - 1", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT 65536 * 65536", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT 46341 * 46341", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT -46341 * 46341", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT CAST(65536 AS int) * 65536", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT 2147483647 * 2", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT -2147483647 * 2", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT CAST(-2147483648 AS int) / -1", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT CAST(-2147483648 AS int) % -1", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT -2147483647 - 2", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT CAST(9223372036854775807 AS bigint) + 1", 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT CAST(9223372036854775807 AS bigint) + CAST(1 AS bigint)", 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT 1 + CAST(9223372036854775807 AS bigint)", 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT CAST(-9223372036854775807 AS bigint) - 2", 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT CAST(3037000500 AS bigint) * CAST(3037000500 AS bigint)", 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT CAST(9223372036854775807 AS bigint) * 2", 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT (CAST(-9223372036854775807 AS bigint) - 1) / -1", 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT (CAST(-9223372036854775807 AS bigint) - 1) % -1", 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT CAST(2147483647 AS int) + CAST(2147483647 AS int)", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT CAST(2147483647 AS int) * CAST(2147483647 AS bigint) * CAST(4 AS bigint)", 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT (2147483646 + 1) + 1", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT 2147483647 - -1", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT 1 - -2147483647 - 1 + 1", 8115, "Arithmetic overflow error converting expression to data type int."},
}

func TestWholeNumberArithmeticRaisesWhereSQLServerDoes(t *testing.T) {
	for _, c := range wholeErrorCases {
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s: error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

// Each answer is SQL Server 2022's: the whole numbers that fit their type, a literal past an int read as the numeric it is.
var wholeValueCases = []struct{ sql, want string }{
	{"SELECT 2147483646 + 1", "2147483647"},
	{"SELECT -2147483647 - 1", "-2147483648"},
	{"SELECT CAST(2147483647 AS int) + CAST(1 AS bigint)", "2147483648"},
	{"SELECT CAST(2147483647 AS bigint) + 1", "2147483648"},
	{"SELECT 5000000000 / 3", "1666666666.666666"},
	{"SELECT 5000000000 * 2", "10000000000"},
	{"SELECT 9223372036854775807 + 1", "9223372036854775808"},
	{"SELECT CAST(0 AS int) + 0", "0"},
	{"SELECT CAST(-2147483648 AS int) + 0", "-2147483648"},
	{"SELECT CAST(-2147483648 AS int) / 1", "-2147483648"},
	{"SELECT CAST(-2147483648 AS int) % 1", "0"},
	{"SELECT CAST(5 AS int) % -1", "0"},
	{"SELECT CAST(-5 AS int) % -1", "0"},
	{"SELECT 7 % 2147483647", "7"},
	{"SELECT -7 % 2147483647", "-7"},
}

func TestWholeNumberArithmeticAnswersWhereSQLServerDoes(t *testing.T) {
	for _, c := range wholeValueCases {
		if got := rowText(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %s, want %s", c.sql, got, c.want)
		}
	}
}

const wholeRows = "(VALUES (1, CAST(5 AS int), CAST(5000000000 AS bigint)), (2, CAST(2147483647 AS int), CAST(9223372036854775807 AS bigint)), (3, CAST(NULL AS int), CAST(NULL AS bigint))) AS v(id, i, b)"

// Each answer is SQL Server 2022's over the same rows; a Msg is the statement stopping with that error, in whatever row it reaches it.
var wholeRowCases = []struct{ sql, want string }{
	{"SELECT id, i + 1 AS a FROM I WHERE id = 1", "1|6"},
	{"SELECT id, i + 1 AS a FROM I", "Msg 8115: Arithmetic overflow error converting expression to data type int."},
	{"SELECT id, b + 1 AS a FROM I WHERE id = 1", "1|5000000001"},
	{"SELECT id, b + 1 AS a FROM I", "Msg 8115: Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT id, i * 2 AS a, b - 1 AS c, i / 2 AS d, i % 2 AS e FROM I WHERE id = 3", "3|NULL|NULL|NULL|NULL"},
	{"SELECT id, i + 1 AS a, i / 0 AS z FROM I WHERE id = 3", "3|NULL|NULL"},
	{"SELECT i + b AS a, b - i AS c, i * 1000 AS m FROM I WHERE id = 1", "5000000005|4999999995|5000"},
	{"SELECT id FROM I WHERE i + 1 > 3", "Msg 8115: Arithmetic overflow error converting expression to data type int."},
	{"SELECT SUM(i + 1) AS s FROM I", "Msg 8115: Arithmetic overflow error converting expression to data type int."},
	{"SELECT MAX(b) + 1 AS m FROM I WHERE id = 1", "5000000001"},
	{"SELECT MAX(b) * 1000 AS m FROM I WHERE id = 1", "5000000000000"},
	{"SELECT MAX(i) + 1 AS m FROM I", "Msg 8115: Arithmetic overflow error converting expression to data type int."},
	{"SELECT MAX(b) + 1 AS m FROM I", "Msg 8115: Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT MAX(i) * 1000 AS m FROM I WHERE id = 1", "5000"},
	{"SELECT MAX(x) * 1000 AS m FROM (VALUES (CAST(5000000 AS bigint)), (CAST(3 AS bigint))) v(x)", "5000000000"},
	{"SELECT MAX(x) * 1000 AS m FROM (VALUES (CAST(5000000 AS int)), (CAST(3 AS int))) v(x)", "Msg 8115: Arithmetic overflow error converting expression to data type int."},
	{"SELECT COUNT(*) * 1000000000 AS m FROM I", "Msg 8115: Arithmetic overflow error converting expression to data type int."},
	{"SELECT COUNT(*) * 100000000 AS m FROM I", "300000000"},
	{"SELECT id FROM I ORDER BY i + 1", "Msg 8115: Arithmetic overflow error converting expression to data type int."},
	{"SELECT x + 1 AS a FROM (SELECT i AS x FROM I WHERE id = 2) q", "Msg 8115: Arithmetic overflow error converting expression to data type int."},
	{"SELECT x + 1 AS a FROM (SELECT b AS x FROM I WHERE id = 1) q", "5000000001"},
	{"SELECT CASE WHEN id = 1 THEN i ELSE 0 END + 2147483647 AS a FROM I WHERE id = 1", "Msg 8115: Arithmetic overflow error converting expression to data type int."},
	{"SELECT 7 / i AS a FROM I WHERE id = 1", "1"},
	{"SELECT 7 / (i - 5) AS a FROM I WHERE id = 1", "Msg 8134: Divide by zero error encountered."},
	{"SELECT 7 % (i - 5) AS a FROM I WHERE id = 1", "Msg 8134: Divide by zero error encountered."},
	{"SELECT id, i - i AS z FROM I WHERE id = 2", "2|0"},
	{"SELECT id, i / i AS o FROM I WHERE id = 2", "2|1"},
	{"SELECT x + 1 AS a FROM (VALUES (CAST(2147483647 AS int))) v(x)", "Msg 8115: Arithmetic overflow error converting expression to data type int."},
	{"SELECT x FROM (VALUES (CAST(5 AS int) + 1), (7)) v(x)", "6 ; 7"},
	{"SELECT n + 1 AS a FROM (SELECT 1 AS n UNION ALL SELECT 2147483647) u", "Msg 8115: Arithmetic overflow error converting expression to data type int."},
}

func TestWholeNumberArithmeticOverRowsAndAggregates(t *testing.T) {
	for _, c := range wholeRowCases {
		_, err := runToError(strings.ReplaceAll(c.sql, "FROM I", "FROM "+wholeRows))
		var num interface{ SQLNumber() int }
		if strings.HasPrefix(c.want, "Msg ") {
			number, text, _ := strings.Cut(strings.TrimPrefix(c.want, "Msg "), ": ")
			if err == nil || !errors.As(err, &num) || fmt.Sprint(num.SQLNumber()) != number || err.Error() != text {
				t.Errorf("%s: error %v, want %s", c.sql, err, c.want)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v, want %s", c.sql, err, c.want)
			continue
		}
		rs, qerr := queryText(strings.ReplaceAll(c.sql, "FROM I", "FROM "+wholeRows))
		if qerr != nil {
			t.Errorf("%s: %v", c.sql, qerr)
			continue
		}
		if got := rowText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// The type of a whole-number expression is SQL Server's: the wider of the two, a literal past an int a numeric of its digits.
func TestAWholeNumberExpressionHasTheTypeSQLServerGivesIt(t *testing.T) {
	cases := []struct {
		expr        string
		kind        types.Kind
		prec, scale int
	}{
		{"1 + 1", types.Int32, 0, 0},
		{"CAST(1 AS int) + 1", types.Int32, 0, 0},
		{"CAST(1 AS bigint) + 1", types.Int64, 0, 0},
		{"1 + CAST(1 AS bigint)", types.Int64, 0, 0},
		{"CAST(1 AS int) * CAST(2 AS bigint)", types.Int64, 0, 0},
		{"CAST(7 AS int) / 2", types.Int32, 0, 0},
		{"CAST(7 AS int) % 2", types.Int32, 0, 0},
		{"-2147483648", types.Int32, 0, 0},
		{"2147483648", types.Decimal, 10, 0},
		{"-2147483649", types.Decimal, 10, 0},
		{"5000000000", types.Decimal, 10, 0},
		{"9223372036854775807", types.Decimal, 19, 0},
		{"5000000000 + 1", types.Decimal, 11, 0},
		{"5000000000 * 2", types.Decimal, 12, 0},
		{"9223372036854775807 + 1", types.Decimal, 20, 0},
		{"5000000000 / 3", types.Decimal, 16, 6},
		{"CAST(1 AS int) + 2147483648", types.Decimal, 11, 0},
		{"CAST(1 AS bigint) + 2147483648", types.Decimal, 20, 0},
		{"-(5000000000)", types.Decimal, 10, 0},
		{"0x100000000 + CAST(0 AS bigint)", types.Int64, 0, 0},
	}
	for _, c := range cases {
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
