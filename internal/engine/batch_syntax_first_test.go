// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
)

func TestASyntaxErrorLateInABatchRunsNothingOfTheStatementsBeforeIt(t *testing.T) {
	cases := []struct {
		name, sql, msg string
	}{
		{"misspelt keyword last", "INSERT INTO users (id, name) VALUES (5, 'a'); SELEC 1", "Incorrect syntax near 'SELEC'."},
		{"missing comma in a later insert", "DELETE FROM users WHERE id = 1; INSERT INTO users (id, name) VALUES (7, 'b'); INSERT INTO users (id name) VALUES (8, 'c')", "Incorrect syntax near 'name'."},
		{"bad update after a delete", "DELETE FROM users WHERE id = 1; UPDATE users SET WHERE id = 2", "Incorrect syntax near"},
		{"bad select after an update", "UPDATE users SET name = 'x' WHERE id = 1; SELECT FROM users", "Incorrect syntax near"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			k := &keyedBackend{Backend: inmem.New()}
			res, err := runKeyed(t, k, c.sql)
			if err == nil || !strings.Contains(err.Error(), c.msg) {
				t.Fatalf("error %v, want %q", err, c.msg)
			}
			if len(res) != 0 {
				t.Errorf("%d results came before the error, want none", len(res))
			}
			if k.inserts != 0 || k.deleted != nil || k.updated != nil || len(k.seenDB) != 0 {
				t.Errorf("the backend was reached before the error: inserts %d, deleted %v, updated %v, calls %v", k.inserts, k.deleted, k.updated, k.seenDB)
			}
		})
	}
}

func TestABatchThatParsesCleanStillRunsOneStatementAtATime(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	res, err := runKeyed(t, k, "INSERT INTO users (id, name) VALUES (5, 'a'); SELECT @@ROWCOUNT; DELETE FROM users WHERE id = 1")
	if err != nil {
		t.Fatal(err)
	}
	if k.inserts != 1 || fmt.Sprint(k.deleted) != "[1]" || len(res) != 3 {
		t.Errorf("inserts %d, deleted %v, %d results, want 1, [1], 3", k.inserts, k.deleted, len(res))
	}
}

func TestAnErrorThatIsNotASyntaxErrorStillLetsTheStatementsBeforeItRun(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	res, err := runKeyed(t, k, "INSERT INTO users (id, name) VALUES (5, 'a'); SELECT 1/0")
	if err == nil && (len(res) == 0 || res[len(res)-1].Err == nil) {
		t.Fatalf("no error came back: %+v", res)
	}
	if k.inserts != 1 {
		t.Errorf("inserts %d, want 1: a divide by zero is found when the statement runs", k.inserts)
	}
}

func TestAFormTheToolkitDoesNotTakeIsFoundWhenItRunsAndTheStatementsBeforeItRan(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	_, err := runKeyed(t, k, "INSERT INTO users (id, name) VALUES (5, 'a'); UPDATE users SET name = 'x' FROM users")
	if err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("err = %v, want the refusal of the form", err)
	}
	if k.inserts != 1 {
		t.Errorf("inserts %d, want 1: only a syntax error stops a batch before its first statement", k.inserts)
	}
}

func TestAProcedureNameBeginsTheBatchAndIsASyntaxErrorAnywhereElse(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	if _, err := runKeyed(t, k, "sp_who; INSERT INTO users (id, name) VALUES (5, 'a')"); err != nil || k.inserts != 1 {
		t.Fatalf("a procedure called by its name at the head of the batch: err %v, inserts %d", err, k.inserts)
	}
	k = &keyedBackend{Backend: inmem.New()}
	_, err := runKeyed(t, k, "INSERT INTO users (id, name) VALUES (5, 'a'); sp_who")
	if err == nil || !strings.Contains(err.Error(), "Incorrect syntax near 'sp_who'.") || k.inserts != 0 {
		t.Errorf("err = %v, inserts %d, want Msg 102 and nothing written", err, k.inserts)
	}
}

func TestTheStatementsThatBeginWithAWordOfTheirOwnAreNotReadAsQueries(t *testing.T) {
	k := &keyedBackend{Backend: inmem.New()}
	res, err := runKeyed(t, k, "DELETE FROM users WHERE id = 1; PRINT 'a'; SET NOCOUNT OFF; RAISERROR('x', 10, 1); SET ROWCOUNT 0; BEGIN TRAN; COMMIT")
	if err != nil {
		t.Fatalf("err = %v, results %d", err, len(res))
	}
	if fmt.Sprint(k.deleted) != "[1]" {
		t.Errorf("deleted %v, want [1]", k.deleted)
	}
}
