// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"slices"
	"testing"
)

// An ALTER TABLE ends where the next statement of a batch with no ';' begins, as SQL Server reads it; the IF EXISTS of a drop list, ON DELETE, ON UPDATE and WITH inside it start no statement, and an ALTER of a routine still runs to the end of its batch.
func TestAnAlterTableEndsWhereTheNextStatementBegins(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"ALTER TABLE #t ADD b int INSERT #t VALUES (1, 2) SELECT a, b FROM #t", []string{"ALTER TABLE #t ADD b int", "INSERT #t VALUES (1, 2)", "SELECT a, b FROM #t"}},
		{"ALTER TABLE dbo.t ADD b int\nSELECT 1", []string{"ALTER TABLE dbo.t ADD b int", "SELECT 1"}},
		{"ALTER TABLE [dbo].[t] ADD b int SELECT 1", []string{"ALTER TABLE [dbo].[t] ADD b int", "SELECT 1"}},
		{"ALTER TABLE tempdb..#t ADD b int SELECT 1", []string{"ALTER TABLE tempdb..#t ADD b int", "SELECT 1"}},
		{"ALTER TABLE #t DROP COLUMN b INSERT #t VALUES (1)", []string{"ALTER TABLE #t DROP COLUMN b", "INSERT #t VALUES (1)"}},
		{"ALTER TABLE #t DROP COLUMN IF EXISTS b SELECT 1", []string{"ALTER TABLE #t DROP COLUMN IF EXISTS b", "SELECT 1"}},
		{"ALTER TABLE #t DROP CONSTRAINT IF EXISTS c1 SELECT 1", []string{"ALTER TABLE #t DROP CONSTRAINT IF EXISTS c1", "SELECT 1"}},
		{"ALTER TABLE #t ALTER COLUMN a bigint INSERT #t VALUES (1)", []string{"ALTER TABLE #t ALTER COLUMN a bigint", "INSERT #t VALUES (1)"}},
		{"ALTER TABLE #t SET (LOCK_ESCALATION = TABLE) SELECT 1", []string{"ALTER TABLE #t SET (LOCK_ESCALATION = TABLE)", "SELECT 1"}},
		{"ALTER TABLE #t WITH CHECK ADD CONSTRAINT c1 CHECK (a > 0) INSERT #t VALUES (1)", []string{"ALTER TABLE #t WITH CHECK ADD CONSTRAINT c1 CHECK (a > 0)", "INSERT #t VALUES (1)"}},
		{"ALTER TABLE #t WITH NOCHECK ADD CONSTRAINT c1 CHECK (a > 0) SELECT 1", []string{"ALTER TABLE #t WITH NOCHECK ADD CONSTRAINT c1 CHECK (a > 0)", "SELECT 1"}},
		{"ALTER TABLE t ADD b int DEFAULT 5 WITH VALUES SELECT 1", []string{"ALTER TABLE t ADD b int DEFAULT 5 WITH VALUES", "SELECT 1"}},
		{"ALTER TABLE t ADD CONSTRAINT f FOREIGN KEY (a) REFERENCES u (a) ON DELETE CASCADE ON UPDATE CASCADE SELECT 1", []string{"ALTER TABLE t ADD CONSTRAINT f FOREIGN KEY (a) REFERENCES u (a) ON DELETE CASCADE ON UPDATE CASCADE", "SELECT 1"}},
		{"ALTER TABLE dbo.t DROP COLUMN b SELECT 1", []string{"ALTER TABLE dbo.t DROP COLUMN b", "SELECT 1"}},
		{"ALTER TABLE [dbo].[t] DROP COLUMN b SELECT 1", []string{"ALTER TABLE [dbo].[t] DROP COLUMN b", "SELECT 1"}},
		{"ALTER TABLE [tempdb]..[#t] DROP COLUMN b SELECT 1", []string{"ALTER TABLE [tempdb]..[#t] DROP COLUMN b", "SELECT 1"}},
		{"ALTER TABLE tempdb..#t DROP COLUMN b SELECT 1", []string{"ALTER TABLE tempdb..#t DROP COLUMN b", "SELECT 1"}},
		{"ALTER TABLE #t ADD CONSTRAINT c1 CHECK (a IN (SELECT 1)) SELECT 2", []string{"ALTER TABLE #t ADD CONSTRAINT c1 CHECK (a IN (SELECT 1))", "SELECT 2"}},
		{"ALTER TABLE #t WITH CHECK ADD CONSTRAINT c1 CHECK (a > 0)", []string{"ALTER TABLE #t WITH CHECK ADD CONSTRAINT c1 CHECK (a > 0)"}},
		{"ALTER TABLE #t DROP COLUMN IF EXISTS b", []string{"ALTER TABLE #t DROP COLUMN IF EXISTS b"}},
		{"ALTER TABLE #t DROP COLUMN IF EXISTS a, b INSERT #t VALUES (1)", []string{"ALTER TABLE #t DROP COLUMN IF EXISTS a, b", "INSERT #t VALUES (1)"}},
		{"ALTER TABLE #t DROP CONSTRAINT a, IF EXISTS b", []string{"ALTER TABLE #t DROP CONSTRAINT a, IF EXISTS b"}},
		{"ALTER TABLE #t ADD b int IF EXISTS (SELECT 1) SELECT 7", []string{"ALTER TABLE #t ADD b int", "IF EXISTS (SELECT 1) SELECT 7"}},
		{"ALTER TABLE #t ADD b int; INSERT #t VALUES (1, 2)", []string{"ALTER TABLE #t ADD b int", "INSERT #t VALUES (1, 2)"}},
		{"ALTER TABLE #t ADD b int", []string{"ALTER TABLE #t ADD b int"}},
		{"ALTER TABLE", []string{"ALTER TABLE"}},
		{"ALTER PROCEDURE p AS SELECT 1 SELECT 2", []string{"ALTER PROCEDURE p AS SELECT 1 SELECT 2"}},
		{"DROP INDEX ix ON #t WITH (ONLINE = OFF) SELECT 1", []string{"DROP INDEX ix ON #t WITH (ONLINE = OFF)", "SELECT 1"}},
		{"DROP INDEX ix ON #t SELECT 1", []string{"DROP INDEX ix ON #t", "SELECT 1"}},
		{"TRUNCATE TABLE #t WITH (PARTITIONS (1)) SELECT 1", []string{"TRUNCATE TABLE #t WITH (PARTITIONS (1))", "SELECT 1"}},
		{"DROP TABLE #t WITH c AS (SELECT 1 AS z) SELECT z FROM c", []string{"DROP TABLE #t", "WITH c AS (SELECT 1 AS z) SELECT z FROM c"}},
	} {
		if got := Split(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Split(%q)\n  = %q\n  want %q", c.in, got, c.want)
		}
	}
}
