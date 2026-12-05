// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"strings"
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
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
	tMoney    // a currency symbol, spaces, a sign and a number, as in $5 or £ -.5
	tBad      // a character no token starts with
	tOpenText // a quoted string or name that runs to the end of the text with no closing quote
)

type token struct {
	kind     tokKind
	text     string
	bound    bool // the token lies between the markers the batch layer writes round the value of a variable
	national bool // tString: written N'...'
	quoted   bool // tIdent or tOpenText: written [...] or "..."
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
	"UNION": true, "ALL": true, "ANY": true, "SOME": true, "INTERSECT": true, "EXCEPT": true,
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

// lex splits the text into tokens; its error is the one SQL Server raises for text it cannot read to the end (an unclosed quote, an unclosed comment), with the tokens read before it.
func lex(s string) ([]token, error) {
	var toks []token
	var tail error
	i, n := 0, len(s)
	bound := 0
	for i < n {
		c := s[i]
		from := len(toks)
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '-' && i+1 < n && s[i+1] == '-':
			for i < n && s[i] != '\n' {
				i++
			}
		case strings.HasPrefix(s[i:], batch.VarOpen):
			bound++
			i += len(batch.VarOpen)
		case strings.HasPrefix(s[i:], batch.VarClose):
			bound = max(bound-1, 0)
			i += len(batch.VarClose)
		case c == '/' && i+1 < n && s[i+1] == '*':
			var closed bool
			i, closed = skipBlockComment(s, i) // block comments nest in T-SQL
			if !closed {
				tail = &sqlError{113, "Missing end comment mark '*/'."}
			}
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
		case c == '&' || c == '|' || c == '^' || c == '~':
			toks = append(toks, token{kind: tOp, text: string(c)})
			i++
		case c == '!' || c == '<' || c == '>':
			if j := nextChar(s, i+1); j < n && joinsOperator(c, s[j]) { // SQL Server reads ! = and < > with a space or a comment between them as != and <>
				toks = append(toks, token{kind: tOp, text: string([]byte{c, s[j]})})
				i = j + 1
			} else if c == '!' {
				toks = append(toks, token{kind: tBad, text: "!"})
				i++
			} else {
				toks = append(toks, token{kind: tOp, text: string(c)})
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
				return append(toks, token{kind: tOpenText, text: b.String()}, token{kind: tEOF, text: ""}), unclosed(b.String())
			}
			toks = append(toks, token{kind: tString, text: b.String(), national: national})
			i = j + 1
		case c == '[':
			j := i + 1
			for j < n && s[j] != ']' {
				j++
			}
			if j >= n {
				return append(toks, token{kind: tOpenText, text: s[i+1:], quoted: true}, token{kind: tEOF, text: ""}), unclosed(s[i+1:])
			}
			toks = append(toks, token{kind: tIdent, text: s[i+1 : j], quoted: true})
			i = j + 1
		case c == '"':
			j := i + 1
			for j < n && s[j] != '"' {
				j++
			}
			if j >= n {
				return append(toks, token{kind: tOpenText, text: s[i+1:], quoted: true}, token{kind: tEOF, text: ""}), unclosed(s[i+1:])
			}
			toks = append(toks, token{kind: tIdent, text: s[i+1 : j], quoted: true})
			i = j + 1
		case moneySymbolLen(s[i:]) > 0:
			j := moneyEnd(s, i)
			toks = append(toks, token{kind: tMoney, text: s[i:j]})
			i = j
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
				dot := false
				for j < n && (isDigit(s[j]) || (s[j] == '.' && !dot)) {
					dot = dot || s[j] == '.'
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
			r, w := utf8.DecodeRuneInString(s[i:])
			toks = append(toks, token{kind: tBad, text: string(r)})
			i += w
		}
		if bound > 0 {
			for k := from; k < len(toks); k++ {
				toks[k].bound = true
			}
		}
	}
	toks = append(toks, token{kind: tEOF, text: ""})
	return toks, tail
}

// moneySymbols are the currency symbols SQL Server opens a money literal with, besides $.
var moneySymbols = map[rune]bool{}

func init() {
	for _, r := range "¢£¤¥৲৳฿៛₠₡₢₣₤₥₦₧₨₩₪₫€₭₮₯₰₱﷼﹩＄￠￡￥￦" {
		moneySymbols[r] = true
	}
}

// moneySymbolLen is the length of the currency symbol that starts s, or 0.
func moneySymbolLen(s string) int {
	r, w := utf8.DecodeRuneInString(s)
	if r == '$' || moneySymbols[r] {
		return w
	}
	return 0
}

// moneyEnd is the end of the money literal that starts at i: its symbol, the spaces after it, one sign, and the digits of a number with a point and its digits; each part may be missing, and the literal is then a zero.
func moneyEnd(s string, i int) int {
	j := i + moneySymbolLen(s[i:])
	for j < len(s) && s[j] == ' ' {
		j++
	}
	if j < len(s) && (s[j] == '+' || s[j] == '-') {
		j++
	}
	for j < len(s) && isDigit(s[j]) {
		j++
	}
	if j < len(s) && s[j] == '.' {
		j++
		for j < len(s) && isDigit(s[j]) {
			j++
		}
	}
	return j
}

// nextChar is the position of the first character at or after i that is not white space or a comment.
func nextChar(s string, i int) int {
	for i < len(s) {
		switch {
		case s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r':
			i++
		case s[i] == '-' && i+1 < len(s) && s[i+1] == '-':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case s[i] == '/' && i+1 < len(s) && s[i+1] == '*':
			i, _ = skipBlockComment(s, i)
		default:
			return i
		}
	}
	return i
}

// joinsOperator is whether first and second make one of the operators != !< !> <= >= <>.
func joinsOperator(first, second byte) bool {
	switch first {
	case '!':
		return second == '=' || second == '<' || second == '>'
	case '<':
		return second == '=' || second == '>'
	case '>':
		return second == '='
	}
	return false
}

// unclosed is SQL Server's error 105 for a quote with no closing quote, which names the text after it; the tokens end there.
func unclosed(text string) error {
	return &sqlError{105, "Unclosed quotation mark after the character string '" + text + "'."}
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
func isIdentPart(c byte) bool { return isIdentStart(c) || isDigit(c) || c == '$' }

func skipBlockComment(s string, i int) (int, bool) {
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
				return i, true
			}
		default:
			i++
		}
	}
	return i, false
}
