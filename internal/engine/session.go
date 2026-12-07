// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/procedures/control"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

type ctxKey int

const dbKey ctxKey = 0

// WithDatabase attaches the session's current database to ctx for default-qualification.
func WithDatabase(ctx context.Context, db string) context.Context {
	return context.WithValue(ctx, dbKey, db)
}

func currentDB(ctx context.Context) string {
	db, _ := ctx.Value(dbKey).(string)
	return db
}

// principalOf is the authenticated identity in ctx (zero value when unauthenticated) for sys.*_principals.
func principalOf(ctx context.Context) tds.Principal {
	p, _ := tds.PrincipalFromContext(ctx)
	return p
}

// sessionOf returns the live-session snapshot from ctx, or nil for the runtime DMVs' empty shape.
func sessionOf(ctx context.Context) []tds.SessionInfo {
	s, _ := tds.SessionsFromContext(ctx)
	return s
}

// Session carries per-connection state (current database, SET ROWCOUNT) across a batch sequence.
type Session struct {
	b           tds.Backend
	db          string
	rowCount    int  // SET ROWCOUNT n; 0 = unlimited
	stream      bool // the session answers the client: a statement that fails on a row answers the rows before it and then the error
	fmtOnly     bool // SET FMTONLY ON: a statement answers its columns and no row, and one that writes does not run
	arithAbort  bool // SET ARITHABORT ON; a session starts with it OFF
	ansiWarnOff bool // SET ANSI_WARNINGS OFF; a session starts with it ON
	noCount     bool // SET NOCOUNT ON: a statement that writes sends no count of its rows
	rows        rowCounter
	home        string     // the database the session was made with, which a reset returns it to
	temp        *tempStore // the #temp tables of the connection, made with the first batch
	mu          sync.Mutex // one batch at a time runs on a session
}

// NewSession makes a session whose current database defaults to db (or "master" if empty).
func NewSession(b tds.Backend, db string) *Session {
	if db == "" {
		db = "master"
	}
	return &Session{b: b, db: db, home: db}
}

// StreamRows makes the session answer a statement that fails on a row with the rows before it and then the error, as SQL Server sends them; a caller that reads the rows without asking for their error must not set it.
func (s *Session) StreamRows() { s.stream = true }

// Database is the session's current database.
func (s *Session) Database() string { return s.db }

// Close ends the session: the #temp tables of the connection go with it.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.temp = nil
}

// Reset returns the session to what its login made it, as the reset-connection bit does for a pooled connection: the database the session started in, no SET ROWCOUNT, the options at their defaults, @@ROWCOUNT 0 and no #temp tables.
func (s *Session) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db, s.rowCount = s.home, 0
	s.fmtOnly, s.arithAbort, s.ansiWarnOff, s.noCount = false, false, false, false
	s.rows.n.Store(0)
	s.temp = nil
}

// batchContext puts the connection's #temp tables in ctx for the batch that is about to run, and clears the table variables the last batch left; a batch nested in another finds its caller's already there.
func (s *Session) batchContext(ctx context.Context) (context.Context, bool) {
	if tempStoreFrom(ctx) != nil {
		return ctx, false
	}
	s.mu.Lock()
	if s.temp == nil {
		s.temp = newTempStore(nil)
	}
	s.temp.forgetVariables()
	return context.WithValue(ctx, tempStoreKey{}, s.temp), true
}

type Result struct {
	Rows     tds.Rows
	Affected int64
}

func (s *Session) Exec(ctx context.Context, sql string) (tds.Rows, int64, string, error) {
	res, envDB, err := s.ExecBatch(ctx, sql)
	if err != nil || len(res) == 0 {
		return nil, -1, envDB, err
	}
	last := res[len(res)-1]
	return last.Rows, last.Affected, envDB, nil
}

func (s *Session) ExecBatch(ctx context.Context, sql string) ([]Result, string, error) {
	ctx, top := s.batchContext(ctx)
	if top {
		defer s.mu.Unlock()
	}
	ctx = routines.WithBatch(withRowCounter(ctx, &s.rows), sql)
	if !batch.RoutineHead(sql) && control.HasControlFlow(sql) { // a procedure's text runs when it is called, not here
		dbBefore := s.db
		rows, err := control.RunAll(WithDatabase(ctx, s.db), sql, engineRunner{b: s.b, sess: s})
		if err != nil {
			return nil, "", err
		}
		res := make([]Result, len(rows))
		for i, r := range rows {
			if s.fmtOnly && r != nil {
				r = &limitRows{Rows: r}
			}
			res[i] = Result{Rows: r, Affected: -1}
		}
		envDB := "" // a control-flow batch that ran USE [db] must still report the context change
		if s.db != dbBefore {
			envDB = s.db
		}
		return res, envDB, nil
	}
	sql, err := batch.Resolve(sql) // bind + substitute DECLARE/SET @var batch variables
	if err != nil {
		return nil, "", err
	}
	var res []Result
	envDB := ""
	for _, stmt := range batch.Split(sql) { // a ';' inside a comment, string or [name] does not split
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if db, ok := parseUse(stmt); ok {
			s.db, envDB = db, db
			resetRowCount(ctx)
			continue
		}
		if s.setOption(ctx, stmt) {
			continue
		}
		sctx := context.WithValue(WithDatabase(ctx, s.db), streamKey{}, s.stream)
		sctx = context.WithValue(sctx, arithKey{}, s.arithNull())
		sctx = context.WithValue(sctx, ansiWarnKey{}, s.ansiWarnOff)
		if s.fmtOnly {
			sctx = withDescribe(sctx)
		}
		rs, aff, err := queryOne(sctx, s.b, stmt)
		if err != nil {
			return nil, envDB, err
		}
		countRows(sctx, aff, rs)
		if rs != nil {
			failed := false
			for _, set := range setsOf(rs) {
				if s.rowCount > 0 {
					set = exec.CapStreamed(set, s.rowCount)
				}
				failed = failed || exec.Pending(set) != nil
				if s.rowCount > 0 {
					set = &limitRows{Rows: set, n: s.rowCount}
				}
				if s.fmtOnly {
					set = &limitRows{Rows: set}
				}
				res = append(res, Result{Rows: set, Affected: -1})
			}
			if failed {
				break
			}
		} else if aff >= 0 && !s.noCount {
			res = append(res, Result{Affected: aff})
		}
	}
	return res, envDB, nil
}

// setOption applies a session setting that is not a variable (`SET ROWCOUNT n`, `SET FMTONLY`, `SET ARITHABORT`, `SET ANSI_WARNINGS`, `SET NOCOUNT`) and reports whether the statement was one; SQL Server leaves @@ROWCOUNT 0 after each, and after USE.
func (s *Session) setOption(ctx context.Context, sql string) bool {
	if n, ok := parseRowcount(sql); ok {
		s.rowCount = n
	} else if on, ok := parseFmtOnly(sql); ok {
		s.fmtOnly = on
	} else if !s.setArith(sql) {
		return false
	}
	resetRowCount(ctx)
	return true
}

type arithKey struct{}

// arithNull is whether a divide by zero or an overflow is NULL in this session, as SQL Server answers it with ARITHABORT and ANSI_WARNINGS both OFF.
func (s *Session) arithNull() bool { return !s.arithAbort && s.ansiWarnOff }

// setArith applies a `SET ARITHABORT`, `SET ANSI_WARNINGS` or `SET NOCOUNT` ON or OFF statement (alone or in a list: `SET ARITHABORT, ANSI_WARNINGS OFF`) and reports whether it was one.
func (s *Session) setArith(sql string) bool {
	f := strings.Fields(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	if len(f) < 3 || !strings.EqualFold(f[0], "SET") {
		return false
	}
	on := strings.EqualFold(f[len(f)-1], "ON")
	if !on && !strings.EqualFold(f[len(f)-1], "OFF") {
		return false
	}
	found := false
	for _, name := range strings.Split(strings.Join(f[1:len(f)-1], ""), ",") {
		switch strings.ToUpper(name) {
		case "ARITHABORT":
			s.arithAbort, found = on, true
		case "ANSI_WARNINGS":
			s.ansiWarnOff, found = !on, true
		case "NOCOUNT":
			s.noCount, found = on, true
		}
	}
	return found
}

// parseRowcount returns n from a `SET ROWCOUNT n` statement.
func parseRowcount(sql string) (int, bool) {
	f := strings.Fields(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	if len(f) == 3 && strings.EqualFold(f[0], "SET") && strings.EqualFold(f[1], "ROWCOUNT") {
		if n, err := strconv.Atoi(f[2]); err == nil && n >= 0 {
			return n, true
		}
	}
	return 0, false
}

// limitRows caps a result at n rows for SET ROWCOUNT.
type limitRows struct {
	tds.Rows
	n, seen int
}

func (l *limitRows) Next() bool {
	if l.seen >= l.n {
		return false
	}
	if l.Rows.Next() {
		l.seen++
		return true
	}
	return false
}

// parseUse returns the target database of a `USE [db]` statement.
func parseUse(sql string) (string, bool) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	if !strings.HasPrefix(strings.ToUpper(s), "USE ") {
		return "", false
	}
	return strings.Trim(strings.TrimSpace(s[4:]), "[]\"`"), true
}

// applyDefaultDB qualifies every unqualified real-table reference (incl. subqueries) with the session db.
func applyDefaultDB(q *tds.Query, db string) {
	if db == "" || q == nil {
		return
	}
	for a := q; a != nil; a = a.Union {
		// A CTE body is its own query; without this a WITH over a real table had no database to read.
		for _, cte := range a.CTEs {
			applyDefaultDB(cte, db)
		}
		if a.Table != "" && a.Database == "" && !isSystemSchema(a.Schema) {
			a.Database = db
		}
		applyDefaultDB(a.FromSub, db)
		for i := range a.Joins {
			j := &a.Joins[i]
			if j.Table != "" && j.Database == "" && !isSystemSchema(j.Schema) {
				j.Database = db
			}
			applyDefaultDB(j.FromSub, db)
		}
		defaultDBExpr(a.Where, db)
		defaultDBExpr(a.Having, db)
		for k := range a.Select {
			defaultDBVal(a.Select[k].Expr, db)
			defaultDBVal(a.Select[k].ArgExpr, db)
		}
	}
}

func defaultDBExpr(e *tds.Expr, db string) {
	if e == nil {
		return
	}
	if e.Pred != nil {
		applyDefaultDB(e.Pred.Sub, db)
		defaultDBVal(e.Pred.LeftExpr, db)
		if ve, ok := e.Pred.Value.(*tds.ValueExpr); ok {
			defaultDBVal(ve, db)
		}
	}
	for _, c := range e.And {
		defaultDBExpr(c, db)
	}
	for _, c := range e.Or {
		defaultDBExpr(c, db)
	}
	defaultDBExpr(e.Not, db)
}

func defaultDBVal(ve *tds.ValueExpr, db string) {
	if ve == nil {
		return
	}
	applyDefaultDB(ve.Sub, db)
	defaultDBVal(ve.Left, db)
	defaultDBVal(ve.Right, db)
	for _, a := range ve.Args {
		defaultDBVal(a, db)
	}
	defaultDBVal(ve.Operand, db)
	defaultDBVal(ve.Else, db)
	for _, w := range ve.Whens {
		defaultDBExpr(w.Cond, db)
		defaultDBVal(w.Match, db)
		defaultDBVal(w.Result, db)
	}
}

// inheritCTEs puts the statement's WITH names in scope for every nested query: derived tables, joined
// subqueries, and subqueries in WHERE, HAVING and the select list. A nested query that names a CTE failed
// with "table not found".
func inheritCTEs(q *tds.Query, ctes map[string]*tds.Query) {
	for a := q; a != nil; a = a.Union {
		if a.CTEs == nil {
			a.CTEs = ctes
		}
		scope := a.CTEs
		if scope == nil {
			continue
		}
		inheritCTEs(a.FromSub, scope)
		for i := range a.Joins {
			inheritCTEs(a.Joins[i].FromSub, scope)
		}
		cteExpr(a.Where, scope)
		cteExpr(a.Having, scope)
		for k := range a.Select {
			cteVal(a.Select[k].Expr, scope)
			cteVal(a.Select[k].ArgExpr, scope)
		}
	}
}

func cteExpr(e *tds.Expr, ctes map[string]*tds.Query) {
	if e == nil {
		return
	}
	if e.Pred != nil {
		inheritCTEs(e.Pred.Sub, ctes)
		cteVal(e.Pred.LeftExpr, ctes)
		if ve, ok := e.Pred.Value.(*tds.ValueExpr); ok {
			cteVal(ve, ctes)
		}
	}
	for _, c := range e.And {
		cteExpr(c, ctes)
	}
	for _, c := range e.Or {
		cteExpr(c, ctes)
	}
	cteExpr(e.Not, ctes)
}

func cteVal(ve *tds.ValueExpr, ctes map[string]*tds.Query) {
	if ve == nil {
		return
	}
	inheritCTEs(ve.Sub, ctes)
	cteVal(ve.Left, ctes)
	cteVal(ve.Right, ctes)
	for _, a := range ve.Args {
		cteVal(a, ctes)
	}
	cteVal(ve.Operand, ctes)
	cteVal(ve.Else, ctes)
	for _, w := range ve.Whens {
		cteExpr(w.Cond, ctes)
		cteVal(w.Match, ctes)
		cteVal(w.Result, ctes)
	}
}

func isSystemSchema(s string) bool {
	return strings.EqualFold(s, "INFORMATION_SCHEMA") || strings.EqualFold(s, "sys")
}
