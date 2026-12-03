// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// Each answer is SQL Server 2022's: a negative number is a literal in an IN list.
var negativeInListCases = []struct{ sql, want string }{
	{"SELECT x FROM (VALUES (-5), (3), (4)) v(x) WHERE x IN (-5, 3) ORDER BY x", "-5 ; 3"},
	{"SELECT x FROM (VALUES (-5), (3), (4)) v(x) WHERE x NOT IN (-5, 3) ORDER BY x", "4"},
	{"SELECT x FROM (VALUES (-5), (3), (4)) v(x) WHERE x IN (- 5) ORDER BY x", "-5"},
	{"SELECT x FROM (VALUES (-5), (3), (4)) v(x) WHERE x IN (-5, NULL) ORDER BY x", "-5"},
	{"SELECT x FROM (VALUES (CAST(-5.5 AS decimal(5,1))), (CAST(3 AS decimal(5,1)))) v(x) WHERE x IN (-5.5, 7) ORDER BY x", "-5.5"},
	{"SELECT x FROM (VALUES (CAST(-5000000000 AS bigint)), (CAST(3 AS bigint))) v(x) WHERE x IN (-5000000000, 7) ORDER BY x", "-5000000000"},
	{"SELECT x FROM (VALUES (CAST(-1.5 AS float)), (CAST(3 AS float))) v(x) WHERE x IN (-1.5, 7) ORDER BY x", "-1.5"},
	{"SELECT CASE WHEN 1 IN (-1, 1) THEN 1 ELSE 0 END", "1"},
	{"SELECT CASE WHEN -1 IN (-1) THEN 1 ELSE 0 END", "1"},
	{"SELECT CASE WHEN 1 NOT IN (-1, 2) THEN 1 ELSE 0 END", "1"},
	{"SELECT CASE WHEN -2147483648 IN (-2147483648, 1) THEN 1 ELSE 0 END", "1"},
	{"SELECT x FROM (VALUES (-5), (3), (4)) v(x) WHERE x IN (3, -5) ORDER BY x", "-5 ; 3"},
	{"SELECT id FROM users WHERE id IN (-1, 2) ORDER BY id", "2"},
}

func TestANegativeNumberInAnInListAnswersAsSQLServerDoes(t *testing.T) {
	for _, c := range negativeInListCases {
		if got := rowText(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %s, want %s", c.sql, got, c.want)
		}
	}
}
