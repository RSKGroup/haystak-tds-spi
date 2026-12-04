// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"slices"
	"testing"
)

// A join hint is not the start of a MERGE statement, and a SELECT after EXISTS or IN is the operand SQL Server reports at (1351).
func TestAJoinHintAndAnOperandWordDoNotEndAStatement(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"SELECT 1 FROM T INNER MERGE JOIN T t2 ON T.id = t2.id", []string{"SELECT 1 FROM T INNER MERGE JOIN T t2 ON T.id = t2.id"}},
		{"SELECT 1 FROM T LEFT OUTER MERGE JOIN T t2 ON T.id = t2.id", []string{"SELECT 1 FROM T LEFT OUTER MERGE JOIN T t2 ON T.id = t2.id"}},
		{"SELECT 1 FROM T FULL MERGE JOIN T t2 ON 1 = 1", []string{"SELECT 1 FROM T FULL MERGE JOIN T t2 ON 1 = 1"}},
		{"SELECT 1 FROM T WHERE EXISTS SELECT 1", []string{"SELECT 1 FROM T WHERE EXISTS SELECT 1"}},
		{"SELECT 1 FROM T WHERE NOT EXISTS SELECT 1", []string{"SELECT 1 FROM T WHERE NOT EXISTS SELECT 1"}},
		{"SELECT 1 FROM T WHERE id IN SELECT 1", []string{"SELECT 1 FROM T WHERE id IN SELECT 1"}},
		{"SELECT 1 WHERE EXISTS SELECT 1", []string{"SELECT 1 WHERE EXISTS SELECT 1"}},
		{"SELECT 1 FROM T WHERE id = 1 SELECT 2", []string{"SELECT 1 FROM T WHERE id = 1", "SELECT 2"}},
		{"SELECT 1 SELECT 2", []string{"SELECT 1", "SELECT 2"}},
		{"SELECT 1 FROM T WHERE EXISTS (SELECT 1) SELECT 2", []string{"SELECT 1 FROM T WHERE EXISTS (SELECT 1)", "SELECT 2"}},
		{"SELECT TOP 1 (SELECT SUM(id) FROM T) FROM T", []string{"SELECT TOP 1 (SELECT SUM(id) FROM T) FROM T"}},
		{"SELECT TOP 10 PERCENT (SELECT 1) AS a FROM T", []string{"SELECT TOP 10 PERCENT (SELECT 1) AS a FROM T"}},
		{"SELECT 1 (SELECT 2)", []string{"SELECT 1", "(SELECT 2)"}},
		{"SELECT TOP 1 WITH id FROM T", []string{"SELECT TOP 1 WITH id FROM T"}},
		{"SELECT TOP 5 PERCENT WITH id FROM T", []string{"SELECT TOP 5 PERCENT WITH id FROM T"}},
		{"SELECT 1 WITH c AS (SELECT 2) SELECT * FROM c", []string{"SELECT 1", "WITH c AS (SELECT 2) SELECT * FROM c"}},
		{"SELECT TOP x WITH c AS (SELECT 2) SELECT * FROM c", []string{"SELECT TOP x", "WITH c AS (SELECT 2) SELECT * FROM c"}},
		{"SELECT 1 FROM T INNER JOIN T t2 ON 1 = 1 MERGE T USING u ON 1 = 1 WHEN MATCHED THEN DELETE", []string{"SELECT 1 FROM T INNER JOIN T t2 ON 1 = 1", "MERGE T USING u ON 1 = 1 WHEN MATCHED THEN DELETE"}},
	} {
		if got := Split(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Split(%q)\n  = %q\n  want %q", c.in, got, c.want)
		}
	}
}
