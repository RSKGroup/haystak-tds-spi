// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"
)

// Which columns SQL Server 2022 describes NOT NULL (sys.dm_exec_describe_first_result_set, and the flags a client reads): a constant, an ISNULL or COALESCE that falls to one, a text joined from those, a CASE with an ELSE, the clock functions, and a column of a derived table, a WITH name or a UNION made of those, except on the side of an outer join that has no row to give; a number's arithmetic, a CAST and a column of a table are nullable.
func TestAComputedColumnIsDescribedNotNullWhereSQLServerDescribesIt(t *testing.T) {
	cases := []struct {
		sql string
		not []bool
	}{
		{"SELECT 1 AS a, 'x' AS b, NULL AS c, GETDATE() AS d", []bool{true, true, false, true}},
		{"SELECT 1.5 AS a, 0x01 AS b, N'x' AS c, -1 AS d, +1 AS e, (1) AS f", []bool{true, true, true, true, true, true}},
		{"SELECT 1 + 1 AS a, 'a' + 'b' AS b, CAST(1 AS bigint) AS c, CAST(NULL AS int) AS d, UPPER('x') AS e", []bool{false, true, false, false, false}},
		{"SELECT 'a' + g AS a, 'a' + CAST(x AS varchar(5)) AS b FROM W", []bool{true, false}},
		{"SELECT CASE WHEN id > 1 THEN 'a' ELSE 'b' END AS a, CASE WHEN id > 1 THEN 'a' END AS b, CASE WHEN id > 1 THEN NULL ELSE 'b' END AS c, CASE WHEN id > 1 THEN CAST(x AS varchar(5)) ELSE 'b' END AS d FROM W", []bool{true, false, false, false}},
		{"SELECT ISNULL(x, 0) AS a, ISNULL(x, NULL) AS b, ISNULL(NULL, 5) AS c, ISNULL(ISNULL(x, 0), x) AS d, ISNULL(x, id) AS e, ISNULL(x, 0) + 1 AS f FROM W", []bool{true, false, true, true, true, false}},
		{"SELECT ISNULL(g, 'z') + 'a' AS a, ISNULL(CAST(x AS varchar(5)), CAST(x AS varchar(5))) AS b FROM W", []bool{true, false}},
		{"SELECT COALESCE(1, x) AS a, COALESCE(x, 1) AS b, COALESCE(NULL, 1) AS c, COALESCE(NULL, x, 1) AS d FROM W", []bool{true, false, true, false}},
		{"SELECT (SELECT 1) AS a, COUNT(*) AS b FROM W", []bool{false, false}},
		{"SELECT a + 1 AS x, 1 AS k, a AS y, COUNT(*) AS c FROM (SELECT 1 AS a) q GROUP BY a", []bool{false, true, true, false}},
		{"SELECT x, k FROM (SELECT a + 1 AS x, 1 AS k, COUNT(*) AS c FROM (SELECT 1 AS a) q GROUP BY a) d", []bool{false, true}},
		{"SELECT s, m FROM (SELECT SUM(a) OVER () AS s, MAX(a) OVER (PARTITION BY a) AS m FROM (SELECT 1 AS a) q) d", []bool{false, false}},
		{"SELECT a, b FROM (SELECT (SELECT 1) AS a, -ISNULL(x, 0) AS b FROM W) d", []bool{false, false}},
		{"SELECT -ISNULL(x, 0) AS a, -x AS b, -1 AS c FROM W", []bool{false, false, true}},
		{"SELECT e.b FROM W CROSS APPLY (SELECT W.x AS b) e", []bool{false}},
		{"SELECT MAX(a) AS m, COUNT(a) AS c, a FROM (SELECT 1 AS a) d GROUP BY a", []bool{false, false, true}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY id) AS r, SUM(id) OVER () AS s, id FROM W", []bool{false, false, true}},
		{"SELECT a, b FROM (SELECT 1 AS a, ISNULL(x, 0) AS b FROM W) d", []bool{true, true}},
		{"WITH c AS (SELECT 1 AS a) SELECT a FROM c", []bool{true}},
		{"SELECT d.a, e.b FROM (SELECT 1 AS a) d JOIN (SELECT 2 AS b) e ON 1 = 1", []bool{true, true}},
		{"SELECT d.a, e.b FROM (SELECT 1 AS a) d LEFT JOIN (SELECT 2 AS b) e ON 1 = 0", []bool{true, false}},
		{"SELECT d.a, e.b FROM (SELECT 1 AS a) d RIGHT JOIN (SELECT 2 AS b) e ON 1 = 0", []bool{false, true}},
		{"SELECT d.a, e.b FROM (SELECT 1 AS a) d FULL JOIN (SELECT 2 AS b) e ON 1 = 0", []bool{false, false}},
		{"SELECT d.a FROM (SELECT 1 AS a) d CROSS APPLY (SELECT 2 AS b) e", []bool{true}},
		{"SELECT e.b FROM (SELECT 1 AS a) d OUTER APPLY (SELECT 2 AS b WHERE 1 = 0) e", []bool{false}},
		{"SELECT 1 AS a UNION SELECT 2", []bool{true}},
		{"SELECT 1 AS a UNION ALL SELECT NULL", []bool{false}},
		{"SELECT NULL AS a UNION SELECT 1", []bool{false}},
	}
	for _, c := range cases {
		rs, err := queryText(sourceSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		cols := rs.Columns()
		collect(t, rs)
		if len(cols) != len(c.not) {
			t.Errorf("%s: %d columns, want %d", c.sql, len(cols), len(c.not))
			continue
		}
		for i, col := range cols {
			if col.Type.NonNull != c.not[i] {
				t.Errorf("%s: column %d (%q) NonNull = %v, want %v", c.sql, i+1, col.Name, col.Type.NonNull, c.not[i])
			}
		}
	}
}

// A CAST to varchar(max) or nvarchar(max) is described as the maximum, not as 255 characters, and a CAST with a length is that length.
func TestACastToTheMaximumTextLengthIsDescribedAsTheMaximum(t *testing.T) {
	cases := []struct {
		expr string
		max  int
	}{
		{"CAST(g AS varchar(max))", -1},
		{"CAST(g AS nvarchar(max))", -1},
		{"CONVERT(varchar(max), g)", -1},
		{"CAST(1 AS varchar(max))", -1},
		{"CAST(g AS varchar(10))", 10},
		{"CAST(g AS nvarchar(7))", 7},
		{"CAST(g AS varchar)", 30},
	}
	for _, c := range cases {
		rs, err := queryText(sourceSQL("SELECT " + c.expr + " FROM W"))
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		got := rs.Columns()[0].Type.MaxLen
		collect(t, rs)
		if got != c.max {
			t.Errorf("%s: MaxLen %d, want %d", c.expr, got, c.max)
		}
	}
}
