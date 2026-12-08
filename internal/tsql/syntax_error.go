// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"errors"
	"strings"
)

// syntaxError is SQL Server's error 102 for a token the grammar does not accept, and error 156 where that token is a reserved keyword.
type syntaxError struct {
	near    string
	keyword bool
	pos     int // the index of the token the parser stopped at
}

func (e *syntaxError) Error() string {
	if e.keyword {
		return "Incorrect syntax near the keyword '" + e.near + "'."
	}
	return "Incorrect syntax near '" + e.near + "'."
}

func (e *syntaxError) SQLNumber() int {
	if e.keyword {
		return 156
	}
	return 102
}

// syntaxNear is the error for the token the parser is looking at; at the end of the text SQL Server names the last token, as error 102 whatever the token is.
func (p *parser) syntaxNear() error {
	t := p.peek()
	end := t.kind == tEOF && p.pos > 0
	if end {
		t = p.toks[p.pos-1]
	}
	near := t.text
	if t.kind == tNumber && len(near) > 2 && strings.EqualFold(near[:2], "0x") { // SQL Server shows a hex literal in lower case, with an even count of digits
		near = "0x" + strings.Repeat("0", len(near)%2) + strings.ToLower(near[2:])
	}
	if t.kind == tOp && len(near) == 2 { // SQL Server reads != <> <= >= as two tokens: the error names the first, or the last when the text ends there
		near = near[:1]
		if end {
			near = t.text[1:]
		}
	}
	e := &syntaxError{near: near, keyword: !end && t.kind != tString && t.kind != tBad && t.kind != tOpenText && reservedWords[strings.ToUpper(t.text)], pos: p.pos}
	if t.kind == tOpenText && p.tail != nil {
		return &errorList{list: []error{p.tail, e}, tail: true}
	}
	return e
}

// sqlError is a message SQL Server raises under its own number.
type sqlError struct {
	number int
	msg    string
}

func (e *sqlError) Error() string  { return e.msg }
func (e *sqlError) SQLNumber() int { return e.number }

// errorList is the errors SQL Server sends for one statement: the first is the statement's error and the rest follow it on the wire; tail marks a list that holds the lexer's own error.
type errorList struct {
	list []error
	tail bool
}

func (e *errorList) Error() string { return e.list[0].Error() }
func (e *errorList) Unwrap() error { return e.list[0] }
func (e *errorList) SQLNumber() int {
	var n interface{ SQLNumber() int }
	if errors.As(e.list[0], &n) {
		return n.SQLNumber()
	}
	return 0
}
func (e *errorList) Following() []error { return e.list[1:] }

// withTail adds the lexer's error to the parser's: SQL Server reports a syntax error before the text it could not read, and the unclosed text alone where the statement read through to it.
func withTail(err, tail error) error {
	switch {
	case tail == nil:
		return err
	case err == nil:
		return tail
	}
	if l, ok := err.(*errorList); ok && l.tail {
		return err
	}
	return &errorList{list: []error{err, tail}}
}

// reservedWords are the words T-SQL reserves, which SQL Server names as keywords in its syntax errors.
var reservedWords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`ADD ALL ALTER AND ANY AS ASC AUTHORIZATION BACKUP BEGIN BETWEEN BREAK BROWSE BULK BY CASCADE CASE CHECK
CHECKPOINT CLOSE CLUSTERED COALESCE COLLATE COLUMN COMMIT COMPUTE CONSTRAINT CONTAINS CONTAINSTABLE CONTINUE CONVERT CREATE CROSS CURRENT
CURRENT_DATE CURRENT_TIME CURRENT_TIMESTAMP CURRENT_USER CURSOR DATABASE DBCC DEALLOCATE DECLARE DEFAULT DELETE DENY DESC DISK DISTINCT
DISTRIBUTED DOUBLE DROP DUMP ELSE END ERRLVL ESCAPE EXCEPT EXEC EXECUTE EXISTS EXIT EXTERNAL FETCH FILE FILLFACTOR FOR FOREIGN FREETEXT
FREETEXTTABLE FROM FULL FUNCTION GOTO GRANT GROUP HAVING HOLDLOCK IDENTITY IDENTITY_INSERT IDENTITYCOL IF IN INDEX INNER INSERT INTERSECT INTO
IS JOIN KEY KILL LEFT LIKE LINENO LOAD MERGE NATIONAL NOCHECK NONCLUSTERED NOT NULL NULLIF OF OFF OFFSETS ON OPEN OPENDATASOURCE OPENQUERY
OPENROWSET OPENXML OPTION OR ORDER OUTER OVER PERCENT PIVOT PLAN PRECISION PRIMARY PRINT PROC PROCEDURE PUBLIC RAISERROR READ READTEXT
RECONFIGURE REFERENCES REPLICATION RESTORE RESTRICT RETURN REVERT REVOKE RIGHT ROLLBACK ROWCOUNT ROWGUIDCOL RULE SAVE SCHEMA SECURITYAUDIT
SELECT SEMANTICKEYPHRASETABLE SEMANTICSIMILARITYDETAILSTABLE SEMANTICSIMILARITYTABLE SESSION_USER SET SETUSER SHUTDOWN SOME STATISTICS
SYSTEM_USER TABLE TABLESAMPLE TEXTSIZE THEN TO TOP TRAN TRANSACTION TRIGGER TRUNCATE TRY_CONVERT TSEQUAL UNION UNIQUE UNPIVOT UPDATE UPDATETEXT
USE USER VALUES VARYING VIEW WAITFOR WHEN WHERE WHILE WITH WRITETEXT`) {
		m[w] = true
	}
	return m
}()

// Reserved is whether SQL Server names the word as a keyword in its syntax errors.
func Reserved(word string) bool { return reservedWords[strings.ToUpper(word)] }
