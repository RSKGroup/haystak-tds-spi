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
	"github.com/RSKGroup/haystak-tds-spi/internal/sqlerr"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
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
	rows        rowCounter
	home        string       // the database the session was made with, which a reset returns it to
	temp        *tempStore   // the #temp tables of the connection, made with the first batch
	glob        *TempGlobals // the ## tables of the server the session belongs to, nil for a session of its own
	state       *sessState   // XACT_ABORT and @@ERROR, shared with the batches nested in it
	mu          sync.Mutex   // one batch at a time runs on a session
}

// NewSession makes a session whose current database defaults to db (or "master" if empty).
func NewSession(b tds.Backend, db string) *Session {
	if db == "" {
		db = "master"
	}
	return &Session{b: b, db: db, home: db}
}

// ShareTempGlobals gives the session the ## tables of its server, which every session of the server sees.
func (s *Session) ShareTempGlobals(g *TempGlobals) {
	s.mu.Lock()
	s.glob = g
	s.mu.Unlock()
}

// endBatch lets another session's batch run with a ## table in sight.
func (s *Session) endBatch() {
	if s.temp != nil && s.temp.glob != nil {
		s.temp.glob.release(s.temp)
	}
}

// dropGlobals ends the ## tables that the session made, as the end of the connection that made them does.
func (s *Session) dropGlobals() {
	if s.temp != nil && s.temp.glob != nil {
		s.temp.glob.dropOwnedBy(s.temp)
	}
}

// StreamRows makes the session answer a statement that fails on a row with the rows before it and then the error, as SQL Server sends them; a caller that reads the rows without asking for their error must not set it.
func (s *Session) StreamRows() { s.stream = true }

// Database is the session's current database.
func (s *Session) Database() string { return s.db }

// Close ends the session: the #temp tables of the connection go with it.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeTx()
	s.dropGlobals()
	s.temp, s.state = nil, nil
}

// Reset returns the session to what its login made it, as the reset-connection bit does for a pooled connection: the database the session started in, no SET ROWCOUNT, the options at their defaults, @@ROWCOUNT 0 and no #temp tables.
func (s *Session) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeTx()
	s.db, s.rowCount = s.home, 0
	s.fmtOnly, s.arithAbort, s.ansiWarnOff = false, false, false
	s.rows.n.Store(0)
	s.dropGlobals()
	s.temp, s.state = nil, nil
}

// batchContext puts the connection's #temp tables in ctx for the batch that is about to run, and clears the table variables the last batch left; a batch nested in another finds its caller's already there.
func (s *Session) batchContext(ctx context.Context) (context.Context, bool) {
	if tempStoreFrom(ctx) != nil {
		return ctx, false
	}
	s.mu.Lock()
	if s.temp == nil {
		s.temp = newTempStore(nil)
		s.temp.glob = s.glob
	}
	s.temp.forgetVariables()
	if s.state == nil {
		s.state = &sessState{}
	}
	return context.WithValue(context.WithValue(ctx, tempStoreKey{}, s.temp), sessStateKey{}, s.state), true
}

type Result struct {
	Rows     tds.Rows
	Affected int64
	Command  uint16   // the command the DONE of a statement that wrote rows names it by (195 for an INSERT); 0 for none
	NoCount  bool     // the DONE of these rows carries no count (SET NOCOUNT ON)
	Info     *Info    // a message the client reads between the result sets, with no rows of its own
	Err      error    // the error of a statement that ended with the batch going on: the client reads it in its place among the result sets
	Tx       *TxEvent // a transaction statement the client is told of
	Rolled   uint64   // the number of the transaction the error that ends this result's rows rolled back
	pend     error    // the error this result's rows fail with once they are read, when it ends the batch
}

// Info is an informational message of a statement (a PRINT, or an error of severity 10 or less).
type Info struct {
	Number  int
	State   uint8
	Class   uint8
	Message string
	Command uint16 // the command of the DONE that follows the message; 0 for none, which leaves the message to the DONE that ends the batch
}

// infoRows is the place of a message among the result sets a statement sends; it has no columns and no rows.
type infoRows struct{ info Info }

func (infoRows) Columns() []catalog.Column { return nil }
func (infoRows) Next() bool                { return false }
func (infoRows) Values() ([]any, error)    { return nil, nil }
func (infoRows) Err() error                { return nil }
func (infoRows) Close() error              { return nil }

func (s *Session) Exec(ctx context.Context, sql string) (tds.Rows, int64, string, error) {
	res, envDB, err := s.ExecBatch(ctx, sql)
	for len(res) > 0 && res[len(res)-1].Info != nil { // a message is no result set
		res = res[:len(res)-1]
	}
	if err == nil {
		for _, r := range res {
			if r.Err != nil { // the statement failed and the batch went on: its caller reads the error
				err = r.Err
				break
			}
		}
	}
	if err != nil || len(res) == 0 {
		return nil, -1, envDB, err
	}
	last := res[len(res)-1]
	return last.Rows, last.Affected, envDB, nil
}

// ExecBatch runs a batch and answers each result set in order, the error of a statement that ended with the batch going on in its place; an error that ended the batch comes back as err, with the result sets before it.
func (s *Session) ExecBatch(ctx context.Context, sql string) ([]Result, string, error) {
	ctx, top := s.batchContext(ctx)
	if top {
		defer s.mu.Unlock()
		defer s.endBatch()
	}
	res, envDB, err := s.runBatch(ctx, sql, top)
	if top {
		res, err = s.batchTxEnd(ctx, res, err)
	}
	return res, envDB, err
}

func (s *Session) runBatch(ctx context.Context, sql string, top bool) ([]Result, string, error) {
	ctx = routines.WithBatch(withRowCounter(ctx, &s.rows), sql)
	if err := batchNameError(sql); err != nil { // SQL Server reads the whole batch before it runs a statement of it
		setLastError(ctx, err)
		return nil, "", err
	}
	if !batch.RoutineHead(sql) && routines.AssignFrom(ctx) == nil && control.HasControlFlow(sql) { // a procedure's text runs when it is called, not here
		if err := s.prebindControl(ctx, sql); err != nil {
			setLastError(ctx, err)
			return nil, "", err
		}
		dbBefore := s.db
		rows, err := control.RunAll(WithDatabase(ctx, s.db), sql, engineRunner{b: s.b, sess: s})
		res := make([]Result, 0, len(rows))
		for _, r := range rows {
			x := resultOf(r)
			if s.fmtOnly && x.Info != nil { // a message is no part of the format of a result
				continue
			}
			if s.fmtOnly && r != nil && x.Rows != nil {
				x.Rows = &limitRows{Rows: r}
			}
			res = append(res, x)
		}
		envDB := "" // a control-flow batch that ran USE [db] must still report the context change
		if s.db != dbBefore {
			envDB = s.db
		}
		if err != nil {
			setLastError(ctx, err)
		}
		res, err = endedBy(res, err)
		return res, envDB, err
	}
	sql, err := batch.ResolveMarked(sql) // bind + substitute DECLARE/SET @var batch variables
	if err != nil {
		setLastError(ctx, err)
		return nil, "", err
	}
	var res []Result
	envDB := ""
	stmts := batch.Split(sql) // a ';' inside a comment, string or [name] does not split
	// SQL Server reads the whole batch before it runs a statement of it
	if err := txSyntax(sql, stmts); err != nil {
		setLastError(ctx, err)
		return nil, "", err
	}
	if err := syntaxFirst(ctx, s.b, stmts); err != nil { // and a batch that writes is read to its last statement before the first runs
		return nil, "", err
	}
	if err := s.prebind(ctx, stmts); err != nil { // and binds it to the tables that are there
		setLastError(ctx, err)
		return nil, "", err
	}
	semi := semicolons(sql, stmts)
	ran, sentAt, seen := 0, 0, 0 // the statements run, the one that sent the last result, the results counted so far
	note := func() {
		if len(res) != seen {
			seen, sentAt = len(res), ran
		}
	}
	for at, stmt := range stmts {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		note()
		ran++
		if stmt == batch.RowCountMark { // a DECLARE with a value or a SET of a variable ran: one row, no error
			countRows(ctx, 1, nil)
			setLastError(ctx, nil)
			continue
		}
		if db, ok := parseUse(stmt); ok {
			if err := unknownDatabase(withHome(WithDatabase(ctx, s.db), s.home), s.b, db); err != nil {
				setLastError(ctx, err)
				return res, envDB, err
			}
			s.db, envDB = db, db
			resetRowCount(ctx)
			setLastError(ctx, nil)
			continue
		}
		if s.setOption(ctx, stmt) {
			setLastError(ctx, nil)
			continue
		}
		if handled, ev, err := s.txStatement(ctx, stmt, semi[at]); handled {
			if err != nil {
				if !statementFailed(ctx, err) {
					return res, envDB, err
				}
				res = append(res, Result{Affected: -1, Err: err})
				continue
			}
			setLastError(ctx, nil)
			resetRowCount(ctx)
			if ev != nil {
				res = append(res, Result{Affected: -1, Tx: ev})
			}
			continue
		}
		if st := stateFrom(ctx); st != nil && !s.fmtOnly && st.implicit.Load() && opensImplicitly(stmt) {
			if open, _ := st.tx.state(); open == 0 {
				if ev, err := st.tx.begin(tempStoreFrom(ctx), ""); err == nil {
					res = append(res, Result{Affected: -1, Tx: &ev})
				}
			}
		}
		if st := stateFrom(ctx); st != nil && !s.fmtOnly && writesTemp(stmt) {
			if _, doomed := st.tx.state(); doomed { // a transaction that cannot be committed takes no write
				err := errDoomed()
				if !statementFailed(ctx, err) {
					return res, envDB, err
				}
				res = append(res, Result{Affected: -1, Err: err})
				continue
			}
			st.tx.noteWrites(tempStoreFrom(ctx), stmt)
		}
		sctx := context.WithValue(WithDatabase(ctx, s.db), streamKey{}, s.stream)
		sctx = context.WithValue(sctx, arithKey{}, s.arithNull())
		sctx = context.WithValue(sctx, ansiWarnKey{}, s.ansiWarnOff)
		if s.fmtOnly {
			sctx = withDescribe(sctx)
		}
		rs, aff, err := queryOne(sctx, s.b, stmt)
		if err != nil {
			if compileFailed(err, stmt, stmts[:at]) {
				res = nil // SQL Server found it before it ran anything, so no result set of the batch was sent
			}
			if rs != nil { // the sets a call sent before it failed
				res, _ = s.sets(ctx, res, rs)
			}
			if !statementFailed(ctx, err) {
				return res, envDB, err
			}
			res = append(res, Result{Affected: -1, Err: err})
			continue
		}
		setLastError(ctx, nil)
		countRows(sctx, aff, rs)
		if rs != nil {
			var stop bool
			if res, stop = s.sets(ctx, res, rs); stop {
				break
			}
		} else if aff >= 0 && !noCountOn(ctx) {
			res = append(res, Result{Affected: aff, Command: doneCommand(stmt)})
		}
	}
	if note(); sentAt == ran { // a statement that ran after the error and sent nothing has the batch go on
		res, err = endedBy(res, nil)
	}
	return res, envDB, err
}

// endedBy is the batch's error when the last thing it answered was a statement's error: nothing ran after it, so it ended the batch as it ended the statement.
func endedBy(res []Result, err error) ([]Result, error) {
	if err == nil && len(res) > 0 {
		if last := res[len(res)-1]; last.Err != nil && last.Rows == nil && last.Info == nil {
			return res[:len(res)-1], last.Err
		}
	}
	return res, err
}

// sets adds the result sets of a statement to the batch's results, and reports whether the batch ends with the last of them: one that fails on a row and does not go on.
func (s *Session) sets(ctx context.Context, res []Result, rs tds.Rows) ([]Result, bool) {
	stop := false
	for _, set := range setsOf(rs) {
		if m, ok := set.(infoRows); ok {
			if !s.fmtOnly {
				res = append(res, Result{Affected: -1, Info: &m.info})
			}
			continue
		}
		if m, ok := set.(errRows); ok {
			res = append(res, Result{Affected: -1, Err: m.err})
			continue
		}
		if m, ok := set.(affectedRows); ok {
			res = append(res, Result{Affected: m.n, Command: m.cmd})
			continue
		}
		if m, ok := set.(txRows); ok {
			res = append(res, Result{Affected: -1, Tx: &m.ev})
			continue
		}
		noCount := noCountOn(ctx)
		if m, ok := set.(countedRows); ok { // a nested call has said whether its rows are counted
			set, noCount = m.Rows, m.noCount
		}
		if s.rowCount > 0 {
			set = exec.CapStreamed(set, s.rowCount)
		}
		var pend error
		if p := exec.Pending(set); p != nil && !statementFailed(ctx, p) {
			stop, pend = true, p
		}
		if s.rowCount > 0 {
			set = &limitRows{Rows: set, n: s.rowCount}
		}
		if s.fmtOnly {
			set = &limitRows{Rows: set}
		}
		res = append(res, Result{Rows: set, Affected: -1, NoCount: noCount, pend: pend})
	}
	return res, stop
}

// resultOf is the result a set of a control-flow batch stands for: a message and the error of a statement have their own place among the result sets.
func resultOf(r tds.Rows) Result {
	switch m := r.(type) {
	case infoRows:
		return Result{Affected: -1, Info: &m.info}
	case errRows:
		return Result{Affected: -1, Err: m.err}
	case txRows:
		return Result{Affected: -1, Tx: &m.ev}
	case affectedRows:
		return Result{Affected: m.n, Command: m.cmd}
	case countedRows:
		return Result{Rows: m.Rows, Affected: -1, NoCount: m.noCount}
	}
	return Result{Rows: r, Affected: -1}
}

// compileFailed is whether SQL Server finds err while it reads the batch, before the first statement runs, so that no result set of the batch was sent: an error of class 15, one that binds a name or a type, and a column or a count of values that a table the batch did not make does not have. The text of an EXEC is read when it runs.
func compileFailed(err error, stmt string, before []string) bool {
	if lead := leadKeyword(stmt); lead == "EXEC" || lead == "EXECUTE" {
		return false
	}
	if sqlerr.Compile(err) {
		return true
	}
	if n := errorNumber(err); n == 207 || n == 213 {
		for _, st := range before {
			if makesNames(st) {
				return false
			}
		}
		return true
	}
	return false
}

// makesNames is whether a statement can make a table or a name that a later statement of the batch reads: SQL Server reads such a later statement when it gets there.
func makesNames(stmt string) bool {
	switch leadKeyword(stmt) {
	case "CREATE", "ALTER", "DROP", "EXEC", "EXECUTE":
		return true
	case "SELECT", "WITH":
		_, _, into := batch.SelectInto(stmt)
		return into
	case "DECLARE":
		return strings.Contains(strings.ToUpper(stmt), " TABLE")
	}
	return false
}

// setOption applies a session setting that is not a variable (`SET ROWCOUNT n`, `SET FMTONLY`, `SET ARITHABORT`, `SET ANSI_WARNINGS`, `SET NOCOUNT`) and reports whether the statement was one; SQL Server leaves @@ROWCOUNT 0 after each, and after USE.
func (s *Session) setOption(ctx context.Context, sql string) bool {
	if n, ok := parseRowcount(sql); ok {
		s.rowCount = n
	} else if on, ok := parseFmtOnly(sql); ok {
		s.fmtOnly = on
	} else if !s.setArith(ctx, sql) {
		return false
	}
	resetRowCount(ctx)
	return true
}

type arithKey struct{}

// arithNull is whether a divide by zero or an overflow is NULL in this session, as SQL Server answers it with ARITHABORT and ANSI_WARNINGS both OFF.
func (s *Session) arithNull() bool { return !s.arithAbort && s.ansiWarnOff }

// setArith applies a `SET ARITHABORT`, `SET ANSI_WARNINGS`, `SET NOCOUNT` or `SET XACT_ABORT` ON or OFF statement (alone or in a list: `SET ARITHABORT, ANSI_WARNINGS OFF`) and reports whether it was one.
func (s *Session) setArith(ctx context.Context, sql string) bool {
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
			if st := stateFrom(ctx); st != nil {
				st.noCount.Store(on)
			}
			found = true
		case "XACT_ABORT":
			if st := stateFrom(ctx); st != nil {
				st.abort.Store(on)
			}
			found = true
		case "IMPLICIT_TRANSACTIONS":
			if st := stateFrom(ctx); st != nil {
				st.implicit.Store(on)
			}
			found = true
		}
	}
	return found
}

// opensImplicitly is whether a statement begins the transaction SET IMPLICIT_TRANSACTIONS ON asks for: the writes of records.
func opensImplicitly(stmt string) bool {
	f := strings.Fields(stmt)
	if len(f) == 0 {
		return false
	}
	switch strings.ToUpper(f[0]) {
	case "INSERT", "UPDATE", "DELETE", "MERGE", "TRUNCATE":
		return true
	}
	return false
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

// applyDatabases qualifies every unqualified real-table reference (incl. subqueries) with the session db; a two-part name whose first part named resolves to a database reads that database (1527): the block takes the database and schema dbo, as the three-part name has them.
func applyDatabases(q *tds.Query, db string, named func(string) (string, bool)) {
	if q == nil || db == "" && named == nil {
		return
	}
	bind := func(database, schema *string, table string) {
		if table == "" || *database != "" {
			return
		}
		if named != nil {
			if d, ok := named(*schema); ok {
				*database, *schema = d, "dbo"
				return
			}
		}
		if db != "" && !isSystemSchema(*schema) {
			*database = db
		}
	}
	for a := q; a != nil; a = a.Union {
		// A CTE body is its own query; without this a WITH over a real table had no database to read.
		for _, cte := range a.CTEs {
			applyDatabases(cte, db, named)
		}
		bind(&a.Database, &a.Schema, a.Table)
		applyDatabases(a.FromSub, db, named)
		for i := range a.Joins {
			j := &a.Joins[i]
			bind(&j.Database, &j.Schema, j.Table)
			applyDatabases(j.FromSub, db, named)
		}
		defaultDBExpr(a.Where, db, named)
		defaultDBExpr(a.Having, db, named)
		for k := range a.Select {
			defaultDBVal(a.Select[k].Expr, db, named)
			defaultDBVal(a.Select[k].ArgExpr, db, named)
		}
	}
}

// databaseSlot reads the first part of a two-part name that is no schema as a database the backend lists, spelled as the backend spells it; the list is asked once, and only for a name that is no schema of the session's database (dbo, sys and INFORMATION_SCHEMA).
func databaseSlot(ctx context.Context, b tds.Backend) func(string) (string, bool) {
	var dbs []string
	asked := false
	return func(name string) (string, bool) {
		if name == "" || strings.EqualFold(name, "dbo") || isSystemSchema(name) {
			return "", false
		}
		if !asked {
			dbs, _ = databaseNames(ctx, b)
			asked = true
		}
		for _, d := range dbs {
			if strings.EqualFold(d, name) {
				return d, true
			}
		}
		return "", false
	}
}

func defaultDBExpr(e *tds.Expr, db string, named func(string) (string, bool)) {
	if e == nil {
		return
	}
	if e.Pred != nil {
		applyDatabases(e.Pred.Sub, db, named)
		defaultDBVal(e.Pred.LeftExpr, db, named)
		if ve, ok := e.Pred.Value.(*tds.ValueExpr); ok {
			defaultDBVal(ve, db, named)
		}
	}
	for _, c := range e.And {
		defaultDBExpr(c, db, named)
	}
	for _, c := range e.Or {
		defaultDBExpr(c, db, named)
	}
	defaultDBExpr(e.Not, db, named)
}

func defaultDBVal(ve *tds.ValueExpr, db string, named func(string) (string, bool)) {
	if ve == nil {
		return
	}
	applyDatabases(ve.Sub, db, named)
	defaultDBVal(ve.Left, db, named)
	defaultDBVal(ve.Right, db, named)
	for _, a := range ve.Args {
		defaultDBVal(a, db, named)
	}
	defaultDBVal(ve.Operand, db, named)
	defaultDBVal(ve.Else, db, named)
	for _, w := range ve.Whens {
		defaultDBExpr(w.Cond, db, named)
		defaultDBVal(w.Match, db, named)
		defaultDBVal(w.Result, db, named)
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
