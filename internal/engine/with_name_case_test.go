// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A WITH name is read in any case (1573): SQL Server reads the name of a WITH query as it reads every name, with the case-insensitive collation of the default database, so `WITH C AS (...) SELECT Id FROM c` answers its rows, a WITH name hides the table of the same name in any case, and the names of two WITH queries that differ in case only are one name. Each answer is SQL Server 2022's over D, R of outerBareSetup and a view vD of D.
var withNameCaseCases = []struct{ sql, want string }{
	{"WITH C AS (SELECT Id FROM D) SELECT Id FROM c", "1 ; 2 ; 3 ; 4 ; 5"},
	{"WITH c AS (SELECT Id FROM D) SELECT Id FROM C", "1 ; 2 ; 3 ; 4 ; 5"},
	{"WITH C AS (SELECT Id FROM D) SELECT c.Id FROM C", "1 ; 2 ; 3 ; 4 ; 5"},
	{"WITH C AS (SELECT Id FROM D) SELECT C.Id FROM c", "1 ; 2 ; 3 ; 4 ; 5"},
	{"WITH C AS (SELECT Id FROM D) SELECT x.Id FROM c x", "1 ; 2 ; 3 ; 4 ; 5"},
	{"WITH C AS (SELECT Id FROM D) SELECT Id FROM c WHERE Id IN (SELECT Id FROM C)", "1 ; 2 ; 3 ; 4 ; 5"},
	{"WITH C AS (SELECT Id FROM D WHERE Id < 3) SELECT Id FROM D WHERE Id IN (SELECT Id FROM c)", "1 ; 2"},
	{"WITH C AS (SELECT Id FROM D WHERE Id < 3) SELECT a.Id FROM D a JOIN c ON c.Id = a.Id", "1 ; 2"},
	{"WITH C AS (SELECT Id FROM D WHERE Id < 3), B AS (SELECT Id FROM c) SELECT Id FROM b", "1 ; 2"},
	{"WITH C AS (SELECT Id FROM D WHERE Id < 3), B AS (SELECT Id FROM C) SELECT b.Id FROM B JOIN c ON c.Id = B.Id", "1 ; 2"},
	{"WITH C AS (SELECT Id FROM D), c AS (SELECT Id FROM D) SELECT Id FROM C", "239 Duplicate common table expression name 'c' was specified."},
	{"WITH C AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM c WHERE n < 3) SELECT n FROM C", "1 ; 2 ; 3"},
	{"WITH c AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM C WHERE n < 3) SELECT n FROM c", "1 ; 2 ; 3"},
	{"WITH c AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM C WHERE n < 3) SELECT n FROM C", "1 ; 2 ; 3"},
	{"WITH C AS (SELECT Id FROM D) SELECT Id FROM dbo.c", "208 Invalid object name 'dbo.c'."},
	{"WITH C AS (SELECT Id FROM D WHERE Id < 3) SELECT Id FROM c UNION ALL SELECT Id FROM C", "1 ; 2 ; 1 ; 2"},
	{"WITH C AS (SELECT Id FROM D) SELECT (SELECT COUNT(*) FROM c)", "5"},
	{"WITH [C] AS (SELECT Id FROM D WHERE Id < 3) SELECT Id FROM [c]", "1 ; 2"},
	{"WITH C AS (SELECT Id FROM D WHERE Id < 3) SELECT Id FROM c ORDER BY C.Id", "1 ; 2"},
	{"WITH C AS (SELECT Id FROM D WHERE Id < 3) SELECT Id FROM c AS C2 ORDER BY c2.Id", "1 ; 2"},
	{"WITH C AS (SELECT Id FROM D WHERE Id < 3) SELECT Id FROM c WHERE c.Id = 1", "1"},
	{"WITH C AS (SELECT Id FROM D) SELECT Id FROM nosuch", "208 Invalid object name 'nosuch'."},
	{"WITH C AS (SELECT Id FROM D) SELECT Id FROM cc", "208 Invalid object name 'cc'."},
	{"WITH C AS (SELECT Id FROM D) SELECT Id FROM c.x", "208 Invalid object name 'c.x'."},
	{"WITH C AS (SELECT Id FROM D) SELECT zz.Id FROM c", "4104 The multi-part identifier \"zz.Id\" could not be bound."},
	{"WITH d AS (SELECT Id FROM R) SELECT Id FROM D", "1 ; 2 ; 5"},
	{"WITH d AS (SELECT Id FROM R) SELECT COUNT(*) FROM D", "3"},
	{"WITH d AS (SELECT Id FROM R) SELECT COUNT(*) FROM dbo.D", "5"},
	{"WITH d AS (SELECT Id FROM R) SELECT COUNT(*) FROM D x JOIN d ON d.Id = x.Id", "3"},
	{"WITH C AS (SELECT Id FROM D WHERE Id < 3) SELECT a.Id FROM D a JOIN c ON c.Id = a.Id", "1 ; 2"},
	{"WITH C AS (SELECT Id FROM D WHERE Id < 3) SELECT a.Id FROM D a JOIN c ON c.Id = a.Id JOIN C c2 ON c2.Id = a.Id", "1 ; 2"},
	{"WITH C AS (SELECT Id FROM D WHERE Id < 3) SELECT D.Id FROM D CROSS APPLY (SELECT 1 AS z FROM c) q WHERE D.Id = 1", "1 ; 1"},
	{"WITH C AS (SELECT Id FROM D) SELECT Id FROM c WHERE EXISTS (SELECT 1 FROM C c3 WHERE c3.Id = c.Id AND c3.Id < 3)", "1 ; 2"},
	{"WITH C AS (SELECT Id FROM D) SELECT s, COUNT(*) FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM c WHERE c.Id = 1)", "a|2 ; b|1 ; c|1 ; d|1"},
	{"WITH Cte AS (SELECT Id, n FROM D) SELECT CTE.Id, cte.n FROM cTE ORDER BY CTE.Id", "1|10 ; 2|20 ; 3|20 ; 4|NULL ; 5|5"},
	{"WITH c AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM c WHERE n < 3) SELECT C.n, D.s FROM C JOIN D ON D.Id = C.n ORDER BY C.n", "1|a ; 2|b ; 3|c"},
	{"WITH C AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM C WHERE n < 3) SELECT x.n, D.s FROM c x JOIN D ON D.Id = x.n ORDER BY x.n", "1|a ; 2|b ; 3|c"},
	{"WITH C AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM C WHERE n < 3) SELECT D.s, c.n FROM D JOIN c ON D.Id = c.n ORDER BY c.n", "a|1 ; b|2 ; c|3"},
	{"WITH vd AS (SELECT Id FROM R) SELECT Id FROM vD ORDER BY 1", "1 ; 2 ; 5"},
	{"WITH VD AS (SELECT Id FROM R) SELECT Id FROM vd ORDER BY 1", "1 ; 2 ; 5"},
	{"WITH VD AS (SELECT Id FROM R) SELECT COUNT(*) FROM vD x JOIN VD ON 1 = 1", "9"},
	{"WITH VD AS (SELECT Id FROM R) SELECT COUNT(*) FROM vD", "3"},
	{"WITH C AS (SELECT Id FROM D) SELECT 1 FROM c JOIN C ON c.Id = C.Id", "1011 The correlation name 'C' is specified multiple times in a FROM clause."},
	{"WITH C AS (SELECT Id FROM D) SELECT 1 FROM c JOIN C ON 1=1", "1011 The correlation name 'C' is specified multiple times in a FROM clause."},
	{"WITH C AS (SELECT Id FROM D) SELECT COUNT(*) FROM c x JOIN C ON 1=1", "25"},
	{"WITH C AS (SELECT Id FROM D) SELECT 1 FROM D c JOIN C ON 1=1", "1011 The correlation name 'C' is specified multiple times in a FROM clause."},
	{"WITH C AS (SELECT Id FROM D) SELECT 1 FROM C JOIN D c ON 1=1", "1011 The correlation name 'c' is specified multiple times in a FROM clause."},
	{"WITH C AS (SELECT Id FROM D) SELECT 1 FROM c JOIN D ON 1=1 WHERE c.Id = 1", "1 ; 1 ; 1 ; 1 ; 1"},
}

func TestAWithNameIsReadInAnyCase(t *testing.T) {
	b := storedFixture(t, append(append([]string{}, outerBareSetup...), "CREATE VIEW vD AS SELECT Id FROM D")...)
	for _, c := range withNameCaseCases {
		if got := bindAnswer(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
