// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/procedures"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/views"
	"github.com/RSKGroup/haystak-tds-spi/internal/sqlerr"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// engineRunner adapts the engine to routines.Runner so the views/procedures packages can execute SQL
// without importing the engine. When sess is non-nil (control flow within a live batch), USE / SET ROWCOUNT
// executed inside an IF/WHILE block mutate that session, so the context they set persists to later
// statements and batches — matching SQL Server, where a control-flow `use [db]` changes the connection.
type engineRunner struct {
	b    tds.Backend
	sess *Session
}

func (r engineRunner) Exec(ctx context.Context, sql string) (tds.Rows, error) {
	return r.exec(ctx, sql, false)
}

// ExecPartial is Exec for a query read row by row: the rows before the one that fails come out, and then its error.
func (r engineRunner) ExecPartial(ctx context.Context, sql string) (tds.Rows, error) {
	return r.exec(ctx, sql, true)
}

func (r engineRunner) exec(ctx context.Context, sql string, stream bool) (tds.Rows, error) {
	if r.sess != nil {
		if db, ok := parseUse(sql); ok {
			r.sess.db = db
			resetRowCount(ctx)
			return nil, nil
		}
		if r.sess.setOption(ctx, sql) {
			return nil, nil
		}
		ctx = WithDatabase(ctx, r.sess.db) // run against the live session db, not the batch-entry snapshot
		ctx = context.WithValue(ctx, arithKey{}, r.sess.arithNull())
	}
	rows, _, err := execMode(ctx, r.b, sql, stream)
	return rows, err
}

// Caught is what a TRY block that caught err does to the transaction it ran in.
func (r engineRunner) Caught(ctx context.Context, err error) {
	if st := stateFrom(ctx); st != nil {
		st.tx.doomBy(st.abort.Load(), err)
	}
}

// Message is the place a message takes among the result sets; the statement that read its arguments left @@ERROR 0, and a RAISERROR WITH SETERROR makes it 50000.
func (r engineRunner) Message(ctx context.Context, m routines.Message) tds.Rows {
	if st := stateFrom(ctx); st != nil && m.SetError {
		st.lastErr.Store(50000)
	}
	return infoRows{Info{Number: m.Number, State: m.State, Class: m.Class, Message: m.Text, Command: m.Command}}
}

// ReadDone is what the control package calls once an IF or WHILE condition or a PRINT has read its expression: SQL Server leaves @@ROWCOUNT 0.
func (r engineRunner) ReadDone(ctx context.Context) { resetRowCount(ctx) }

func (r engineRunner) ExecAll(ctx context.Context, sql string) ([]tds.Rows, error) {
	if r.sess != nil {
		if db, ok := parseUse(sql); ok {
			r.sess.db = db
			resetRowCount(ctx)
			return nil, nil
		}
		if r.sess.setOption(ctx, sql) {
			return nil, nil
		}
		ctx = WithDatabase(ctx, r.sess.db)
		if r.sess.fmtOnly {
			ctx = withDescribe(ctx)
		}
	}
	ns := NewSession(r.b, currentDB(ctx))
	if r.sess != nil {
		ns.arithAbort, ns.ansiWarnOff = r.sess.arithAbort, r.sess.ansiWarnOff
	} else {
		inheritArith(ns, ctx)
	}
	res, _, err := ns.ExecBatch(ctx, sql)
	return setsOfResults(res), err
}

// StatementFailed is whether the batch goes on after a statement of a control-flow batch raised err, and the place the error takes among its result sets.
func (r engineRunner) StatementFailed(ctx context.Context, err error) (tds.Rows, bool) {
	if !statementFailed(ctx, err) {
		return nil, false
	}
	return errRows{err}, true
}

// setsOfResults is the result sets a nested batch answered with, for the statement that ran it: the error of a statement the batch went on after keeps its place.
func setsOfResults(res []Result) []tds.Rows {
	var sets []tds.Rows
	for _, x := range res {
		switch {
		case x.Rows != nil:
			sets = append(sets, countedRows{x.Rows, x.NoCount})
		case x.Err != nil:
			sets = append(sets, errRows{x.Err})
		case x.Tx != nil:
			sets = append(sets, txRows{*x.Tx})
		case x.Info != nil:
			sets = append(sets, infoRows{*x.Info})
		case x.Affected >= 0:
			sets = append(sets, affectedRows{x.Affected, x.Command})
		}
	}
	return sets
}

// nestedFailed is what the statement that ran a nested call (the text of an EXEC, a procedure) does with the error that ended the call: a name that is not found, or text that does not parse, ends that call only, so the statement's caller goes on, where SET XACT_ABORT is OFF (text that does not parse goes on either way).
func nestedFailed(ctx context.Context, sets []tds.Rows, err error) ([]tds.Rows, error) {
	if err != nil && sqlerr.Scope(err) {
		if st := stateFrom(ctx); st == nil || !st.abort.Load() || sqlerr.Parse(err) {
			setLastError(ctx, err)
			return append(sets, errRows{err}), nil
		}
	}
	return sets, err
}

func (r engineRunner) RunQuery(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	if r.sess != nil {
		ctx = WithDatabase(ctx, r.sess.db)
	}
	return runParsed(ctx, r.b, q)
}

func (r engineRunner) CurrentDB(ctx context.Context) string { return currentDB(ctx) }

// handleRoutineDDL routes CREATE/ALTER/DROP VIEW|PROCEDURE to the feature packages.
func handleRoutineDDL(ctx context.Context, b tds.Backend, sql string) (bool, error) {
	store, ok := b.(tds.RoutineStore)
	if !ok {
		return false, nil
	}
	db := currentDB(ctx)
	if handled, err := views.HandleDDL(ctx, store, db, sql); handled {
		return true, err
	}
	if text, ok := procedures.BindText(sql); ok { // SQL Server binds the body to the tables that are there when it reads the statement
		if err := bindText(ctx, b, text, 1); err != nil {
			return true, err
		}
	}
	return procedures.HandleDDL(ctx, store, db, sql)
}

// listRoutines returns the stored routines for db, or nil when the backend has no RoutineStore.
func listRoutines(ctx context.Context, b tds.Backend, db string) []*tds.Routine {
	if c := schemaCacheFrom(ctx); c != nil {
		if r, ok := c.getRoutines(db); ok {
			return r
		}
		r := listRoutinesUncached(ctx, b, db)
		c.putRoutines(db, r)
		return r
	}
	return listRoutinesUncached(ctx, b, db)
}

func listRoutinesUncached(ctx context.Context, b tds.Backend, db string) []*tds.Routine {
	store, ok := b.(tds.RoutineStore)
	if !ok {
		return nil
	}
	rts, err := store.ListRoutines(ctx, db)
	if err != nil {
		return nil
	}
	return rts
}

// expandViewIfAny rewrites and runs q if its FROM target is a stored view.
func expandViewIfAny(ctx context.Context, b tds.Backend, q *tds.Query) (tds.Rows, bool, error) {
	store, ok := b.(tds.RoutineStore)
	if !ok {
		return nil, false, nil
	}
	return views.ExpandView(ctx, store, engineRunner{b: b}, q)
}

// expandJoinedViews reads each stored view a join names, as the left table or as a joined one, as the derived table of its body.
func expandJoinedViews(ctx context.Context, b tds.Backend, q *tds.Query) (*tds.Query, error) {
	store, ok := b.(tds.RoutineStore)
	if !ok {
		return q, nil
	}
	c := *q
	changed := false
	view := func(database, schema, table, written string) (*tds.Query, bool, error) {
		if table == "" || isSystemSchema(schema) || isTempName(table) || (q.CTEs != nil && !qualified(schema, written, table) && cteBody(q.CTEs, table) != nil) {
			return nil, false, nil
		}
		db := database
		if db == "" {
			db = currentDB(ctx)
		}
		return views.Body(ctx, store, db, table)
	}
	if q.FromSub == nil && q.FromFunc == nil {
		sub, isView, err := view(q.Database, q.Schema, q.Table, q.Written)
		if err != nil {
			return nil, err
		}
		if isView {
			c.FromSub, c.Table, c.Database, c.Schema, changed = sub, "", "", "", true
			if c.FromAlias == "" {
				c.FromAlias = q.Table
			}
		}
	}
	joins := append([]tds.Join(nil), q.Joins...)
	for i, j := range joins {
		if j.FromSub != nil || j.FromFunc != nil || j.FromValues != nil {
			continue
		}
		sub, isView, err := view(j.Database, j.Schema, j.Table, j.Written)
		if err != nil {
			return nil, err
		}
		if isView {
			if j.Alias == "" {
				j.Alias = j.Table
			}
			j.FromSub, j.Table, j.Database, j.Schema, changed = sub, "", "", "", true
			joins[i] = j
		}
	}
	if !changed {
		return q, nil
	}
	c.Joins = joins
	return &c, nil
}

// execStoredProc runs a stored procedure by name and returns every result set it sends; found is false when it isn't one.
func execStoredProc(ctx context.Context, b tds.Backend, name string, args []procArg) ([]tds.Rows, bool, error) {
	store, ok := b.(tds.RoutineStore)
	if !ok {
		return nil, false, nil
	}
	ra := make([]routines.Arg, len(args))
	for i, a := range args {
		ra[i] = routines.Arg{Name: a.name, Val: a.val}
	}
	restore := keepAbort(ctx)
	sets, found, err := procedures.ExecProc(withScope(ctx), store, engineRunner{b: b}, name, ra)
	sets, err = nestedFailed(ctx, sets, err)
	return sets, found, restore(err)
}

// multiRows is the several result sets one statement sends (a stored procedure's); the cursor it carries is the last set, as a batch's last result is the one Exec answers.
type multiRows struct {
	tds.Rows
	sets []tds.Rows
}

func (m *multiRows) Close() error {
	var first error
	for _, s := range m.sets {
		if err := s.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// joinSets is the one cursor a statement answers with: nil for none, the set itself for one, a multiRows for several.
func joinSets(sets []tds.Rows) tds.Rows {
	switch len(sets) {
	case 0:
		return nil
	case 1:
		return sets[0]
	}
	return &multiRows{Rows: sets[len(sets)-1], sets: sets}
}

// setsOf is the result sets a statement answered with, in order.
func setsOf(rs tds.Rows) []tds.Rows {
	if m, ok := rs.(*multiRows); ok {
		return m.sets
	}
	return []tds.Rows{rs}
}
