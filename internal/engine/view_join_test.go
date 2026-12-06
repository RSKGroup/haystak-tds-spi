// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"sync"
	"testing"
)

// A stored view is a source of a join as it is of a plain SELECT, as the left or the right table, with or without an alias. Each answer is SQL Server 2022's for the same statement over the same rows (the view read as the derived table of its body).
var viewJoinSetup = []string{
	"CREATE TABLE D (Id INT, n INT, s VARCHAR(20))",
	"INSERT INTO D (Id, n, s) VALUES (1, 10, 'a')",
	"INSERT INTO D (Id, n, s) VALUES (2, 20, 'b')",
	"INSERT INTO D (Id, n, s) VALUES (3, 20, 'c')",
	"INSERT INTO D (Id, n, s) VALUES (4, NULL, 'd')",
	"INSERT INTO D (Id, n, s) VALUES (5, 5, 'a')",
	"CREATE TABLE R (Id INT, n INT)",
	"INSERT INTO R (Id, n) VALUES (1, 10)",
	"INSERT INTO R (Id, n) VALUES (2, 20)",
	"INSERT INTO R (Id, n) VALUES (5, 5)",
	"CREATE VIEW vg AS SELECT n, COUNT(*) AS c FROM D GROUP BY n",
	"CREATE VIEW vh AS SELECT n FROM vg WHERE c > 1",
	"CREATE VIEW vd AS SELECT Id, s FROM D WHERE n IS NOT NULL",
}

var viewJoinCases = []struct{ sql, want string }{
	{"SELECT v.n, v.c, r.Id FROM vg v JOIN R r ON r.n = v.n ORDER BY r.Id", "10|1|1 ; 20|2|2 ; 5|1|5"},
	{"SELECT * FROM vg v JOIN R r ON r.n = v.n ORDER BY r.Id", "10|1|1|10 ; 20|2|2|20 ; 5|1|5|5"},
	{"SELECT r.Id, v.c FROM R r LEFT JOIN vg v ON r.n = v.n ORDER BY r.Id", "1|1 ; 2|2 ; 5|1"},
	{"SELECT vg.n, R.Id FROM vg JOIN R ON R.n = vg.n ORDER BY R.Id", "10|1 ; 20|2 ; 5|5"},
	{"SELECT v.n FROM vg v JOIN vg w ON w.n = v.n ORDER BY v.n", "5 ; 10 ; 20"},
	{"SELECT 1 FROM nosuchview v JOIN R r ON r.n = v.n", "208 Invalid object name 'nosuchview'."},
	{"SELECT r.Id, v.c FROM R r INNER JOIN vg v ON v.n = r.n WHERE v.c > 1", "2|2"},
	{"SELECT r.Id, h.n FROM R r JOIN vh h ON h.n = r.n ORDER BY r.Id", "2|20"},
	{"SELECT d.Id, v.s FROM D d LEFT JOIN vd v ON v.Id = d.Id ORDER BY d.Id", "1|a ; 2|b ; 3|c ; 4|NULL ; 5|a"},
	{"SELECT d.Id, v.s FROM D d RIGHT JOIN vd v ON v.Id = d.Id ORDER BY d.Id", "1|a ; 2|b ; 3|c ; 5|a"},
	{"SELECT v.Id, r.n FROM vd v FULL JOIN R r ON r.Id = v.Id + 10 ORDER BY v.Id, r.n", "NULL|5 ; NULL|10 ; NULL|20 ; 1|NULL ; 2|NULL ; 3|NULL ; 5|NULL"},
	{"SELECT COUNT(*) FROM vd v CROSS JOIN vh h", "4"},
	{"SELECT d.Id, v.s, g.c FROM D d JOIN vd v ON v.Id = d.Id JOIN vg g ON g.n = d.n ORDER BY d.Id", "1|a|1 ; 2|b|2 ; 3|c|2 ; 5|a|1"},
	{"SELECT x.Id FROM D x WHERE x.n IN (SELECT g.n FROM vg g JOIN R r ON r.n = g.n WHERE g.c = 1) ORDER BY x.Id", "1 ; 5"},
	{"SELECT Id, c FROM R JOIN vg ON vg.n = R.n ORDER BY Id", "1|1 ; 2|2 ; 5|1"},
	{"SELECT v.s, COUNT(*) AS k FROM vd v JOIN R r ON r.Id = v.Id GROUP BY v.s ORDER BY v.s", "a|2 ; b|1"},
	{"SELECT TOP 2 v.Id FROM vd v JOIN R r ON r.Id = v.Id ORDER BY v.Id DESC", "5 ; 2"},
	{"SELECT v.Id FROM vd v JOIN vd w ON w.Id = v.Id AND w.s = 'a' ORDER BY v.Id", "1 ; 5"},
	{"WITH vg AS (SELECT 10 AS n, 7 AS c) SELECT r.Id, vg.c FROM R r JOIN vg ON vg.n = r.n", "1|7"},
	{"SELECT r.Id, v.c FROM R r JOIN dbo.vg v ON v.n = r.n ORDER BY r.Id", "1|1 ; 2|2 ; 5|1"},
}

func TestAStoredViewIsASourceOfAJoin(t *testing.T) {
	b := storedFixture(t, viewJoinSetup...)
	for _, c := range viewJoinCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAStoredViewJoinAnswersTheSameFromManyGoroutines(t *testing.T) {
	b := storedFixture(t, viewJoinSetup...)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				c := viewJoinCases[(g+i)%len(viewJoinCases)]
				if got := answerText(t, b, c.sql); got != c.want {
					t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
					return
				}
			}
		}()
	}
	wg.Wait()
}

// A catalog view a join names is the catalog's, not a stored view of the same name.
func TestAStoredViewNamedLikeACatalogViewDoesNotReplaceTheCatalogInAJoin(t *testing.T) {
	b := storedFixture(t, append([]string{"CREATE VIEW tables AS SELECT 1 AS a"}, viewJoinSetup...)...)
	plain := answerText(t, b, "SELECT COUNT(*) FROM sys.tables")
	if plain == "1" || plain == "0" {
		t.Fatalf("the control reads %s tables", plain)
	}
	if got, want := answerText(t, b, "SELECT COUNT(*) FROM sys.tables t JOIN R r ON r.Id > 0"), answerText(t, b, "SELECT 3 * COUNT(*) FROM sys.tables"); got != want {
		t.Errorf("sys.tables joined reads %s, want %s", got, want)
	}
}
