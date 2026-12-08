// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"
)

const txCount = "SELECT @@TRANCOUNT AS tc, XACT_STATE() AS xs"

// txGridAnswer runs sql in a transaction (variants C and CW after SET XACT_ABORT ON) and answers what the batch sent, then the count of transactions and XACT_STATE() it left.
func txGridAnswer(t *testing.T, variant, sql string) string {
	t.Helper()
	sess := errorSession(t, strings.HasPrefix(variant, "C"))
	if _, _, err := sess.ExecBatch(context.Background(), "BEGIN TRAN"); err != nil {
		return "BEGIN TRAN: " + err.Error()
	}
	var parts []string
	for _, b := range []string{sql, txCount} {
		if got := batchLines(t, sess, b); got != "" {
			parts = append(parts, got)
		}
	}
	return strings.Join(parts, " / ")
}

// A statement in the middle of a batch inside BEGIN TRAN ends as it does outside one, and the transaction is what SQL Server leaves it: open and committable, rolled back by SET XACT_ABORT ON or by an error that rolls back whatever the setting, as the oracle answers each (1582).
func TestAStatementInATransactionLeavesTheTransactionAsSQLServerDoes(t *testing.T) {
	for _, c := range txErrorGrid {
		if got := txGridAnswer(t, c.variant, "SELECT 1 AS first; "+c.sql+"; SELECT 2 AS second"); got != c.want {
			t.Errorf("%s (%s)\n got %s\nwant %s", c.sql, c.variant, got, c.want)
		}
	}
}

// The same for whole batches: TRY, IF and WHILE, a variable that takes @@ERROR, SET XACT_ABORT inside the batch and inside an EXEC (1582).
func TestABatchInATransactionLeavesTheTransactionAsSQLServerDoes(t *testing.T) {
	for _, c := range txBatchGrid {
		if got := txGridAnswer(t, c.variant, c.sql); got != c.want {
			t.Errorf("%s (%s)\n got %s\nwant %s", c.sql, c.variant, got, c.want)
		}
	}
}
