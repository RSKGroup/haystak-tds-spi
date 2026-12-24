// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/procedures/control"
	"github.com/RSKGroup/haystak-tds-spi/internal/sqlerr"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// sessState is what a connection keeps between its statements and batches that a nested batch shares: the error of the last statement (@@ERROR) and SET XACT_ABORT. It rides in ctx as the temp store does.
type sessState struct {
	abort    atomic.Bool  // SET XACT_ABORT ON
	lastErr  atomic.Int64 // @@ERROR: the number of the last statement's error, 0 when it ran clean
	noCount  atomic.Bool  // SET NOCOUNT ON: no DONE sends the count of its rows
	implicit atomic.Bool  // SET IMPLICIT_TRANSACTIONS ON: a write opens a transaction the client must end
	tx       txState      // the transaction of the connection
}

type sessStateKey struct{}

func stateFrom(ctx context.Context) *sessState {
	st, _ := ctx.Value(sessStateKey{}).(*sessState)
	return st
}

// errorNumber is the number SQL Server gives err, 50000 for a message the client raised without one and 0 for one with no number.
func errorNumber(err error) int64 {
	var numbered interface{ SQLNumber() int }
	if errors.As(err, &numbered) {
		return int64(numbered.SQLNumber())
	}
	return 0
}

// setLastError is what a statement leaves in @@ERROR: its error number, or 0.
func setLastError(ctx context.Context, err error) {
	if st := stateFrom(ctx); st != nil {
		st.lastErr.Store(errorNumber(err))
	}
}

// lastErrorReader reads @@ERROR for the session the context belongs to; nil where there is none.
func lastErrorReader(ctx context.Context) func() int64 {
	if st := stateFrom(ctx); st != nil {
		return st.lastErr.Load
	}
	return nil
}

// countedRows is a set of rows that a nested call (a procedure, the text of an EXEC, a statement of a control-flow batch) answers with whether its DONE carries the count: the call's own SET NOCOUNT decides.
type countedRows struct {
	tds.Rows
	noCount bool
}

// affectedRows is the place of the count of a statement that wrote, among the result sets of a nested call (the text of an EXEC, a procedure, a statement of a control-flow batch); it has no columns and no rows.
type affectedRows struct {
	n   int64
	cmd uint16
}

func (affectedRows) Columns() []catalog.Column { return nil }
func (affectedRows) Next() bool                { return false }
func (affectedRows) Values() ([]any, error)    { return nil, nil }
func (affectedRows) Err() error                { return nil }
func (affectedRows) Close() error              { return nil }

// noCountOn is whether SET NOCOUNT ON is in force for the session of ctx.
func noCountOn(ctx context.Context) bool {
	st := stateFrom(ctx)
	return st != nil && st.noCount.Load()
}

// errRows is the place of a statement's error among the result sets of a batch, which the statements after it follow.
type errRows struct{ err error }

func (errRows) Columns() []catalog.Column { return nil }
func (errRows) Next() bool                { return false }
func (errRows) Values() ([]any, error)    { return nil, nil }
func (e errRows) Err() error              { return e.err }
func (errRows) Close() error              { return nil }

// keepAbort is what a nested call (a procedure, the text of an EXEC) runs under: a SET XACT_ABORT or SET NOCOUNT it makes lasts to its end, and the caller's setting is back after it; the function it returns takes the error that ended the call, which stays an end of the batch when the setting that made it so is the call's own, and it answers Msg 266 for a call that returns with another count of transactions than it began with.
func keepAbort(ctx context.Context) func(error) error {
	st := stateFrom(ctx)
	if st == nil {
		return func(err error) error { return err }
	}
	was, wasCounting := st.abort.Load(), st.noCount.Load()
	before, _ := st.tx.state()
	return func(err error) error {
		if err != nil && !was && st.abort.Load() && sqlerr.FateOf(err) == sqlerr.Statement {
			err = &batchEnd{err}
		}
		st.abort.Store(was)
		st.noCount.Store(wasCounting)
		if after, _ := st.tx.state(); err == nil && after != before {
			err = txError(266, "Transaction count after EXECUTE indicates a mismatching number of BEGIN and COMMIT statements. Previous count = %d, current count = %d.", before, after)
		}
		return err
	}
}

// batchEnd is an error that ends the batch where it would end its statement.
type batchEnd struct{ error }

func (e *batchEnd) Unwrap() error        { return e.error }
func (e *batchEnd) SQLFate() sqlerr.Fate { return sqlerr.Batch }

// statementFailed is whether the batch goes on after err: SQL Server ends only the statement for the errors it names so, unless the error is raised in a TRY block (which catches it) or SET XACT_ABORT is ON; the error is the client's to read either way.
func statementFailed(ctx context.Context, err error) bool {
	setLastError(ctx, err)
	if control.InTry(ctx) || sqlerr.FateOf(err) != sqlerr.Statement {
		return false
	}
	if st := stateFrom(ctx); st != nil && st.abort.Load() && !sqlerr.Immune(err) {
		return false
	}
	return true
}

var _ tds.Rows = errRows{}
