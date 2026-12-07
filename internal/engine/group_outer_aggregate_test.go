// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strconv"
	"strings"
	"testing"
)

// An aggregate of a column of the grouped statement inside a sub-select of its HAVING or select list is that aggregate over the group, and no call the sub-select makes (1521); one over the sub-select's own columns, or over none, is still Msg 147 in its WHERE. Each answer is SQL Server 2022's over the rows of outerBareSetup; a column of the grouped statement read in a sub-select outside such an aggregate must be grouped (Msg 8121 or 8120), as it is outside one.
var groupOuterAggregateCases = []struct{ sql, want string }{
	{"SELECT s, MAX(n) AS m FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n))", "a|10 ; b|20 ; c|20"},
	{"SELECT s, MAX(n) AS m FROM D GROUP BY s HAVING EXISTS (SELECT 10/(R.Id - 2) FROM R WHERE R.n = MAX(D.n))", "a|10 ; b|20 ; c|20"},
	{"SELECT s, MAX(n) AS m FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = SUM(D.n))", "b|20 ; c|20"},
	{"SELECT s, MAX(n) AS m FROM D GROUP BY s HAVING (SELECT COUNT(*) FROM E WHERE k > MAX(D.n) * 10) = 2", "a|10"},
	{"SELECT s, MAX(n) AS m FROM D GROUP BY s HAVING s IN (SELECT 'a' FROM E WHERE E.Id = MIN(D.Id))", "a|10"},
	{"SELECT s, (SELECT COUNT(*) FROM R WHERE R.n = MAX(D.n)) AS c FROM D GROUP BY s", "a|1 ; b|1 ; c|1 ; d|0"},
	{"SELECT s, (SELECT COUNT(*) FROM R WHERE R.n <= SUM(D.n)) AS c FROM D GROUP BY s", "a|2 ; b|3 ; c|3 ; d|0"},
	{"SELECT s, COUNT(*) AS c FROM D GROUP BY s HAVING (SELECT COUNT(*) FROM R WHERE R.n < COUNT(D.Id) * 10) > 0", "a|2 ; b|1 ; c|1 ; d|1"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n) AND R.Id > 0)", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n) OR R.Id = 5)", "a ; b ; c ; d"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R GROUP BY R.Id HAVING MAX(R.n) = MAX(D.n))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(R.n))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n) + MAX(R.n))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n)) GROUP BY s", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s FROM D WHERE n = MAX(n) GROUP BY s", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n)) ORDER BY s DESC", "c ; b ; a"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = COUNT(*))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM E WHERE E.k = MAX(n) * 10)", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(n))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT x.s FROM D x GROUP BY x.s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(x.n))", "a ; b ; c"},
	{"SELECT s, COUNT(*) AS c FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = AVG(D.n))", "b|1 ; c|1"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n < AVG(D.n))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n * 2) / 2)", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.Id = COUNT(DISTINCT D.n))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.Id = COUNT(D.n))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = SUM(D.n * 1000000000))", "8115 Arithmetic overflow error converting expression to data type int."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n > MAX(D.n * 1.5))", "a"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n < MAX(D.n * 1.5) AND R.Id IN (SELECT Id FROM E WHERE E.k > SUM(D.n)))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.Id IN (SELECT Id FROM E WHERE E.k = MAX(D.n) * 10))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.Id IN (SELECT Id FROM E WHERE E.k = MAX(R.n) * 10))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s FROM D GROUP BY s HAVING s IN (SELECT 'a' FROM E WHERE E.k > MAX(D.n)) AND COUNT(*) > 0", "a"},
	{"SELECT s FROM D GROUP BY s HAVING COUNT(*) > 0 AND EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING NOT EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n))", "d"},
	{"SELECT s FROM D GROUP BY s HAVING (SELECT COUNT(*) FROM R WHERE R.n <= MAX(D.n)) = 2", "a"},
	{"SELECT s FROM D GROUP BY s HAVING (SELECT MAX(R.n) FROM R WHERE R.n <= MAX(D.n)) = 10", "a"},
	{"SELECT s FROM D GROUP BY s HAVING MAX(D.n) = (SELECT MAX(R.n) FROM R WHERE R.n <= MAX(D.n))", "a ; b ; c"},
	{"SELECT s, (SELECT COUNT(*) FROM R WHERE R.n = MAX(D.n)) AS c FROM D GROUP BY s ORDER BY c DESC, s", "a|1 ; b|1 ; c|1 ; d|0"},
	{"SELECT s, MAX(n) AS m, (SELECT MAX(R.n) FROM R WHERE R.n <= MAX(D.n)) AS r FROM D GROUP BY s", "a|10|10 ; b|20|20 ; c|20|20 ; d|NULL|NULL"},
	{"SELECT s, (SELECT MAX(E.k) FROM E WHERE E.k <= MAX(D.n) * 10) + 1 AS r FROM D GROUP BY s", "a|101 ; b|201 ; c|201 ; d|NULL"},
	{"SELECT COUNT(*) AS c FROM D HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n))", "5"},
	{"SELECT COUNT(*) AS c FROM D WHERE 1 = 0 HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n))", ""},
	{"SELECT COUNT(*) AS c FROM D WHERE 1 = 0 HAVING EXISTS (SELECT 1 FROM R WHERE R.n IS NULL OR R.n = MAX(D.n))", ""},
	{"SELECT COUNT(*) AS c, (SELECT COUNT(*) FROM R WHERE R.n = MAX(D.n)) AS r FROM D", "5|1"},
	{"SELECT D.s, COUNT(*) AS c FROM D JOIN R ON R.Id = D.Id GROUP BY D.s HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = MAX(R.Id))", "a|2 ; b|1"},
	{"SELECT D.s FROM D JOIN R ON R.Id = D.Id GROUP BY D.s HAVING EXISTS (SELECT 1 FROM E WHERE E.k = MAX(R.n) * 10 AND E.Id = MAX(D.Id))", "b"},
	{"SELECT D.s FROM D JOIN R ON R.Id = D.Id GROUP BY D.s HAVING EXISTS (SELECT 1 FROM R r2 WHERE r2.n = MAX(R.n))", "a ; b"},
	{"SELECT D.s FROM D JOIN R ON R.Id = D.Id GROUP BY D.s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n))", "a ; b"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R r2 WHERE r2.n = MAX(R.n))", "4104 The multi-part identifier \"R.n\" could not be bound."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n) AND EXISTS (SELECT 1 FROM E WHERE E.Id = R.Id AND E.k >= MIN(D.Id)))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n) AND EXISTS (SELECT 1 FROM E WHERE E.Id = R.Id AND E.k >= MAX(R.n)))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM (SELECT Id, n FROM R) r2 WHERE r2.n = MAX(D.n))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R JOIN E ON E.Id = R.Id WHERE E.k = MAX(D.n) * 10)", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R GROUP BY R.Id HAVING R.Id = MAX(D.Id))", "a ; b"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n)) AND s <> 'a'", "b ; c"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n)) UNION SELECT 'z'", "a ; b ; c ; z"},
	{"SELECT s FROM D GROUP BY s HAVING CASE WHEN EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n)) THEN 1 ELSE 0 END = 1", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING ISNULL((SELECT MAX(R.n) FROM R WHERE R.n = MAX(D.n)), 0) > 0", "a ; b ; c"},
	{"SELECT s, MAX(n) AS m FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = m)", "207 Invalid column name 'm'."},
	{"SELECT s, CASE WHEN EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n)) THEN 'y' ELSE 'n' END AS e FROM D GROUP BY s", "a|y ; b|y ; c|y ; d|n"},
	{"SELECT s, CASE WHEN MAX(n) > 5 THEN (SELECT COUNT(*) FROM R WHERE R.n <= MAX(D.n)) ELSE 0 END AS e FROM D GROUP BY s", "a|2 ; b|3 ; c|3 ; d|0"},
	{"SELECT s, MAX(n) AS m FROM D GROUP BY s HAVING MAX(n) > (SELECT MIN(R.n) FROM R WHERE R.n < MAX(D.n))", "a|10 ; b|20 ; c|20"},
	{"SELECT s, MAX(n) + (SELECT COUNT(*) FROM R WHERE R.n <= MAX(D.n)) AS e FROM D GROUP BY s", "a|12 ; b|23 ; c|23 ; d|NULL"},
	{"SELECT s, GROUPING(s) AS g FROM D GROUP BY ROLLUP (s) HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n))", "a|0 ; b|0 ; c|0 ; NULL|1"},
	{"SELECT s, (SELECT COUNT(*) FROM R WHERE R.n = MAX(D.n)) AS c FROM D GROUP BY ROLLUP (s)", "a|1 ; b|1 ; c|1 ; d|0 ; NULL|1"},
	{"SELECT TOP 2 s, (SELECT COUNT(*) FROM R WHERE R.n <= MAX(D.n)) AS c FROM D GROUP BY s ORDER BY c DESC, s", "b|3 ; c|3"},
	{"SELECT x.s FROM (SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n))) x", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n)) AND EXISTS (SELECT 1 FROM R WHERE R.n = MIN(D.n))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(CASE WHEN D.n > 5 THEN D.n END))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = SUM(CASE WHEN D.Id > 1 THEN 1 ELSE 0 END) * 10)", "a ; b ; c ; d"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(ISNULL(D.n, 0)))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(ABS(D.n)))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = ABS(MAX(D.n)))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n + 1) - 1)", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = STRING_AGG(D.s, ',') + 0)", "245 Conversion failed when converting the varchar value 'a,a' to data type int."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = ABS(D.n))", "8121 Column 'D.n' is invalid in the HAVING clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.Id = LEN(D.s))", "a ; b ; c ; d"},
	{"SELECT s, (SELECT COUNT(*) FROM R WHERE R.Id = LEN(D.s)) AS c FROM D GROUP BY s", "a|1 ; b|1 ; c|1 ; d|1"},
	{"SELECT s, (SELECT COUNT(*) FROM R WHERE R.n = D.n) AS c FROM D GROUP BY s", "8120 Column 'D.n' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT s FROM D GROUP BY s HAVING (SELECT COUNT(*) FROM R WHERE R.n = D.n) > 0", "8121 Column 'D.n' is invalid in the HAVING clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT s FROM D GROUP BY s HAVING s IN (SELECT 'a' FROM R WHERE R.n = D.n)", "8121 Column 'D.n' is invalid in the HAVING clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n) AND R.Id = D.Id)", "8121 Column 'D.Id' is invalid in the HAVING clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n) AND R.Id = LEN(D.s))", "a"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM E WHERE E.k = n)", "8121 Column 'D.n' is invalid in the HAVING clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = D.n)", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id, (SELECT COUNT(*) FROM R WHERE R.n = D.n) AS c FROM D", "1|1 ; 2|1 ; 3|1 ; 4|0 ; 5|1"},
	{"SELECT COUNT(*) AS a, (SELECT COUNT(*) FROM R WHERE R.n = D.n) AS c FROM D", "8120 Column 'D.n' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT LOWER(s) AS l FROM D GROUP BY LOWER(s) HAVING EXISTS (SELECT 1 FROM R WHERE R.Id = LEN(LOWER(D.s)))", "a ; b ; c ; d"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = (SELECT MAX(E.k) FROM E WHERE E.Id = D.Id))", "8121 Column 'D.Id' is invalid in the HAVING clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT D.s FROM D JOIN R ON R.Id = D.Id GROUP BY D.s HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = R.Id)", "8121 Column 'R.Id' is invalid in the HAVING clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT D.s FROM D JOIN R ON R.Id = D.Id GROUP BY D.s, R.Id HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = R.Id)", "a ; b ; a"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n) AND EXISTS (SELECT 1 FROM E WHERE E.Id = D.Id))", "8121 Column 'D.Id' is invalid in the HAVING clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n) AND EXISTS (SELECT 1 FROM E WHERE E.k = MAX(D.n) * 10))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R r JOIN E e ON e.Id = r.Id WHERE e.k = MAX(D.n) * 10 AND r.n = LEN(D.s))", ""},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = D.s)", "245 Conversion failed when converting the varchar value 'a' to data type int."},
	{"SELECT s, MAX(n) AS m FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n < 5 OR D.s = 'a')", "a|10"},
	{"SELECT s FROM D GROUP BY s ORDER BY (SELECT COUNT(*) FROM R WHERE R.n = MAX(D.n))", "d ; a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM D d2 WHERE d2.n = MAX(D.n))", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM D WHERE D.n = MAX(D.n))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.Id = LEN(STRING_AGG(D.s, ',') WITHIN GROUP (ORDER BY D.n DESC)) - 1)", "a"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(CASE WHEN D.n > 5 THEN 1 END) * 10)", "a ; b ; c"},
	{"SELECT s FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = D.n) GROUP BY s", "a ; b ; c"},
	{"SELECT s FROM D JOIN R ON R.n = D.n AND EXISTS (SELECT 1 FROM E WHERE E.Id = D.Id) GROUP BY s", "a ; b"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(10))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = SUM(D.n) - SUM(D.n) + MAX(10))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s FROM D GROUP BY s HAVING s IN (SELECT 'a' FROM E WHERE E.k > SUM(D.n * 1000000000))", "8115 Arithmetic overflow error converting expression to data type int."},
	{"SELECT s, (SELECT COUNT(*) FROM R WHERE R.n < SUM(D.n * 1000000000)) AS c FROM D GROUP BY s", "8115 Arithmetic overflow error converting expression to data type int."},
	{"SELECT s FROM D GROUP BY s HAVING CASE WHEN EXISTS (SELECT 1 FROM R WHERE R.n < SUM(D.n * 1000000000)) THEN 1 ELSE 0 END = 1", "8115 Arithmetic overflow error converting expression to data type int."},
	{"SELECT s, CASE WHEN EXISTS (SELECT 1 FROM R WHERE R.n < SUM(D.n * 1000000000)) THEN 1 ELSE 0 END AS e FROM D GROUP BY s", "8115 Arithmetic overflow error converting expression to data type int."},
}

func TestAnAggregateOfAnOuterColumnInASubSelectOfAGroupIsTheGroups(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range groupOuterAggregateCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// SQL Server refuses an aggregate over a column of the grouped statement and a column of the sub-select (Msg 8124) and over a sub-select (Msg 130); the gateway refuses them too, by another number (D407Q-07).
func TestAnAggregateOverAnOuterColumnAndAnotherColumnIsStillAnError(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, sql := range []string{
		"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n + R.n))",
		"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(CASE WHEN R.Id > 1 THEN D.n END))",
		"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(CASE WHEN D.n > 5 THEN R.n END))",
		"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.Id = LEN(STRING_AGG(D.s, ',') WITHIN GROUP (ORDER BY R.n)) - 1)",
		"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n + (SELECT 1)))",
	} {
		got := answerText(t, b, sql)
		if _, err := strconv.Atoi(strings.Fields(got + " x")[0]); err != nil {
			t.Errorf("%s\n got %s, want an error", sql, got)
		}
	}
}
