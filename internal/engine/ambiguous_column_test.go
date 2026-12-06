// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A bare column name that two sources of the FROM both carry is Msg 209 wherever a statement reads it, and a name the select list gives is the ORDER BY's own (1424). Each answer is SQL Server 2022's for the rows of outerBareSetup.
var ambiguousColumnCases = []struct{ sql, want string }{
	{"SELECT D.s FROM D JOIN R ON Id = D.Id", "209 Ambiguous column name 'Id'."},
	{"SELECT D.s FROM D JOIN R ON D.Id = R.Id AND n > 5", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D LEFT JOIN R ON D.Id = R.Id AND n > 5", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D JOIN R ON D.Id = R.Id JOIN E ON E.Id = Id", "209 Ambiguous column name 'Id'."},
	{"SELECT D.s FROM D JOIN R ON D.Id = R.Id JOIN E ON E.Id = D.Id AND k > n", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D JOIN E0 ON Id = D.Id", "209 Ambiguous column name 'Id'."},
	{"SELECT D.s FROM D JOIN R ON D.Id = R.Id ORDER BY n", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D JOIN R ON D.Id = R.Id ORDER BY Id", "209 Ambiguous column name 'Id'."},
	{"SELECT D.s FROM D JOIN R ON D.Id = R.Id ORDER BY ABS(n)", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D JOIN R ON D.Id = R.Id ORDER BY CASE WHEN n > 5 THEN 1 ELSE 0 END", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D JOIN R ON D.Id = R.Id WHERE D.n IS NOT NULL ORDER BY s, n", "209 Ambiguous column name 'n'."},
	{"SELECT TOP 1 D.s FROM D JOIN R ON D.Id = R.Id ORDER BY n DESC", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D JOIN R ON D.Id = R.Id GROUP BY D.s, n", "209 Ambiguous column name 'n'."},
	{"SELECT D.s, COUNT(*) FROM D JOIN R ON D.Id = R.Id GROUP BY D.s, ABS(n)", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D JOIN (SELECT Id, n FROM R) r ON D.Id = r.Id WHERE n > 5", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D JOIN (SELECT Id, n FROM R) r ON D.Id = r.Id WHERE Id > 0", "209 Ambiguous column name 'Id'."},
	{"SELECT D.s FROM D JOIN (SELECT Id, n FROM R) r ON D.Id = r.Id ORDER BY n", "209 Ambiguous column name 'n'."},
	{"WITH c AS (SELECT Id, n FROM R) SELECT D.s FROM D JOIN c ON D.Id = c.Id WHERE n > 5", "209 Ambiguous column name 'n'."},
	{"SELECT s FROM (SELECT Id, n, s FROM D) x JOIN R ON x.Id = R.Id WHERE n > 5", "209 Ambiguous column name 'n'."},
	{"SELECT D.n FROM D JOIN R ON D.Id = R.Id ORDER BY n", "5 ; 10 ; 20"},
	{"SELECT D.Id, R.n FROM D JOIN R ON D.Id = R.Id ORDER BY n", "5|5 ; 1|10 ; 2|20"},
	{"SELECT D.s AS q, R.n FROM D JOIN R ON D.Id = R.Id ORDER BY n", "a|5 ; a|10 ; b|20"},
	{"SELECT R.n, D.s FROM D JOIN R ON D.Id = R.Id ORDER BY n DESC", "20|b ; 10|a ; 5|a"},
	{"WITH c AS (SELECT Id, n FROM R) SELECT D.s FROM c JOIN D ON D.Id = c.Id WHERE n > 5", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D CROSS APPLY (VALUES (1, 2)) v(Id, n) WHERE n > 5", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D CROSS APPLY (VALUES (1, 2)) v(Id, m) WHERE m > 1", "a ; b ; c ; d ; a"},
	{"SELECT D.n, R.n FROM D JOIN R ON D.Id = R.Id ORDER BY n", "209 Ambiguous column name 'n'."},
	{"SELECT D.s FROM D JOIN R ON D.Id = R.Id ORDER BY s", "a ; a ; b"},
	{"SELECT s, COUNT(*) FROM D JOIN R ON D.Id = R.Id GROUP BY s ORDER BY s", "a|2 ; b|1"},
	{"SELECT D.s FROM D JOIN E ON E.Id = D.Id ORDER BY k", "a ; b ; a"},
	{"SELECT D.s FROM D JOIN E ON k > n AND E.Id = D.Id", "a ; b ; a"},
	{"SELECT D.s FROM D JOIN (SELECT Id AS rid, n AS rn FROM R) r ON D.Id = r.rid WHERE rn > 5", "a ; b"},
	{"SELECT D.s FROM D JOIN (SELECT Id AS rid, n AS rn FROM R) r ON D.Id = r.rid WHERE s = 'a'", "a ; a"},
	{"SELECT D.s FROM D JOIN (SELECT Id AS rid, n AS rn FROM R) r ON D.Id = r.rid ORDER BY rn", "a ; a ; b"},
	{"SELECT D.s FROM D JOIN R ON D.Id = R.Id WHERE D.n > 5 AND R.n > 5", "a ; b"},
	{"SELECT x.n FROM D x JOIN R y ON x.Id = y.Id ORDER BY n", "5 ; 10 ; 20"},
	{"SELECT x.n FROM D x JOIN D y ON x.Id = y.Id ORDER BY n", "NULL ; 5 ; 10 ; 20 ; 20"},
	{"SELECT x.s FROM D x JOIN D y ON x.Id = y.Id ORDER BY s", "a ; a ; b ; c ; d"},
	{"SELECT n, n FROM D ORDER BY n", "209 Ambiguous column name 'n'."},
	{"SELECT n AS x, Id AS x FROM D ORDER BY x", "209 Ambiguous column name 'x'."},
	{"SELECT n AS x, n AS x FROM D ORDER BY x", "209 Ambiguous column name 'x'."},
	{"SELECT D.n, D.n FROM D ORDER BY n", "209 Ambiguous column name 'n'."},
	{"SELECT D.n, D.n FROM D JOIN R ON D.Id = R.Id ORDER BY n", "209 Ambiguous column name 'n'."},
	{"SELECT D.n AS x, R.n AS x FROM D JOIN R ON D.Id = R.Id ORDER BY x", "209 Ambiguous column name 'x'."},
	{"SELECT D.s AS n, R.n FROM D JOIN R ON D.Id = R.Id ORDER BY n", "209 Ambiguous column name 'n'."},
}

func TestABareNameTwoSourcesCarryIsAmbiguousWhereverItIsRead(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range ambiguousColumnCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAColumnAFunctionAndATableBothCarryIsAmbiguous(t *testing.T) {
	b := storedFixture(t, "CREATE TABLE tv (Id int, value varchar(5))", "INSERT INTO tv VALUES (1, 'a'), (2, 'b')")
	for _, c := range []struct{ sql, want string }{
		{"SELECT tv.Id FROM tv CROSS APPLY STRING_SPLIT('a,b', ',') s WHERE value = 'a'", "209 Ambiguous column name 'value'."},
		{"SELECT tv.Id FROM tv CROSS APPLY STRING_SPLIT('a,b', ',') s WHERE s.value = 'a'", "1 ; 2"},
		{"SELECT tv.Id FROM tv CROSS APPLY STRING_SPLIT('a,b', ',') s ORDER BY value", "209 Ambiguous column name 'value'."},
		{"SELECT tv.Id FROM tv CROSS APPLY STRING_SPLIT('a,b', ',') s WHERE Id = 1", "1 ; 1"},
	} {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
