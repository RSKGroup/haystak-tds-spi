// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"fmt"
	"strings"
)

type tokKind int

const (
	tEOF tokKind = iota
	tIdent
	tKeyword
	tNumber
	tString
	tStar
	tComma
	tDot
	tColon
	tLParen
	tRParen
	tOp
)

type token struct {
	kind     tokKind
	text     string
	national bool // tString: written N'...'
}

var keywords = map[string]bool{
	"SELECT": true, "WITH": true, "DISTINCT": true, "TOP": true, "PERCENT": true, "FROM": true, "WHERE": true,
	"GROUP": true, "HAVING": true, "ORDER": true, "BY": true, "ASC": true, "DESC": true, "AS": true,
	"AND": true, "OR": true, "NOT": true, "IN": true, "LIKE": true, "EXISTS": true,
	"IS": true, "NULL": true, "BETWEEN": true,
	"JOIN": true, "INNER": true, "LEFT": true, "RIGHT": true, "FULL": true, "OUTER": true, "CROSS": true, "ON": true, "APPLY": true,
	"PIVOT": true, "UNPIVOT": true, "TABLESAMPLE": true,
	"OFFSET": true, "FETCH": true, "NEXT": true, "FIRST": true, "ROWS": true, "ROW": true, "ONLY": true,
	"CASE": true, "WHEN": true, "THEN": true, "ELSE": true, "END": true,
	"UNION": true, "ALL": true, "INTERSECT": true, "EXCEPT": true,
	"INSERT": true, "INTO": true, "VALUES": true, "UPDATE": true, "SET": true,
	"DELETE": true, "CREATE": true, "DROP": true, "TABLE": true, "DATABASE": true,
	"ALTER": true, "ADD": true, "COLUMN": true, "CURRENT_TIMESTAMP": true,
}

// nonReserved keywords also parse as identifiers (e.g. a column named first).
var nonReserved = map[string]bool{
	"FIRST": true, "NEXT": true, "ROW": true, "ROWS": true, "ONLY": true,
	"OFFSET": true, "FETCH": true, "ADD": true, "COLUMN": true, "VALUE": true, "APPLY": true,
	"PIVOT": true, "UNPIVOT": true, "TABLESAMPLE": true,
}

func lex(s string) ([]token, error) {
	var toks []token
	i, n := 0, len(s)
	for i < n {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '-' && i+1 < n && s[i+1] == '-':
			for i < n && s[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < n && s[i+1] == '*':
			i = skipBlockComment(s, i) // block comments nest in T-SQL
		case c == '*':
			toks = append(toks, token{kind: tStar, text: "*"})
			i++
		case c == ',':
			toks = append(toks, token{kind: tComma, text: ","})
			i++
		case c == '.' && i+1 < n && isDigit(s[i+1]) && (len(toks) == 0 || toks[len(toks)-1].kind != tIdent):
			j := i + 1
			for j < n && isDigit(s[j]) {
				j++
			}
			j = exponentEnd(s, j)
			toks = append(toks, token{kind: tNumber, text: s[i:j]})
			i = j
		case c == '.':
			toks = append(toks, token{kind: tDot, text: "."})
			i++
		case c == ':':
			toks = append(toks, token{kind: tColon, text: ":"})
			i++
		case c == '(':
			toks = append(toks, token{kind: tLParen, text: "("})
			i++
		case c == ')':
			toks = append(toks, token{kind: tRParen, text: ")"})
			i++
		case c == '=':
			toks = append(toks, token{kind: tOp, text: "="})
			i++
		case c == '+' || c == '-' || c == '/' || c == '%':
			toks = append(toks, token{kind: tOp, text: string(c)})
			i++
		case c == '&' || c == '|' || c == '^':
			toks = append(toks, token{kind: tOp, text: string(c)})
			i++
		case c == '<':
			switch {
			case i+1 < n && s[i+1] == '=':
				toks = append(toks, token{kind: tOp, text: "<="})
				i += 2
			case i+1 < n && s[i+1] == '>':
				toks = append(toks, token{kind: tOp, text: "<>"})
				i += 2
			default:
				toks = append(toks, token{kind: tOp, text: "<"})
				i++
			}
		case c == '>':
			if i+1 < n && s[i+1] == '=' {
				toks = append(toks, token{kind: tOp, text: ">="})
				i += 2
			} else {
				toks = append(toks, token{kind: tOp, text: ">"})
				i++
			}
		case c == '\'' || ((c == 'N' || c == 'n') && i+1 < n && s[i+1] == '\''):
			national := c != '\''
			if national {
				i++ // skip the N prefix on a national (Unicode) string literal
			}
			j := i + 1
			var b strings.Builder
			for j < n {
				if s[j] == '\'' {
					if j+1 < n && s[j+1] == '\'' {
						b.WriteByte('\'')
						j += 2
						continue
					}
					break
				}
				b.WriteByte(s[j])
				j++
			}
			if j >= n {
				return nil, fmt.Errorf("tsql: unterminated string literal")
			}
			toks = append(toks, token{kind: tString, text: b.String(), national: national})
			i = j + 1
		case c == '[':
			j := i + 1
			for j < n && s[j] != ']' {
				j++
			}
			if j >= n {
				return nil, fmt.Errorf("tsql: unterminated [identifier]")
			}
			toks = append(toks, token{kind: tIdent, text: s[i+1 : j]})
			i = j + 1
		case c == '"':
			j := i + 1
			for j < n && s[j] != '"' {
				j++
			}
			if j >= n {
				return nil, fmt.Errorf("tsql: unterminated quoted identifier")
			}
			toks = append(toks, token{kind: tIdent, text: s[i+1 : j]})
			i = j + 1
		case c == '@': // @@global
			j := i + 1
			for j < n && (s[j] == '@' || isIdentPart(s[j])) {
				j++
			}
			toks = append(toks, token{kind: tIdent, text: s[i:j]})
			i = j
		case isDigit(c):
			j := i
			if c == '0' && i+1 < n && (s[i+1] == 'x' || s[i+1] == 'X') {
				j = i + 2
				for j < n && isHexDigit(s[j]) {
					j++
				}
			} else {
				for j < n && (isDigit(s[j]) || s[j] == '.') {
					j++
				}
				j = exponentEnd(s, j)
			}
			toks = append(toks, token{kind: tNumber, text: s[i:j]})
			i = j
		case isIdentStart(c):
			j := i
			for j < n && isIdentPart(s[j]) {
				j++
			}
			word := s[i:j]
			if keywords[strings.ToUpper(word)] {
				toks = append(toks, token{kind: tKeyword, text: word}) // keep original case for keyword-as-identifier
			} else {
				toks = append(toks, token{kind: tIdent, text: word})
			}
			i = j
		default:
			return nil, fmt.Errorf("tsql: unexpected character %q", string(c))
		}
	}
	toks = append(toks, token{kind: tEOF, text: ""})
	return toks, nil
}

// exponentEnd is the end of an exponent (e or E, an optional sign and digits) that starts at j, or j when none does: a name that starts with e after a number is a name.
func exponentEnd(s string, j int) int {
	if j >= len(s) || (s[j] != 'e' && s[j] != 'E') {
		return j
	}
	k := j + 1
	if k < len(s) && (s[k] == '+' || s[k] == '-') {
		k++
	}
	if k >= len(s) || !isDigit(s[k]) {
		return j
	}
	for k < len(s) && isDigit(s[k]) {
		k++
	}
	return k
}

func isDigit(c byte) bool    { return c >= '0' && c <= '9' }
func isHexDigit(c byte) bool { return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') }
func isIdentStart(c byte) bool {
	return c == '_' || c == '#' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
func isIdentPart(c byte) bool { return isIdentStart(c) || isDigit(c) }

func skipBlockComment(s string, i int) int {
	depth := 0
	for i < len(s) {
		switch {
		case i+1 < len(s) && s[i] == '/' && s[i+1] == '*':
			depth++
			i += 2
		case i+1 < len(s) && s[i] == '*' && s[i+1] == '/':
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return i
}
