// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"slices"
	"testing"
)

// The WITH of GROUP BY ... WITH ROLLUP or WITH CUBE belongs to its SELECT, and a CTE named rollup or cube still starts a statement (1513).
func TestTheWithOfAGroupByEndsNoStatement(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"SELECT a, COUNT(*) FROM T GROUP BY a WITH ROLLUP ORDER BY a", []string{"SELECT a, COUNT(*) FROM T GROUP BY a WITH ROLLUP ORDER BY a"}},
		{"SELECT a, b, COUNT(*) FROM T GROUP BY a, b WITH CUBE HAVING COUNT(*) > 1", []string{"SELECT a, b, COUNT(*) FROM T GROUP BY a, b WITH CUBE HAVING COUNT(*) > 1"}},
		{"SELECT a FROM T GROUP BY a WITH rollup SELECT 2", []string{"SELECT a FROM T GROUP BY a WITH rollup", "SELECT 2"}},
		{"SELECT a FROM T GROUP BY a WITH ROLLUP; SELECT 2", []string{"SELECT a FROM T GROUP BY a WITH ROLLUP", "SELECT 2"}},
		{"INSERT INTO U SELECT a FROM T GROUP BY a WITH ROLLUP", []string{"INSERT INTO U SELECT a FROM T GROUP BY a WITH ROLLUP"}},
		{"DELETE FROM U WHERE a IN (SELECT a FROM T GROUP BY a WITH CUBE) SELECT 2", []string{"DELETE FROM U WHERE a IN (SELECT a FROM T GROUP BY a WITH CUBE)", "SELECT 2"}},
		{"WITH c AS (SELECT 1 AS a) SELECT a FROM c GROUP BY a WITH CUBE", []string{"WITH c AS (SELECT 1 AS a) SELECT a FROM c GROUP BY a WITH CUBE"}},
		{"SELECT 1 WITH rollup AS (SELECT 2 AS a) SELECT a FROM rollup", []string{"SELECT 1", "WITH rollup AS (SELECT 2 AS a) SELECT a FROM rollup"}},
		{"SELECT 1 WITH cube AS (SELECT 2 AS a) SELECT a FROM cube", []string{"SELECT 1", "WITH cube AS (SELECT 2 AS a) SELECT a FROM cube"}},
		{"SELECT 1 WITH x AS (SELECT 2 AS a) SELECT a FROM x", []string{"SELECT 1", "WITH x AS (SELECT 2 AS a) SELECT a FROM x"}},
	} {
		if got := Split(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Split(%q)\n  = %q\n  want %q", c.in, got, c.want)
		}
	}
}
