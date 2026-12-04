// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
)

// Each answer is SQL Server 2022's: != is <>, !< is >= and !> is <=.
func TestNotEqualNotLessAndNotGreaterAreComparisons(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT id FROM W WHERE x != 20 ORDER BY id", "1 ; 4 ; 5 ; 7"},
		{"SELECT id FROM W WHERE x !< 20 ORDER BY id", "2 ; 3 ; 4"},
		{"SELECT id FROM W WHERE x !> 20 ORDER BY id", "1 ; 2 ; 3 ; 5 ; 7"},
	}
	for _, c := range cases {
		rows, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// Each sequence is SQL Server 2022's; the statements fail where they are read, before any table is looked for.
func TestASyntaxErrorReachesTheCallerAsSQLServerSendsIt(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT 1 +", "102 Incorrect syntax near '+'."},
		{"SELECT id, FROM W", "156 Incorrect syntax near the keyword 'FROM'."},
		{"SELECT 1 2", "102 Incorrect syntax near '2'."},
		{"SELECT 'abc", "105 Unclosed quotation mark after the character string 'abc'.|102 Incorrect syntax near 'abc'."},
		{"SELECT 1 2 'abc", "102 Incorrect syntax near '2'.|105 Unclosed quotation mark after the character string 'abc'."},
		{"SELECT 1 /* open", "113 Missing end comment mark '*/'."},
		{"SELECT 1 ? 2", "102 Incorrect syntax near '?'."},
		{"SELECT COUNT(1, 2) FROM W", "174 The COUNT function requires 1 argument(s)."},
		{"SELECT 1.2.3", "102 Incorrect syntax near '.3'."},
		{"SELECT TOP 1.5 id FROM W", "1060 The number of rows provided for a TOP or FETCH clauses row count parameter must be an integer."},
		{"SELECT id AS FROM W", "156 Incorrect syntax near the keyword 'FROM'."},
		{"SELECT id AS, 1 FROM W", "102 Incorrect syntax near ','."},
	}
	for _, c := range cases {
		_, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
		if err == nil {
			t.Errorf("%s: no error, want %s", c.sql, c.want)
			continue
		}
		if got := errorSequence(err); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
