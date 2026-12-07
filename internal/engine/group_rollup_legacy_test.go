// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// GROUP BY a, b WITH ROLLUP and WITH CUBE are the ROLLUP (a, b) and CUBE (a, b) lists, a plain term beside a ROLLUP, CUBE or GROUPING SETS crosses with it, and the legacy WITH beside one of those is Msg 10702 (1513). Each answer is SQL Server 2022's for the rows of outerBareSetup.
var legacyRollupCases = []struct{ sql, want string }{
	{"SELECT s, n, COUNT(*) FROM D GROUP BY s, n WITH CUBE ORDER BY s, n", "NULL|NULL|1 ; NULL|NULL|5 ; NULL|5|1 ; NULL|10|1 ; NULL|20|2 ; a|NULL|2 ; a|5|1 ; a|10|1 ; b|NULL|1 ; b|20|1 ; c|NULL|1 ; c|20|1 ; d|NULL|1 ; d|NULL|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s WITH ROLLUP ORDER BY s", "NULL|5 ; a|2 ; b|1 ; c|1 ; d|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY s, n WITH ROLLUP ORDER BY s, n", "NULL|NULL|5 ; a|NULL|2 ; a|5|1 ; a|10|1 ; b|NULL|1 ; b|20|1 ; c|NULL|1 ; c|20|1 ; d|NULL|1 ; d|NULL|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY ROLLUP (s, n) ORDER BY s, n", "NULL|NULL|5 ; a|NULL|2 ; a|5|1 ; a|10|1 ; b|NULL|1 ; b|20|1 ; c|NULL|1 ; c|20|1 ; d|NULL|1 ; d|NULL|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s WITH ROLLUP HAVING COUNT(*) > 1 ORDER BY s", "NULL|5 ; a|2"},
	{"SELECT s, COUNT(*) AS c, GROUPING(s) AS g FROM D GROUP BY s WITH ROLLUP ORDER BY s", "NULL|5|1 ; a|2|0 ; b|1|0 ; c|1|0 ; d|1|0"},
	{"SELECT s, n, GROUPING(s) AS gs, GROUPING(n) AS gn, COUNT(*) AS c FROM D GROUP BY s, n WITH CUBE ORDER BY s, n", "NULL|NULL|1|0|1 ; NULL|NULL|1|1|5 ; NULL|5|1|0|1 ; NULL|10|1|0|1 ; NULL|20|1|0|2 ; a|NULL|0|1|2 ; a|5|0|0|1 ; a|10|0|0|1 ; b|NULL|0|1|1 ; b|20|0|0|1 ; c|NULL|0|1|1 ; c|20|0|0|1 ; d|NULL|0|0|1 ; d|NULL|0|1|1"},
	{"SELECT s, n, GROUPING_ID(s, n) AS gi, COUNT(*) AS c FROM D GROUP BY s, n WITH ROLLUP ORDER BY s, n", "NULL|NULL|3|5 ; a|NULL|1|2 ; a|5|0|1 ; a|10|0|1 ; b|NULL|1|1 ; b|20|0|1 ; c|NULL|1|1 ; c|20|0|1 ; d|NULL|0|1 ; d|NULL|1|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s WITH ROLLUP ORDER BY 1", "NULL|5 ; a|2 ; b|1 ; c|1 ; d|1"},
	{"SELECT s, SUM(n) FROM D GROUP BY s WITH ROLLUP ORDER BY s DESC", "d|NULL ; c|20 ; b|20 ; a|15 ; NULL|55"},
	{"SELECT TOP 3 s, SUM(n) FROM D GROUP BY s WITH ROLLUP ORDER BY s", "NULL|55 ; a|15 ; b|20"},
	{"SELECT s, SUM(n) AS t FROM D GROUP BY s WITH ROLLUP HAVING SUM(n) > 15 ORDER BY t", "b|20 ; c|20 ; NULL|55"},
	{"SELECT s, n, COUNT(*) FROM D WHERE Id > 1 GROUP BY s, n WITH ROLLUP ORDER BY s, n", "NULL|NULL|4 ; a|NULL|1 ; a|5|1 ; b|NULL|1 ; b|20|1 ; c|NULL|1 ; c|20|1 ; d|NULL|1 ; d|NULL|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY s, n WITH ROLLUP HAVING GROUPING(n) = 1 ORDER BY s, n", "NULL|NULL|5 ; a|NULL|2 ; b|NULL|1 ; c|NULL|1 ; d|NULL|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY s, n WITH CUBE HAVING GROUPING(s) = 1 ORDER BY s, n", "NULL|NULL|1 ; NULL|NULL|5 ; NULL|5|1 ; NULL|10|1 ; NULL|20|2"},
	{"SELECT D.s, R.n, COUNT(*) FROM D JOIN R ON R.Id = D.Id GROUP BY D.s, R.n WITH ROLLUP ORDER BY D.s, R.n", "NULL|NULL|3 ; a|NULL|2 ; a|5|1 ; a|10|1 ; b|NULL|1 ; b|20|1"},
	{"SELECT d.s, COUNT(*) FROM D d GROUP BY d.s WITH ROLLUP ORDER BY d.s", "NULL|5 ; a|2 ; b|1 ; c|1 ; d|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY s, n WITH ROLLUP ORDER BY GROUPING(s), GROUPING(n), s, n", "a|5|1 ; a|10|1 ; b|20|1 ; c|20|1 ; d|NULL|1 ; a|NULL|2 ; b|NULL|1 ; c|NULL|1 ; d|NULL|1 ; NULL|NULL|5"},
	{"SELECT s, MAX(n) AS m, MIN(n) AS lo, AVG(n) AS av FROM D GROUP BY s WITH ROLLUP ORDER BY s", "NULL|20|5|13 ; a|10|5|7 ; b|20|20|20 ; c|20|20|20 ; d|NULL|NULL|NULL"},
	{"SELECT COUNT(*) AS c FROM D GROUP BY s WITH ROLLUP ORDER BY c", "1 ; 1 ; 1 ; 2 ; 5"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s WITH CUBE ORDER BY s", "NULL|5 ; a|2 ; b|1 ; c|1 ; d|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY s, n WITH ROLLUP ORDER BY COUNT(*), s, n", "a|5|1 ; a|10|1 ; b|NULL|1 ; b|20|1 ; c|NULL|1 ; c|20|1 ; d|NULL|1 ; d|NULL|1 ; a|NULL|2 ; NULL|NULL|5"},
	{"SELECT ISNULL(s, 'all') AS g, COUNT(*) FROM D GROUP BY s WITH ROLLUP ORDER BY g", "a|2 ; all|5 ; b|1 ; c|1 ; d|1"},
	{"SELECT CASE WHEN GROUPING(s) = 1 THEN 'total' ELSE s END AS g, COUNT(*) FROM D GROUP BY s WITH ROLLUP ORDER BY g", "a|2 ; b|1 ; c|1 ; d|1 ; total|5"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY s, ROLLUP (n) ORDER BY s, n", "a|NULL|2 ; a|5|1 ; a|10|1 ; b|NULL|1 ; b|20|1 ; c|NULL|1 ; c|20|1 ; d|NULL|1 ; d|NULL|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY ROLLUP (s), n ORDER BY s, n", "NULL|NULL|1 ; NULL|5|1 ; NULL|10|1 ; NULL|20|2 ; a|5|1 ; a|10|1 ; b|20|1 ; c|20|1 ; d|NULL|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY CUBE (s), n ORDER BY s, n", "NULL|NULL|1 ; NULL|5|1 ; NULL|10|1 ; NULL|20|2 ; a|5|1 ; a|10|1 ; b|20|1 ; c|20|1 ; d|NULL|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY ROLLUP (s), ROLLUP (n) ORDER BY s, n", "NULL|NULL|1 ; NULL|NULL|5 ; NULL|5|1 ; NULL|10|1 ; NULL|20|2 ; a|NULL|2 ; a|5|1 ; a|10|1 ; b|NULL|1 ; b|20|1 ; c|NULL|1 ; c|20|1 ; d|NULL|1 ; d|NULL|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY s, GROUPING SETS ((n), ()) ORDER BY s, n", "a|NULL|2 ; a|5|1 ; a|10|1 ; b|NULL|1 ; b|20|1 ; c|NULL|1 ; c|20|1 ; d|NULL|1 ; d|NULL|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY ROLLUP (s, n) WITH ROLLUP", "10702 The WITH CUBE and WITH ROLLUP options are not permitted with a ROLLUP, CUBE, or GROUPING SETS specification."},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY s, ROLLUP (n) WITH ROLLUP", "10702 The WITH CUBE and WITH ROLLUP options are not permitted with a ROLLUP, CUBE, or GROUPING SETS specification."},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY CUBE (s, n) WITH CUBE", "10702 The WITH CUBE and WITH ROLLUP options are not permitted with a ROLLUP, CUBE, or GROUPING SETS specification."},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY GROUPING SETS ((s), (n)) WITH ROLLUP", "10702 The WITH CUBE and WITH ROLLUP options are not permitted with a ROLLUP, CUBE, or GROUPING SETS specification."},
	{"SELECT LOWER(s) AS ls, COUNT(*) FROM D GROUP BY LOWER(s) WITH ROLLUP ORDER BY ls", "NULL|5 ; a|2 ; b|1 ; c|1 ; d|1"},
	{"SELECT LOWER(s) AS ls, n % 2 AS p, COUNT(*) FROM D GROUP BY LOWER(s), n % 2 WITH ROLLUP ORDER BY ls, p", "NULL|NULL|5 ; a|NULL|2 ; a|0|1 ; a|1|1 ; b|NULL|1 ; b|0|1 ; c|NULL|1 ; c|0|1 ; d|NULL|1 ; d|NULL|1"},
	{"SELECT LOWER(s) + 'x' AS ls, COUNT(*) FROM D GROUP BY LOWER(s) WITH ROLLUP ORDER BY ls", "NULL|5 ; ax|2 ; bx|1 ; cx|1 ; dx|1"},
	{"SELECT LOWER(s), COUNT(*) FROM D GROUP BY ROLLUP (LOWER(s)) ORDER BY 1", "NULL|5 ; a|2 ; b|1 ; c|1 ; d|1"},
	{"SELECT s, n % 10 AS m, COUNT(*) FROM D GROUP BY s, n % 10 WITH CUBE ORDER BY s, m", "NULL|NULL|1 ; NULL|NULL|5 ; NULL|0|3 ; NULL|5|1 ; a|NULL|2 ; a|0|1 ; a|5|1 ; b|NULL|1 ; b|0|1 ; c|NULL|1 ; c|0|1 ; d|NULL|1 ; d|NULL|1"},
	{"SELECT s, nosuch, COUNT(*) FROM D GROUP BY s WITH ROLLUP", "207 Invalid column name 'nosuch'."},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY s WITH ROLLUP", "8120 Column 'D.n' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY CUBE (s, n) ORDER BY s, n", "NULL|NULL|1 ; NULL|NULL|5 ; NULL|5|1 ; NULL|10|1 ; NULL|20|2 ; a|NULL|2 ; a|5|1 ; a|10|1 ; b|NULL|1 ; b|20|1 ; c|NULL|1 ; c|20|1 ; d|NULL|1 ; d|NULL|1"},
	{"SELECT LOWER(s) AS ls, GROUPING(LOWER(s)) AS g, COUNT(*) FROM D GROUP BY ROLLUP (LOWER(s)) ORDER BY ls", "NULL|1|5 ; a|0|2 ; b|0|1 ; c|0|1 ; d|0|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY s, ROLLUP (s, n) ORDER BY s, n", "a|NULL|2 ; a|NULL|2 ; a|5|1 ; a|10|1 ; b|NULL|1 ; b|NULL|1 ; b|20|1 ; c|NULL|1 ; c|NULL|1 ; c|20|1 ; d|NULL|1 ; d|NULL|1 ; d|NULL|1"},
}

func TestALegacyWithRollupAndWithCubeAreTheRollupAndCubeLists(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range legacyRollupCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
