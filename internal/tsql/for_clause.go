// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"fmt"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// forAhead is whether the parser is at the FOR of a FOR JSON or FOR XML clause, which SQL Server reads as the clause where a bare alias of a table or a column would stand (FOR is reserved there).
func (p *parser) forAhead() bool {
	next := bareWord(p.peekN(1))
	return bareWord(p.peek()) == "FOR" && (next == "JSON" || next == "XML")
}

// bareWord is the word of a token written as a keyword is, in capitals: a name in brackets or double quotes, a string and any other token are not one.
func bareWord(t token) string {
	if t.kind == tIdent && !t.quoted {
		return strings.ToUpper(t.text)
	}
	return ""
}

// forClause reads FOR JSON { PATH | AUTO } [, ROOT [('name')]] [, INCLUDE_NULL_VALUES] [, WITHOUT_ARRAY_WRAPPER] or FOR XML { PATH | RAW | AUTO } [('name')] [, ELEMENTS [XSINIL | ABSENT]] [, ROOT [('name')]] [, TYPE] [, BINARY BASE64] after a query into q. Where SQL Server cannot place a word it names the word after FOR (JSON or XML); a word it does not know is named itself.
func (p *parser) forClause(q *tds.Query) error {
	if !p.forAhead() {
		return nil
	}
	p.next()
	kindAt := p.pos
	kind := p.next()
	f := &tds.ForClause{XML: kind.isWord("XML")}
	bad := func() error { return p.syntaxAt(kindAt) }
	if f.XML {
		if err := p.forXMLMode(f); err != nil {
			return err
		}
	} else {
		if err := p.forJSONMode(f, bad); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for p.peek().kind == tComma {
		p.next()
		word := bareWord(p.peek())
		if f.XML && (word == "XMLDATA" || word == "XMLSCHEMA") {
			return fmt.Errorf("tsql: FOR XML %s is not supported", word)
		}
		known := forOptions(f.XML)[word]
		if !known {
			if forOptions(!f.XML)[word] || forModeWord(word) {
				return bad()
			}
			return p.syntaxNear()
		}
		if seen[word] {
			return bad()
		}
		seen[word] = true
		p.next()
		if err := p.forOption(f, word, bad); err != nil {
			return err
		}
	}
	if !f.XML && forOptions(false)[bareWord(p.peek())] {
		return p.syntaxAt(kindAt + 1)
	}
	if f.RootSet && f.WithoutArrayWrapper {
		return &sqlError{13620, "ROOT option and WITHOUT_ARRAY_WRAPPER option cannot be used together in FOR JSON. Remove one of these options."}
	}
	q.For = f
	return nil
}

func forOptions(xml bool) map[string]bool {
	if xml {
		return map[string]bool{"ELEMENTS": true, "ROOT": true, "TYPE": true, "BINARY": true}
	}
	return map[string]bool{"ROOT": true, "INCLUDE_NULL_VALUES": true, "WITHOUT_ARRAY_WRAPPER": true}
}

func (p *parser) forJSONMode(f *tds.ForClause, bad func() error) error {
	switch w := bareWord(p.peek()); {
	case w == "PATH", w == "AUTO":
		f.Mode = w
		p.next()
		if p.peek().kind == tLParen {
			return bad()
		}
		return nil
	case forModeWord(w):
		return bad()
	}
	return p.syntaxNear()
}

func forModeWord(w string) bool {
	switch w {
	case "PATH", "AUTO", "RAW", "EXPLICIT", "XMLDATA", "XMLSCHEMA":
		return true
	}
	return false
}

func (p *parser) forXMLMode(f *tds.ForClause) error {
	switch w := bareWord(p.peek()); {
	case w == "PATH", w == "RAW", w == "AUTO":
		f.Mode = w
		p.next()
		if p.peek().kind != tLParen {
			return nil
		}
		p.next()
		if p.peek().kind != tString {
			return p.syntaxNear()
		}
		name := p.next().text
		if p.peek().kind != tRParen {
			return p.syntaxNear()
		}
		p.next()
		if f.Mode == "AUTO" {
			return &sqlError{6859, "Row tag name is only allowed with RAW or PATH mode of FOR XML."}
		}
		f.Name, f.NameSet = name, true
		return nil
	case w == "EXPLICIT":
		return fmt.Errorf("tsql: FOR XML %s is not supported", w)
	}
	return p.syntaxNear()
}

// forOption reads what follows the option word at the front of the clause's list.
func (p *parser) forOption(f *tds.ForClause, word string, bad func() error) error {
	switch word {
	case "INCLUDE_NULL_VALUES":
		f.IncludeNullValues = true
	case "WITHOUT_ARRAY_WRAPPER":
		f.WithoutArrayWrapper = true
	case "TYPE":
		f.Type = true
	case "ROOT":
		f.RootSet, f.Root = true, "root"
		if p.peek().kind != tLParen {
			return nil
		}
		p.next()
		if p.peek().kind != tString {
			return p.syntaxNear()
		}
		f.Root = p.next().text
		if p.peek().kind != tRParen {
			return p.syntaxNear()
		}
		p.next()
	case "ELEMENTS":
		f.Elements = true
		switch {
		case bareWord(p.peek()) == "XSINIL":
			f.XSINil = true
			p.next()
		case bareWord(p.peek()) == "ABSENT":
			p.next()
		}
	case "BINARY":
		if bareWord(p.peek()) != "BASE64" {
			return p.syntaxNear()
		}
		p.next()
		f.BinaryBase64 = true
	}
	return nil
}
