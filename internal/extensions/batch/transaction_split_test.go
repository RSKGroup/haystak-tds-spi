// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"slices"
	"testing"
)

// BEGIN TRAN, COMMIT, ROLLBACK and SAVE TRAN each end where the next statement starts, with no ';' between them, as SQL Server 2022 reads them (1582).
func TestATransactionStatementEndsWhereTheNextStatementStarts(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"BEGIN TRANSACTION SELECT 2 AS a COMMIT TRANSACTION", []string{"BEGIN TRANSACTION", "SELECT 2 AS a", "COMMIT TRANSACTION"}},
		{"SELECT 1 AS a COMMIT", []string{"SELECT 1 AS a", "COMMIT"}},
		{"SELECT 1 AS a BEGIN TRAN SELECT @@TRANCOUNT AS b COMMIT", []string{"SELECT 1 AS a", "BEGIN TRAN", "SELECT @@TRANCOUNT AS b", "COMMIT"}},
		{"DECLARE @x int = 1 BEGIN TRAN SELECT @x AS x COMMIT", []string{"DECLARE @x int = 1", "BEGIN TRAN", "SELECT @x AS x", "COMMIT"}},
		{"INSERT t VALUES (1) COMMIT", []string{"INSERT t VALUES (1)", "COMMIT"}},
		{"UPDATE t SET a = 1 ROLLBACK TRAN s1", []string{"UPDATE t SET a = 1", "ROLLBACK TRAN s1"}},
		{"BEGIN TRAN SAVE TRAN s1 ROLLBACK TRAN s1 COMMIT", []string{"BEGIN TRAN", "SAVE TRAN s1", "ROLLBACK TRAN s1", "COMMIT"}},
		{"BEGIN DISTRIBUTED TRAN SELECT 1", []string{"BEGIN DISTRIBUTED TRAN", "SELECT 1"}},
		{"BEGIN TRAN t1 WITH MARK 'x' SELECT 1", []string{"BEGIN TRAN t1 WITH MARK 'x'", "SELECT 1"}},
		{"COMMIT WITH (DELAYED_DURABILITY = OFF) SELECT 1", []string{"COMMIT WITH (DELAYED_DURABILITY = OFF)", "SELECT 1"}},
		{"COMMIT TRAN t1 SELECT 1", []string{"COMMIT TRAN t1", "SELECT 1"}},
		{"BEGIN TRAN; COMMIT; SELECT 1", []string{"BEGIN TRAN", "COMMIT", "SELECT 1"}},
		{"BEGIN TRY SELECT 1 END TRY BEGIN CATCH SELECT 2 END CATCH", []string{"BEGIN TRY SELECT 1 END TRY BEGIN CATCH SELECT 2 END CATCH"}},
		{"SELECT 1 AS [commit], 2 AS [save]", []string{"SELECT 1 AS [commit], 2 AS [save]"}},
	} {
		if got := Split(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Split(%q)\n  = %q\n  want %q", c.in, got, c.want)
		}
	}
}
