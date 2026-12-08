// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// messageEvents is what a driver reads of a batch: each message with its number, class and state, each set of rows, each error, in the order the batch sends them.
func messageEvents(t *testing.T, sess *engine.Session, sql string) string {
	t.Helper()
	res, _, err := sess.ExecBatch(context.Background(), sql)
	var ev []string
	for _, r := range res {
		switch {
		case r.Info != nil:
			ev = append(ev, fmt.Sprintf("INFO %d c%d s%d %s", r.Info.Number, r.Info.Class, r.Info.State, r.Info.Message))
		case r.Err != nil:
			ev = append(ev, "ERR "+sqlErrorText(r.Err))
		case r.Rows != nil:
			var rows []string
			for r.Rows.Next() {
				v, verr := r.Rows.Values()
				if verr != nil {
					ev = append(ev, "ERR "+sqlErrorText(verr))
					break
				}
				rows = append(rows, strings.TrimSuffix(rowText([][]any{v}), " / "))
			}
			_ = r.Rows.Close()
			if rows != nil {
				ev = append(ev, "ROWS["+strings.Join(rows, ";")+"]")
			}
		}
	}
	if err != nil {
		ev = append(ev, "ERR "+sqlErrorText(err))
	}
	return strings.Join(ev, " | ")
}

// PRINT and a RAISERROR of severity 10 or less are messages the client reads where the batch sends them, between the sets of rows; the events are SQL Server 2022's for 300 batches (1580).
func TestAMessageIsSentWhereTheBatchSendsIt(t *testing.T) {
	for _, c := range messageGrid {
		if got := messageEvents(t, engine.NewSession(inmem.New(), ""), c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// A message inside a procedure, a procedure called by a procedure, sp_executesql and the text of an EXEC is kept where it is sent (1580).
func TestAMessageInsideAProcedureAndANestedCallIsSent(t *testing.T) {
	for _, c := range messageProcGrid {
		sess := engine.NewSession(inmem.New(), "")
		for _, s := range c.setup {
			if _, _, err := sess.ExecBatch(context.Background(), s); err != nil {
				t.Fatalf("%s: %v", s, err)
			}
		}
		if got := messageEvents(t, sess, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// A message of more than 8000 characters (4000 of a national string) is cut there by PRINT, and one of more than 2047 ends in three dots after its 2044th by RAISERROR; an empty one is a space (1580).
func TestTheLengthOfAMessageIsLimited(t *testing.T) {
	a := func(n int) string { return strings.Repeat("a", n) }
	cases := []struct{ sql, want string }{
		{"PRINT REPLICATE('a', 8100)", "INFO 0 c0 s1 " + a(8000)},
		{"PRINT REPLICATE(N'a', 4100)", "INFO 0 c0 s1 " + a(4000)},
		{"DECLARE @v varchar(max) = REPLICATE('a', 9000); PRINT @v", "INFO 0 c0 s1 " + a(8000)},
		{"DECLARE @v nvarchar(max) = REPLICATE(N'a', 9000); PRINT @v", "INFO 0 c0 s1 " + a(4000)},
		{"DECLARE @m varchar(4000) = REPLICATE('x', 2047); RAISERROR(@m, 10, 1)", "INFO 50000 c0 s1 " + strings.Repeat("x", 2047)},
		{"DECLARE @m varchar(4000) = REPLICATE('x', 2048); RAISERROR(@m, 10, 1)", "INFO 50000 c0 s1 " + strings.Repeat("x", 2044) + "..."},
		{"DECLARE @m varchar(4000) = REPLICATE('x', 2100); RAISERROR(@m, 10, 1)", "INFO 50000 c0 s1 " + strings.Repeat("x", 2044) + "..."},
		{"DECLARE @m varchar(4000) = REPLICATE('x', 2100); RAISERROR(@m, 16, 1)", "ERR 50000 " + strings.Repeat("x", 2044) + "..."},
	}
	for _, c := range cases {
		if got := messageEvents(t, engine.NewSession(inmem.New(), ""), c.sql); got != c.want {
			t.Errorf("%.60s\n got %.80s (%d)\nwant %.80s (%d)", c.sql, got, len(got), c.want, len(c.want))
		}
	}
}

// A loop that prints sends one message for each turn; the batch after SET XACT_ABORT ON goes on after a RAISERROR format error as SQL Server does (1580).
func TestMessagesOfALoopAndOfAnAbortingBatch(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"DECLARE @i int = 0; WHILE @i < 3 BEGIN PRINT @i; SET @i = @i + 1 END", "INFO 0 c0 s1 0 | INFO 0 c0 s1 1 | INFO 0 c0 s1 2"},
		{"DECLARE @i int = 0; WHILE @i < 2 BEGIN RAISERROR('turn %d', 10, 1, @i) WITH NOWAIT; SET @i = @i + 1 END", "INFO 50000 c0 s1 turn 0 | INFO 50000 c0 s1 turn 1"},
		{"UPDATE #p SET b = 2; RAISERROR('rows %d', 0, 1, @@ROWCOUNT) WITH NOWAIT", "INFO 50000 c0 s1 rows 2"},
	}
	for _, c := range cases {
		sess := errorSession(t, false)
		if got := messageEvents(t, sess, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
