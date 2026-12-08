// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// BEGIN TRAN opens a transaction, not a block, and COMMIT, ROLLBACK and SAVE TRAN are statements of their own: the condition of an IF ends at ROLLBACK (1582).
func TestATransactionStatementIsNotABlockAndEndsACondition(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []Stmt
	}{
		{"BEGIN TRAN", []Stmt{&Raw{SQL: "BEGIN TRAN"}}},
		{"BEGIN TRANSACTION t1", []Stmt{&Raw{SQL: "BEGIN TRANSACTION t1"}}},
		{"BEGIN DISTRIBUTED TRAN", []Stmt{&Raw{SQL: "BEGIN DISTRIBUTED TRAN"}}},
		{"BEGIN TRAN t1 WITH MARK 'x'; SELECT 1", []Stmt{&Raw{SQL: "BEGIN TRAN t1 WITH MARK 'x'"}, &Raw{SQL: "SELECT 1"}}},
		{"IF @@TRANCOUNT > 0 ROLLBACK TRAN", []Stmt{&If{Cond: "@@TRANCOUNT > 0", Then: &Raw{SQL: "ROLLBACK TRAN"}}}},
		{"IF @@TRANCOUNT > 0 COMMIT", []Stmt{&If{Cond: "@@TRANCOUNT > 0", Then: &Raw{SQL: "COMMIT"}}}},
		{"IF 1 = 1 BEGIN TRAN; SELECT 2", []Stmt{&If{Cond: "1 = 1", Then: &Raw{SQL: "BEGIN TRAN"}}, &Raw{SQL: "SELECT 2"}}},
		{"INSERT t VALUES (1) COMMIT", []Stmt{&Raw{SQL: "INSERT t VALUES ( 1 )"}, &Raw{SQL: "COMMIT"}}},
		{"INSERT t VALUES (1) SAVE TRAN s1", []Stmt{&Raw{SQL: "INSERT t VALUES ( 1 )"}, &Raw{SQL: "SAVE TRAN s1"}}},
		{"INSERT t VALUES (1) ROLLBACK", []Stmt{&Raw{SQL: "INSERT t VALUES ( 1 )"}, &Raw{SQL: "ROLLBACK"}}},
		{"COMMIT WITH (DELAYED_DURABILITY = ON) SELECT 1", []Stmt{&Raw{SQL: "COMMIT WITH ( DELAYED_DURABILITY = ON )"}, &Raw{SQL: "SELECT 1"}}},
		{"SAVE TRAN s1; ROLLBACK TRAN s1", []Stmt{&Raw{SQL: "SAVE TRAN s1"}, &Raw{SQL: "ROLLBACK TRAN s1"}}},
		{"BEGIN BEGIN TRAN; COMMIT END", []Stmt{&Block{Stmts: []Stmt{&Raw{SQL: "BEGIN TRAN"}, &Raw{SQL: "COMMIT"}}}}},
	} {
		blk, err := parse(c.in)
		if err != nil {
			t.Errorf("parse(%q): %v", c.in, err)
			continue
		}
		if !reflect.DeepEqual(blk.Stmts, c.want) {
			t.Errorf("parse(%q)\n got %#v\nwant %#v", c.in, blk.Stmts, c.want)
		}
	}
}

func TestATransactionIsControlFlowOnlyWhereTheBatchIs(t *testing.T) {
	for in, want := range map[string]bool{
		"BEGIN TRAN":                    false,
		"BEGIN DISTRIBUTED TRANSACTION": false,
		"BEGIN TRAN; SELECT 1; COMMIT":  false,
		"COMMIT":                        false,
		"BEGIN TRY BEGIN TRAN; COMMIT END TRY BEGIN CATCH SELECT 1 END CATCH": true,
		"IF @@TRANCOUNT > 0 ROLLBACK":                                         true,
		"DECLARE @n int; SET @n = @@TRANCOUNT":                                true,
		"DECLARE @n int = @@TRANCOUNT":                                        true,
		"DECLARE @n smallint; SELECT @n = XACT_STATE()":                       true,
		"DECLARE @n int; SET @n = XACT_STATE()":                               true,
	} {
		if got := HasControlFlow(in); got != want {
			t.Errorf("HasControlFlow(%q) = %v, want %v", in, got, want)
		}
	}
}

// caughtRunner records the errors a TRY block caught and fails the statement "SELECT boom".
type caughtRecorder struct {
	recordingRunner
	caught []error
}

func (c *caughtRecorder) ExecAll(_ context.Context, sql string) ([]tds.Rows, error) {
	if sql == "SELECT boom" {
		return nil, errors.New("boom")
	}
	return nil, nil
}

func (c *caughtRecorder) Caught(_ context.Context, err error) { c.caught = append(c.caught, err) }

// A TRY block that catches an error tells the runner, whose transaction the error may leave uncommittable.
func TestATryBlockTellsTheRunnerWhatItCaught(t *testing.T) {
	r := &caughtRecorder{}
	if _, err := RunAll(context.Background(), "BEGIN TRY SELECT boom END TRY BEGIN CATCH SELECT 1 END CATCH; SELECT 2", r); err != nil {
		t.Fatal(err)
	}
	if len(r.caught) != 1 || r.caught[0].Error() != "boom" {
		t.Errorf("caught = %v, want [boom]", r.caught)
	}
	r = &caughtRecorder{}
	if _, err := RunAll(context.Background(), "BEGIN TRY SELECT 1 END TRY BEGIN CATCH SELECT 2 END CATCH", r); err != nil {
		t.Fatal(err)
	}
	if len(r.caught) != 0 {
		t.Errorf("caught = %v, want none", r.caught)
	}
}
