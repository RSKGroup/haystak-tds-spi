// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A table is read without regard to case, as SQL Server (case-insensitive by default) reads a name; a name the store lacks is still Msg 208 with the name as written. Each answer is SQL Server 2022's for the same rows.
var tableCaseCases = []struct{ sql, want string }{
	{"SELECT Id FROM d ORDER BY Id", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT ID, N FROM D ORDER BY id", "1|10 ; 2|20 ; 3|20 ; 4|NULL ; 5|5"},
	{"SELECT COUNT(*) FROM d", "5"},
	{"SELECT n, COUNT(*) AS k FROM d GROUP BY n ORDER BY n", "NULL|1 ; 5|1 ; 10|1 ; 20|2"},
	{"SELECT x.Id FROM d x JOIN r ON r.Id = x.Id ORDER BY x.Id", "1 ; 2 ; 5"},
	{"SELECT d.Id FROM D JOIN r ON r.Id = D.Id ORDER BY d.Id", "1 ; 2 ; 5"},
	{"SELECT Id FROM d WHERE Id IN (SELECT id FROM r) ORDER BY Id", "1 ; 2 ; 5"},
	{"SELECT TOP 2 Id FROM d ORDER BY Id DESC", "5 ; 4"},
	{"SELECT D.Id FROM d ORDER BY Id", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT Id FROM d UNION ALL SELECT id FROM R ORDER BY Id", "1 ; 1 ; 2 ; 2 ; 3 ; 4 ; 5 ; 5"},
	{"SELECT (SELECT COUNT(*) FROM d)", "5"},
	{"SELECT n FROM VG ORDER BY n", "NULL ; 5 ; 10 ; 20"},
	{"SELECT r.Id FROM R r JOIN VG v ON v.n = r.n ORDER BY r.Id", "1 ; 2 ; 5"},
	{"SELECT COUNT(*) FROM nosuch", "208 Invalid object name 'nosuch'."},
	{"SELECT Id FROM nosuch", "208 Invalid object name 'nosuch'."},
	{"SELECT x.Id FROM d x JOIN nosuch r ON r.Id = x.Id", "208 Invalid object name 'nosuch'."},
}

func TestATableIsReadWithoutRegardToCase(t *testing.T) {
	b := storedFixture(t, viewJoinSetup...)
	for _, c := range tableCaseCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
