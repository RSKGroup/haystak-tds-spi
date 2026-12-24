// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// SQL Server binds a batch to the tables that are there before it runs a statement: a column that an existing table lacks is Msg 207 and nothing of the batch runs, while a table that is not there yet is bound when its statement is reached, so the statements before it have run. tableBinder is that reading for the tables of the backend, made for a batch that writes.

// tableBinder binds the statements of one batch to the backend's tables as they are when the batch is read. It asks a table for its columns once, as a describing read that reads no record.
type tableBinder struct {
	ctx    context.Context
	b      tds.Backend
	keyed  bool
	tables map[string][]catalog.Column
	moved  bool // a USE was read: the statements after it are bound in a database this binder has not read
}

// plainBinder is the binder of a batch that writes to the tables of the backend; nil for a batch that only reads, which answers as it did.
func (s *Session) plainBinder(ctx context.Context, stmts []string) func(string) error {
	if s.fmtOnly || !changesData(stmts) {
		return nil
	}
	_, keyed := s.b.(tds.KeyedWriter)
	t := &tableBinder{ctx: ctx, b: s.b, keyed: keyed, tables: map[string][]catalog.Column{}}
	return t.bind
}

// bind is the bind error of one statement, if the tables it names are there and lack a column it names; a table that is not there, a form the toolkit does not read and anything that is not a bind error is for the statement to find when it runs.
func (t *tableBinder) bind(stmt string) error {
	if t.moved || namesASessionTable(stmt) {
		return nil
	}
	switch leadKeyword(stmt) {
	case "USE":
		t.moved = true
	case "SELECT", "WITH":
		text := stmt
		if _, rest, into := batch.SelectInto(stmt); into {
			text = rest
		}
		return bindQuery(t.ctx, t.b, text)
	case "INSERT", "UPDATE", "DELETE":
		parse := tsql.ParseWrite
		if t.keyed {
			parse = tsql.ParseWriteKeyed
		}
		w, isWrite, err := parse(stmt)
		if !isWrite || err != nil {
			return nil
		}
		return t.write(stmt, w)
	}
	return nil
}

func (t *tableBinder) write(stmt string, w *tds.WriteStmt) error {
	switch {
	case w.Insert != nil:
		cols := t.columnsOf(w.Insert.Database, w.Insert.Schema, w.Insert.Table)
		return lacking(cols, w.Insert.Columns)
	case w.Update != nil:
		cols := t.columnsOf(w.Update.Database, w.Update.Schema, w.Update.Table)
		if cols == nil {
			return nil
		}
		if err := t.where(stmt, cols); err != nil {
			return err
		}
		set := make([]string, len(w.Update.Assignments))
		for i, a := range w.Update.Assignments {
			set[i] = a.Column
		}
		return lacking(cols, set)
	case w.Delete != nil:
		cols := t.columnsOf(w.Delete.Database, w.Delete.Schema, w.Delete.Table)
		if cols == nil {
			return nil
		}
		return t.where(stmt, cols)
	}
	return nil
}

// where binds the WHERE of an UPDATE or DELETE as the read of the keys it runs does, without reading a record.
func (t *tableBinder) where(stmt string, cols []catalog.Column) error {
	again := func() *tds.Query {
		q, err := tsql.MatchQuery(stmt, cols[0].Name)
		if err != nil {
			return nil
		}
		return q
	}
	q := again()
	if q == nil {
		return nil
	}
	rs, err := runMatch(withDescribe(t.ctx), t.b, q, again)
	if rs != nil {
		_ = rs.Close()
	}
	return bindError(err)
}

// columnsOf is the columns of a table of the backend, read once; nil where the table is not there for this person or cannot be read.
func (t *tableBinder) columnsOf(db, schema, table string) []catalog.Column {
	key := strings.ToLower(db + "\x00" + schema + "\x00" + table)
	if cols, ok := t.tables[key]; ok {
		return cols
	}
	var cols []catalog.Column
	rs, _, err := queryOne(withDescribe(t.ctx), t.b, "SELECT * FROM "+qualifiedName(db, schema, table))
	if rs != nil {
		if err == nil {
			cols = append(cols, rs.Columns()...)
		}
		_ = rs.Close()
	}
	t.tables[key] = cols
	return cols
}

func qualifiedName(db, schema, table string) string {
	quote := func(s string) string { return "[" + strings.ReplaceAll(s, "]", "]]") + "]" }
	switch {
	case db != "" && schema != "":
		return quote(db) + "." + quote(schema) + "." + quote(table)
	case db != "":
		return quote(db) + ".." + quote(table)
	case schema != "":
		return quote(schema) + "." + quote(table)
	}
	return quote(table)
}

// lacking is Msg 207 for the first of names that the columns do not have; nothing for a table that is not there.
func lacking(cols []catalog.Column, names []string) error {
	if cols == nil {
		return nil
	}
	for _, n := range names {
		bare := strings.Trim(n, "[]\"")
		found := false
		for _, c := range cols {
			if strings.EqualFold(c.Name, bare) {
				found = true
				break
			}
		}
		if !found {
			return &numberedError{207, "Invalid column name '" + bare + "'."}
		}
	}
	return nil
}

// namesASessionTable is whether a statement names a # table or an @ variable outside its string literals: those are bound against the session's own tables.
func namesASessionTable(stmt string) bool {
	stmt = batch.StripComments(stmt)
	in := false
	for i := 0; i < len(stmt); i++ {
		switch c := stmt[i]; {
		case c == '\'':
			in = !in
		case !in && (c == '#' || c == '@'):
			return true
		}
	}
	return false
}
