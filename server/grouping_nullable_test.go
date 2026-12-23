// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"reflect"
	"strings"
	"testing"
)

// The grouping columns of a ROLLUP, a CUBE, a GROUPING SETS and a WITH ROLLUP or WITH CUBE, and the value columns of a PIVOT, are described as able to hold a NULL even where the data has none, as SQL Server 2022 describes them (sys.dm_exec_describe_first_result_set on the same statements over a table of NOT NULL columns); a column of a plain GROUP BY, and an expression that is never NULL, stay as they were.
func TestGroupingAndPivotColumnsAreDescribedNullableAsSQLServerDescribesThem(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	for _, s := range []string{
		"CREATE TABLE #t (a int NOT NULL, b int NOT NULL, c int NULL, d datetime NOT NULL, m money NOT NULL, n varchar(5) NULL)",
		"INSERT #t VALUES (1, 1, 1, '2026-01-01', 1.5, 'p'), (1, 2, NULL, '2026-01-02', 2.5, NULL), (2, 1, 3, '2026-01-03', 3.5, 'q')",
	} {
		sendBatch(t, c, s, false)
	}
	const (
		fixedInt = "0038"
		nullInt  = "0126/04"
		fixedDT  = "003d"
		nullDT   = "016f/08"
		nullMon  = "016e/08"
		fixedTxt = "00e7"
		nullTxt  = "01e7"
	)
	for _, tc := range []struct {
		sql  string
		cols []string
	}{
		{"SELECT a, b, COUNT(*) AS n FROM #t GROUP BY a, b", []string{fixedInt, fixedInt, nullInt}},
		{"SELECT a, b FROM #t GROUP BY ROLLUP(a, b)", []string{nullInt, nullInt}},
		{"SELECT a, b FROM #t GROUP BY CUBE(a, b)", []string{nullInt, nullInt}},
		{"SELECT a, b FROM #t GROUP BY GROUPING SETS ((a, b), (a))", []string{nullInt, nullInt}},
		{"SELECT a, b FROM #t GROUP BY GROUPING SETS ((a, b))", []string{nullInt, nullInt}},
		{"SELECT a, b FROM #t GROUP BY a, ROLLUP(b)", []string{nullInt, nullInt}},
		{"SELECT a, b FROM #t GROUP BY a, b WITH ROLLUP", []string{nullInt, nullInt}},
		{"SELECT a, b FROM #t GROUP BY a, b WITH CUBE", []string{nullInt, nullInt}},
		{"SELECT d, m FROM #t GROUP BY CUBE(d, m)", []string{nullDT, nullMon}},
		{"SELECT a, d FROM #t GROUP BY ROLLUP(a), d", []string{nullInt, nullDT}},
		{"SELECT x.a, x.d FROM (SELECT a, d FROM #t) x GROUP BY CUBE(x.a, x.d)", []string{nullInt, nullDT}},
		{"SELECT a AS aa, a AS bb FROM #t GROUP BY ROLLUP(a)", []string{nullInt, nullInt}},
		{"SELECT x.a FROM (SELECT a FROM #t GROUP BY ROLLUP(a)) x", []string{nullInt}},
		{"SELECT ISNULL(c, 0) AS e FROM #t GROUP BY ROLLUP(ISNULL(c, 0))", []string{nullInt}},
		{"SELECT ISNULL(c, 0) AS e FROM #t GROUP BY ISNULL(c, 0)", []string{fixedInt}},
		{"SELECT ISNULL(a, 0) AS e FROM #t GROUP BY ROLLUP(a)", []string{fixedInt}},
		{"SELECT 1 AS one, GETDATE() AS g, a FROM #t GROUP BY ROLLUP(a)", []string{fixedInt, fixedDT, nullInt}},
		{"SELECT CASE WHEN GROUPING(a) = 0 THEN 1 ELSE a END AS e FROM #t GROUP BY ROLLUP(a)", []string{nullInt}},
		{"SELECT CASE WHEN GROUPING(ISNULL(c, 0)) = 0 THEN 1 ELSE ISNULL(c, 0) END AS e FROM #t GROUP BY ROLLUP(ISNULL(c, 0))", []string{nullInt}},
		{"SELECT CASE WHEN GROUPING(ISNULL(c, 0)) = 0 THEN 1 ELSE 2 END AS e FROM #t GROUP BY ROLLUP(ISNULL(c, 0))", []string{fixedInt}},
		{"SELECT ISNULL(ISNULL(c, 0), 5) AS e FROM #t GROUP BY ROLLUP(ISNULL(c, 0))", []string{fixedInt}},
		{"SELECT ISNULL(c, 0) AS e FROM #t GROUP BY GROUPING SETS ((ISNULL(c, 0)))", []string{nullInt}},
		{"SELECT CASE WHEN GROUPING(a) = 0 THEN 1 ELSE a END AS e FROM #t GROUP BY GROUPING SETS ((a))", []string{fixedInt}},
		{"SELECT CASE WHEN GROUPING(ISNULL(c, 0)) = 0 THEN 1 ELSE ISNULL(c, 0) END AS e FROM #t GROUP BY GROUPING SETS ((ISNULL(c, 0)))", []string{fixedInt}},
		{"SELECT COALESCE(ISNULL(c, 0), ISNULL(c, 0)) AS e FROM #t GROUP BY ROLLUP(ISNULL(c, 0))", []string{nullInt}},
		{"SELECT COALESCE(ISNULL(c, 0), ISNULL(c, 0)) AS e FROM #t GROUP BY GROUPING SETS ((ISNULL(c, 0)), (ISNULL(c, 0)))", []string{nullInt}},
		{"SELECT COALESCE(ISNULL(c, 0), ISNULL(c, 0)) AS e FROM #t GROUP BY ISNULL(c, 0)", []string{fixedInt}},
		{"SELECT ISNULL(n, 'x') + 'y' AS e FROM #t GROUP BY ROLLUP(ISNULL(n, 'x'))", []string{nullTxt}},
		{"SELECT 'y' + ISNULL(n, 'x') AS e FROM #t GROUP BY ROLLUP(ISNULL(n, 'x'))", []string{nullTxt}},
		{"SELECT ISNULL(n, 'x') + 'y' AS e FROM #t GROUP BY ISNULL(n, 'x')", []string{fixedTxt}},
		{"SELECT CASE WHEN GROUPING(ISNULL(c, 0)) = 0 THEN ISNULL(c, 0) ELSE 2 END AS e FROM #t GROUP BY ROLLUP(ISNULL(c, 0))", []string{nullInt}},
		{"SELECT CASE WHEN GROUPING(ISNULL(c, 0)) = 0 THEN ISNULL(c, 0) ELSE 2 END AS e FROM #t GROUP BY ISNULL(c, 0)", []string{fixedInt}},
		{"SELECT CASE WHEN GROUPING(b) = 0 THEN 1 ELSE a END AS e FROM #t GROUP BY a, ROLLUP(b)", []string{nullInt}},
		{"SELECT CASE WHEN GROUPING(ISNULL(c, 0)) = 0 THEN 1 ELSE ISNULL(c, 0) END AS e FROM #t GROUP BY GROUPING SETS ((ISNULL(c, 0)), (ISNULL(c, 0)))", []string{nullInt}},
		{"SELECT CASE WHEN GROUPING(a) = 0 THEN 1 ELSE a END AS e FROM #t GROUP BY GROUPING SETS ((a), (a))", []string{nullInt}},
		{"SELECT CASE WHEN GROUPING(ISNULL(c, 0)) = 0 THEN 1 ELSE 2 END AS e FROM #t GROUP BY GROUPING SETS ((ISNULL(c, 0)), (ISNULL(c, 0)))", []string{fixedInt}},
		{"SELECT CASE WHEN GROUPING(a) = 0 THEN 1 ELSE a END AS e FROM #t GROUP BY GROUPING SETS ((a), ())", []string{nullInt}},
		{"SELECT * FROM (SELECT a, 1 AS one FROM #t) s PIVOT (MAX(one) FOR a IN ([1], [2])) p", []string{nullInt, nullInt}},
		{"SELECT * FROM (SELECT a, b, d FROM #t) s PIVOT (MAX(b) FOR a IN ([1], [2])) p", []string{fixedDT, nullInt, nullInt}},
		{"SELECT * FROM (SELECT a, b, d FROM #t) s PIVOT (COUNT(b) FOR a IN ([1], [2])) p", []string{fixedDT, nullInt, nullInt}},
		{"SELECT * FROM (SELECT a, m, d FROM #t) s PIVOT (MAX(m) FOR a IN ([1], [2])) p", []string{fixedDT, nullMon, nullMon}},
		{"SELECT * FROM (SELECT a, d FROM #t) s PIVOT (MAX(d) FOR a IN ([1], [2])) p", []string{nullDT, nullDT}},
		{"SELECT * FROM (SELECT a, b FROM #t) s PIVOT (MIN(b) FOR a IN ([1])) p", []string{nullInt}},
	} {
		none := strings.Replace(tc.sql, " GROUP BY", " WHERE a > 100 GROUP BY", 1)
		none = strings.Replace(none, ") s PIVOT", " WHERE a > 100) s PIVOT", 1)
		for _, sql := range []string{tc.sql, none} {
			cols, _ := answerColumns(t, sendBatch(t, c, sql, false))
			if !reflect.DeepEqual(cols, tc.cols) {
				t.Errorf("%s\n the columns are %v, want %v", sql, cols, tc.cols)
			}
		}
	}
}
