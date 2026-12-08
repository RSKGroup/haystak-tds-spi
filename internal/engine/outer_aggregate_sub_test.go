// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// An aggregate in a sub-select that reads columns of the enclosing statement alone is the enclosing statement's (1567): it runs over that statement's rows (or the group of its GROUP BY), makes the statement an aggregate query, and is Msg 147 in its WHERE and Msg 1015 in a JOIN's ON. The aggregate is a select item of the sub-select (MAX(D.n)) or a call in an expression of it. Each answer is SQL Server 2022's over D, R, E of outerBareSetup (the database is the session's, written q407db); the sub-selects that answer several rows (a FROM R under an outer aggregate) are Msg 512.
var outerAggregateSubCases = []struct{ sql, want string }{
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT MAX(D.n) FROM R)", "a ; b ; c ; d"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT MAX(D.n) FROM R) ORDER BY s", "a ; b ; c ; d"},
	{"SELECT s FROM D GROUP BY s HAVING (SELECT MAX(D.n) FROM R) > 10 ORDER BY s", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT s, (SELECT MAX(D.n) FROM R) FROM D GROUP BY s ORDER BY s", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT s, (SELECT SUM(D.n) FROM R) FROM D GROUP BY s ORDER BY s", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT s, (SELECT COUNT(D.n) FROM R) FROM D GROUP BY s ORDER BY s", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT s, (SELECT MIN(D.n) + 1 FROM R) FROM D GROUP BY s ORDER BY s", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT s, (SELECT MAX(D.n) + MAX(R.n) FROM R) FROM D GROUP BY s ORDER BY s", "a|30 ; b|40 ; c|40 ; d|NULL"},
	{"SELECT s, (SELECT COUNT(*) FROM R WHERE R.n = MAX(D.n)) FROM D GROUP BY s ORDER BY s", "a|1 ; b|1 ; c|1 ; d|0"},
	{"SELECT (SELECT COUNT(*) FROM R WHERE R.n = MAX(D.n)) AS c FROM D", "1"},
	{"SELECT (SELECT MAX(D.n) FROM R) AS c FROM D", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D", "20"},
	{"SELECT (SELECT MAX(n) FROM R) AS c FROM D", "20 ; 20 ; 20 ; 20 ; 20"},
	{"SELECT (SELECT COUNT(*) FROM R WHERE R.n = D.n) AS c FROM D", "1 ; 1 ; 1 ; 0 ; 1"},
	{"SELECT s, (SELECT MAX(D.n)) FROM D GROUP BY s ORDER BY s", "a|10 ; b|20 ; c|20 ; d|NULL"},
	{"SELECT s, (SELECT COUNT(D.n)) FROM D GROUP BY s ORDER BY s", "a|2 ; b|1 ; c|1 ; d|0"},
	{"SELECT s, (SELECT MAX(D.Id) FROM R WHERE R.Id = 1) FROM D GROUP BY s ORDER BY s", "a|5 ; b|2 ; c|3 ; d|4"},
	{"SELECT s, (SELECT MAX(D.n) FROM R WHERE R.Id > 1) FROM D GROUP BY s ORDER BY s", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT s, (SELECT MAX(D.n) FROM R WHERE R.Id > 100) FROM D GROUP BY s ORDER BY s", "a|NULL ; b|NULL ; c|NULL ; d|NULL"},
	{"SELECT s, (SELECT TOP 1 MAX(D.n) FROM R) FROM D GROUP BY s ORDER BY s", "a|10 ; b|20 ; c|20 ; d|NULL"},
	{"SELECT s, (SELECT MAX(D.n) FROM R GROUP BY R.Id HAVING COUNT(*) > 5) FROM D GROUP BY s ORDER BY s", "a|NULL ; b|NULL ; c|NULL ; d|NULL"},
	{"SELECT s, (SELECT SUM(D.n) OVER () FROM R) FROM D GROUP BY s ORDER BY s", "8120 Column 'D.n' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT s, (SELECT STRING_AGG(D.s, ',') FROM R) FROM D GROUP BY s ORDER BY s", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT s, (SELECT MAX(D.n) FROM R) AS m, COUNT(*) FROM D GROUP BY s ORDER BY s", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT s FROM D GROUP BY s HAVING MAX(n) > (SELECT MAX(D.n) FROM R) ORDER BY s", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM R WHERE R.n = MAX(D.n)) ORDER BY s", "a ; b ; c"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT MAX(D.n) FROM R WHERE R.Id > 100) ORDER BY s", ""},
	{"SELECT s, (SELECT MAX(D.n) FROM R) FROM D GROUP BY s HAVING COUNT(*) > 1 ORDER BY s", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT s, (SELECT MAX(x.n) FROM R) FROM D GROUP BY s ORDER BY s", "4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT s, (SELECT MAX(D.n) FROM D) FROM D GROUP BY s ORDER BY s", "a|20 ; b|20 ; c|20 ; d|20"},
	{"SELECT s, (SELECT MAX(R.n) FROM R) FROM D GROUP BY s ORDER BY s", "a|20 ; b|20 ; c|20 ; d|20"},
	{"SELECT (SELECT MAX(D.n) FROM R) FROM D", "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{"SELECT Id, (SELECT MAX(D.n) FROM R) FROM D", "8120 Column 'D.Id' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT Id FROM D WHERE n = (SELECT MAX(D.n) FROM R)", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT s, (SELECT MAX(D.n) + COUNT(R.n) FROM R) AS m FROM D GROUP BY s ORDER BY s", "a|13 ; b|23 ; c|23 ; d|NULL"},
	{"SELECT 1 AS x FROM D ORDER BY (SELECT MAX(D.n))", "1"},
	{"SELECT CASE WHEN (SELECT MAX(D.n)) > 10 THEN 'y' ELSE 'n' END AS c FROM D", "y"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D JOIN R ON D.Id = R.Id", "20"},
	{"SELECT (SELECT MAX(x.n)) AS c FROM D x", "20"},
	{"SELECT (SELECT MAX(n)) AS c FROM D", "20"},
	{"SELECT (SELECT COUNT(DISTINCT D.s)) AS c FROM D", "4"},
	{"SELECT (SELECT STRING_AGG(D.s, ',')) AS c FROM D", "a,b,c,d,a"},
	{"SELECT (SELECT STRING_AGG(D.s, ',') WITHIN GROUP (ORDER BY D.s DESC)) AS c FROM D", "d,c,b,a,a"},
	{"SELECT (SELECT MAX(D.n * 2)) AS c FROM D", "40"},
	{"SELECT (SELECT SUM(CASE WHEN D.n > 5 THEN 1 ELSE 0 END)) AS c FROM D", "3"},
	{"SELECT s FROM D GROUP BY s HAVING (SELECT MAX(D.n)) > 10 ORDER BY s", "b ; c"},
	{"SELECT (SELECT (SELECT MAX(D.n))) AS c FROM D", "20"},
	{"SELECT COUNT(*) AS k, (SELECT MAX(D.n)) AS c FROM D", "5|20"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D WHERE s = 'a'", "10"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D WHERE n > 1000", "NULL"},
	{"SELECT (SELECT COUNT(D.n)) AS c FROM D WHERE 1 = 0", "0"},
	{"SELECT (SELECT MAX(D.n)) AS a, (SELECT MIN(D.n)) AS b FROM D", "20|5"},
	{"SELECT Id, (SELECT MAX(D.n)) AS c FROM D", "8120 Column 'D.Id' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT TOP 1 (SELECT MAX(D.n)) AS c FROM D", "20"},
	{"SELECT DISTINCT (SELECT MAX(D.n)) AS c FROM D", "20"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D UNION ALL SELECT 1", "20 ; 1"},
	{"SELECT Id FROM D WHERE n = (SELECT MAX(D.n))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT Id FROM D WHERE EXISTS (SELECT MAX(D.n) FROM R)", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT * FROM (SELECT (SELECT MAX(D.n)) AS m FROM D) t", "20"},
	{"SELECT s, (SELECT MAX(D.n) + LEN(D.s)) AS m FROM D GROUP BY s ORDER BY s", "a|11 ; b|21 ; c|21 ; d|NULL"},
	{"SELECT s FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = (SELECT MAX(D.n)))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT (SELECT MAX(R.n) FROM R WHERE R.Id = D.Id) AS c FROM D ORDER BY Id", "10 ; 20 ; NULL ; NULL ; 5"},
	{"SELECT (SELECT MAX(D.n)) FROM D", "20"},
	{"SELECT (SELECT MAX(D.n)) AS c, s FROM D", "8120 Column 'D.s' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D HAVING COUNT(*) > 100", ""},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D HAVING COUNT(*) > 1", "20"},
	{"SELECT (SELECT SUM(D.n)) AS c FROM D", "55"},
	{"SELECT (SELECT AVG(D.n)) AS c FROM D", "13"},
	{"SELECT (SELECT COUNT_BIG(D.n)) AS c FROM D", "4"},
	{"SELECT (SELECT MIN(D.s)) AS c FROM D", "a"},
	{"SELECT (SELECT MAX(D.n)) + 1 AS c FROM D", "21"},
	{"SELECT ISNULL((SELECT MAX(D.n)), 0) AS c FROM D", "20"},
	{"SELECT * FROM (SELECT (SELECT MAX(D.n)) AS m FROM D) t WHERE m > 5", "20"},
	{"SELECT * FROM (SELECT (SELECT MAX(D.n)) AS m FROM D) t WHERE m > 50", ""},
	{"WITH c AS (SELECT (SELECT MAX(D.n)) AS m FROM D) SELECT * FROM c", "20"},
	{"WITH c AS (SELECT (SELECT MAX(D.n)) AS m FROM D) SELECT * FROM c WHERE m = 20", "20"},
	{"SELECT t.m, E.Id FROM (SELECT (SELECT MAX(D.n)) AS m FROM D) t CROSS JOIN E ORDER BY E.Id", "20|1 ; 20|2 ; 20|5"},
	{"SELECT (SELECT MAX(D.n) FROM R WHERE R.Id = 1) AS c FROM D", "20"},
	{"SELECT (SELECT MAX(D.n) FROM R WHERE R.Id = 1) AS c FROM D WHERE s = 'a'", "10"},
	{"SELECT (SELECT SUM(D.n) FROM R WHERE R.Id = 1) AS c FROM D", "55"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D d1 JOIN D d2 ON d1.Id = d2.Id", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT (SELECT MAX(d1.n)) AS c FROM D d1 JOIN D d2 ON d1.Id = d2.Id", "20"},
	{"SELECT (SELECT MAX(d1.n + d2.n)) AS c FROM D d1 JOIN D d2 ON d1.Id = d2.Id", "40"},
	{"SELECT (SELECT MAX(d1.n) + MAX(d2.n)) AS c FROM D d1 JOIN D d2 ON d1.Id = d2.Id", "40"},
	{"SELECT (SELECT COUNT(*) FROM R WHERE R.Id > 100 AND R.n = MAX(D.n)) AS c FROM D", "0"},
	{"SELECT (SELECT MAX(dbo.D.n)) AS c FROM D", "20"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM dbo.D", "20"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM dbo.D AS x", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT (SELECT MAX(D.n) FROM R WHERE R.Id = 1) AS c FROM D ORDER BY c", "20"},
	{"SELECT s, COUNT(*) AS k, (SELECT MAX(D.n)) AS m FROM D GROUP BY s HAVING (SELECT COUNT(D.n)) > 2 ORDER BY s", ""},
	{"SELECT s FROM D GROUP BY s ORDER BY (SELECT MAX(D.n)), s", "d ; a ; b ; c"},
	{"SELECT s FROM D GROUP BY s ORDER BY (SELECT MIN(D.n)) DESC, s", "b ; c ; a ; d"},
	{"SELECT Id FROM D WHERE n > (SELECT MAX(D.n))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT Id FROM D WHERE n IN (SELECT MAX(D.n))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT Id FROM D WHERE n IN (SELECT MAX(D.n) FROM R)", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = (SELECT MAX(D.n)))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT Id FROM D WHERE CASE WHEN (SELECT MAX(D.n)) > 5 THEN 1 ELSE 0 END = 1", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT zz, (SELECT MAX(D.n)) AS c FROM D", "207 Invalid column name 'zz'."},
	{"SELECT (SELECT MAX(D.n)) AS c, zz FROM D WHERE zz = 1", "207 Invalid column name 'zz'. | 207 Invalid column name 'zz'."},
	{"SELECT Id FROM D WHERE zz = (SELECT MAX(D.n))", "207 Invalid column name 'zz'."},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D ORDER BY Id", "8127 Column \"D.Id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D ORDER BY c", "20"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D ORDER BY 1", "20"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D GROUP BY s", "10 ; 20 ; 20 ; NULL"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D GROUP BY s ORDER BY s", "10 ; 20 ; 20 ; NULL"},
	{"SELECT COUNT(*) FROM D WHERE n = (SELECT MAX(D.n))", "147 An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."},
	{"SELECT (SELECT MAX(D.n)) AS c, COUNT(*) FROM D", "20|5"},
	{"SELECT (SELECT MAX(D.n)) AS c, SUM(n) FROM D", "20|55"},
	{"SELECT (SELECT MAX(D.n) + SUM(D.n)) AS c FROM D", "75"},
	{"SELECT s, (SELECT m FROM (SELECT MAX(D.n) AS m) t) AS c FROM D GROUP BY s ORDER BY s", "a|10 ; b|20 ; c|20 ; d|NULL"},
	{"SELECT (SELECT m FROM (SELECT MAX(D.n) AS m) t) AS c FROM D", "20"},
	{"SELECT (SELECT t.m FROM (SELECT MAX(D.n) AS m) t) AS c FROM D", "20"},
	{"SELECT (SELECT m + 1 FROM (SELECT MAX(D.n) AS m) t) AS c FROM D", "21"},
	{"SELECT (SELECT * FROM (SELECT MAX(D.n) AS m) t) AS c FROM D", "20"},
	{"SELECT (SELECT TOP 1 m FROM (SELECT MAX(D.n) AS m, MIN(D.n) AS k FROM R) t) AS c FROM D", "20"},
	{"SELECT s, (SELECT TOP 1 m FROM (SELECT MAX(D.n) AS m, MIN(D.n) AS k FROM R) t) AS c FROM D GROUP BY s ORDER BY s", "a|10 ; b|20 ; c|20 ; d|NULL"},
	{"SELECT s, (SELECT COUNT(*) FROM (SELECT MAX(D.n) AS m FROM R) t) AS c FROM D GROUP BY s ORDER BY s", "a|3 ; b|3 ; c|3 ; d|3"},
	{"SELECT s, (SELECT MAX(m) FROM (SELECT MAX(D.n) AS m FROM R) t) AS c FROM D GROUP BY s ORDER BY s", "a|10 ; b|20 ; c|20 ; d|NULL"},
	{"SELECT CASE WHEN 1 = 0 THEN 0 ELSE (SELECT MAX(D.n)) END AS c FROM D", "20"},
	{"SELECT 1 + (SELECT MAX(D.n)) AS c FROM D", "21"},
	{"SELECT CASE WHEN 1 = 1 THEN (SELECT MAX(D.n)) ELSE 0 END AS c FROM D", "20"},
	{"SELECT CASE (SELECT MAX(D.n)) WHEN 20 THEN 'x' ELSE 'y' END AS c FROM D", "x"},
	{"SELECT CASE 20 WHEN (SELECT MAX(D.n)) THEN 'x' ELSE 'y' END AS c FROM D", "x"},
	{"SELECT CASE WHEN EXISTS (SELECT MAX(D.n) FROM R) THEN 1 ELSE 0 END AS c FROM D", "1"},
	{"SELECT CASE WHEN 5 < (SELECT MAX(D.n)) THEN 'x' ELSE 'y' END AS c FROM D", "x"},
	{"SELECT CASE WHEN NOT ((SELECT MAX(D.n)) > 50) THEN 'x' ELSE 'y' END AS c FROM D", "x"},
	{"SELECT CASE WHEN 1 = 1 AND (SELECT MAX(D.n)) > 5 THEN 'x' ELSE 'y' END AS c FROM D", "x"},
	{"SELECT CASE WHEN 1 = 0 OR (SELECT MAX(D.n)) > 5 THEN 'x' ELSE 'y' END AS c FROM D", "x"},
	{"SELECT COALESCE(NULL, (SELECT MAX(D.n))) AS c FROM D", "20"},
	{"SELECT CAST((SELECT MAX(D.n)) AS varchar(5)) AS c FROM D", "20"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D ORDER BY (SELECT MIN(D.n))", "20"},
	{"SELECT 1 AS c FROM D ORDER BY CASE WHEN (SELECT MAX(D.n)) > 5 THEN 1 ELSE 0 END", "1"},
	{"SELECT (SELECT MAX(n)) AS c", "207 Invalid column name 'n'."},
	{"SELECT (SELECT MAX(x.n)) AS c", "4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT (SELECT COUNT(1)) AS c", "1"},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D x", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT (SELECT COUNT(*)) AS c FROM D", "1 ; 1 ; 1 ; 1 ; 1"},
	{"SELECT (SELECT COUNT(*) FROM R) AS c FROM D", "3 ; 3 ; 3 ; 3 ; 3"},
	{"SELECT (SELECT MAX(D.n) FROM R WHERE R.Id = 1) AS c FROM D x", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT (SELECT MAX(D.n) FROM R) AS c FROM D x", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT (SELECT COUNT(*) FROM R WHERE R.n = MAX(D.n)) AS c FROM D x", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT x.s, (SELECT MAX(D.n)) AS c FROM D x GROUP BY x.s", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT x.s, (SELECT MAX(x.n)) AS c FROM D x GROUP BY x.s ORDER BY x.s", "a|10 ; b|20 ; c|20 ; d|NULL"},
	{"SELECT s, (SELECT MAX(D.n)) AS c FROM D x GROUP BY s", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D x WHERE 1 = 0", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT (SELECT MAX(D.n)) AS c FROM D x HAVING COUNT(*) > 100", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT s, (SELECT COUNT(*) FROM R WHERE R.n = MAX(D.n)) AS c FROM D x GROUP BY s", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT s, (SELECT MAX(D.n) + 1 FROM R WHERE R.Id = 1) AS c FROM D x GROUP BY s", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT s, (SELECT MAX(D.n) FROM R WHERE R.Id = 1) AS c FROM D x GROUP BY s", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT s, (SELECT COUNT(*) FROM R WHERE R.n = D.n) AS c FROM D x GROUP BY s", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT (SELECT COUNT(*) FROM R WHERE R.n = D.n) AS c FROM D x", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT (SELECT MAX(CASE D.n WHEN 5 THEN 1 ELSE 0 END)) AS c FROM D", "1"},
	{"SELECT (SELECT MAX(CASE WHEN 1 = 0 THEN 1 ELSE D.n END)) AS c FROM D", "20"},
	{"SELECT (SELECT MAX(CASE 5 WHEN D.n THEN 1 ELSE 0 END)) AS c FROM D", "1"},
	{"SELECT (SELECT MAX(CASE WHEN 1 = 1 THEN D.n ELSE 0 END)) AS c FROM D", "20"},
	{"SELECT (SELECT MAX(SUM(D.n) OVER ())) AS c FROM D", "4109 Windowed functions cannot be used in the context of another windowed function or aggregate."},
	{"SELECT (SELECT STRING_AGG('x', ',') WITHIN GROUP (ORDER BY D.n + 0)) AS c FROM D", "x,x,x,x,x"},
	{"SELECT (SELECT STRING_AGG('x', ',') WITHIN GROUP (ORDER BY D.n)) AS c FROM D", "x,x,x,x,x"},
	{"SELECT s, (SELECT MAX(CASE D.n WHEN 5 THEN 1 ELSE 0 END)) AS c FROM D GROUP BY s ORDER BY s", "a|1 ; b|0 ; c|0 ; d|0"},
	{"SELECT s, (SELECT MAX(CASE WHEN 1 = 0 THEN 1 ELSE D.n END)) AS c FROM D GROUP BY s ORDER BY s", "a|10 ; b|20 ; c|20 ; d|NULL"},
	{"SELECT s, (SELECT MAX(CASE 5 WHEN D.n THEN 1 ELSE 0 END)) AS c FROM D GROUP BY s ORDER BY s", "a|1 ; b|0 ; c|0 ; d|0"},
	{"SELECT s, (SELECT STRING_AGG('x', ',') WITHIN GROUP (ORDER BY D.n + 0)) AS c FROM D GROUP BY s ORDER BY s", "a|x,x ; b|x ; c|x ; d|x"},
	{"SELECT s, (SELECT MAX(CASE D.n WHEN 5 THEN 1 ELSE 0 END)) AS c FROM D x GROUP BY s ORDER BY s", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT s, (SELECT MAX(D.n) + D.Id) AS c FROM D GROUP BY s", "8120 Column 'D.Id' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT (SELECT MAX(D.n) + D.Id) AS c FROM D", "8120 Column 'D.Id' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT s, (SELECT MAX(D.n) + LEN(D.s) + COUNT(*) FROM R) AS c FROM D GROUP BY s ORDER BY s", "a|14 ; b|24 ; c|24 ; d|NULL"},
	{"SELECT Id FROM D WHERE MAX((SELECT MAX(D.n))) > 1", "130 Cannot perform an aggregate function on an expression containing an aggregate or a subquery."},
	{"SELECT (SELECT MAX(D.n) + D.Id FROM R WHERE R.Id = 1) AS c FROM D", "8120 Column 'D.Id' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT Id, (SELECT MAX(x.n) FROM R) AS c FROM D", "4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT Id, (SELECT MAX(D.n) FROM R) AS c FROM D x", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT Id, (SELECT MAX(D.n)) AS c FROM D x", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT Id, (SELECT MAX(x.n)) AS c FROM D", "4104 The multi-part identifier \"x.n\" could not be bound."},
}

func TestAnAggregateOfTheOuterColumnsInASubSelectIsTheOuterStatementsOwn(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range outerAggregateSubCases {
		if got := bindAnswer(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// An aggregate in a JOIN's ON, of the statement's own columns, is Msg 1015 whether it is written there or in a sub-select of the ON (SQL Server 2022's answers; the class is 15).
var outerAggregateOnCases = []struct{ sql, want string }{
	{"SELECT D.Id FROM D JOIN R ON MAX(D.n) = R.n", "1015 An aggregate cannot appear in an ON clause unless it is in a subquery contained in a HAVING clause or select list, and the column being aggregated is an outer reference."},
	{"SELECT D.Id FROM D JOIN R ON R.n = (SELECT MAX(D.n) FROM E)", "1015 An aggregate cannot appear in an ON clause unless it is in a subquery contained in a HAVING clause or select list, and the column being aggregated is an outer reference."},
	{"SELECT D.Id FROM D JOIN R ON EXISTS (SELECT MAX(D.n) FROM E)", "1015 An aggregate cannot appear in an ON clause unless it is in a subquery contained in a HAVING clause or select list, and the column being aggregated is an outer reference."},
}

func TestAnAggregateInAnOnClauseIsMsg1015(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range outerAggregateOnCases {
		if got := bindAnswer(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// The same where the sub-select reads no source of its own, or reads a list: the unchanged engine never answered these (it ran until stopped), so they are told apart from the rows above, which it answers wrongly.
var outerAggregateOnLoopCases = []struct{ sql, want string }{
	{"SELECT Id FROM D JOIN R ON R.n = (SELECT MAX(D.n))", "1015 An aggregate cannot appear in an ON clause unless it is in a subquery contained in a HAVING clause or select list, and the column being aggregated is an outer reference. | 209 Ambiguous column name 'Id'."},
	{"SELECT D.Id FROM D JOIN R ON R.n = (SELECT MAX(D.n))", "1015 An aggregate cannot appear in an ON clause unless it is in a subquery contained in a HAVING clause or select list, and the column being aggregated is an outer reference."},
	{"SELECT D.Id FROM D JOIN R ON R.n IN (SELECT MAX(D.n))", "1015 An aggregate cannot appear in an ON clause unless it is in a subquery contained in a HAVING clause or select list, and the column being aggregated is an outer reference."},
	{"SELECT D.Id FROM D JOIN R ON R.n = D.n AND R.Id = (SELECT MAX(D.Id))", "1015 An aggregate cannot appear in an ON clause unless it is in a subquery contained in a HAVING clause or select list, and the column being aggregated is an outer reference."},
}

func TestAnAggregateOfTheOuterColumnsInAnOnClauseIsMsg1015AndEndsThere(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range outerAggregateOnLoopCases {
		if got := bindAnswer(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
