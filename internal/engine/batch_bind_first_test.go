// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func numberOf(err error) int {
	var num interface{ SQLNumber() int }
	if errors.As(err, &num) {
		return num.SQLNumber()
	}
	return 0
}

func wasReached(k *keyedBackend) bool {
	return k.inserts != 0 || k.deleted != nil || k.updated != nil
}

func TestABindErrorLateInABatchThatWritesRunsNothingOfTheStatementsBeforeIt(t *testing.T) {
	cases := []struct {
		name, sql, msg string
	}{
		{"a column of an UPDATE's SET", "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE users SET nosuchcol = 'x' WHERE id = 1", "Invalid column name 'nosuchcol'."},
		{"a column of an UPDATE's WHERE", "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE users SET name = 'x' WHERE nosuchcol = 1", "Invalid column name 'nosuchcol'."},
		{"a column of a DELETE's WHERE", "INSERT INTO users (id, name) VALUES (5, 'a'); DELETE FROM users WHERE nosuchcol = 1", "Invalid column name 'nosuchcol'."},
		{"a column of an INSERT's list", "DELETE FROM users WHERE id = 1; INSERT INTO users (id, nosuchcol) VALUES (6, 'b')", "Invalid column name 'nosuchcol'."},
		{"a column of a SELECT", "INSERT INTO users (id, name) VALUES (5, 'a'); SELECT nosuchcol FROM users", "Invalid column name 'nosuchcol'."},
		{"a column of a SELECT's WHERE", "INSERT INTO users (id, name) VALUES (5, 'a'); SELECT id FROM users WHERE nosuchcol = 1", "Invalid column name 'nosuchcol'."},
		{"a qualifier no table of the SELECT has", "INSERT INTO users (id, name) VALUES (5, 'a'); SELECT z.id FROM users", "The multi-part identifier \"z.id\" could not be bound."},
		{"another case of the table's name", "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE USERS SET nosuchcol = 'x' WHERE id = 1", "Invalid column name 'nosuchcol'."},
		{"a schema-qualified table", "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE dbo.users SET nosuchcol = 'x' WHERE id = 1", "Invalid column name 'nosuchcol'."},
		{"a string with a hash and an at sign before it", "INSERT INTO users (id, name) VALUES (5, 'a#b@c'); UPDATE users SET nosuchcol = 'x' WHERE id = 1", "Invalid column name 'nosuchcol'."},
		{"a string with a hash and an at sign in the statement that is wrong", "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE users SET nosuchcol = 'a#b@c' WHERE id = 1", "Invalid column name 'nosuchcol'."},
		{"a WHERE with an OR", "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE users SET name = 'x' WHERE id = 1 OR nosuchcol = 2", "Invalid column name 'nosuchcol'."},
		{"a SELECT INTO", "INSERT INTO users (id, name) VALUES (5, 'a'); SELECT nosuchcol INTO copied FROM users", "Invalid column name 'nosuchcol'."},
		{"a transaction around them", "BEGIN TRAN; INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE users SET nosuchcol = 'x' WHERE id = 1; COMMIT", "Invalid column name 'nosuchcol'."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			k := &keyedBackend{Backend: inmem.New()}
			res, err := runKeyed(t, k, c.sql)
			if err == nil || !strings.Contains(err.Error(), c.msg) {
				t.Fatalf("error %v, want %q", err, c.msg)
			}
			if n := numberOf(err); n != 207 && n != 4104 {
				t.Errorf("message number %d, want 207 or 4104", n)
			}
			if len(res) != 0 {
				t.Errorf("%d results came before the error, want none", len(res))
			}
			if wasReached(k) {
				t.Errorf("a write ran before the error: inserts %d, deleted %v, updated %v", k.inserts, k.deleted, k.updated)
			}
		})
	}
}

func TestTheFirstBindErrorInTheTextOfABatchIsTheOneAnswered(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	_, err := runKeyed(t, k, "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE users SET name = 'x' WHERE firstbad = 1; DELETE FROM users WHERE secondbad = 1")
	if err == nil || !strings.Contains(err.Error(), "'firstbad'") || wasReached(k) {
		t.Errorf("err = %v, reached = %v, want the first bad column and nothing written", err, wasReached(k))
	}
	k = &keyedBackend{Backend: inmem.New()}
	_, err = runKeyed(t, k, "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE users SET setbad = 'x' WHERE wherebad = 1")
	if err == nil || !strings.Contains(err.Error(), "'wherebad'") || wasReached(k) {
		t.Errorf("err = %v, want the column of the WHERE first, as SQL Server names it", err)
	}
}

func TestATableThatIsNotThereIsFoundWhenItsStatementIsReachedAndTheStatementsBeforeItRan(t *testing.T) {
	cases := []struct{ name, sql string }{
		{"a DELETE", "INSERT INTO users (id, name) VALUES (5, 'a'); DELETE FROM nosuchtable WHERE id = 1"},
		{"an UPDATE", "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE nosuchtable SET name = 'x' WHERE id = 1"},
		{"a SELECT", "INSERT INTO users (id, name) VALUES (5, 'a'); SELECT * FROM nosuchtable"},
		{"a SELECT of a table beside one that has the column", "INSERT INTO users (id, name) VALUES (5, 'a'); SELECT users.nosuchcol FROM users JOIN nosuchtable n ON n.id = users.id"},
		{"a schema that is not there", "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE nos.users SET name = 'x' WHERE id = 1"},
		{"a schema that is not there, with a column the table has not", "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE nos.users SET nosuchcol = 'x' WHERE id = 1"},
		{"a sub-select of a table that is not there", "INSERT INTO users (id, name) VALUES (5, 'a'); DELETE FROM users WHERE id IN (SELECT id FROM nosuchtable)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			k := &keyedBackend{Backend: inmem.New()}
			_, err := runKeyed(t, k, c.sql)
			if err == nil || numberOf(err) != 208 {
				t.Fatalf("err = %v (number %d), want Msg 208", err, numberOf(err))
			}
			if k.inserts != 1 {
				t.Errorf("inserts %d, want 1: SQL Server finds a table that is not there when it reaches the statement", k.inserts)
			}
		})
	}
}

func TestABindErrorBeatsATableThatIsNotThereEarlierInTheBatch(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	_, err := runKeyed(t, k, "INSERT INTO users (id, name) VALUES (5, 'a'); DELETE FROM nosuchtable WHERE id = 1; UPDATE users SET nosuchcol = 'x' WHERE id = 1")
	if err == nil || numberOf(err) != 207 || wasReached(k) {
		t.Errorf("err = %v, reached = %v, want Msg 207 and nothing written", err, wasReached(k))
	}
}

func TestATableTheBatchMakesIsBoundWhenItsStatementIsReached(t *testing.T) {
	b := inmem.New()
	k := &keyedBackend{Backend: b}
	if _, err := runKeyed(t, k, "CREATE TABLE late (id INT, a INT); INSERT INTO late (id, a) VALUES (1, 2); UPDATE late SET a = 3 WHERE id = 1; DELETE FROM late WHERE id = 1; SELECT a FROM late"); err != nil {
		t.Fatalf("a table made in the batch and written to in it: %v", err)
	}
	if k.inserts != 1 {
		t.Errorf("inserts %d, want the INSERT into the table the batch made run", k.inserts)
	}
	k = &keyedBackend{Backend: inmem.New()}
	_, err := runKeyed(t, k, "CREATE TABLE late2 (id INT, a INT); INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE late2 SET a = 1 WHERE nosuchcol = 1")
	if err == nil || numberOf(err) != 207 {
		t.Fatalf("err = %v, want Msg 207 when its statement is reached", err)
	}
	if k.inserts != 1 {
		t.Errorf("inserts %d, want 1: a table the batch makes is not there when SQL Server reads it", k.inserts)
	}
}

func TestABatchWithNoBindErrorRunsAsBefore(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	res, err := runKeyed(t, k, "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE USERS SET NAME = 'x' WHERE ID = 1; SELECT name FROM users WHERE id = 5; DELETE FROM dbo.users WHERE id = 1 AND name IN (SELECT name FROM users)")
	if err != nil {
		t.Fatal(err)
	}
	if k.inserts != 1 || fmt.Sprint(k.updated) != "[1]" || len(res) != 4 {
		t.Errorf("inserts %d, updated %v, %d results, want 1, [1], 4", k.inserts, k.updated, len(res))
	}
}

func TestABatchThatOnlyReadsKeepsItsAnswerAndAStatementAloneIsLeftToItsBackend(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	res, err := runKeyed(t, k, "SELECT 1 AS one; SELECT nosuchcol FROM users")
	if err == nil || numberOf(err) != 207 || len(res) != 0 {
		t.Errorf("a batch that only reads: err %v, %d results", err, len(res))
	}
	k = &keyedBackend{Backend: inmem.New()}
	if _, err := runKeyed(t, k, "UPDATE users SET nosuchcol = 'x' WHERE id = 1"); err != nil || fmt.Sprint(k.updated) != "[1]" {
		t.Errorf("a lone statement reaches its backend as before: err %v, updated %v", err, k.updated)
	}
}

type probeCount struct {
	*keyedBackend
	zero, other int
}

func (p *probeCount) Scan(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	if q.LimitTop && q.Limit == 0 {
		p.zero++
	} else {
		p.other++
	}
	return p.keyedBackend.Backend.Scan(ctx, q)
}

func TestTheBindingOfABatchReadsNoRecordAndAsksTheTableOncePerTable(t *testing.T) {
	p := &probeCount{keyedBackend: &keyedBackend{Backend: inmem.New()}}
	sql := ""
	for i := 10; i < 40; i++ {
		sql += fmt.Sprintf("INSERT INTO users (id, name) VALUES (%d, 'a'); ", i)
	}
	if _, _, err := engine.NewSession(p, "").ExecBatch(context.Background(), sql+"SELECT 1"); err != nil {
		t.Fatal(err)
	}
	if p.other != 0 || p.zero > 2 {
		t.Errorf("the backend was scanned %d times for records and %d times for columns: 30 inserts of one table must ask for its columns once", p.other, p.zero)
	}
}

func TestTheTextOfAnEXECIsReadAsABatchOfItsOwnBeforeItsFirstStatementRuns(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	_, err := runKeyed(t, k, "EXEC('INSERT INTO users (id, name) VALUES (5, ''a''); UPDATE users SET name = ''x'' WHERE nosuchcol = 1')")
	if err == nil || numberOf(err) != 207 || wasReached(k) {
		t.Errorf("err = %v, reached = %v, want Msg 207 and nothing written", err, wasReached(k))
	}
}

func TestAWriteThatSQLServerDoesNotRunUnderFMTONLYIsNotBound(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	sess := engine.NewSession(k, "")
	if _, _, err := sess.ExecBatch(context.Background(), "SET FMTONLY ON"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := sess.ExecBatch(context.Background(), "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE users SET name = 'x' WHERE nosuchcol = 1"); err != nil || wasReached(k) {
		t.Errorf("err = %v, reached = %v, want no error and no write", err, wasReached(k))
	}
}

func TestAStatementAfterAUSEIsLeftForWhenItIsReached(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	_, err := runKeyed(t, k, "INSERT INTO users (id, name) VALUES (5, 'a'); USE master; UPDATE users SET name = 'x' WHERE nosuchcol = 1")
	if err == nil || k.inserts != 1 {
		t.Errorf("err = %v, inserts %d, want the INSERT run before a statement bound in another database", err, k.inserts)
	}
}
