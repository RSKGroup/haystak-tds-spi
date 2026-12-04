// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const windowValueRows = "(VALUES (1,'a',CAST(10.50 AS decimal(10,2)),CAST('2026-03-01' AS date)), (2,'a',CAST(20.25 AS decimal(10,2)),CAST('2026-03-05' AS date)), (3,'b',CAST(NULL AS decimal(10,2)),CAST('2026-03-03' AS date)), (4,'b',CAST(40.00 AS decimal(10,2)),NULL), (5,'b',CAST(9.25 AS decimal(10,2)),CAST('2026-03-09' AS date))) AS v(id,g,x,d)"

// A window function is a value: arithmetic, CAST, CASE and the functions wrap it, and a window reads the aggregates of its own query's GROUP BY. Each answer is SQL Server 2022's for the same statement over the same rows.
var windowValueCases = []struct{ sql, want string }{
	{"SELECT id, x * 100.0 / SUM(x) OVER () AS pct FROM E ORDER BY id", "1|13.125000000000000000000000 ; 2|25.312500000000000000000000 ; 3|NULL ; 4|50.000000000000000000000000 ; 5|11.562500000000000000000000"},
	{"SELECT id, SUM(x) OVER () - x AS r FROM E ORDER BY id", "1|69.50 ; 2|59.75 ; 3|NULL ; 4|40.00 ; 5|70.75"},
	{"SELECT id, CAST(MAX(d) OVER () AS varchar(30)) AS r FROM E ORDER BY id", "1|2026-03-09 ; 2|2026-03-09 ; 3|2026-03-09 ; 4|2026-03-09 ; 5|2026-03-09"},
	{"SELECT id, ROW_NUMBER() OVER (ORDER BY id) * 10 AS r FROM E ORDER BY id", "1|10 ; 2|20 ; 3|30 ; 4|40 ; 5|50"},
	{"SELECT id, CASE WHEN SUM(x) OVER () > 50 THEN 'big' ELSE 'small' END AS r FROM E ORDER BY id", "1|big ; 2|big ; 3|big ; 4|big ; 5|big"},
	{"SELECT id, x - AVG(x) OVER (PARTITION BY g) AS dev FROM E ORDER BY id", "1|-4.875000 ; 2|4.875000 ; 3|NULL ; 4|15.375000 ; 5|-15.375000"},
	{"SELECT id, COALESCE(LAG(x) OVER (ORDER BY id), 0) AS prev FROM E ORDER BY id", "1|0.00 ; 2|10.50 ; 3|20.25 ; 4|0.00 ; 5|40.00"},
	{"SELECT id, ROUND(x * 100.0 / SUM(x) OVER (), 2) AS pct FROM E ORDER BY id", "1|13.130000000000000000000000 ; 2|25.310000000000000000000000 ; 3|NULL ; 4|50.000000000000000000000000 ; 5|11.560000000000000000000000"},
	{"SELECT id, SUM(x) OVER () - SUM(x) OVER (PARTITION BY g) AS r FROM E ORDER BY id", "1|49.25 ; 2|49.25 ; 3|30.75 ; 4|30.75 ; 5|30.75"},
	{"SELECT id, (SUM(x) OVER ()) AS r FROM E ORDER BY id", "1|80.00 ; 2|80.00 ; 3|80.00 ; 4|80.00 ; 5|80.00"},
	{"SELECT id, -SUM(x) OVER () AS r FROM E ORDER BY id", "1|-80.00 ; 2|-80.00 ; 3|-80.00 ; 4|-80.00 ; 5|-80.00"},
	{"SELECT id, ISNULL(x, 0) * 1.0 / NULLIF(SUM(x) OVER (), 0) AS r FROM E ORDER BY id", "1|0.13125000000000000000000000 ; 2|0.25312500000000000000000000 ; 3|0.00000000000000000000000000 ; 4|0.50000000000000000000000000 ; 5|0.11562500000000000000000000"},
	{"SELECT id FROM E ORDER BY SUM(x) OVER () - id", "5 ; 4 ; 3 ; 2 ; 1"},
	{"SELECT id FROM E ORDER BY ROW_NUMBER() OVER (ORDER BY x DESC), id", "4 ; 2 ; 1 ; 5 ; 3"},
	{"SELECT id FROM E ORDER BY ROW_NUMBER() OVER (ORDER BY x), id", "3 ; 5 ; 1 ; 2 ; 4"},
	{"SELECT DISTINCT SUM(x) OVER () - SUM(x) OVER () AS z FROM E", "0.00"},
	{"SELECT id, SUM(x) OVER (ORDER BY id) + 1 AS r FROM E ORDER BY id", "1|11.50 ; 2|31.75 ; 3|31.75 ; 4|71.75 ; 5|81.00"},
	{"SELECT id, CONCAT('r', ROW_NUMBER() OVER (ORDER BY id)) AS r FROM E ORDER BY id", "1|r1 ; 2|r2 ; 3|r3 ; 4|r4 ; 5|r5"},
	{"SELECT id, SUM(x) OVER () AS a, x * 100.0 / SUM(x) OVER () AS b FROM E ORDER BY id", "1|80.00|13.125000000000000000000000 ; 2|80.00|25.312500000000000000000000 ; 3|80.00|NULL ; 4|80.00|50.000000000000000000000000 ; 5|80.00|11.562500000000000000000000"},
	{"SELECT TOP 2 id, x / SUM(x) OVER () AS r FROM E ORDER BY id DESC", "5|0.1156250000000000000000000000 ; 4|0.5000000000000000000000000000"},
	{"SELECT id, SUM(x) OVER () * 2 FROM E WHERE id > 2 ORDER BY id", "3|98.50 ; 4|98.50 ; 5|98.50"},
	{"SELECT id, SUM(x) OVER () - x AS r FROM E WHERE id > 99", ""},
	{"SELECT id, SUM(x) OVER (ORDER BY id) - SUM(x) OVER (ORDER BY id) AS z FROM E ORDER BY id", "1|0.00 ; 2|0.00 ; 3|0.00 ; 4|0.00 ; 5|0.00"},
	{"SELECT id, UPPER(CAST(MAX(d) OVER () AS varchar(30))) AS r FROM E ORDER BY id", "1|2026-03-09 ; 2|2026-03-09 ; 3|2026-03-09 ; 4|2026-03-09 ; 5|2026-03-09"},
	{"SELECT id, MAX(d) OVER () AS r FROM E ORDER BY id", "1|2026-03-09 ; 2|2026-03-09 ; 3|2026-03-09 ; 4|2026-03-09 ; 5|2026-03-09"},
	{"SELECT id, CAST(SUM(x) OVER () AS int) AS r FROM E ORDER BY id", "1|80 ; 2|80 ; 3|80 ; 4|80 ; 5|80"},
	{"SELECT id, 100 * SUM(x) OVER () AS r FROM E ORDER BY id", "1|8000.00 ; 2|8000.00 ; 3|8000.00 ; 4|8000.00 ; 5|8000.00"},
	{"SELECT g, SUM(SUM(x)) OVER () AS t FROM E GROUP BY g ORDER BY g", "a|80.00 ; b|80.00"},
	{"SELECT g, SUM(x) * 100.0 / SUM(SUM(x)) OVER () AS pct FROM E GROUP BY g ORDER BY g", "a|38.437500 ; b|61.562500"},
	{"SELECT g, RANK() OVER (ORDER BY SUM(x) DESC) AS rk FROM E GROUP BY g ORDER BY g", "a|2 ; b|1"},
	{"SELECT SUM(SUM(x)) OVER () AS s FROM E", "80.00"},
	{"SELECT g, SUM(x) AS s, SUM(x) - AVG(SUM(x)) OVER () AS dev FROM E GROUP BY g ORDER BY g", "a|30.75|-9.25 ; b|49.25|9.25"},
	{"SELECT g, ROW_NUMBER() OVER (ORDER BY g) AS rn FROM E GROUP BY g ORDER BY g", "a|1 ; b|2"},
	{"SELECT g, SUM(SUM(x)) OVER (ORDER BY g) AS running FROM E GROUP BY g ORDER BY g", "a|30.75 ; b|80.00"},
	{"SELECT MONTH(d) AS m, COUNT(*) AS c, SUM(COUNT(*)) OVER () AS t FROM E GROUP BY MONTH(d) ORDER BY m", "NULL|1|5 ; 3|4|5"},
	{"SELECT g, SUM(SUM(x)) OVER () AS t FROM E GROUP BY g HAVING SUM(x) > 40 ORDER BY g", "b|49.25"},
	{"SELECT g, SUM(x) AS s FROM E GROUP BY g ORDER BY SUM(SUM(x)) OVER () - SUM(x)", "b|49.25 ; a|30.75"},
	{"SELECT TOP 1 g, SUM(x) * 100.0 / SUM(SUM(x)) OVER () AS pct FROM E GROUP BY g ORDER BY pct DESC", "b|61.562500"},
	{"SELECT g, SUM(SUM(x)) OVER (PARTITION BY g) AS t FROM E GROUP BY g ORDER BY g", "a|30.75 ; b|49.25"},
	{"SELECT g, MAX(MAX(d)) OVER () AS md FROM E GROUP BY g ORDER BY g", "a|2026-03-09 ; b|2026-03-09"},
	{"SELECT g, CAST(MAX(MAX(d)) OVER () AS varchar(30)) AS md FROM E GROUP BY g ORDER BY g", "a|2026-03-09 ; b|2026-03-09"},
	{"SELECT g, SUM(x) AS s, ROW_NUMBER() OVER (ORDER BY SUM(x) DESC) AS rn FROM E GROUP BY g ORDER BY rn", "b|49.25|1 ; a|30.75|2"},
	{"SELECT g, COUNT(*) AS c, CASE WHEN COUNT(*) > AVG(COUNT(*)) OVER () THEN 'hi' ELSE 'lo' END AS lvl FROM E GROUP BY g ORDER BY g", "a|2|lo ; b|3|hi"},
	{"SELECT UPPER(g) AS ug, SUM(x) * 100.0 / SUM(SUM(x)) OVER () AS pct FROM E GROUP BY UPPER(g) ORDER BY ug", "A|38.437500 ; B|61.562500"},
	{"SELECT g, SUM(x), SUM(SUM(x)) OVER () FROM E GROUP BY g ORDER BY g", "a|30.75|80.00 ; b|49.25|80.00"},
	{"SELECT SUM(x) AS s, COUNT(*) AS c, SUM(SUM(x)) OVER () AS t FROM E", "80.00|5|80.00"},
	{"SELECT DISTINCT SUM(SUM(x)) OVER () AS t FROM E GROUP BY g", "80.00"},
	{"SELECT SUM(SUM(x)) OVER () - 1 AS r FROM E", "79.00"},
	{"SELECT 2 * SUM(COUNT(*)) OVER () AS r FROM E", "10"},
	{"SELECT g, COUNT(*) * 1.0 / SUM(COUNT(*)) OVER () AS share FROM E GROUP BY g ORDER BY g", "a|0.400000000000 ; b|0.600000000000"},
	{"SELECT id, x / COUNT(*) OVER () AS r FROM E ORDER BY id", "1|2.1000000000000 ; 2|4.0500000000000 ; 3|NULL ; 4|8.0000000000000 ; 5|1.8500000000000"},
}

var windowValueErrors = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT id FROM E WHERE SUM(x) OVER () > 1", 4108, "Windowed functions can only appear in the SELECT or ORDER BY clauses."},
	{"SELECT g FROM E GROUP BY SUM(x) OVER ()", 4108, "Windowed functions can only appear in the SELECT or ORDER BY clauses."},
	{"SELECT SUM(SUM(x) OVER ()) OVER () FROM E", 4109, "Windowed functions cannot be used in the context of another windowed function or aggregate."},
	{"SELECT SUM(ROW_NUMBER() OVER (ORDER BY id)) FROM E", 4109, "Windowed functions cannot be used in the context of another windowed function or aggregate."},
	{"SELECT 1 + SUM(ROW_NUMBER() OVER (ORDER BY id)) FROM E", 4109, "Windowed functions cannot be used in the context of another windowed function or aggregate."},
	{"SELECT 1 + SUM(SUM(x) OVER ()) OVER () FROM E", 4109, "Windowed functions cannot be used in the context of another windowed function or aggregate."},
	{"SELECT MAX(d) OVER () + 1 AS r FROM E", 206, "Operand type clash: date is incompatible with int"},
}

func TestAWindowFunctionIsAValueWhereverAValueIsRead(t *testing.T) {
	for _, c := range windowValueCases {
		rows, err := runToError(strings.ReplaceAll(c.sql, "FROM E", "FROM "+windowValueRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAWindowFunctionOutsideTheSelectListIsRefusedAsSQLServerRefusesIt(t *testing.T) {
	for _, c := range windowValueErrors {
		_, err := runToError(strings.ReplaceAll(c.sql, "FROM E", "FROM "+windowValueRows))
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s\n error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

// A window in the wrong place is an error before any row is read, as SQL Server finds it at compile.
func TestAWindowFunctionInTheWrongPlaceIsRefusedOverNoRows(t *testing.T) {
	for _, sql := range []string{
		"SELECT id FROM " + windowValueRows + " WHERE id > 99 AND SUM(x) OVER () > 1",
		"SELECT g FROM " + windowValueRows + " WHERE id > 99 GROUP BY SUM(x) OVER ()",
	} {
		_, err := runToError(sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 4108 {
			t.Errorf("%s: error %v, want Msg 4108", sql, err)
		}
	}
}

// The column types are SQL Server 2022's SQL_VARIANT_PROPERTY of the same expression.
func TestAnExpressionAroundAWindowHasTheTypeSQLServerGivesIt(t *testing.T) {
	cases := []struct {
		sql         string
		kind        types.Kind
		prec, scale int
	}{
		{"SELECT SUM(x) OVER () - x AS w FROM E", types.Decimal, 38, 2},
		{"SELECT x * 100.0 / SUM(x) OVER () AS w FROM E", types.Decimal, 38, 24},
		{"SELECT ROW_NUMBER() OVER (ORDER BY id) * 10 AS w FROM E", types.Int64, 0, 0},
		{"SELECT MAX(d) OVER () AS w FROM E", types.Time, 0, 0},
		{"SELECT 100 * MAX(MAX(x)) OVER () AS w FROM E GROUP BY g", types.Decimal, 14, 2},
		{"SELECT SUM(x) * 100.0 / SUM(SUM(x)) OVER () AS w FROM E GROUP BY g", types.Decimal, 38, 6},
		{"SELECT COUNT(*) * 1.0 / SUM(COUNT(*)) OVER () AS w FROM E GROUP BY g", types.Decimal, 24, 12},
		{"SELECT x / COUNT(*) OVER () AS w FROM E", types.Decimal, 21, 13},
	}
	for _, c := range cases {
		rs, err := queryText(strings.ReplaceAll(c.sql, "FROM E", "FROM "+windowValueRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		got := rs.Columns()[0].Type
		collect(t, rs)
		if got.Kind != c.kind || (c.kind == types.Decimal && (got.Precision != c.prec || got.Scale != c.scale)) {
			t.Errorf("%s: kind %v (%d,%d), want kind %v (%d,%d)", c.sql, got.Kind, got.Precision, got.Scale, c.kind, c.prec, c.scale)
		}
	}
}

// A window in a join's ON is refused, as SQL Server refuses it.
func TestAWindowFunctionInAJoinConditionIsRefused(t *testing.T) {
	_, err := runToError("SELECT a.id FROM (VALUES (1, CAST(10.50 AS decimal(10,2)))) a(id, x) JOIN (VALUES (1, 2)) b(id, y) ON a.id = b.id AND SUM(a.x) OVER () > 1")
	var num interface{ SQLNumber() int }
	if err == nil || !errors.As(err, &num) || num.SQLNumber() != 4108 {
		t.Errorf("error %v, want Msg 4108", err)
	}
}

func TestWindowFunctionsInExpressionsAnswerTheSameFromManyGoroutines(t *testing.T) {
	pick := []int{0, 1, 4, 8, 12, 26, 27, 30}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 50; n++ {
				c := windowValueCases[pick[n%len(pick)]%len(windowValueCases)]
				rows, err := runToError(strings.ReplaceAll(c.sql, "FROM E", "FROM "+windowValueRows))
				if err != nil || rowText(rows) != c.want {
					t.Errorf("%s: got %q, %v, want %q", c.sql, rowText(rows), err, c.want)
					return
				}
			}
		}()
	}
	wg.Wait()
}

// An outer column read inside a window in an expression is bound per outer row, as it is inside a bare window.
func TestAnOuterColumnInsideAWindowInAnExpressionIsBoundPerRow(t *testing.T) {
	rows := qry(t, "SELECT u.name, (SELECT TOP 1 SUM(o.amount) OVER () - u.id FROM orders o WHERE o.user_id = u.id) AS r FROM users u ORDER BY u.name")
	want := map[string]string{"ada": "99", "alan": "248"}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	for _, r := range rows {
		if got, w := cell(r[1]), want[cell(r[0])]; got != w {
			t.Errorf("%s = %q, want %q", cell(r[0]), got, w)
		}
	}
}

func TestAnOuterColumnInsideAWindowArgumentIsBoundPerRow(t *testing.T) {
	rows := qry(t, "SELECT u.name, (SELECT TOP 1 SUM(o.amount + u.id) OVER () * 2 FROM orders o WHERE o.user_id = u.id) AS r FROM users u ORDER BY u.name")
	want := map[string]string{"ada": "202", "alan": "508"}
	for _, r := range rows {
		if got, w := cell(r[1]), want[cell(r[0])]; got != w {
			t.Errorf("%s = %q, want %q", cell(r[0]), got, w)
		}
	}
}
