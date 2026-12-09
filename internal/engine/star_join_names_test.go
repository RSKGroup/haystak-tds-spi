// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A SELECT * over a join, a comma join or an APPLY names its columns as the tables name them (Id, n, s, Id, n), not as the table that holds each (D.Id, D.n), as SQL Server does, and a position in an ORDER BY of a set operation of such selects is the column at that place, and a SELECT * over one table keeps a dot in a column's name. Each answer is SQL Server 2022's over D, R and E of outerBareSetup: the column names, "=>", the rows or the error.
var starJoinCases = []struct{ sql, want string }{
	{"SELECT * FROM D JOIN R ON D.Id = R.Id ORDER BY D.Id", "Id|n|s|Id|n => 1|10|a|1|10 ; 2|20|b|2|20 ; 5|5|a|5|5"},
	{"SELECT * FROM D, R WHERE D.Id = R.Id ORDER BY D.Id", "Id|n|s|Id|n => 1|10|a|1|10 ; 2|20|b|2|20 ; 5|5|a|5|5"},
	{"SELECT * FROM D CROSS JOIN R ORDER BY D.Id, R.Id", "Id|n|s|Id|n => 1|10|a|1|10 ; 1|10|a|2|20 ; 1|10|a|5|5 ; 2|20|b|1|10 ; 2|20|b|2|20 ; 2|20|b|5|5 ; 3|20|c|1|10 ; 3|20|c|2|20 ; 3|20|c|5|5 ; 4|NULL|d|1|10 ; 4|NULL|d|2|20 ; 4|NULL|d|5|5 ; 5|5|a|1|10 ; 5|5|a|2|20 ; 5|5|a|5|5"},
	{"SELECT * FROM D x JOIN R y ON x.Id = y.Id ORDER BY x.Id", "Id|n|s|Id|n => 1|10|a|1|10 ; 2|20|b|2|20 ; 5|5|a|5|5"},
	{"SELECT * FROM D LEFT JOIN R ON D.Id = R.Id ORDER BY D.Id", "Id|n|s|Id|n => 1|10|a|1|10 ; 2|20|b|2|20 ; 3|20|c|NULL|NULL ; 4|NULL|d|NULL|NULL ; 5|5|a|5|5"},
	{"SELECT * FROM D RIGHT JOIN R ON D.Id = R.Id ORDER BY R.Id", "Id|n|s|Id|n => 1|10|a|1|10 ; 2|20|b|2|20 ; 5|5|a|5|5"},
	{"SELECT * FROM D FULL JOIN R ON D.Id = R.Id ORDER BY D.Id, R.Id", "Id|n|s|Id|n => 1|10|a|1|10 ; 2|20|b|2|20 ; 3|20|c|NULL|NULL ; 4|NULL|d|NULL|NULL ; 5|5|a|5|5"},
	{"SELECT TOP 2 * FROM D JOIN R ON D.Id = R.Id ORDER BY D.Id DESC", "Id|n|s|Id|n => 5|5|a|5|5 ; 2|20|b|2|20"},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id ORDER BY Id", "209 Ambiguous column name 'Id'."},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id ORDER BY 1", "Id|n|s|Id|n => 1|10|a|1|10 ; 2|20|b|2|20 ; 5|5|a|5|5"},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id ORDER BY 4 DESC", "Id|n|s|Id|n => 5|5|a|5|5 ; 2|20|b|2|20 ; 1|10|a|1|10"},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id ORDER BY 9", "108 The ORDER BY position number 9 is out of range of the number of items in the select list."},
	{"SELECT DISTINCT * FROM D JOIN R ON D.Id = R.Id ORDER BY D.Id", "Id|n|s|Id|n => 1|10|a|1|10 ; 2|20|b|2|20 ; 5|5|a|5|5"},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id WHERE D.Id < 3 ORDER BY D.Id", "Id|n|s|Id|n => 1|10|a|1|10 ; 2|20|b|2|20"},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id JOIN E ON E.Id = D.Id ORDER BY D.Id", "Id|n|s|Id|n|Id|k => 1|10|a|1|10|1|100 ; 2|20|b|2|20|2|200 ; 5|5|a|5|5|5|500"},
	{"SELECT * FROM D CROSS APPLY (SELECT n AS m FROM R WHERE R.Id = D.Id) a ORDER BY D.Id", "Id|n|s|m => 1|10|a|10 ; 2|20|b|20 ; 5|5|a|5"},
	{"SELECT * FROM D OUTER APPLY (SELECT n AS m FROM R WHERE R.Id = D.Id) a ORDER BY D.Id", "Id|n|s|m => 1|10|a|10 ; 2|20|b|20 ; 3|20|c|NULL ; 4|NULL|d|NULL ; 5|5|a|5"},
	{"SELECT D.*, R.* FROM D JOIN R ON D.Id = R.Id ORDER BY D.Id", "Id|n|s|Id|n => 1|10|a|1|10 ; 2|20|b|2|20 ; 5|5|a|5|5"},
	{"SELECT R.*, D.* FROM D JOIN R ON D.Id = R.Id ORDER BY D.Id", "Id|n|Id|n|s => 1|10|1|10|a ; 2|20|2|20|b ; 5|5|5|5|a"},
	{"SELECT *, D.Id FROM D JOIN R ON D.Id = R.Id ORDER BY D.Id", "Id|n|s|Id|n|Id => 1|10|a|1|10|1 ; 2|20|b|2|20|2 ; 5|5|a|5|5|5"},
	{"SELECT * FROM (SELECT * FROM D JOIN R ON D.Id = R.Id) t", "8156 The column 'Id' was specified multiple times for 't'."},
	{"SELECT COUNT(*) FROM (SELECT * FROM D JOIN R ON D.Id = R.Id) t", "8156 The column 'Id' was specified multiple times for 't'."},
	{"SELECT * FROM (SELECT D.*, R.n AS rn FROM D JOIN R ON D.Id = R.Id) t ORDER BY Id", "Id|n|s|rn => 1|10|a|10 ; 2|20|b|20 ; 5|5|a|5"},
	{"WITH c AS (SELECT * FROM D JOIN R ON D.Id = R.Id) SELECT * FROM c", "8156 The column 'Id' was specified multiple times for 'c'."},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id UNION ALL SELECT * FROM D JOIN R ON D.Id = R.Id ORDER BY 1", "Id|n|s|Id|n => 1|10|a|1|10 ; 1|10|a|1|10 ; 2|20|b|2|20 ; 2|20|b|2|20 ; 5|5|a|5|5 ; 5|5|a|5|5"},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id UNION ALL SELECT * FROM D JOIN R ON D.Id = R.Id ORDER BY 4 DESC", "Id|n|s|Id|n => 5|5|a|5|5 ; 5|5|a|5|5 ; 2|20|b|2|20 ; 2|20|b|2|20 ; 1|10|a|1|10 ; 1|10|a|1|10"},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id UNION SELECT * FROM D JOIN R ON D.Id = R.Id ORDER BY 1", "Id|n|s|Id|n => 1|10|a|1|10 ; 2|20|b|2|20 ; 5|5|a|5|5"},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id UNION ALL SELECT * FROM D JOIN R ON D.Id = R.Id ORDER BY D.Id", "Id|n|s|Id|n => 1|10|a|1|10 ; 1|10|a|1|10 ; 2|20|b|2|20 ; 2|20|b|2|20 ; 5|5|a|5|5 ; 5|5|a|5|5"},
	{"SELECT D.Id FROM D WHERE EXISTS (SELECT * FROM R JOIN E ON E.Id = R.Id WHERE R.Id = D.Id) ORDER BY D.Id", "Id => 1 ; 2 ; 5"},
	{"SELECT D.Id FROM D WHERE D.Id IN (SELECT * FROM R JOIN E ON E.Id = R.Id)", "116 Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT D.Id, (SELECT * FROM R JOIN E ON E.Id = R.Id WHERE R.Id = D.Id) AS x FROM D", "116 Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id FOR JSON PATH", "13601 Property 'Id' cannot be generated in JSON output due to a conflict with another column name or alias. Use different names and aliases for each column in SELECT list."},
	{"SELECT * FROM D, R WHERE D.Id = R.Id FOR XML PATH", "XML_F52E2B61-18A1-11d1-B105-00805F49916B => <row><Id>1</Id><n>10</n><s>a</s><Id>1</Id><n>10</n></row><row><Id>2</Id><n>20</n><s>b</s><Id>2</Id><n>20</n></row><row><Id>5</Id><n>5</n><s>a</s><Id>5</Id><n>5</n></row>"},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id FOR XML RAW", "6810 Column name 'Id' is repeated. The same attribute cannot be generated more than once on the same XML tag."},
	{"SELECT * FROM D JOIN R ON D.Id = R.Id FOR XML RAW, ELEMENTS", "XML_F52E2B61-18A1-11d1-B105-00805F49916B => <row><Id>1</Id><n>10</n><s>a</s><Id>1</Id><n>10</n></row><row><Id>2</Id><n>20</n><s>b</s><Id>2</Id><n>20</n></row><row><Id>5</Id><n>5</n><s>a</s><Id>5</Id><n>5</n></row>"},
	{"SELECT D.*, R.n AS rn FROM D JOIN R ON D.Id = R.Id ORDER BY D.Id FOR JSON PATH", "JSON_F52E2B61-18A1-11d1-B105-00805F49916B => [{\"Id\":1,\"n\":10,\"s\":\"a\",\"rn\":10},{\"Id\":2,\"n\":20,\"s\":\"b\",\"rn\":20},{\"Id\":5,\"n\":5,\"s\":\"a\",\"rn\":5}]"},
	{"SELECT s, * FROM D JOIN R ON D.Id = R.Id UNION ALL SELECT s, * FROM D JOIN R ON D.Id = R.Id ORDER BY 2", "s|Id|n|s|Id|n => a|1|10|a|1|10 ; a|1|10|a|1|10 ; b|2|20|b|2|20 ; b|2|20|b|2|20 ; a|5|5|a|5|5 ; a|5|5|a|5|5"},
	{"SELECT s, * FROM D JOIN R ON D.Id = R.Id UNION ALL SELECT s, * FROM D JOIN R ON D.Id = R.Id ORDER BY 3 DESC, 2", "s|Id|n|s|Id|n => b|2|20|b|2|20 ; b|2|20|b|2|20 ; a|1|10|a|1|10 ; a|1|10|a|1|10 ; a|5|5|a|5|5 ; a|5|5|a|5|5"},
	{"SELECT s, * FROM D JOIN R ON D.Id = R.Id UNION ALL SELECT s, * FROM D JOIN R ON D.Id = R.Id ORDER BY 1, 5 DESC", "s|Id|n|s|Id|n => a|5|5|a|5|5 ; a|5|5|a|5|5 ; a|1|10|a|1|10 ; a|1|10|a|1|10 ; b|2|20|b|2|20 ; b|2|20|b|2|20"},
	{"SELECT * INTO #t2 FROM D JOIN R ON D.Id = R.Id", "2705 Column names in each table must be unique. Column name 'Id' in table '#t2' is specified more than once."},
	{"CREATE TABLE #t3 (a int, b int, c varchar(5), d int, e int); INSERT #t3 SELECT * FROM D JOIN R ON D.Id = R.Id; SELECT * FROM #t3 ORDER BY a", "a|b|c|d|e => 1|10|a|1|10 ; 2|20|b|2|20 ; 5|5|a|5|5"},
	{"DECLARE @x TABLE (a int, b int, c varchar(5), d int, e int); INSERT @x SELECT * FROM D JOIN R ON D.Id = R.Id; SELECT * FROM @x ORDER BY a", "a|b|c|d|e => 1|10|a|1|10 ; 2|20|b|2|20 ; 5|5|a|5|5"},
	{"CREATE TABLE #d ([a.b] int, c int); INSERT #d VALUES (1, 2); SELECT * FROM #d", "a.b|c => 1|2"},
	{"CREATE TABLE #d ([a.b] int, [e.f] int); INSERT #d VALUES (1, 2); SELECT * FROM #d", "a.b|e.f => 1|2"},
	{"CREATE TABLE #d ([a.b] int, c int); INSERT #d VALUES (1, 2); SELECT * FROM #d x JOIN #d y ON x.c = y.c", "a.b|c|a.b|c => 1|2|1|2"},
	{"CREATE TABLE #d ([a.b] int, c int); INSERT #d VALUES (1, 2); SELECT TOP 1 * FROM #d ORDER BY c", "a.b|c => 1|2"},
	{"CREATE TABLE #d ([a.b] int, c int); INSERT #d VALUES (1, 2); SELECT * FROM #d UNION ALL SELECT * FROM #d", "a.b|c => 1|2 ; 1|2"},
}

func TestAStarOverAJoinNamesItsColumnsAsTheTablesNameThem(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range starJoinCases {
		if got := namedAnswer(t, b, c.sql); got != c.want {
			t.Errorf("%s\n  got:  %s\n  want: %s", c.sql, got, c.want)
		}
	}
}
