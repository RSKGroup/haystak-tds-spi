// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// The names an aggregate in the ORDER BY of a grouped select reads are checked as the select list's are (1569): a qualifier no source has is Msg 4104, a column no source carries is Msg 207 (not the Msg 8117 of the type a missing column has), and an ambiguous one Msg 209. Each answer is SQL Server 2022's over D, R, E of outerBareSetup (the database is the session's, written q407db).
var orderAggregateNameCases = []struct{ sql, want string }{
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY COUNT(x.n)", "4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(nosuch.D.n)", "4104 The multi-part identifier \"nosuch.D.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY SUM(zz)", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY SUM(n)", "d|1 ; a|2 ; b|1 ; c|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(D.n)", "d|1 ; a|2 ; b|1 ; c|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(dbo.D.n)", "d|1 ; a|2 ; b|1 ; c|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(q407db.dbo.D.n)", "d|1 ; a|2 ; b|1 ; c|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(master.dbo.D.n)", "4104 The multi-part identifier \"master.dbo.D.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(R.n)", "4104 The multi-part identifier \"R.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(nosuch)", "207 Invalid column name 'nosuch'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(zz.n)", "4104 The multi-part identifier \"zz.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY COUNT(DISTINCT nosuch)", "207 Invalid column name 'nosuch'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY COUNT(*) + SUM(zz)", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(n) + MIN(zz)", "207 Invalid column name 'zz'."},
	{"SELECT s FROM D GROUP BY s ORDER BY COUNT(x.n)", "4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT s FROM D GROUP BY s ORDER BY SUM(zz)", "207 Invalid column name 'zz'."},
	{"SELECT s FROM D GROUP BY s ORDER BY MAX(n), MIN(zz)", "207 Invalid column name 'zz'."},
	{"SELECT s FROM D GROUP BY s ORDER BY MAX(Id) DESC", "a ; d ; c ; b"},
	{"SELECT COUNT(*) FROM D ORDER BY COUNT(x.n)", "4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT COUNT(*) FROM D ORDER BY SUM(zz)", "207 Invalid column name 'zz'."},
	{"SELECT COUNT(*) FROM D ORDER BY SUM(n)", "5"},
	{"SELECT s, COUNT(*) FROM D x GROUP BY s ORDER BY MAX(D.n)", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D x GROUP BY s ORDER BY MAX(x.n)", "d|1 ; a|2 ; b|1 ; c|1"},
	{"SELECT x.s, COUNT(*) FROM D x JOIN R ON R.Id = x.Id GROUP BY x.s ORDER BY MAX(R.n)", "a|2 ; b|1"},
	{"SELECT x.s, COUNT(*) FROM D x JOIN R ON R.Id = x.Id GROUP BY x.s ORDER BY MAX(y.n)", "4104 The multi-part identifier \"y.n\" could not be bound."},
	{"SELECT x.s, COUNT(*) FROM D x JOIN R ON R.Id = x.Id GROUP BY x.s ORDER BY MAX(n)", "209 Ambiguous column name 'n'."},
	{"SELECT s, COUNT(*) AS c FROM D GROUP BY s ORDER BY MAX(c)", "207 Invalid column name 'c'."},
	{"SELECT s, COUNT(*) AS c FROM D GROUP BY s ORDER BY SUM(c)", "207 Invalid column name 'c'."},
	{"SELECT s, MAX(n) AS m FROM D GROUP BY s ORDER BY MAX(m)", "207 Invalid column name 'm'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY STRING_AGG(nosuch, ',')", "207 Invalid column name 'nosuch'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY AVG(nosuch.D.n)", "4104 The multi-part identifier \"nosuch.D.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s HAVING MAX(zz) > 1", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s HAVING MAX(x.n) > 1", "4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY (SELECT MAX(zz) FROM R)", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY ABS(SUM(zz))", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY CASE WHEN COUNT(*) > 1 THEN SUM(zz) ELSE 0 END", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY COUNT(*), SUM(zz)", "207 Invalid column name 'zz'."},
	{"SELECT TOP 2 s, COUNT(*) FROM D GROUP BY s ORDER BY SUM(zz)", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY SUM(zz) OFFSET 1 ROWS", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY ROLLUP(s) ORDER BY SUM(zz)", "207 Invalid column name 'zz'."},
	{"SELECT Id FROM D ORDER BY SUM(zz)", "207 Invalid column name 'zz'."},
	{"SELECT Id FROM D GROUP BY Id ORDER BY MAX(n)", "4 ; 5 ; 1 ; 2 ; 3"},
	{"SELECT Id FROM D GROUP BY Id ORDER BY MAX(x.n)", "4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(n), COUNT(*)", "d|1 ; a|2 ; b|1 ; c|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(n) DESC, s", "b|1 ; c|1 ; a|2 ; d|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(D.n) DESC, s", "b|1 ; c|1 ; a|2 ; d|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(dbo.D.n) DESC, s", "b|1 ; c|1 ; a|2 ; d|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(D.n) + MIN(R.n)", "4104 The multi-part identifier \"R.n\" could not be bound."},
	{"SELECT D.s, COUNT(*) FROM D JOIN R ON R.Id = D.Id GROUP BY D.s ORDER BY MAX(R.n) DESC, D.s", "b|1 ; a|2"},
	{"SELECT D.s, COUNT(*) FROM D JOIN R ON R.Id = D.Id GROUP BY D.s ORDER BY MAX(R.nosuch)", "207 Invalid column name 'nosuch'."},
	{"SELECT D.s, COUNT(*) FROM D JOIN R ON R.Id = D.Id GROUP BY D.s ORDER BY MAX(E.n)", "4104 The multi-part identifier \"E.n\" could not be bound."},
	{"SELECT D.s, COUNT(*) FROM D JOIN R ON R.Id = D.Id GROUP BY D.s ORDER BY MAX(Id)", "209 Ambiguous column name 'Id'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY ISNULL(MAX(zz), 0)", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY SUM(DISTINCT zz)", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY AVG(n + zz)", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY AVG(n + x.n)", "4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY SUM(n) + zz", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY SUM(x.n), zz", "4104 The multi-part identifier \"x.n\" could not be bound. | 207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY zz, SUM(x.n)", "207 Invalid column name 'zz'. | 4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY SUM(x.n), SUM(zz)", "4104 The multi-part identifier \"x.n\" could not be bound. | 207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY SUM(zz), SUM(x.n)", "207 Invalid column name 'zz'. | 4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s HAVING COUNT(*) > 0 ORDER BY SUM(zz)", "207 Invalid column name 'zz'."},
	{"SELECT s, SUM(n) AS total FROM D GROUP BY s ORDER BY SUM(total)", "207 Invalid column name 'total'."},
	{"SELECT s, SUM(n) AS total FROM D GROUP BY s ORDER BY total", "d|NULL ; a|15 ; b|20 ; c|20"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY (SELECT MAX(R.n) FROM R WHERE R.Id = MAX(D.Id))", "c|1 ; d|1 ; a|2 ; b|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX((SELECT zz FROM R))", "130 Cannot perform an aggregate function on an expression containing an aggregate or a subquery."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY COUNT(*) OVER ()", "a|2 ; b|1 ; c|1 ; d|1"},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY STRING_AGG(zz, ',')", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY STRING_AGG(x.s, ',')", "4104 The multi-part identifier \"x.s\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY STRING_AGG(s, x.s)", "4104 The multi-part identifier \"x.s\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY STRING_AGG(s, ',') WITHIN GROUP (ORDER BY zz)", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY STRING_AGG(s, ',') WITHIN GROUP (ORDER BY x.n)", "4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY GROUPING(zz)", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY MAX(n) COLLATE Latin1_General_CI_AS", "447 Expression type int is invalid for COLLATE clause."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY CAST(MAX(zz) AS varchar(5))", "207 Invalid column name 'zz'."},
	{"SELECT s, COUNT(*) FROM D GROUP BY s ORDER BY CAST(MAX(x.n) AS varchar(5))", "4104 The multi-part identifier \"x.n\" could not be bound."},
}

func TestAnAggregateInTheOrderByOfAGroupedSelectHasItsNamesChecked(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range orderAggregateNameCases {
		if got := bindAnswer(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
