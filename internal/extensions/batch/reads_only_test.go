// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "testing"

func TestReadsOnlyIsAnyTextThatOnlyReads(t *testing.T) {
	for _, k := range []struct {
		sql  string
		want bool
	}{
		{"SELECT 1", true},
		{"select a from t where b = 1", true},
		{"  SELECT 1;", true},
		{"WITH w AS (SELECT 1 AS n) SELECT n FROM w", true},
		{"SELECT 1; SELECT 2", true},
		{"SELECT 'INSERT', 'update' FROM t", true},
		{"SELECT [update], [delete] FROM t", true},
		{"SELECT 1 -- DELETE", true},
		{"SELECT /* EXEC */ 1", true},
		{"SELECT updated, deleted, execution FROM t", true},
		{"SELECT a INTO #t FROM t", true},
		{"", false},
		{"   ", false},
		{"-- only a comment", false},
		{"INSERT INTO t (a) VALUES (1)", false},
		{"UPDATE t SET a = 1", false},
		{"DELETE FROM t", false},
		{"MERGE t USING s ON t.a = s.a WHEN MATCHED THEN DELETE;", false},
		{"EXEC p", false},
		{"EXECUTE p", false},
		{"DECLARE @v int = 1; SELECT @v", false},
		{"SET @v = 1", false},
		{"SELECT 1; INSERT INTO t (a) VALUES (1)", false},
		{"INSERT INTO t (a) VALUES (1); SELECT 1", false},
		{"WITH w AS (SELECT 1 AS n) DELETE FROM w", false},
		{"WITH w AS (SELECT 1 AS n) UPDATE t SET a = 1", false},
		{"WITH w AS (SELECT 1 AS n) INSERT t SELECT n FROM w", false},
		{"WITH w AS (SELECT 1 AS n) MERGE t USING w ON 1 = 1 WHEN MATCHED THEN DELETE;", false},
		{"SELECT 1 EXEC p", false},
		{"SELECT 1 DECLARE @v int", false},
		{"SELECT 1; EXEC p", false},
		{"SELECT 1 UNION ALL SELECT 2; DECLARE @v int", false},
		{"CREATE TABLE t (a int)", false},
		{"IF 1 = 1 SELECT 1", false},
	} {
		if got := ReadsOnly(k.sql); got != k.want {
			t.Errorf("ReadsOnly(%q) = %v, want %v", k.sql, got, k.want)
		}
	}
}
