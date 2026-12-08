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

// A transaction statement of a batch is told to the client as a result of its own, with the transaction it began or ended (1582).
func TestATransactionStatementOfABatchIsAResultOfItsOwn(t *testing.T) {
	sess := engine.NewSession(storedFixture(t), "t408db")
	defer sess.Close()
	res, _, err := sess.ExecBatch(context.Background(), "BEGIN TRAN; BEGIN TRAN; SAVE TRAN s1; COMMIT; ROLLBACK TRAN s1")
	if err != nil {
		t.Fatal(err)
	}
	type tx struct {
		kind engine.TxKind
		edge bool
		num  uint64
	}
	var got []tx
	for _, r := range res {
		if r.Tx != nil {
			got = append(got, tx{r.Tx.Kind, r.Tx.Edge, r.Tx.Number})
		}
	}
	want := []tx{{engine.TxBegin, true, 1}, {engine.TxBegin, false, 1}, {engine.TxSave, false, 1}, {engine.TxCommit, false, 1}, {engine.TxRollback, false, 1}}
	if len(got) != len(want) {
		t.Fatalf("results %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("result %d is %+v, want %+v", i, got[i], want[i])
		}
	}
}

// A transaction a procedure, the text of an EXEC or a control-flow batch begins or ends is told to the client as one the batch made (1582).
func TestATransactionStatementInAProcedureIsAResultOfItsOwn(t *testing.T) {
	sess := engine.NewSession(storedFixture(t), "t408db")
	defer sess.Close()
	if _, _, err := sess.ExecBatch(context.Background(), "CREATE PROCEDURE dbo.t408p_tx AS BEGIN BEGIN TRAN; SELECT 1 AS one; COMMIT; END"); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{"EXEC dbo.t408p_tx", "EXEC ('BEGIN TRAN; COMMIT')", "IF 1 = 1 BEGIN BEGIN TRAN; SELECT 1 AS one; COMMIT END"} {
		res, _, err := sess.ExecBatch(context.Background(), sql)
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		var kinds []engine.TxKind
		for _, r := range res {
			if r.Tx != nil {
				if !r.Tx.Edge {
					t.Errorf("%s: %+v is not an edge", sql, *r.Tx)
				}
				kinds = append(kinds, r.Tx.Kind)
			}
		}
		if len(kinds) != 2 || kinds[0] != engine.TxBegin || kinds[1] != engine.TxCommit {
			t.Errorf("%s: transaction results %v, want a begin and a commit", sql, kinds)
		}
	}
}
