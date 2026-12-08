// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"
	"unicode"

	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
)

// tok is a token of a DDL statement: 'w' a word, 'q' a [quoted] or "quoted" name (text without the quotes), 's' a string, 'n' a number, 'p' one punctuation character.
type tok struct {
	kind    byte
	text    string
	at, end int
}

func isWordStart(r rune) bool { return r == '_' || r == '#' || r == '@' || unicode.IsLetter(r) }

func isWordPart(r rune) bool { return isWordStart(r) || r == '$' || unicode.IsDigit(r) }

// lexDDL cuts the text of a statement into tokens; comments are skipped and a closing ; is left off.
func lexDDL(s string) []tok {
	var out []tok
	rs := []rune(s)
	pos := make([]int, len(rs)+1)
	n := 0
	for i, r := range rs {
		pos[i] = n
		n += len(string(r))
	}
	pos[len(rs)] = n
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case unicode.IsSpace(r):
			i++
		case r == '-' && i+1 < len(rs) && rs[i+1] == '-':
			for i < len(rs) && rs[i] != '\n' {
				i++
			}
		case r == '/' && i+1 < len(rs) && rs[i+1] == '*':
			i += 2
			for i+1 < len(rs) && !(rs[i] == '*' && rs[i+1] == '/') {
				i++
			}
			i += 2
		case r == '\'' || ((r == 'N' || r == 'n') && i+1 < len(rs) && rs[i+1] == '\''):
			j := i
			if r != '\'' {
				j++
			}
			for j++; j < len(rs); j++ {
				if rs[j] == '\'' {
					if j+1 < len(rs) && rs[j+1] == '\'' {
						j++
						continue
					}
					break
				}
			}
			if j >= len(rs) {
				j = len(rs) - 1
			}
			out = append(out, tok{'s', string(rs[i : j+1]), pos[i], pos[j+1]})
			i = j + 1
		case r == '[' || r == '"':
			closer := ']'
			if r == '"' {
				closer = '"'
			}
			j := i + 1
			for j < len(rs) && rs[j] != closer {
				j++
			}
			end := j
			if j >= len(rs) {
				end = len(rs) - 1
			}
			out = append(out, tok{'q', string(rs[i+1 : min(j, len(rs))]), pos[i], pos[end+1]})
			i = end + 1
		case isWordStart(r):
			j := i + 1
			for j < len(rs) && isWordPart(rs[j]) {
				j++
			}
			out = append(out, tok{'w', string(rs[i:j]), pos[i], pos[j]})
			i = j
		case unicode.IsDigit(r):
			j := i + 1
			for j < len(rs) && (unicode.IsDigit(rs[j]) || rs[j] == '.' || (rs[j] == 'e' || rs[j] == 'E')) {
				j++
			}
			out = append(out, tok{'n', string(rs[i:j]), pos[i], pos[j]})
			i = j
		default:
			out = append(out, tok{'p', string(r), pos[i], pos[i+1]})
			i++
		}
	}
	for len(out) > 0 && out[len(out)-1].kind == 'p' && out[len(out)-1].text == ";" {
		out = out[:len(out)-1]
	}
	return out
}

// lx walks the tokens of one statement.
type lx struct {
	src string
	t   []tok
	i   int
}

func newLx(sql string) *lx { return &lx{src: sql, t: lexDDL(sql)} }

func (p *lx) eof() bool { return p.i >= len(p.t) }

func (p *lx) cur() tok {
	if p.eof() {
		return tok{}
	}
	return p.t[p.i]
}

// is is whether the token at offset k from the cursor is the word w (a bare word, in any case).
func (p *lx) is(k int, w string) bool {
	j := p.i + k
	return j < len(p.t) && p.t[j].kind == 'w' && strings.EqualFold(p.t[j].text, w)
}

func (p *lx) isPunct(k int, c string) bool {
	j := p.i + k
	return j < len(p.t) && p.t[j].kind == 'p' && p.t[j].text == c
}

// eat moves past the word w if the cursor is on it.
func (p *lx) eat(w string) bool {
	if p.is(0, w) {
		p.i++
		return true
	}
	return false
}

func (p *lx) eatPunct(c string) bool {
	if p.isPunct(0, c) {
		p.i++
		return true
	}
	return false
}

// syntax is the error for the token at the cursor: Msg 156 for a reserved word, Msg 102 for any other token, and Msg 102 naming the last token where the text ends.
func (p *lx) syntax() error {
	if p.eof() {
		if len(p.t) == 0 {
			return &numberedError{102, "Incorrect syntax near ';'."}
		}
		return &numberedError{102, "Incorrect syntax near '" + p.written(p.t[len(p.t)-1]) + "'."}
	}
	t := p.t[p.i]
	if t.kind == 'w' && tsql.Reserved(t.text) {
		return &numberedError{156, "Incorrect syntax near the keyword '" + t.text + "'."}
	}
	return &numberedError{102, "Incorrect syntax near '" + p.written(t) + "'."}
}

func (p *lx) written(t tok) string {
	text := p.src[t.at:t.end]
	if t.kind == 's' && len(text) >= 2 && text[0] == '\'' && text[len(text)-1] == '\'' {
		return strings.ReplaceAll(text[1:len(text)-1], "''", "'")
	}
	return text
}

// text is the source between the start of token a and the end of token b-1.
func (p *lx) text(a, b int) string {
	if a >= b || a >= len(p.t) {
		return ""
	}
	return p.src[p.t[a].at:p.t[b-1].end]
}

// closing is the index of the token that closes the parenthesis at token i, or -1.
func (p *lx) closing(i int) int {
	depth := 0
	for j := i; j < len(p.t); j++ {
		if p.t[j].kind != 'p' {
			continue
		}
		switch p.t[j].text {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// ident reads a name: a word that is not reserved, or a quoted name; ok is false at any other token.
func (p *lx) ident() (string, bool) {
	if p.eof() || (p.t[p.i].kind != 'w' && p.t[p.i].kind != 'q') || (p.t[p.i].kind == 'w' && tsql.Reserved(p.t[p.i].text)) {
		return "", false
	}
	s := p.t[p.i].text
	p.i++
	return s, true
}

// objRef is a table name as a statement writes it: up to three parts, the empty ones kept (tempdb..#t).
type objRef struct {
	parts []string
	text  string // as written, the quotes of each part dropped
}

func (o objRef) name() string { return o.parts[len(o.parts)-1] }

// tableRef reads a dotted name.
func (p *lx) tableRef() (objRef, bool) {
	var o objRef
	first := true
	for {
		part := ""
		if s, ok := p.ident(); ok {
			part = s
		} else if first || !p.isPunct(0, ".") {
			return o, false
		}
		o.parts = append(o.parts, part)
		first = false
		if !p.eatPunct(".") {
			break
		}
	}
	o.text = strings.Join(o.parts, ".")
	return o, len(o.parts) <= 3
}
