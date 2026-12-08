// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import "strings"

// tokKind classifies a control-batch token. Raw SQL is reassembled from token text, so the lexer keeps
// strings and [bracketed] names intact and never splits inside them.
type tokKind int

const (
	tWord   tokKind = iota // identifier or keyword
	tString                // '…' literal (text includes the quotes)
	tParenL
	tParenR
	tSemi
	tOther // any other run of punctuation/operators (=, >, +, etc.)
)

type tok struct {
	kind tokKind
	text string
	sp   bool // white space or a comment came before it
}

func lex(s string) []tok {
	var out []tok
	gap := false
	emit := func(k tokKind, text string) {
		out = append(out, tok{k, text, gap})
		gap = false
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
			gap = true
		case c == '-' && i+1 < len(s) && s[i+1] == '-':
			for i < len(s) && s[i] != '\n' {
				i++
			}
			gap = true
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			i = skipBlockComment(s, i) // block comments nest in T-SQL
			gap = true
		case c == '\'' || ((c == 'N' || c == 'n') && i+1 < len(s) && s[i+1] == '\''):
			start := i
			if c != '\'' {
				i++ // keep the national-literal N prefix with the string
			}
			j := i + 1
			for j < len(s) {
				if s[j] == '\'' {
					if j+1 < len(s) && s[j+1] == '\'' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			emit(tString, s[start:j])
			i = j
		case c == '[':
			j := i + 1
			for j < len(s) && s[j] != ']' {
				j++
			}
			if j < len(s) {
				j++
			}
			emit(tWord, s[i:j])
			i = j
		case c == '(':
			emit(tParenL, "(")
			i++
		case c == ')':
			emit(tParenR, ")")
			i++
		case c == ';':
			emit(tSemi, ";")
			i++
		case isNamePart(c) || c == '@' || c == '#':
			j := i
			for j < len(s) && (isNamePart(s[j]) || s[j] == '@' || s[j] == '#' || s[j] == '.') {
				j++
			}
			j = exponentEnd(s, i, j)
			emit(tWord, s[i:j])
			i = j
		default:
			j := i
			for j < len(s) && isOther(s[j]) {
				j++
			}
			if j == i {
				j++
			}
			emit(tOther, s[i:j])
			i = j
		}
	}
	return out
}

// exponentEnd is the end of the number that s[i:j] starts when it stops at the sign of an exponent: 1.5e+3 and 1e-5 are each one number, where 0x1e-5 and x1e-5 are a name and a minus.
func exponentEnd(s string, i, j int) int {
	if j >= len(s) || (s[j] != '+' && s[j] != '-') || j+1 >= len(s) || s[j+1] < '0' || s[j+1] > '9' {
		return j
	}
	if last := s[j-1]; last != 'e' && last != 'E' {
		return j
	}
	dots := 0
	for _, c := range []byte(s[i : j-1]) {
		switch {
		case c == '.':
			dots++
		case c < '0' || c > '9':
			return j
		}
	}
	if dots > 1 || j-1 == i { // two dots are no number, and the mark has to follow a digit
		return j
	}
	j++
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	return j
}

func isNamePart(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isOther(c byte) bool {
	switch c {
	case ' ', '\t', '\r', '\n', '\'', '[', '(', ')', ';', '@', '#':
		return false
	}
	return !isNamePart(c)
}

// stmtKeywords lead a statement; at paren depth 0 they bound a preceding raw-SQL run or condition.
var stmtKeywords = map[string]bool{
	"BEGIN": true, "END": true, "IF": true, "ELSE": true, "WHILE": true,
	"BREAK": true, "CONTINUE": true, "RETURN": true, "PRINT": true, "THROW": true,
	"RAISERROR": true, "GOTO": true, "WAITFOR": true, "DECLARE": true, "SET": true,
	"SELECT": true, "INSERT": true, "UPDATE": true, "DELETE": true, "EXEC": true,
	"EXECUTE": true, "WITH": true, "MERGE": true, "TRUNCATE": true, "CREATE": true,
	"DROP": true, "ALTER": true, "USE": true, "TRY": true, "CATCH": true,
	"COMMIT": true, "ROLLBACK": true, "SAVE": true,
}

func isStmtKeyword(t tok) bool {
	return t.kind == tWord && stmtKeywords[strings.ToUpper(t.text)]
}

func eqKw(t tok, kw string) bool {
	return t.kind == tWord && strings.EqualFold(t.text, kw)
}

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
