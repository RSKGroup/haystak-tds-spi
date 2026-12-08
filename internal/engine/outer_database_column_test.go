// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A column of an enclosing query written with its database, schema and table (database.schema.table.column) binds in a sub-select where the database is the table's own, and is Msg 4104 where it is another (1572). Each answer is SQL Server 2022's over D, R, E of outerBareSetup (the database is the session's, written q407db).
var outerDatabaseColumnCases = []struct{ sql, want string }{
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = q407db.dbo.D.n)", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = dbo.D.n)", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = D.n)", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = master.dbo.D.n)", "4104 The multi-part identifier \"master.dbo.D.n\" could not be bound."},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = q407db.dbo.D.n AND R.Id = D.Id)", "1 ; 2 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = q407db.dbo.E.n)", "4104 The multi-part identifier \"q407db.dbo.E.n\" could not be bound."},
	{"SELECT Id FROM D x WHERE EXISTS (SELECT 1 FROM R WHERE R.n = q407db.dbo.D.n)", "4104 The multi-part identifier \"q407db.dbo.D.n\" could not be bound."},
	{"SELECT Id FROM q407db.dbo.D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = q407db.dbo.D.n)", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM q407db.dbo.D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = dbo.D.n)", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM q407db.dbo.D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = D.n)", "1 ; 2 ; 3 ; 5"},
	{"SELECT (SELECT COUNT(*) FROM R WHERE R.n = q407db.dbo.D.n) FROM D", "1 ; 1 ; 1 ; 0 ; 1"},
	{"SELECT Id FROM D WHERE n IN (SELECT n FROM R WHERE R.Id = q407db.dbo.D.Id)", "1 ; 2 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE EXISTS (SELECT 1 FROM E WHERE E.n = q407db.dbo.D.n))", "207 Invalid column name 'n'."},
	{"SELECT Id, (SELECT TOP 1 R.n FROM R WHERE R.Id = q407db.dbo.D.Id) FROM D", "1|10 ; 2|20 ; 3|NULL ; 4|NULL ; 5|5"},
	{"SELECT D.Id FROM D JOIN R ON R.Id = D.Id WHERE EXISTS (SELECT 1 FROM E WHERE E.n = q407db.dbo.R.n)", "207 Invalid column name 'n'."},
	{"SELECT D.Id FROM D CROSS APPLY (SELECT TOP 1 R.n FROM R WHERE R.Id = q407db.dbo.D.Id) x", "1 ; 2 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE q407db.dbo.D.n = R.n)", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = q407db.dbo.D.n) ORDER BY Id", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D GROUP BY Id HAVING EXISTS (SELECT 1 FROM R WHERE R.Id = q407db.dbo.D.Id)", "1 ; 2 ; 5"},
	{"SELECT Id FROM D ORDER BY (SELECT TOP 1 R.n FROM R WHERE R.Id = q407db.dbo.D.Id), Id", "3 ; 4 ; 5 ; 1 ; 2"},
	{"WITH C AS (SELECT Id, n FROM D) SELECT Id FROM C WHERE EXISTS (SELECT 1 FROM R WHERE R.n = C.n)", "1 ; 2 ; 3 ; 5"},
	{"WITH C AS (SELECT Id, n FROM D) SELECT Id FROM C WHERE EXISTS (SELECT 1 FROM R WHERE R.n = dbo.C.n)", "4104 The multi-part identifier \"dbo.C.n\" could not be bound."},
	{"WITH C AS (SELECT Id, n FROM D) SELECT Id FROM C WHERE EXISTS (SELECT 1 FROM R WHERE R.n = q407db.dbo.C.n)", "4104 The multi-part identifier \"q407db.dbo.C.n\" could not be bound."},
	{"SELECT Id FROM (SELECT Id, n FROM D) C WHERE EXISTS (SELECT 1 FROM R WHERE R.n = C.n)", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM (SELECT Id, n FROM D) C WHERE EXISTS (SELECT 1 FROM R WHERE R.n = dbo.C.n)", "4104 The multi-part identifier \"dbo.C.n\" could not be bound."},
	{"SELECT Id FROM (SELECT Id, n FROM D) C WHERE EXISTS (SELECT 1 FROM R WHERE R.n = q407db.dbo.C.n)", "4104 The multi-part identifier \"q407db.dbo.C.n\" could not be bound."},
	{"SELECT Id FROM D x WHERE EXISTS (SELECT 1 FROM R WHERE R.n = x.n)", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D x WHERE EXISTS (SELECT 1 FROM R WHERE R.n = dbo.D.n)", "4104 The multi-part identifier \"dbo.D.n\" could not be bound."},
	{"SELECT Id FROM D x WHERE EXISTS (SELECT 1 FROM R WHERE R.n = D.n)", "4104 The multi-part identifier \"D.n\" could not be bound."},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = [q407db].[dbo].[D].[n])", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = Q407DB.DBO.d.N)", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM q407db.dbo.D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = Q407DB.DBO.d.N)", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = tempdb.dbo.D.n)", "4104 The multi-part identifier \"tempdb.dbo.D.n\" could not be bound."},
	{"SELECT Id FROM D JOIN R ON R.Id = D.Id WHERE EXISTS (SELECT 1 FROM E WHERE E.Id = q407db.dbo.R.Id)", "209 Ambiguous column name 'Id'."},
	{"SELECT Id FROM D JOIN R ON R.Id = D.Id WHERE EXISTS (SELECT 1 FROM E WHERE E.Id = q407db.dbo.E.Id)", "209 Ambiguous column name 'Id'."},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = master.dbo.D.nosuch)", "4104 The multi-part identifier \"master.dbo.D.nosuch\" could not be bound."},
	{"SELECT q407db.dbo.D.n FROM D", "10 ; 20 ; 20 ; NULL ; 5"},
	{"SELECT master.dbo.D.n FROM D", "4104 The multi-part identifier \"master.dbo.D.n\" could not be bound."},
	{"SELECT Id FROM D WHERE q407db.dbo.D.n = 10", "1"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = master.dbo.R.n)", "4104 The multi-part identifier \"master.dbo.R.n\" could not be bound."},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = q407db.dbo.R.n)", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n = q407db.dbo.D.n AND q407db.dbo.D.Id < 3)", "1 ; 2"},
	{"SELECT Id FROM D WHERE n = ANY (SELECT n FROM R WHERE R.Id = q407db.dbo.D.Id)", "1 ; 2 ; 5"},
	{"SELECT Id FROM D WHERE NOT EXISTS (SELECT 1 FROM R WHERE R.Id = q407db.dbo.D.Id)", "3 ; 4"},
}

func TestAColumnOfTheEnclosingQueryWrittenWithItsDatabaseBinds(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range outerDatabaseColumnCases {
		if got := bindAnswer(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
