// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/sqlerr"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// SQL Server compiles a whole batch before it runs a statement of it, so a syntax error anywhere in it answers alone and nothing before it ran. A batch that changes data is read in full here first, so the statements ahead of a typo are not applied and left behind the error.

// changesData is whether a statement of the batch writes: the only batches that need the whole text read before the first statement runs.
func changesData(stmts []string) bool {
	for _, st := range stmts {
		switch leadKeyword(st) {
		case "INSERT", "UPDATE", "DELETE", "MERGE", "TRUNCATE":
			return true
		}
	}
	return false
}

// syntaxFirst is the first syntax error of the statements of a batch that writes, found without running any of them; a statement the parser reads and finds well formed, and one that something other than the parser runs, pass.
func syntaxFirst(ctx context.Context, b tds.Backend, stmts []string) error {
	if !changesData(stmts) {
		return nil
	}
	_, keyed := b.(tds.KeyedWriter)
	first := true
	for _, st := range stmts {
		if st == "" || st == batch.RowCountMark || len(batch.StripComments(st)) == 0 {
			continue
		}
		err := statementSyntax(st, keyed, first)
		first = false
		if err != nil && sqlerr.Parse(err) {
			setLastError(ctx, err)
			return err
		}
	}
	return nil
}

// statementSyntax parses a statement the way the session runs it: a write by the write parser, a SELECT by the query parser, and a word that begins no statement SQL Server knows as a query too, except at the head of a batch where it is the name of a procedure.
func statementSyntax(stmt string, keyed, first bool) error {
	switch lead := leadKeyword(stmt); lead {
	case "INSERT", "UPDATE", "DELETE":
		if strings.ContainsAny(stmt, "#@") { // a session table or a table variable is written by its own parser
			return nil
		}
		parse := tsql.ParseWrite
		if keyed {
			parse = tsql.ParseWriteKeyed
		}
		if _, isWrite, err := parse(stmt); isWrite {
			return err
		}
	case "SELECT", "WITH":
		if _, _, into := batch.SelectInto(stmt); !into {
			_, err := tsql.Parse(stmt)
			return err
		}
	case "":
	default:
		if !first && !beginsAStatement[lead] {
			_, err := tsql.Parse(stmt)
			return err
		}
	}
	return nil
}

// beginsAStatement are the words a T-SQL statement can begin with, other than the query and the writes the parsers read above; each is run by its own handler.
var beginsAStatement = map[string]bool{
	"ALTER": true, "BACKUP": true, "BEGIN": true, "BREAK": true, "BULK": true, "CHECKPOINT": true, "CLOSE": true, "COMMIT": true,
	"CONTINUE": true, "CREATE": true, "DBCC": true, "DEALLOCATE": true, "DECLARE": true, "DENY": true, "DISABLE": true, "DROP": true,
	"ELSE": true, "ENABLE": true, "END": true, "EXEC": true, "EXECUTE": true, "FETCH": true, "GOTO": true, "GRANT": true, "IF": true,
	"KILL": true, "MERGE": true, "OPEN": true, "PRINT": true, "RAISERROR": true, "READTEXT": true, "RECONFIGURE": true, "RESTORE": true,
	"RETURN": true, "REVERT": true, "REVOKE": true, "ROLLBACK": true, "SAVE": true, "SET": true, "SETUSER": true, "SHUTDOWN": true,
	"THROW": true, "TRUNCATE": true, "UPDATETEXT": true, "USE": true, "WAITFOR": true, "WHILE": true, "WRITETEXT": true,
}
