// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import "errors"

// shiftsBeforeReport is how many tokens of a new statement SQL Server reads before it reports an error in it; an error sooner than that is the wreckage of the one before.
const shiftsBeforeReport = 3

// withNotTerminated is error 319, which SQL Server raises where a WITH starts a statement that follows one with no semicolon.
var withNotTerminated = &sqlError{319, "Incorrect syntax near the keyword 'with'. If this statement is a common table expression, an xmlnamespaces clause or a change tracking context clause, the previous statement must be terminated with a semicolon."}

// following is the errors SQL Server sends after the syntax error at token from: it drops the statement, starts a new one at the next SELECT, WITH or parenthesis, and reports the errors it meets once it has read three tokens since the last error. A statement that ends where another can start is followed by that one.
func (p *parser) following(from int) []error {
	var out []error
	i, shifted := from, 0
	for {
		k := p.nextStart(i)
		if k < 0 {
			return out
		}
		sub := &parser{toks: p.toks[k:], more: true}
		read := 0
		if sub.isKeyword("WITH") {
			out = append(out, withNotTerminated)
			read, shifted = 1, 0
		}
		_, err := sub.queryBody()
		var se *syntaxError
		switch {
		case err == nil:
			if sub.peek().kind == tEOF {
				return out
			}
			shifted += sub.pos - read
			i = k + sub.pos
		case !errors.As(err, &se):
			return out
		case shifted+se.pos-read >= shiftsBeforeReport:
			out = append(out, se)
			i, shifted = k+se.pos, 0
		default:
			i, shifted = k+max(se.pos, 1), 0
		}
	}
}

// nextStart is the index of the first token from i on that can start a statement, or -1.
func (p *parser) nextStart(i int) int {
	for ; i < len(p.toks); i++ {
		if startsStatement(p.toks[i]) {
			return i
		}
	}
	return -1
}

// startsStatement is whether a token can start a statement.
func startsStatement(t token) bool {
	return t.kind == tLParen || t.kind == tKeyword && (t.isWord("SELECT") || t.isWord("WITH"))
}
