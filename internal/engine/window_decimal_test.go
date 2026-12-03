// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const windowDecimalRows = "(VALUES (1, 'a', CAST(1.10 AS decimal(10,2)), CAST(1.125 AS decimal(10,3)), 5), (2, 'a', CAST(2.25 AS decimal(10,2)), CAST(NULL AS decimal(10,3)), 7), (3, 'b', CAST(NULL AS decimal(10,2)), CAST(NULL AS decimal(10,3)), 9), (4, 'b', CAST(0.05 AS decimal(10,2)), CAST(-2.5 AS decimal(10,3)), 4), (5, 'a', CAST(2.25 AS decimal(10,2)), CAST(0.001 AS decimal(10,3)), 6)) AS v(id, g, x, y, n)"

// A window aggregate over a decimal reduces as the plain aggregate does: SUM is numeric(38,s), AVG numeric(38,max(6,s)) cut toward zero, MIN and MAX keep the scale; each answer is SQL Server 2022's for the same statement over the same rows.
var windowDecimalCases = []struct{ sql, want string }{
	{"SELECT id, SUM(x) OVER () AS s, AVG(x) OVER () AS a, MIN(x) OVER () AS mi, MAX(x) OVER () AS ma, COUNT(x) OVER () AS c FROM E ORDER BY id", "1|5.65|1.412500|0.05|2.25|4 ; 2|5.65|1.412500|0.05|2.25|4 ; 3|5.65|1.412500|0.05|2.25|4 ; 4|5.65|1.412500|0.05|2.25|4 ; 5|5.65|1.412500|0.05|2.25|4"},
	{"SELECT id, SUM(y) OVER () AS s, AVG(y) OVER () AS a, MIN(y) OVER () AS mi, MAX(y) OVER () AS ma FROM E ORDER BY id", "1|-1.374|-0.458000|-2.500|1.125 ; 2|-1.374|-0.458000|-2.500|1.125 ; 3|-1.374|-0.458000|-2.500|1.125 ; 4|-1.374|-0.458000|-2.500|1.125 ; 5|-1.374|-0.458000|-2.500|1.125"},
	{"SELECT id, SUM(x) OVER (ORDER BY id) AS s, AVG(x) OVER (ORDER BY id) AS a, MIN(x) OVER (ORDER BY id) AS mi, MAX(x) OVER (ORDER BY id) AS ma FROM E ORDER BY id", "1|1.10|1.100000|1.10|1.10 ; 2|3.35|1.675000|1.10|2.25 ; 3|3.35|1.675000|1.10|2.25 ; 4|3.40|1.133333|0.05|2.25 ; 5|5.65|1.412500|0.05|2.25"},
	{"SELECT id, SUM(x) OVER (PARTITION BY g) AS s, AVG(x) OVER (PARTITION BY g) AS a, MIN(x) OVER (PARTITION BY g) AS mi, MAX(x) OVER (PARTITION BY g) AS ma FROM E ORDER BY id", "1|5.60|1.866666|1.10|2.25 ; 2|5.60|1.866666|1.10|2.25 ; 3|0.05|0.050000|0.05|0.05 ; 4|0.05|0.050000|0.05|0.05 ; 5|5.60|1.866666|1.10|2.25"},
	{"SELECT id, SUM(x) OVER (PARTITION BY g ORDER BY id) AS s, AVG(x) OVER (PARTITION BY g ORDER BY id) AS a FROM E ORDER BY id", "1|1.10|1.100000 ; 2|3.35|1.675000 ; 3|NULL|NULL ; 4|0.05|0.050000 ; 5|5.60|1.866666"},
	{"SELECT id, SUM(y) OVER (PARTITION BY g ORDER BY id) AS s, AVG(y) OVER (PARTITION BY g ORDER BY id) AS a FROM E ORDER BY id", "1|1.125|1.125000 ; 2|1.125|1.125000 ; 3|NULL|NULL ; 4|-2.500|-2.500000 ; 5|1.126|0.563000"},
	{"SELECT id, SUM(x * 2) OVER () AS s, AVG(x + 1) OVER () AS a, SUM(CASE WHEN id > 1 THEN x ELSE 0 END) OVER () AS c FROM E ORDER BY id", "1|11.30|2.412500|4.55 ; 2|11.30|2.412500|4.55 ; 3|11.30|2.412500|4.55 ; 4|11.30|2.412500|4.55 ; 5|11.30|2.412500|4.55"},
	{"SELECT id, SUM(x) OVER (PARTITION BY id) AS s, AVG(x) OVER (PARTITION BY id) AS a FROM E ORDER BY id", "1|1.10|1.100000 ; 2|2.25|2.250000 ; 3|NULL|NULL ; 4|0.05|0.050000 ; 5|2.25|2.250000"},
	{"SELECT id, SUM(x + y) OVER () AS s, AVG(x - y) OVER () AS a FROM E ORDER BY id", "1|2.026|1.591333 ; 2|2.026|1.591333 ; 3|2.026|1.591333 ; 4|2.026|1.591333 ; 5|2.026|1.591333"},
	{"SELECT id, SUM(n) OVER () AS s, MIN(n) OVER () AS mi, MAX(n) OVER (ORDER BY id) AS ma FROM E ORDER BY id", "1|31|4|5 ; 2|31|4|7 ; 3|31|4|9 ; 4|31|4|9 ; 5|31|4|9"},
	{"SELECT id, SUM(x) OVER (ORDER BY id) AS s FROM E WHERE id > 99", ""},
	{"SELECT x, SUM(x) OVER () AS s FROM (VALUES (CAST(NULL AS decimal(10,2))), (CAST(NULL AS decimal(10,2)))) v(x)", "NULL|NULL ; NULL|NULL"},
	{"SELECT id, AVG(x) OVER (ORDER BY id) AS a FROM (VALUES (1, CAST(1 AS decimal(10,0))), (2, CAST(1 AS decimal(10,0))), (3, CAST(2 AS decimal(10,0)))) v(id, x)", "1|1.000000 ; 2|1.000000 ; 3|1.333333"},
	{"SELECT id, AVG(x) OVER () AS a, SUM(x) OVER () AS s FROM (VALUES (1, CAST(-1 AS decimal(10,2))), (2, CAST(-1 AS decimal(10,2))), (3, CAST(0 AS decimal(10,2)))) v(id, x)", "1|-0.666666|-2.00 ; 2|-0.666666|-2.00 ; 3|-0.666666|-2.00"},
	{"SELECT id, AVG(x) OVER () AS a, SUM(x) OVER () AS s, MIN(x) OVER () AS m FROM (VALUES (1, CAST(1 AS decimal(20,8))), (2, CAST(1 AS decimal(20,8))), (3, CAST(0.00000001 AS decimal(20,8)))) v(id, x)", "1|0.66666667|2.00000001|0.00000001 ; 2|0.66666667|2.00000001|0.00000001 ; 3|0.66666667|2.00000001|0.00000001"},
}

func TestAWindowAggregateOverADecimalKeepsItsScale(t *testing.T) {
	for _, c := range windowDecimalCases {
		rs, err := queryText(strings.ReplaceAll(c.sql, "FROM E", "FROM "+windowDecimalRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// The column types are SQL Server 2022's SQL_VARIANT_PROPERTY of the same window aggregate.
func TestAWindowAggregateOverADecimalHasTheTypeSQLServerGivesIt(t *testing.T) {
	cases := []struct {
		expr        string
		kind        types.Kind
		prec, scale int
	}{
		{"SUM(x) OVER ()", types.Decimal, 38, 2},
		{"SUM(x) OVER (ORDER BY id)", types.Decimal, 38, 2},
		{"SUM(y) OVER (PARTITION BY g)", types.Decimal, 38, 3},
		{"AVG(x) OVER ()", types.Decimal, 38, 6},
		{"AVG(y) OVER (ORDER BY id)", types.Decimal, 38, 6},
		{"MIN(x) OVER ()", types.Decimal, 10, 2},
		{"MAX(y) OVER (PARTITION BY g)", types.Decimal, 10, 3},
		{"SUM(x * 2) OVER ()", types.Decimal, 38, 2},
		{"AVG(x + 1) OVER ()", types.Decimal, 38, 6},
		{"COUNT(x) OVER ()", types.Int64, 0, 0},
		{"SUM(n) OVER ()", types.Float64, 0, 0},
	}
	for _, c := range cases {
		rs, err := queryText("SELECT " + c.expr + " AS w FROM " + windowDecimalRows)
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

func TestAWindowSumPastThirtyEightDigitsIsAnError(t *testing.T) {
	_, err := runToError("SELECT SUM(x) OVER () FROM (VALUES (CAST('99999999999999999999999999999999999999' AS decimal(38,0))), (CAST(1 AS decimal(38,0)))) v(x)")
	var num interface{ SQLNumber() int }
	if err == nil || !errors.As(err, &num) || num.SQLNumber() != 8115 || err.Error() != "Arithmetic overflow error converting expression to data type numeric." {
		t.Errorf("error %v, want Msg 8115 Arithmetic overflow error converting expression to data type numeric.", err)
	}
}
