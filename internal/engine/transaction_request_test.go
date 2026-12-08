// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

func init() {
	txRequestAnswer = func(sess *engine.Session, sql string) (string, bool) {
		kind, ok := map[string]engine.TxKind{"--BEGINTX": engine.TxBegin, "--COMMITTX": engine.TxCommit, "--ROLLBACKTX": engine.TxRollback}[sql]
		if !ok {
			return "", false
		}
		if _, err := sess.Transact(context.Background(), kind, ""); err != nil {
			return "ERR " + sqlErrorText(err), true
		}
		return "ok", true
	}
}

// A transaction manager request, a procedure and the text of an EXEC begin, end and count the transaction as a batch does (1582).
func TestATransactionStatementInABatchAndInARequestIsTheSame(t *testing.T) {
	sess := engine.NewSession(storedFixture(t), "t408db")
	sess.StreamRows()
	ctx := context.Background()
	ev, err := sess.Transact(ctx, engine.TxBegin, "")
	if err != nil || ev.Kind != engine.TxBegin || !ev.Edge || ev.Number != 1 {
		t.Fatalf("begin: %+v %v", ev, err)
	}
	if got := txAnswer(sess, "BEGIN TRAN; SELECT @@TRANCOUNT"); got != "2" {
		t.Errorf("a BEGIN TRAN in a batch after the request counts %s, want 2", got)
	}
	if ev, err = sess.Transact(ctx, engine.TxCommit, ""); err != nil || ev.Edge {
		t.Fatalf("a nested commit ends nothing: %+v %v", ev, err)
	}
	if ev, err = sess.Transact(ctx, engine.TxCommit, ""); err != nil || !ev.Edge || ev.Kind != engine.TxCommit || ev.Number != 1 {
		t.Fatalf("the commit that ends it: %+v %v", ev, err)
	}
	if _, err = sess.Transact(ctx, engine.TxCommit, ""); err == nil || sqlErrorText(err) != "3902 The COMMIT TRANSACTION request has no corresponding BEGIN TRANSACTION." {
		t.Errorf("a commit with none open: %v", err)
	}
	if ev, err = sess.Transact(ctx, engine.TxBegin, ""); err != nil || ev.Number != 2 {
		t.Fatalf("the next transaction is a new one: %+v %v", ev, err)
	}
	if ev, err = sess.Transact(ctx, engine.TxRollback, ""); err != nil || !ev.Edge || ev.Kind != engine.TxRollback || ev.Number != 2 {
		t.Fatalf("rollback: %+v %v", ev, err)
	}
}
