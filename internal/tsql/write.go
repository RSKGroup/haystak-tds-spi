// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"fmt"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// ParseWrite parses INSERT/UPDATE/DELETE/CREATE/DROP. ok=false means it is not a write statement
// (the caller should try the SELECT path); ok=true with a non-nil error means a malformed write.
func ParseWrite(sql string) (*tds.WriteStmt, bool, error) {
	st, ok, _, err := parseWrite(sql, false)
	return st, ok, err
}

// ParseWriteKeyed is ParseWrite for a backend that takes the keys of the records a WHERE reaches: an UPDATE or DELETE carries its whole WHERE in Expr, with every operator a SELECT takes, where ParseWrite reads plain comparisons joined by AND only.
func ParseWriteKeyed(sql string) (*tds.WriteStmt, bool, error) {
	st, ok, _, err := parseWrite(sql, true)
	return st, ok, err
}

// MatchQuery is the SELECT of key from the table an UPDATE or DELETE names under its WHERE, which finds the records the statement reaches; nil for a statement that is neither.
func MatchQuery(sql, key string) (*tds.Query, error) {
	st, ok, target, err := parseWrite(sql, true)
	if !ok || err != nil || target == nil {
		return nil, err
	}
	target.Select = []tds.SelectItem{{Column: key}}
	switch {
	case st.Update != nil:
		target.Where = st.Update.Expr
	case st.Delete != nil:
		target.Where = st.Delete.Expr
	default:
		return nil, nil
	}
	return target, nil
}

func parseWrite(sql string, keyed bool) (*tds.WriteStmt, bool, *tds.Query, error) {
	toks, tail := lex(sql)
	p := &parser{toks: toks, tail: tail, keyedWhere: keyed}
	st, ok, perr := p.parseWrite()
	if ok && perr == nil {
		// The SELECT path has required this since it was written. Without it here, an unconsumed
		// clause left the WHERE unparsed and the write silently widened to the whole table.
		if t := p.peek(); t.kind != tEOF {
			return nil, true, nil, fmt.Errorf("tsql: unexpected %q after write statement; this form is not supported", t.text)
		}
	}
	if ok {
		perr = withTail(perr, tail)
	}
	return st, ok, p.target, perr
}

// DropTableList reads DROP TABLE name [, name ...] and answers the table part of each name; ok is false where the statement is not one.
func DropTableList(sql string) ([]string, bool) {
	toks, tail := lex(sql)
	p := &parser{toks: toks, tail: tail}
	if !p.isKeyword("DROP") {
		return nil, false
	}
	p.next()
	if !p.isKeyword("TABLE") {
		return nil, false
	}
	p.next()
	var names []string
	for {
		_, _, tbl, err := p.tableName()
		if err != nil {
			return nil, false
		}
		names = append(names, tbl)
		if p.peek().kind != tComma {
			break
		}
		p.next()
	}
	if p.peek().kind != tEOF {
		return nil, false
	}
	return names, true
}

func (p *parser) parseWrite() (*tds.WriteStmt, bool, error) {
	switch {
	case p.isKeyword("INSERT"):
		ins, err := p.parseInsert()
		return &tds.WriteStmt{Insert: ins}, true, err
	case p.isKeyword("UPDATE"):
		up, err := p.parseUpdate()
		return &tds.WriteStmt{Update: up}, true, err
	case p.isKeyword("DELETE"):
		del, err := p.parseDelete()
		return &tds.WriteStmt{Delete: del}, true, err
	case p.isKeyword("CREATE"):
		p.next()
		if p.isKeyword("TABLE") {
			p.next()
			t, err := p.parseTableDef()
			return &tds.WriteStmt{CreateTable: t}, true, err
		}
		if p.isKeyword("DATABASE") {
			p.next()
			name, _ := p.qualifiedName()
			return &tds.WriteStmt{CreateDB: name}, true, nil
		}
		return nil, true, p.syntaxNear()
	case p.isKeyword("DROP"):
		p.next()
		if p.isKeyword("TABLE") {
			p.next()
			_, _, tbl, err := p.tableName()
			return &tds.WriteStmt{DropTable: tbl}, true, err
		}
		if p.isKeyword("DATABASE") {
			p.next()
			name, _ := p.qualifiedName()
			return &tds.WriteStmt{DropDB: name}, true, nil
		}
		return nil, true, p.syntaxNear()
	case p.isKeyword("ALTER"):
		p.next()
		if err := p.expectKeyword("TABLE"); err != nil {
			return nil, true, err
		}
		a, err := p.parseAlter()
		return &tds.WriteStmt{Alter: a}, true, err
	}
	return nil, false, nil
}

func (p *parser) parseInsert() (*tds.Insert, error) {
	p.next() // INSERT
	if p.isKeyword("INTO") {
		p.next() // INTO is optional in T-SQL
	}
	db, sch, tbl, err := p.tableName()
	if err != nil {
		return nil, err
	}
	ins := &tds.Insert{Database: db, Schema: sch, Table: tbl}
	if p.peek().kind == tLParen {
		p.next()
		cols, err := p.identList()
		if err != nil {
			return nil, err
		}
		ins.Columns = cols
		if p.peek().kind != tRParen {
			return nil, p.syntaxNear()
		}
		p.next()
	}
	if p.peekIs("OUTPUT") {
		p.next()
		out, err := p.insertedList()
		if err != nil {
			return nil, err
		}
		ins.Output = out
	}
	if err := p.expectKeyword("VALUES"); err != nil {
		return nil, err
	}
	for {
		if p.peek().kind != tLParen {
			return nil, p.syntaxNear()
		}
		p.next()
		vals, err := p.literalList()
		if err != nil {
			return nil, err
		}
		if p.peek().kind != tRParen {
			return nil, p.syntaxNear()
		}
		p.next()
		ins.Rows = append(ins.Rows, vals)
		if p.peek().kind == tComma {
			p.next()
			continue
		}
		break
	}
	return ins, nil
}

func (p *parser) parseUpdate() (*tds.Update, error) {
	p.next() // UPDATE
	db, sch, tbl, err := p.tableName()
	if err != nil {
		return nil, err
	}
	written := p.written
	// Hints are no-ops but must be CONSUMED: leaving them made isKeyword("WHERE") false, so the
	// predicate was dropped and the write widened to every row.
	if err := p.tableHints(hintSource{write: true}); err != nil {
		return nil, err
	}
	up := &tds.Update{Database: db, Schema: sch, Table: tbl}
	p.target = &tds.Query{Database: db, Schema: sch, Table: tbl, Written: written}
	if err := p.expectKeyword("SET"); err != nil {
		return nil, err
	}
	for {
		col, ok := p.qualifiedName()
		if !ok {
			return nil, p.syntaxNear()
		}
		if p.peek().kind != tOp || p.peek().text != "=" {
			return nil, p.syntaxNear()
		}
		p.next()
		val, err := p.literal()
		if err != nil {
			return nil, err
		}
		up.Assignments = append(up.Assignments, tds.Assignment{Column: col, Value: val})
		if p.peek().kind == tComma {
			p.next()
			continue
		}
		break
	}
	if p.isKeyword("WHERE") {
		p.next()
		if p.keyedWhere {
			e, err := p.orExpr()
			if err != nil {
				return nil, err
			}
			up.Expr = e
			return up, nil
		}
		preds, err := p.simpleWhere()
		if err != nil {
			return nil, err
		}
		up.Where = preds
	}
	return up, nil
}

func (p *parser) parseDelete() (*tds.Delete, error) {
	p.next() // DELETE
	if err := p.expectKeyword("FROM"); err != nil {
		return nil, err
	}
	db, sch, tbl, err := p.tableName()
	if err != nil {
		return nil, err
	}
	written := p.written
	if err := p.tableHints(hintSource{write: true}); err != nil {
		return nil, err
	}
	del := &tds.Delete{Database: db, Schema: sch, Table: tbl}
	p.target = &tds.Query{Database: db, Schema: sch, Table: tbl, Written: written}
	if p.isKeyword("WHERE") {
		p.next()
		if p.keyedWhere {
			e, err := p.orExpr()
			if err != nil {
				return nil, err
			}
			del.Expr = e
			return del, nil
		}
		preds, err := p.simpleWhere()
		if err != nil {
			return nil, err
		}
		del.Where = preds
	}
	return del, nil
}

func (p *parser) parseTableDef() (*catalog.Table, error) {
	_, _, tbl, err := p.tableName()
	if err != nil {
		return nil, err
	}
	t := &catalog.Table{Name: tbl}
	if p.peek().kind != tLParen {
		return nil, p.syntaxNear()
	}
	p.next()
	for {
		if p.tableConstraint() {
			p.skipConstraint()
			if p.peek().kind == tComma {
				p.next()
				continue
			}
			break
		}
		col, ok := p.qualifiedName()
		if !ok {
			return nil, p.syntaxNear()
		}
		colDef := catalog.Column{Name: col, Type: sqlTypeToKind("")}
		if p.isKeyword("AS") {
			p.next()
		} else {
			typ, err := p.typeName()
			if err != nil {
				return nil, err
			}
			colDef.Type = sqlTypeToKind(typ)
		}
		p.parseColumnConstraints(&colDef)
		t.Columns = append(t.Columns, colDef)
		if p.peek().kind == tComma {
			p.next()
			continue
		}
		break
	}
	if p.peek().kind != tRParen {
		return nil, p.syntaxNear()
	}
	p.next()
	return t, p.tableOptions()
}

// tableConstraint is whether the next part of a column list is a constraint or an index of the table, which a column cannot be named for.
func (p *parser) tableConstraint() bool {
	t := p.peek()
	if t.kind != tIdent || t.quoted {
		return false
	}
	switch strings.ToUpper(t.text) {
	case "CONSTRAINT", "PRIMARY", "UNIQUE", "CHECK", "FOREIGN", "INDEX":
		return true
	}
	return false
}

// skipConstraint consumes a part of a column list to the comma or the parenthesis that ends it.
func (p *parser) skipConstraint() {
	for {
		switch p.peek().kind {
		case tEOF, tComma, tRParen:
			return
		case tLParen:
			if p.skipParenGroup() != nil {
				return
			}
		default:
			p.next()
		}
	}
}

// tableOptions consumes what follows the column list of a CREATE TABLE: ON <filegroup or scheme (column)>, TEXTIMAGE_ON, FILESTREAM_ON, WITH (...) and AS NODE or EDGE, none of which changes a table that is not placed on storage.
func (p *parser) tableOptions() error {
	for {
		switch {
		case p.peekIs("ON") || p.peekIs("TEXTIMAGE_ON") || p.peekIs("FILESTREAM_ON"):
			p.next()
			if p.peek().kind == tEOF || p.peek().kind == tLParen {
				return p.syntaxNear()
			}
			p.next()
			if p.peek().kind == tLParen {
				if err := p.skipParenGroup(); err != nil {
					return err
				}
			}
		case p.peekIs("WITH") && p.peekN(1).kind == tLParen:
			p.next()
			if err := p.skipParenGroup(); err != nil {
				return err
			}
		case p.peekIs("AS") && (p.peekN(1).isWord("NODE") || p.peekN(1).isWord("EDGE")):
			p.next()
			p.next()
		default:
			return nil
		}
	}
}

// parseColumnConstraints consumes trailing column options (NULL/NOT NULL, COLLATE, DEFAULT, …) to the next comma or ')'.
func (p *parser) parseColumnConstraints(col *catalog.Column) {
	for {
		t := p.peek()
		if t.kind == tComma || t.kind == tRParen || t.kind == tEOF {
			return
		}
		switch strings.ToUpper(t.text) {
		case "NOT":
			p.next()
			if strings.EqualFold(p.peek().text, "NULL") {
				p.next()
			}
			col.Type.Nullable = false
		case "NULL":
			p.next()
			col.Type.Nullable = true
		case "COLLATE":
			p.next()
			p.next() // collation name
		default:
			if t.kind == tLParen {
				_ = p.skipParenGroup()
			} else {
				p.next()
			}
		}
	}
}

func (p *parser) parseAlter() (*tds.AlterTable, error) {
	_, _, tbl, err := p.tableName()
	if err != nil {
		return nil, err
	}
	a := &tds.AlterTable{Table: tbl}
	switch {
	case p.isKeyword("ADD"):
		p.next()
		if p.isKeyword("COLUMN") {
			p.next()
		}
		for {
			col, ok := p.qualifiedName()
			if !ok {
				return nil, p.syntaxNear()
			}
			typ, err := p.typeName()
			if err != nil {
				return nil, err
			}
			a.AddColumns = append(a.AddColumns, catalog.Column{Name: col, Type: sqlTypeToKind(typ)})
			if p.peek().kind == tComma {
				p.next()
				continue
			}
			break
		}
	case p.isKeyword("DROP"):
		p.next()
		if p.isKeyword("COLUMN") {
			p.next()
		}
		for {
			col, ok := p.qualifiedName()
			if !ok {
				return nil, p.syntaxNear()
			}
			a.DropColumns = append(a.DropColumns, col)
			if p.peek().kind == tComma {
				p.next()
				continue
			}
			break
		}
	default:
		return nil, p.syntaxNear()
	}
	return a, nil
}

func (p *parser) simpleWhere() ([]tds.Predicate, error) {
	var preds []tds.Predicate
	for {
		col, ok := p.qualifiedName()
		if !ok {
			return nil, p.syntaxNear()
		}
		cs, err := p.optCollate()
		if err != nil {
			return nil, err
		}
		opTok := p.peek()
		if opTok.kind != tOp {
			return nil, p.syntaxNear()
		}
		p.next()
		op, err := mapOp(opTok.text)
		if err != nil {
			return nil, err
		}
		val, err := p.literal()
		if err != nil {
			return nil, err
		}
		rcs, err := p.optCollate()
		if err != nil {
			return nil, err
		}
		preds = append(preds, tds.Predicate{Column: col, Op: op, Value: val, CaseSensitive: cs || rcs})
		if p.isKeyword("AND") {
			p.next()
			continue
		}
		break
	}
	return preds, nil
}

func sqlTypeToKind(t string) types.Type {
	switch strings.ToUpper(t) {
	case "INT", "INTEGER", "SMALLINT", "TINYINT":
		return types.Type{Kind: types.Int32}
	case "BIGINT":
		return types.Type{Kind: types.Int64}
	case "BIT":
		return types.Type{Kind: types.Bool}
	case "FLOAT":
		return types.Type{Kind: types.Float64}
	case "REAL":
		return types.Type{Kind: types.Float64, Name: "real"}
	case "DECIMAL", "NUMERIC":
		return types.Type{Kind: types.Decimal, Precision: 18, Scale: 2}
	case "MONEY":
		return types.Type{Kind: types.Decimal, Precision: 19, Scale: 4, Name: "money"}
	case "SMALLMONEY":
		return types.Type{Kind: types.Decimal, Precision: 10, Scale: 4, Name: "smallmoney"}
	case "DATE", "DATETIME", "DATETIME2", "TIME":
		return types.Type{Kind: types.Time}
	case "UNIQUEIDENTIFIER":
		return types.Type{Kind: types.UUID}
	case "VARBINARY", "BINARY":
		return types.Type{Kind: types.Bytes}
	}
	return types.Type{Kind: types.String, MaxLen: 255}
}

// insertedList reads the columns of an OUTPUT clause: inserted.name, [inserted].[name] or inserted.*, separated by commas.
func (p *parser) insertedList() ([]string, error) {
	var out []string
	for {
		if !p.peekIs("INSERTED") {
			return nil, p.syntaxNear()
		}
		p.next()
		if p.peek().kind != tDot {
			return nil, p.syntaxNear()
		}
		p.next()
		if p.peek().kind == tStar {
			p.next()
			out = append(out, "*")
		} else {
			if !p.identLike() {
				return nil, p.syntaxNear()
			}
			out = append(out, p.peek().text)
			p.next()
		}
		if p.peek().kind != tComma {
			return out, nil
		}
		p.next()
	}
}
