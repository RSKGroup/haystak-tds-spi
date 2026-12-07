// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/procedures"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/views"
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
	if r.sess != nil {
		if db, ok := parseUse(sql); ok {
			r.sess.db = db
			return nil, nil
		}
		if n, ok := parseRowcount(sql); ok {
			r.sess.rowCount = n
			return nil, nil
		}
		if on, ok := parseFmtOnly(sql); ok {
			r.sess.fmtOnly = on
			return nil, nil
		}
		if r.sess.setArith(sql) {
			return nil, nil
		}
		ctx = WithDatabase(ctx, r.sess.db) // run against the live session db, not the batch-entry snapshot
		ctx = context.WithValue(ctx, arithKey{}, r.sess.arithNull())
	}
	rows, _, err := Exec(ctx, r.b, sql)
	resetRowCount(ctx)
	return rows, err
}

func (r engineRunner) ExecAll(ctx context.Context, sql string) ([]tds.Rows, error) {
	if r.sess != nil {
		if db, ok := parseUse(sql); ok {
			r.sess.db = db
			return nil, nil
		}
		if n, ok := parseRowcount(sql); ok {
			r.sess.rowCount = n
			return nil, nil
		}
		if on, ok := parseFmtOnly(sql); ok {
			r.sess.fmtOnly = on
			return nil, nil
		}
		if r.sess.setArith(sql) {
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
	}
	res, _, err := ns.ExecBatch(ctx, sql)
	if err != nil {
		return nil, err
	}
	var sets []tds.Rows
	for _, x := range res {
		if x.Rows != nil {
			sets = append(sets, x.Rows)
		}
	}
	return sets, nil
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
		if table == "" || isSystemSchema(schema) || isTempName(table) || (q.CTEs != nil && !qualified(schema, written, table) && q.CTEs[table] != nil) {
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
	return procedures.ExecProc(ctx, store, engineRunner{b: b}, name, ra)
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
