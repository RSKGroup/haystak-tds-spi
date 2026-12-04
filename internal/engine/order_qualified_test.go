// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
)

// An ORDER BY term written with its table or alias (t.x) sorts by that column; it sorted by the first column of the source, which is the column it names only when the table happens to be in that order. Every answer is SQL Server 2022's for the same statement over the same rows.
var orderQualifiedCases = []struct{ sql, want string }{
	{"SELECT id, x FROM W ORDER BY W.x", "6|NULL ; 5|5 ; 1|10 ; 7|15 ; 2|20 ; 3|20 ; 4|40"},
	{"SELECT id, x FROM T ORDER BY T.x", "6|NULL ; 5|5 ; 1|10 ; 7|15 ; 2|20 ; 3|20 ; 4|40"},
	{"SELECT id, x FROM A ORDER BY t.x", "6|NULL ; 5|5 ; 1|10 ; 7|15 ; 2|20 ; 3|20 ; 4|40"},
	{"SELECT t.id FROM A ORDER BY t.x DESC", "4 ; 2 ; 3 ; 7 ; 1 ; 5 ; 6"},
	{"SELECT id, g, x FROM A ORDER BY t.g DESC, t.x", "6|b|NULL ; 5|b|5 ; 7|b|15 ; 1|a|10 ; 2|a|20 ; 3|a|20 ; 4|a|40"},
	{"SELECT id, x FROM A ORDER BY t.x DESC, t.id DESC", "4|40 ; 3|20 ; 2|20 ; 7|15 ; 1|10 ; 5|5 ; 6|NULL"},
	{"SELECT DISTINCT g, x FROM A ORDER BY t.x, t.g", "b|NULL ; b|5 ; a|10 ; b|15 ; a|20 ; a|40"},
	{"SELECT id, x FROM A WHERE x > 5 ORDER BY t.x", "1|10 ; 7|15 ; 2|20 ; 3|20 ; 4|40"},
	{"SELECT id FROM A ORDER BY t.dt, t.id", "4 ; 1 ; 6 ; 3 ; 7 ; 2 ; 5"},
	{"SELECT id, UPPER(g) AS u FROM A ORDER BY t.g DESC, t.id", "5|B ; 6|B ; 7|B ; 1|A ; 2|A ; 3|A ; 4|A"},
	{"SELECT id, x FROM A ORDER BY x", "6|NULL ; 5|5 ; 1|10 ; 7|15 ; 2|20 ; 3|20 ; 4|40"},
}

func TestAnOrderByTermQualifiedByItsTableSortsByThatColumn(t *testing.T) {
	aliased := strings.ReplaceAll(windowFrameRows, "AS W(", "AS t(")
	for _, c := range orderQualifiedCases {
		sql := strings.ReplaceAll(c.sql, "FROM A", "FROM "+aliased)
		rows, err := runToError(subSelectSQL(sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
