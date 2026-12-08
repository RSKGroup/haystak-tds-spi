// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import "github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"

// Prebind reads a batch the way SQL Server reads it before it runs a statement: every statement of every branch (both arms of an IF, the body of a WHILE, the body and the CATCH of a TRY) is handed to bind in the order of the text, a condition or a value as the query that answers it, and the variables of the batch as the NULL of their type. bind answers the error SQL Server finds for the statement; the first one is Prebind's. A batch that does not parse is the run's to refuse.
func Prebind(sql string, bind func(stmt string) error) error {
	blk, err := parse(sql)
	if err != nil {
		return nil
	}
	sc := &scope{vars: map[string]string{}, types: map[string]string{}}
	return bindStmt(blk, sc, bind)
}

func bindStmt(s Stmt, sc *scope, bind func(string) error) error {
	switch n := s.(type) {
	case *Block:
		for _, inner := range n.Stmts {
			if err := bindStmt(inner, sc, bind); err != nil {
				return err
			}
		}
	case *Raw:
		if q, _, ok := assignQuery(n.SQL, sc); ok {
			return bind(subst(q, sc))
		}
		if toks := lex(n.SQL); len(toks) > 0 && eqKw(toks[0], "UPDATE") && updatesVariable(toks, 0) {
			return nil // an UPDATE that sets a variable (SET @v = column) is read when it runs: a variable on the left of its SET is no value to put in the text
		}
		return bind(subst(n.SQL, sc))
	case *Declare:
		for _, v := range n.Vars {
			if cols, ok := batch.TableColumns(v.typ); ok {
				sc.vars[v.name] = batch.TableName(v.name)
				if err := bind("CREATE TABLE " + sc.vars[v.name] + " " + cols); err != nil {
					return err
				}
				continue
			}
			sc.vars[v.name] = nullLiteralForType(v.typ)
			sc.types[v.name] = v.typ
			if v.init != "" {
				if err := bind("SELECT (" + subst(declaredExpr(v.init, v.typ), sc) + ")"); err != nil {
					return err
				}
			}
		}
	case *Set:
		return bind("SELECT (" + subst(declaredExpr(n.Expr, sc.types[n.Name]), sc) + ")")
	case *If:
		if err := bind("SELECT CASE WHEN (" + subst(n.Cond, sc) + ") THEN 1 ELSE 0 END"); err != nil {
			return err
		}
		if err := bindStmt(n.Then, sc, bind); err != nil {
			return err
		}
		if n.Else != nil {
			return bindStmt(n.Else, sc, bind)
		}
	case *While:
		if err := bind("SELECT CASE WHEN (" + subst(n.Cond, sc) + ") THEN 1 ELSE 0 END"); err != nil {
			return err
		}
		return bindStmt(n.Body, sc, bind)
	case *Try:
		if err := bindStmt(n.Body, sc, bind); err != nil {
			return err
		}
		return bindStmt(n.Catch, sc, bind)
	}
	return nil
}
