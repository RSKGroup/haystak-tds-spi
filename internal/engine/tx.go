// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/sqlerr"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// TxKind is which transaction statement a client is told of.
type TxKind uint8

const (
	TxBegin TxKind = iota + 1
	TxCommit
	TxRollback
	TxSave
)

// TxEvent is what a transaction statement did, for the client that must know of it: Edge is set where the transaction began or ended with it (the client learns it from an ENVCHANGE), and Number names the transaction.
type TxEvent struct {
	Kind   TxKind
	Edge   bool
	Number uint64
}

// txState is the transaction of a connection: the count @@TRANCOUNT reads, whether it can still be committed, and the copies a rollback goes back to. It belongs to the session and rides in ctx with the rest of its state, so a nested batch shares it.
type txState struct {
	mu     sync.Mutex
	count  int
	doomed bool       // an error left the transaction uncommittable: XACT_STATE() is -1
	live   int64      // the records the transaction's writes to the backend changed, which no rollback gives back
	seq    uint64     // the transactions the connection has begun
	desc   uint64     // the number of the open one
	name   string     // what the outermost BEGIN TRAN called it
	base   txSnapshot // the tables as it began
	saves  []savePoint
	gbase  map[string]globalCopy // the ## tables it has written, as they were before its first write
}

type savePoint struct {
	name string
	live int64 // x.live when it was made
	snap txSnapshot
	g    map[string]globalCopy // the ## tables it had written when the savepoint was made, as they were then
}

func txError(number int, format string, args ...any) error {
	return &numberedError{number, fmt.Sprintf(format, args...)}
}

func errNoBegin(number int, verb string) error {
	return txError(number, "The %s TRANSACTION request has no corresponding BEGIN TRANSACTION.", verb)
}

func errDoomed() error {
	return txError(3930, "The current transaction cannot be committed and cannot support operations that write to the log file. Roll back the transaction.")
}

func (x *txState) begin(store *tempStore, name string) (TxEvent, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.doomed {
		return TxEvent{}, errDoomed()
	}
	if x.count++; x.count > 1 {
		return TxEvent{Kind: TxBegin, Number: x.desc}, nil
	}
	x.seq++
	x.desc, x.name = x.seq, name
	x.base = snapshotTables(store)
	x.gbase = map[string]globalCopy{}
	return TxEvent{Kind: TxBegin, Edge: true, Number: x.desc}, nil
}

func (x *txState) commit(store *tempStore) (TxEvent, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.count == 0 {
		return TxEvent{}, errNoBegin(3902, "COMMIT")
	}
	if x.doomed {
		return TxEvent{}, errDoomed()
	}
	x.count--
	ev := TxEvent{Kind: TxCommit, Number: x.desc}
	if x.count == 0 {
		ev.Edge = true
		x.base, x.saves, x.live = nil, nil, 0
		x.letGoOfGlobals(store)
	}
	return ev, nil
}

// rollback undoes the transaction, or what came after the savepoint of the name: a name that is the outermost transaction's own (matched as written) or none at all ends the transaction; a savepoint is gone once it has been rolled back to.
func (x *txState) rollback(store *tempStore, name string) (TxEvent, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.count == 0 {
		return TxEvent{}, errNoBegin(3903, "ROLLBACK")
	}
	if name != "" && name != x.name {
		at := -1
		for i := len(x.saves) - 1; i >= 0; i-- {
			if strings.EqualFold(x.saves[i].name, name) {
				at = i
				break
			}
		}
		if at < 0 {
			return TxEvent{}, txError(6401, "Cannot roll back %s. No transaction or savepoint of that name was found.", name)
		}
		if x.doomed {
			return TxEvent{}, txError(3931, "The current transaction cannot be committed and cannot be rolled back to a savepoint. Roll back the entire transaction.")
		}
		restoreTables(store, x.saves[at].snap)
		x.restoreGlobalsTo(store, x.saves[at].g)
		kept := x.saves[at].live
		x.saves = x.saves[:at] // the savepoint goes with the ones after it
		ev := TxEvent{Kind: TxRollback, Number: x.desc}
		if stay := x.live - kept; stay > 0 {
			return ev, errChangesStay(stay)
		}
		return ev, nil
	}
	stay := x.live
	ev := x.undoAll(store)
	if stay > 0 {
		return ev, MarkRolledBack(errChangesStay(stay), ev.Number)
	}
	return ev, nil
}

// errChangesStay is what a ROLLBACK answers when the transaction wrote records of the backend, which a backend with no transactions of its own cannot give back: the transaction is over and the changes are not.
func errChangesStay(n int64) error {
	return &changesStay{txError(50000, "The transaction was rolled back, but %d record %s the transaction wrote were already applied and are not undone.", n, plural(n, "change", "changes"))}
}

func plural(n int64, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// changesStay ends its statement and no more: the client's transaction is over either way.
type changesStay struct{ error }

func (e *changesStay) Unwrap() error { return e.error }

func (*changesStay) SQLFate() sqlerr.Fate { return sqlerr.Statement }

// noteLive counts n records the backend changed inside the open transaction.
func (x *txState) noteLive(n int64) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.count > 0 {
		x.live += n
	}
}

// undoAll ends the transaction, its tables back as they were; the caller holds the lock.
func (x *txState) undoAll(store *tempStore) TxEvent {
	restoreTables(store, x.base)
	x.restoreGlobalsTo(store, nil)
	ev := TxEvent{Kind: TxRollback, Edge: true, Number: x.desc}
	x.count, x.doomed, x.base, x.saves, x.live = 0, false, nil, nil, 0
	x.letGoOfGlobals(store)
	return ev
}

func (x *txState) save(store *tempStore, name string) (TxEvent, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.count == 0 {
		return TxEvent{}, txError(628, "Cannot issue SAVE TRANSACTION when there is no active transaction.")
	}
	if x.doomed {
		return TxEvent{}, errDoomed()
	}
	x.saves = append(x.saves, savePoint{name: name, live: x.live, snap: snapshotTables(store), g: x.globalsNow(store)})
	return TxEvent{Kind: TxSave, Number: x.desc}, nil
}

// state is the count and whether the transaction can no longer be committed.
func (x *txState) state() (int, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.count, x.doomed
}

// doomBy marks the open transaction uncommittable when an error that a TRY block caught would have rolled it back (SET XACT_ABORT ON, or an error SQL Server rolls back for).
func (x *txState) doomBy(abort bool, err error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.count > 0 && (abort || sqlerr.FateOf(err) == sqlerr.BatchRollback) {
		x.doomed = true
	}
}

// rollbackAll ends the transaction if one is open and answers its number, 0 where none was.
func (x *txState) rollbackAll(store *tempStore) uint64 {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.count == 0 {
		return 0
	}
	return x.undoAll(store).Number
}

// tranCountReader reads @@TRANCOUNT for the session the context belongs to; nil where there is none.
func tranCountReader(ctx context.Context) func() int64 {
	st := stateFrom(ctx)
	if st == nil {
		return nil
	}
	return func() int64 { n, _ := st.tx.state(); return int64(n) }
}

// xactStateReader reads XACT_STATE(): 0 with no transaction, 1 with one that can be committed, -1 with one that cannot.
func xactStateReader(ctx context.Context) func() int64 {
	st := stateFrom(ctx)
	if st == nil {
		return nil
	}
	return func() int64 {
		n, doomed := st.tx.state()
		switch {
		case n == 0:
			return 0
		case doomed:
			return -1
		}
		return 1
	}
}

// txRows is the place of a transaction statement among the result sets a nested batch sends: it has no columns and no rows.
type txRows struct{ ev TxEvent }

func (txRows) Columns() []catalog.Column { return nil }
func (txRows) Next() bool                { return false }
func (txRows) Values() ([]any, error)    { return nil, nil }
func (txRows) Err() error                { return nil }
func (txRows) Close() error              { return nil }

var _ tds.Rows = txRows{}

// rolledBack is the error that ended a batch whose transaction it rolled back: the client is told of the rollback before the batch's last DONE.
type rolledBack struct {
	error
	number uint64
}

func (e *rolledBack) Unwrap() error { return e.error }

// MarkRolledBack is err as the error that ended a batch and rolled back transaction number n.
func MarkRolledBack(err error, n uint64) error {
	if n == 0 {
		return err
	}
	return &rolledBack{err, n}
}

// RolledBack is the number of the transaction the error that ended the batch rolled back, 0 for none.
func RolledBack(err error) uint64 {
	var r *rolledBack
	if errors.As(err, &r) {
		return r.number
	}
	return 0
}

// txStmt is a transaction statement as written.
type txStmt struct {
	kind  TxKind
	name  string
	named bool
	mark  bool // BEGIN TRAN ... WITH MARK
}

type txTok struct {
	kind byte // w word, v variable, b [name], s string, n number, ; semicolon, o other
	text string
}

func txTokens(s string) []txTok {
	var out []txTok
	for i := 0; i < len(s); {
		if j := batch.SkipComment(s, i); j > i {
			i = j
			continue
		}
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case c == '\'':
			j := i + 1
			for j < len(s) {
				if s[j] == '\'' {
					if j+1 >= len(s) || s[j+1] != '\'' {
						break
					}
					j++
				}
				j++
			}
			j = min(j+1, len(s))
			out = append(out, txTok{'s', s[i:j]})
			i = j
		case c == '[':
			j := strings.IndexByte(s[i:], ']')
			if j < 0 {
				j = len(s) - i - 1
			}
			out = append(out, txTok{'b', s[i : i+j+1]})
			i += j + 1
		case c == ';':
			out = append(out, txTok{';', ";"})
			i++
		case c == '@' || c == '_' || c == '#' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9':
			j := i
			for j < len(s) && (s[j] == '@' || s[j] == '_' || s[j] == '#' || s[j] == '$' || s[j] >= 'A' && s[j] <= 'Z' || s[j] >= 'a' && s[j] <= 'z' || s[j] >= '0' && s[j] <= '9') {
				j++
			}
			k := byte('w')
			switch {
			case c == '@':
				k = 'v'
			case c >= '0' && c <= '9':
				k = 'n'
			}
			out = append(out, txTok{k, s[i:j]})
			i = j
		default:
			out = append(out, txTok{'o', s[i : i+1]})
			i++
		}
	}
	return out
}

func (t txTok) is(word string) bool { return t.kind == 'w' && strings.EqualFold(t.text, word) }

func (t txTok) isTran() bool { return t.is("TRAN") || t.is("TRANSACTION") }

// parseTx reads BEGIN [DISTRIBUTED] TRAN[SACTION], COMMIT, ROLLBACK and SAVE TRAN[SACTION] as SQL Server's grammar has them; ok is false for a statement that is none of them, and err is the syntax error of one that is written wrong.
func parseTx(stmt string, semi bool) (t txStmt, ok bool, err error) {
	toks := txTokens(stmt)
	if len(toks) == 0 || toks[0].kind != 'w' {
		return t, false, nil
	}
	at := 1
	near := func() error {
		var text string
		switch {
		case at < len(toks):
			text = toks[at].text
		case semi: // the statement ends where the batch has its ';'
			text = ";"
		case len(toks) > 0:
			text = toks[len(toks)-1].text
		}
		return &numberedError{102, "Incorrect syntax near '" + text + "'."}
	}
	peek := func() txTok {
		if at < len(toks) {
			return toks[at]
		}
		return txTok{}
	}
	// name reads an optional transaction or savepoint name: a word, a [name], a variable (already bound to its text) or the text of one.
	name := func() (string, bool) {
		if k := peek().kind; k == 'w' && !peek().is("WITH") && !peek().is("WORK") || k == 'b' || k == 'v' || k == 's' {
			n := toks[at].text
			at++
			return unquoteName(n), true
		}
		return "", false
	}
	end := func() error {
		if at < len(toks) {
			return near()
		}
		return nil
	}
	switch strings.ToUpper(toks[0].text) {
	case "BEGIN":
		if len(toks) <= 1 || (!toks[1].isTran() && (!toks[1].is("DISTRIBUTED") || len(toks) <= 2 || !toks[2].isTran())) {
			return t, false, nil
		}
		t.kind = TxBegin
		if toks[1].is("DISTRIBUTED") {
			at = 2
		}
		at++ // TRAN
		t.name, t.named = name()
		if peek().is("WITH") {
			at++
			if !peek().is("MARK") {
				return t, true, near()
			}
			at++
			t.mark = true
			if peek().kind == 's' {
				at++
			}
		}
		if t.mark && !t.named {
			return t, true, txError(3901, "The transaction name must be specified when it is used with the mark option.")
		}
	case "COMMIT", "ROLLBACK":
		t.kind = TxCommit
		if strings.EqualFold(toks[0].text, "ROLLBACK") {
			t.kind = TxRollback
		}
		switch {
		case peek().isTran():
			at++
			t.name, t.named = name()
		case peek().is("WORK"):
			at++
		}
		if t.kind == TxCommit && peek().is("WITH") { // WITH ( DELAYED_DURABILITY = { OFF | ON } )
			at++
			for _, w := range []string{"(", "DELAYED_DURABILITY", "=", "", ")"} {
				p := peek()
				switch {
				case w == "" && (p.is("ON") || p.is("OFF")), w == p.text:
				default:
					return t, true, near()
				}
				at++
			}
		}
	case "SAVE":
		if len(toks) <= 1 || !toks[1].isTran() {
			return t, false, nil
		}
		t.kind = TxSave
		at = 2
		if t.name, t.named = name(); !t.named {
			return t, true, near()
		}
	default:
		return t, false, nil
	}
	return t, true, end()
}

func unquoteName(n string) string {
	switch {
	case len(n) >= 2 && n[0] == '[' && n[len(n)-1] == ']':
		return n[1 : len(n)-1]
	case len(n) >= 2 && n[0] == '\'' && n[len(n)-1] == '\'':
		return strings.ReplaceAll(n[1:len(n)-1], "''", "'")
	}
	return n
}

// txSyntax is the syntax error of the first transaction statement of the batch (or SET XACT_ABORT) that is written wrong, which SQL Server finds before it runs any statement of the batch.
func txSyntax(sql string, stmts []string) error {
	semi := semicolons(sql, stmts)
	for i, st := range stmts {
		switch leadKeyword(st) {
		case "BEGIN", "COMMIT", "ROLLBACK", "SAVE":
			if _, ok, err := parseTx(st, semi[i]); ok && err != nil && sqlerr.Parse(err) {
				return err
			}
		case "SET":
			if f := strings.Fields(st); len(f) > 1 && strings.EqualFold(f[1], "XACT_ABORT") && (len(f) != 3 || (!strings.EqualFold(f[2], "ON") && !strings.EqualFold(f[2], "OFF"))) {
				return &numberedError{102, "Incorrect syntax near 'XACT_ABORT'."}
			}
		}
	}
	return nil
}

// semicolons is for each statement whether the batch has a ';' right after it.
func semicolons(sql string, stmts []string) []bool {
	out := make([]bool, len(stmts))
	pos := 0
	for i, st := range stmts {
		k := strings.Index(sql[pos:], st)
		if st == "" || k < 0 {
			continue
		}
		pos += k + len(st)
		j := pos
		for j < len(sql) {
			if sql[j] == ' ' || sql[j] == '\t' || sql[j] == '\r' || sql[j] == '\n' {
				j++
			} else if e := batch.SkipComment(sql, j); e > j {
				j = e
			} else {
				break
			}
		}
		out[i] = j < len(sql) && sql[j] == ';'
	}
	return out
}

// txStatement runs a transaction statement of the batch; handled is false for any other. The statement is not run under SET FMTONLY ON, which runs none.
func (s *Session) txStatement(ctx context.Context, stmt string, semi bool) (handled bool, ev *TxEvent, err error) {
	switch leadKeyword(stmt) {
	case "BEGIN", "COMMIT", "ROLLBACK", "SAVE":
	default:
		return false, nil, nil
	}
	t, ok, err := parseTx(stmt, semi)
	if !ok {
		return false, nil, nil
	}
	if err != nil {
		return true, nil, err
	}
	if s.fmtOnly {
		return true, nil, nil
	}
	got, err := applyTx(ctx, t.kind, t.name)
	if err != nil {
		return true, nil, err
	}
	return true, &got, nil
}

func applyTx(ctx context.Context, kind TxKind, name string) (TxEvent, error) {
	st := stateFrom(ctx)
	if st == nil {
		return TxEvent{}, txError(3902, "The transaction request has no session to belong to.")
	}
	store := tempStoreFrom(ctx)
	switch kind {
	case TxBegin:
		return st.tx.begin(store, name)
	case TxCommit:
		return st.tx.commit(store)
	case TxRollback:
		return st.tx.rollback(store, name)
	}
	return st.tx.save(store, name)
}

// Transact answers a transaction manager request, which a driver sends in place of a batch to begin, commit or roll back a transaction or to save a point in it.
func (s *Session) Transact(ctx context.Context, kind TxKind, name string) (TxEvent, error) {
	ctx, top := s.batchContext(ctx)
	if top {
		defer s.mu.Unlock()
	}
	ev, err := applyTx(ctx, kind, name)
	if err != nil {
		return TxEvent{}, err
	}
	setLastError(ctx, nil)
	return ev, nil
}

// endTx is err as the batch it ended leaves the transaction: rolled back where SQL Server rolls it back for an error that ends a batch (one it rolls back for whatever the setting, or any but a RAISERROR and a syntax error under SET XACT_ABORT ON).
func (s *Session) endTx(ctx context.Context, err error) error {
	st := stateFrom(ctx)
	if st == nil || err == nil {
		return err
	}
	if sqlerr.FateOf(err) == sqlerr.BatchRollback || st.abort.Load() && !sqlerr.Immune(err) && !sqlerr.Parse(err) {
		if number := st.tx.rollbackAll(tempStoreFrom(ctx)); number != 0 {
			return &rolledBack{err, number}
		}
	}
	return err
}

// batchTxEnd is what the end of a batch does to its transaction: the error that ended it may roll it back, and an uncommittable transaction still open is rolled back with a message of its own, after the error that ended the batch if there was one.
func (s *Session) batchTxEnd(ctx context.Context, res []Result, err error) ([]Result, error) {
	st := stateFrom(ctx)
	if st == nil {
		return res, err
	}
	if err != nil {
		err = s.endTx(ctx, err)
		if _, doomed := st.tx.state(); doomed {
			number := st.tx.rollbackAll(tempStoreFrom(ctx))
			err = &rolledBack{&afterError{err, []error{errUncommittable()}}, number}
		}
		return res, err
	}
	if n := len(res); n > 0 && res[n-1].pend != nil { // the last set fails as it is read, and the error ends the batch
		res[n-1].Rolled = RolledBack(s.endTx(ctx, res[n-1].pend))
		return res, nil
	}
	if _, doomed := st.tx.state(); doomed {
		number := st.tx.rollbackAll(tempStoreFrom(ctx))
		return res, &rolledBack{errUncommittable(), number}
	}
	return res, nil
}

// closeTx gives the tables of an open transaction back as they were when it began, for the connection that ends or is reset with it open.
func (s *Session) closeTx() {
	if s.state != nil && s.temp != nil {
		s.state.tx.rollbackAll(s.temp)
	}
}

// writesTemp is whether the statement writes to a # or ## table, which SQL Server refuses in a transaction that cannot be committed (Msg 3930); a table variable and a read are not.
func writesTemp(stmt string) bool { return len(tempWriteNames(stmt)) > 0 }

// tempWriteNames is the # and ## tables the statement writes, as it names them.
func tempWriteNames(stmt string) []string {
	toks := txTokens(stmt)
	i := 0
	for i < len(toks) && toks[i].kind == ';' {
		i++
	}
	if i >= len(toks) || toks[i].kind != 'w' {
		return nil
	}
	lead := strings.ToUpper(toks[i].text)
	i++
	is := func(w string) bool { return i < len(toks) && toks[i].is(w) }
	one := func(at int) []string {
		if name := tempNameAt(toks, at); name != "" {
			return []string{name}
		}
		return nil
	}
	skip := func(w string) {
		if is(w) {
			i++
		}
	}
	top := func() { // TOP n, TOP (n), TOP n PERCENT
		if !is("TOP") {
			return
		}
		i++
		if i < len(toks) && toks[i].text == "(" {
			for depth := 0; i < len(toks); i++ {
				if toks[i].text == "(" {
					depth++
				} else if toks[i].text == ")" {
					if depth--; depth == 0 {
						i++
						break
					}
				}
			}
		} else {
			i++
		}
		skip("PERCENT")
	}
	switch lead {
	case "INSERT":
		top()
		skip("INTO")
		return one(i)
	case "UPDATE":
		top()
		return one(i)
	case "DELETE", "MERGE":
		top()
		skip("FROM")
		skip("INTO")
		return one(i)
	case "TRUNCATE", "ALTER":
		skip("TABLE")
		return one(i)
	case "CREATE":
		if is("TABLE") {
			i++
			return one(i)
		}
		for ; i < len(toks); i++ { // CREATE [UNIQUE] [CLUSTERED] INDEX name ON table
			if toks[i].is("ON") {
				return one(i + 1)
			}
		}
	case "DROP":
		if !is("TABLE") {
			return nil
		}
		i++
		if is("IF") {
			i += 2
		}
		var names []string
		for {
			if name := tempNameAt(toks, i); name != "" {
				names = append(names, name)
			}
			for i < len(toks) && toks[i].text != "," {
				i++
			}
			if i >= len(toks) {
				return names
			}
			i++
		}
	case "SELECT":
		for depth := 0; i < len(toks); i++ {
			switch {
			case toks[i].text == "(":
				depth++
			case toks[i].text == ")":
				depth--
			case depth == 0 && toks[i].is("INTO"):
				return one(i + 1)
			}
		}
	}
	return nil
}

// tempNameAt is the # or ## table name that starts at toks[i] (schema- and database-qualified, bracketed or not), "" where it is another.
func tempNameAt(toks []txTok, i int) string {
	last := ""
	for i < len(toks) && (toks[i].kind == 'w' || toks[i].kind == 'b') {
		last = unquoteName(toks[i].text)
		if i++; i < len(toks) && toks[i].text == "." {
			for i < len(toks) && toks[i].text == "." {
				i++
			}
			continue
		}
		break
	}
	if strings.HasPrefix(last, "#") && !isVariableTable(last) { // a table variable is #@ in the batch once its name is bound
		return last
	}
	return ""
}

// afterError is err and the errors SQL Server sends after it in the same answer.
type afterError struct {
	error
	then []error
}

func (e *afterError) Unwrap() error { return e.error }

func (e *afterError) Following() []error {
	var inner interface{ Following() []error }
	if errors.As(e.error, &inner) {
		return append(inner.Following(), e.then...)
	}
	return e.then
}

func errUncommittable() error {
	return txError(3998, "Uncommittable transaction is detected at the end of the batch. The transaction is rolled back.")
}
