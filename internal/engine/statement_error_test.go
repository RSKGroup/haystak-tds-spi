// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

const errorGridSetup = "CREATE TABLE #p (a int PRIMARY KEY, b int NOT NULL, c varchar(3), d int CHECK (d > 0)); INSERT #p VALUES (1, 1, 'x', 1), (2, 1, 'y', 2); CREATE TABLE #q (a int)"

var generatedNames = []struct {
	re *regexp.Regexp
	to string
}{
	{regexp.MustCompile(`'(PK|UQ)__[^']*'`), `'${1}__'`},
	{regexp.MustCompile(`"CK__[^"]*"`), `"CK__"`},
	{regexp.MustCompile(`tempdb\.dbo\.#p_+[0-9A-F]{12}`), `tempdb.dbo.#p<id>`},
}

// maskNames hides the names SQL Server makes up for a constraint and a table, which differ from one run to the next.
func maskNames(s string) string {
	for _, g := range generatedNames {
		s = g.re.ReplaceAllString(s, g.to)
	}
	return s
}

func errorSession(t *testing.T, abort bool) *engine.Session {
	t.Helper()
	sess := engine.NewSession(inmem.New(), "")
	sess.StreamRows()
	ctx := context.Background()
	if _, _, err := sess.ExecBatch(ctx, errorGridSetup); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if abort {
		if _, _, err := sess.ExecBatch(ctx, "SET XACT_ABORT ON"); err != nil {
			t.Fatal(err)
		}
	}
	return sess
}

// errorLines is the error and the ones SQL Server sends after it for the same statement.
func errorLines(err error) []string {
	out := []string{"!! " + sqlErrorText(err)}
	var more interface{ Following() []error }
	if errors.As(err, &more) {
		for _, f := range more.Following() {
			out = append(out, "!! "+sqlErrorText(f))
		}
	}
	return out
}

// batchLines is what the batch sends, one entry for each row, message and error in the order a client reads them, joined by " / " as the oracle's output is.
func batchLines(t *testing.T, sess *engine.Session, sql string) string {
	t.Helper()
	res, _, err := sess.ExecBatch(context.Background(), sql)
	var parts []string
	for _, r := range res {
		switch {
		case r.Info != nil:
			parts = append(parts, r.Info.Message)
		case resultErr(r) != nil:
			parts = append(parts, errorLines(resultErr(r))...)
		case r.Rows != nil:
			failed := false
			for r.Rows.Next() {
				v, verr := r.Rows.Values()
				if verr != nil {
					parts = append(parts, errorLines(verr)...)
					failed = true
					break
				}
				parts = append(parts, rowText([][]any{v}))
			}
			if e := r.Rows.Err(); e != nil && !failed {
				parts = append(parts, errorLines(e)...)
			}
			_ = r.Rows.Close()
		}
	}
	if err != nil {
		parts = append(parts, errorLines(err)...)
	}
	return maskNames(strings.Join(parts, " / "))
}

// A statement-terminating error ends its statement: the sets before it are sent, the statements after it run; the errors that end the batch do, and SET XACT_ABORT ON ends it at any error but a RAISERROR (1563).
func TestAStatementErrorEndsOnlyItsStatement(t *testing.T) {
	for _, c := range statementErrorGrid {
		sess := errorSession(t, c.variant == "D")
		if got := batchLines(t, sess, "SELECT 1 AS first; "+c.sql+"; SELECT 2 AS second"); got != c.want {
			t.Errorf("%s (%s)\n got %s\nwant %s", c.sql, c.variant, got, c.want)
		}
	}
}

// The same for whole batches: TRY, IF and WHILE, a variable that takes @@ERROR, a SET XACT_ABORT inside the batch and inside an EXEC (1563).
func TestAStatementErrorInABatchOfControlFlowAndOfSettings(t *testing.T) {
	for _, c := range batchErrorGrid {
		if got := batchLines(t, errorSession(t, false), c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// A procedure goes on after its statement's error as a batch does, a name it cannot find ends the procedure and not its caller, and the SET XACT_ABORT it makes is its own; the answers are SQL Server 2022's (1563).
func TestAStatementErrorInAProcedure(t *testing.T) {
	sess := errorSession(t, false)
	ctx := context.Background()
	for _, ddl := range []string{
		"CREATE PROCEDURE dbo.p408a AS BEGIN SELECT 1/0 AS x; SELECT 5 AS in_proc END",
		"CREATE PROCEDURE dbo.p408b AS BEGIN SELECT 6 AS b1; SELECT a FROM nosuchtab; SELECT 7 AS in_b END",
		"CREATE PROCEDURE dbo.p408c AS BEGIN SELECT 8 AS c1; SELECT CAST('x' AS int) AS z; SELECT 9 AS in_c END",
		"CREATE PROCEDURE dbo.p408d AS BEGIN SET XACT_ABORT ON; SELECT 1/0; SELECT 10 AS in_d END",
		"CREATE PROCEDURE dbo.p408e AS BEGIN SET XACT_ABORT ON; RAISERROR('x', 16, 1); SELECT 11 AS in_e END",
	} {
		if _, _, err := sess.ExecBatch(ctx, ddl); err != nil {
			t.Fatalf("%s: %v", ddl, err)
		}
	}
	const (
		div = "!! 8134 Divide by zero error encountered."
		inv = "!! 208 Invalid object name 'nosuchtab'."
		cnv = "!! 245 Conversion failed when converting the varchar value 'x' to data type int."
	)
	steps := []struct{ abort, sql, want string }{
		{"", "SELECT 1 AS first; EXEC dbo.p408a; SELECT 2 AS second", "1 / " + div + " / 5 / 2"},
		{"", "SELECT 1 AS first; EXEC dbo.p408b; SELECT 2 AS second", "1 / 6 / " + inv + " / 2"},
		{"", "SELECT 1 AS first; EXEC dbo.p408c; SELECT 2 AS second", "1 / 8 / " + cnv},
		{"SET XACT_ABORT ON", "SELECT 1 AS first; EXEC dbo.p408a; SELECT 2 AS second", "1 / " + div},
		{"", "SELECT 1 AS first; EXEC dbo.p408b; SELECT 2 AS second", "1 / 6 / " + inv},
		{"SET XACT_ABORT OFF", "SELECT 1 AS first; EXEC dbo.p408d; SELECT 2 AS second", "1 / " + div},
		{"", "SELECT 3 AS third; SELECT 1/0; SELECT 4 AS fourth", "3 / " + div + " / 4"},
		{"", "SELECT 1 AS first; EXEC dbo.p408e; SELECT 2 AS second", "1 / !! 50000 x / 11 / 2"},
	}
	for _, s := range steps {
		if s.abort != "" {
			if _, _, err := sess.ExecBatch(ctx, s.abort); err != nil {
				t.Fatal(err)
			}
		}
		if got := batchLines(t, sess, s.sql); got != s.want {
			t.Errorf("%s\n got %s\nwant %s", s.sql, got, s.want)
		}
	}
}

// A reset puts SET XACT_ABORT and @@ERROR back, as it does the other options (1563).
func TestAResetClearsXactAbortAndTheLastError(t *testing.T) {
	sess := errorSession(t, true)
	if got := batchLines(t, sess, "SELECT 1/0; SELECT 2 AS b"); got != "!! 8134 Divide by zero error encountered." {
		t.Fatalf("with XACT_ABORT ON: %s", got)
	}
	sess.Reset()
	if got := batchLines(t, sess, "SELECT @@ERROR AS e; SELECT 1/0; SELECT 2 AS b"); got != "0 / !! 8134 Divide by zero error encountered. / 2" {
		t.Errorf("after the reset: %s", got)
	}
}

// @@ERROR is the error of the last statement of the session, the one before the batch that reads it included, and each statement that runs clean leaves it 0; the answers are SQL Server 2022's (1563).
func TestTheLastErrorLastsToTheNextBatchAndIsReadOnce(t *testing.T) {
	sess := errorSession(t, false)
	for _, s := range []struct{ sql, want string }{
		{"SELECT 1/0", "!! 8134 Divide by zero error encountered."},
		{"SELECT @@ERROR AS after_flat", "8134"},
		{"SELECT @@ERROR AS second_read", "0"},
		{"IF 1 = 1 SELECT CAST('x' AS int)", "!! 245 Conversion failed when converting the varchar value 'x' to data type int."},
		{"SELECT @@ERROR AS after_control", "245"},
		{"SELECT 1 AS ok", "1"},
		{"SELECT @@ERROR AS after_ok", "0"},
		{"IF 1 = 1 THROW 50001, 'boom', 1", "!! 50001 boom"},
		{"SELECT @@ERROR AS after_throw", "50001"},
		{"BEGIN TRY SELECT 1/0 END TRY BEGIN CATCH SELECT 2 AS c END CATCH", "2"},
		{"SELECT @@ERROR AS after_catch", "0"},
	} {
		if got := batchLines(t, sess, s.sql); got != s.want {
			t.Errorf("%s\n got %s\nwant %s", s.sql, got, s.want)
		}
	}
}
