// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/procedures/control"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// SQL Server binds a batch to the tables that are there when it reads it: a column such a table does not have is Msg 207 before the batch runs a statement, whatever the batch does to the table on the way (drops it and makes it again, adds a column), and a table the batch makes itself is bound when its statement is reached. prebind reads the statements against a copy of the # tables in sight with their columns and no rows, runs none of them for good, and answers the first error of that kind.

// shadow is a copy of the # tables the scope sees with their columns and no rows; a nearer scope's table of a name is the one seen, and a table variable of a caller is not in sight of the text of an EXEC.
func (s *tempStore) shadow() *tempStore {
	sh := newTempStore(nil)
	var chain []*tempStore
	for o := s; o != nil; o = o.parent {
		chain = append(chain, o)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		o := chain[i]
		o.mu.Lock()
		for k, t := range o.tables {
			if isVariableTable(k) && o != s {
				continue
			}
			sh.tables[k] = t.rowless()
		}
		o.mu.Unlock()
	}
	return sh
}

// shadowGlobals copies into the shadow the ## tables that stmt names: the session takes the turn on them as the batch does when it reaches them, and the shadow keeps a set of its own, so a statement run there writes nothing of the server's.
func (s *tempStore) shadowGlobals(sh *tempStore, stmt string) {
	if s == nil {
		return
	}
	for _, tok := range txTokens(stmt) {
		key := normTemp(tok.text)
		if !isGlobalTemp(key) {
			continue
		}
		h := s.home(key)
		h.mu.Lock()
		t, ok := h.tables[key]
		if ok {
			t = t.rowless()
		}
		h.mu.Unlock()
		if ok {
			g := sh.globals().store
			g.mu.Lock()
			g.tables[key] = t
			g.mu.Unlock()
		}
	}
}

// binderFor binds statements to a shadow of the tables in sight of ts.
func binderFor(ctx context.Context, b tds.Backend, ts *tempStore) func(string) error {
	sh := ts.shadow()
	sctx := shadowContext(ctx, sh)
	return func(stmt string) error {
		ts.shadowGlobals(sh, stmt)
		return bindStatement(sctx, b, stmt)
	}
}

// shadowContext is ctx for statements that run against the shadow.
func shadowContext(ctx context.Context, sh *tempStore) context.Context {
	return context.WithValue(ctx, tempStoreKey{}, sh)
}

// prebind is the error SQL Server answers for the statements of a batch when it reads them, before the first one runs; nil where there is none, or only one statement stands in the batch (it fails as it runs, the same).
func (s *Session) prebind(ctx context.Context, stmts []string) error {
	ctx = withHome(WithDatabase(ctx, s.db), s.home)
	return bindStatements(ctx, s.b, stmts, 2, s.plainBinder(ctx, stmts))
}

// prebindControl is prebind for a batch with control flow: the statements of every branch, with the batch's variables as the NULL of their type.
func (s *Session) prebindControl(ctx context.Context, sql string) error {
	return bindControl(withHome(WithDatabase(ctx, s.db), s.home), s.b, sql)
}

// bindText binds the text of a batch that is not run now (the body of a procedure that is being made); a body of fewer than min statements has nothing to bind.
func bindText(ctx context.Context, b tds.Backend, sql string, min int) error {
	if !batch.RoutineHead(sql) && control.HasControlFlow(sql) {
		return bindControl(ctx, b, sql)
	}
	resolved, err := batch.Resolve(sql)
	if err != nil {
		return nil
	}
	return bindStatements(ctx, b, batch.Split(resolved), min, nil)
}

func bindStatements(ctx context.Context, b tds.Backend, stmts []string, min int, plain func(string) error) error {
	ts := tempStoreFrom(ctx)
	n := 0
	for _, st := range stmts {
		if strings.TrimSpace(st) != "" {
			n++
		}
	}
	if n < min {
		return nil
	}
	var bind func(string) error
	for _, stmt := range stmts {
		if strings.ContainsAny(stmt, "#@") || leadKeyword(stmt) == "USE" {
			if bind == nil {
				bind = binderFor(ctx, b, ts)
			}
			if err := bind(stmt); err != nil {
				return err
			}
		}
		if plain != nil {
			if err := plain(stmt); err != nil {
				return err
			}
		}
	}
	return nil
}

func bindControl(ctx context.Context, b tds.Backend, sql string) error {
	ts := tempStoreFrom(ctx)
	var bind func(string) error
	return control.Prebind(sql, func(stmt string) error {
		if !strings.ContainsAny(stmt, "#@") && leadKeyword(stmt) != "USE" {
			return nil
		}
		if bind == nil {
			bind = binderFor(ctx, b, ts)
		}
		return bind(stmt)
	})
}

// bindError is err when it is a name or a column that is not there, the errors SQL Server finds as it binds a statement to a table; any other (the statement may well run once the batch has made what it names) is nothing yet.
func bindError(err error) error {
	switch errorNumber(err) {
	case 207, 209, 4104:
		return err
	}
	return nil
}

// bindStatement binds one statement to the shadow: a USE of a database that is not there is Msg 911, a table variable is made there, a query is described against it, an INSERT is read for its columns and its source, and an UPDATE or DELETE of a # table runs on the shadow's tables, which hold no row; the rest bind to nothing a # table has.
func bindStatement(ctx context.Context, b tds.Backend, stmt string) error {
	switch leadKeyword(stmt) {
	case "USE":
		if db, ok := parseUse(stmt); ok {
			return unknownDatabase(ctx, b, db)
		}
	case "CREATE":
		if f := strings.Fields(stmt); len(f) > 2 && strings.EqualFold(f[1], "TABLE") && isVariableTable(strings.Trim(f[2], "[]\"")) {
			_, _, _ = queryOne(ctx, b, stmt)
		}
	case "SELECT", "WITH":
		text := stmt
		if _, rest, into := batch.SelectInto(stmt); into {
			text = rest
		}
		return bindQuery(ctx, b, text)
	case "INSERT":
		return bindInsert(ctx, b, stmt)
	case "UPDATE", "DELETE":
		_, _, _, err := execTempModify(ctx, b, stmt)
		return bindError(err)
	}
	return nil
}

// bindQuery describes a query against the shadow: it reads no row.
func bindQuery(ctx context.Context, b tds.Backend, text string) error {
	rs, _, err := queryOne(withDescribe(ctx), b, text)
	if rs != nil {
		_ = rs.Close()
	}
	return bindError(err)
}

// bindInsert reads `INSERT [INTO] #t [(columns)] SELECT ...`: a column the table has not is Msg 207 (a table that is not there yet is bound when the batch makes it), and the SELECT binds as a query does.
func bindInsert(ctx context.Context, b tds.Backend, stmt string) error {
	s := tempStoreFrom(ctx)
	rest := strings.TrimSpace(strings.TrimSpace(stmt)[len("INSERT"):])
	if hasWordPrefix(rest, "INTO") {
		rest = strings.TrimSpace(rest[len("INTO"):])
	}
	name, after := firstToken(rest)
	t, there := s.get(name)
	after = strings.TrimSpace(after)
	if strings.HasPrefix(after, "(") {
		end := matchParen(after)
		if end <= 0 {
			return nil
		}
		for _, c := range splitTopList(after[1:end]) {
			if bare := bareColumn(c); there && !t.hasColumn(bare) {
				return &numberedError{207, "Invalid column name '" + bare + "'."}
			}
		}
		after = strings.TrimSpace(after[end+1:])
	}
	if hasWordPrefix(after, "SELECT") {
		return bindQuery(ctx, b, after)
	}
	return nil
}

func (t *tempTable) hasColumn(name string) bool {
	for _, c := range t.cols {
		if strings.EqualFold(c.Name, name) {
			return true
		}
	}
	return false
}
