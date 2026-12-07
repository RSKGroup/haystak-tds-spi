// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"slices"
	"testing"
)

// The SELECT that feeds an INSERT is read as any SELECT is: a statement that starts after it ends it, a set operator or an operand word continues it.
func TestAnInsertSelectEndsWhereASelectEnds(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"INSERT INTO t (a) SELECT b FROM u SELECT a FROM t", []string{"INSERT INTO t (a) SELECT b FROM u", "SELECT a FROM t"}},
		{"INSERT t SELECT b FROM u SELECT 1 INSERT t SELECT 2", []string{"INSERT t SELECT b FROM u", "SELECT 1", "INSERT t SELECT 2"}},
		{"INSERT INTO t SELECT b FROM u UNION ALL SELECT 9 SELECT * FROM t", []string{"INSERT INTO t SELECT b FROM u UNION ALL SELECT 9", "SELECT * FROM t"}},
		{"INSERT INTO t SELECT b FROM u EXCEPT SELECT b FROM v SELECT 1", []string{"INSERT INTO t SELECT b FROM u EXCEPT SELECT b FROM v", "SELECT 1"}},
		{"INSERT INTO t SELECT b FROM u WHERE EXISTS (SELECT 1) SELECT 2", []string{"INSERT INTO t SELECT b FROM u WHERE EXISTS (SELECT 1)", "SELECT 2"}},
		{"INSERT INTO t SELECT TOP 1 WITH TIES b FROM u ORDER BY b SELECT 2", []string{"INSERT INTO t SELECT TOP 1 WITH TIES b FROM u ORDER BY b", "SELECT 2"}},
		{"INSERT INTO t SELECT b FROM u WITH (NOLOCK) SELECT 2", []string{"INSERT INTO t SELECT b FROM u WITH (NOLOCK)", "SELECT 2"}},
		{"INSERT INTO t WITH (TABLOCK) SELECT b FROM u SELECT 2", []string{"INSERT INTO t WITH (TABLOCK) SELECT b FROM u", "SELECT 2"}},
		{"INSERT INTO t SELECT b FROM u WHERE b = 1 WITH c AS (SELECT 1 AS z) SELECT z FROM c", []string{"INSERT INTO t SELECT b FROM u WHERE b = 1", "WITH c AS (SELECT 1 AS z) SELECT z FROM c"}},
		{"WITH c AS (SELECT 1 AS z) INSERT INTO t SELECT z FROM c SELECT 2", []string{"WITH c AS (SELECT 1 AS z) INSERT INTO t SELECT z FROM c", "SELECT 2"}},
		{"INSERT INTO t EXEC p SELECT 1", []string{"INSERT INTO t EXEC p", "SELECT 1"}},
		{"INSERT INTO t EXECUTE p @a = 1 SELECT 1", []string{"INSERT INTO t EXECUTE p @a = 1", "SELECT 1"}},
		{"INSERT INTO t SELECT b FROM u DELETE FROM t", []string{"INSERT INTO t SELECT b FROM u", "DELETE FROM t"}},
		{"INSERT INTO t SELECT b FROM u", []string{"INSERT INTO t SELECT b FROM u"}},
		{"INSERT INTO t VALUES (1) SELECT 2", []string{"INSERT INTO t VALUES (1)", "SELECT 2"}},
	} {
		if got := Split(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Split(%q)\n  = %q\n  want %q", c.in, got, c.want)
		}
	}
}
