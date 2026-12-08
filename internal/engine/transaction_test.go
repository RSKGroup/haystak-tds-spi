// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// txAnswer is what a driver that stops at the first error reads from the batch: its rows, then " !! " and the error; "(no rows)" for a batch with no result set.
func txAnswer(sess *engine.Session, sql string) string {
	res, _, err := sess.ExecBatch(context.Background(), sql)
	var out [][]any
	fail, sawSet := "", false
	for _, r := range res {
		if r.Err != nil {
			fail = sqlErrorText(r.Err)
			break
		}
		if r.Rows == nil {
			continue
		}
		sawSet = true
		for r.Rows.Next() {
			v, verr := r.Rows.Values()
			if verr != nil {
				fail = sqlErrorText(verr)
				break
			}
			out = append(out, v)
		}
		if e := r.Rows.Err(); e != nil && fail == "" {
			fail = sqlErrorText(e)
		}
		_ = r.Rows.Close()
		if fail != "" {
			break
		}
	}
	if fail == "" && err != nil {
		fail = sqlErrorText(err)
	}
	text := rowText(out)
	switch {
	case fail != "" && len(out) == 0:
		return fail
	case fail != "":
		return text + " !! " + fail
	case !sawSet:
		return "(no rows)"
	}
	return text
}

// txRequestAnswer answers the steps of a case that a driver sends as a transaction manager request; the file that knows the request sets it.
var txRequestAnswer func(sess *engine.Session, sql string) (string, bool)

// txStepAnswer is the answer of a step of a case: a batch, or the transaction manager request a driver sends in place of one.
func txStepAnswer(sess *engine.Session, sql string) string {
	if txRequestAnswer != nil {
		if ans, ok := txRequestAnswer(sess, sql); ok {
			return ans
		}
	}
	return txAnswer(sess, sql)
}

func runTxCases(t *testing.T, cases []sessionCase) {
	t.Helper()
	for _, c := range cases {
		b := storedFixture(t)
		conns := map[string]*engine.Session{}
		for i, st := range c.steps {
			if st.sql == "--CONN" {
				continue
			}
			sess := conns[st.conn]
			if sess == nil {
				sess = engine.NewSession(b, "t408db")
				sess.StreamRows()
				conns[st.conn] = sess
			}
			switch st.sql {
			case "--CLOSE":
				sess.Close()
				delete(conns, st.conn)
				continue
			case "--RESET":
				sess.Reset()
				continue
			}
			if got := txStepAnswer(sess, st.sql); got != st.want {
				t.Errorf("%s step %d (connection %s)\n%s\n got %s\nwant %s", c.name, i+1, st.conn, st.sql, got, st.want)
			}
		}
		for _, sess := range conns {
			sess.Close()
		}
	}
}

// BEGIN TRAN, COMMIT, ROLLBACK and SAVE TRAN, the count and state of the transaction, and what a rollback undoes of the tables of the connection, as SQL Server 2022 answers each across the batches of one connection (1582).
func TestATransactionIsTheConnectionsAcrossBatches(t *testing.T) {
	runTxCases(t, txSessionCases)
}
