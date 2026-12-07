// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "strings"

// DropIf is DROP <object> IF EXISTS name [, name ...]; On holds the table of each name of a DROP INDEX.
type DropIf struct {
	Object string
	Names  []string
	On     []string
}

// ParseDropIf reads a statement that drops objects only where they exist; ok is false for any other text.
func ParseDropIf(sql string) (DropIf, bool) {
	if !startsWithDrop(sql) {
		return DropIf{}, false
	}
	s := StripComments(sql)
	ws := words(s)
	if len(ws) < 4 || !strings.EqualFold(ws[0].text, "DROP") || !strings.EqualFold(ws[2].text, "IF") || !strings.EqualFold(ws[3].text, "EXISTS") {
		return DropIf{}, false
	}
	d := DropIf{Object: strings.ToUpper(ws[1].text)}
	if d.Object == "PROC" {
		d.Object = "PROCEDURE"
	}
	for _, part := range splitTopCommas(strings.TrimRight(strings.TrimSpace(s[ws[3].end:]), "; \t\r\n")) {
		part = strings.TrimSpace(part)
		if part == "" {
			return DropIf{}, false
		}
		if d.Object == "INDEX" {
			name, on := splitOn(part)
			d.Names, d.On = append(d.Names, name), append(d.On, on)
			continue
		}
		d.Names = append(d.Names, part)
	}
	return d, len(d.Names) > 0
}

// ParseDrop reads DROP TABLE, VIEW, PROCEDURE or FUNCTION of one or more plain names with no IF EXISTS; ok is false for any other text, and for a name that is not written as a plain name.
func ParseDrop(sql string) (DropIf, bool) {
	if !startsWithDrop(sql) {
		return DropIf{}, false
	}
	s := StripComments(sql)
	ws := words(s)
	if len(ws) < 3 {
		return DropIf{}, false
	}
	d := DropIf{Object: strings.ToUpper(ws[1].text)}
	switch d.Object {
	case "PROC":
		d.Object = "PROCEDURE"
	case "TABLE", "VIEW", "PROCEDURE", "FUNCTION":
	default:
		return DropIf{}, false
	}
	if strings.EqualFold(ws[2].text, "IF") {
		return DropIf{}, false
	}
	for _, part := range splitTopCommas(strings.TrimRight(strings.TrimSpace(s[ws[1].end:]), "; \t\r\n")) {
		part = strings.TrimSpace(part)
		if !PlainName(part) {
			return DropIf{}, false
		}
		d.Names = append(d.Names, part)
	}
	return d, true
}

// startsWithDrop is whether the first token of sql is DROP, so a statement of any other kind is not read word by word.
func startsWithDrop(sql string) bool {
	s := TrimLeadingComments(sql)
	return len(s) > 4 && strings.EqualFold(s[:4], "DROP") && !isWordByte(s[4])
}

// PlainName is whether s is an object name of dot-joined parts, each a bare word, a [bracketed] name or a "quoted" one.
func PlainName(s string) bool {
	if s == "" || s[0] == '@' || s[len(s)-1] == '.' {
		return false
	}
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == '[':
			j := skipBracket(s, i)
			if s[j-1] != ']' {
				return false
			}
			i = j
		case c == '"':
			j := strings.IndexByte(s[i+1:], '"')
			if j < 0 {
				return false
			}
			i += j + 2
		case isWordByte(c):
			i++
		default:
			return false
		}
	}
	return true
}

func splitOn(part string) (name, on string) {
	for _, w := range words(part) {
		if w.depth == 0 && strings.EqualFold(w.text, "ON") {
			on = strings.TrimSpace(part[w.end:])
			if i := strings.Index(strings.ToUpper(on), " WITH"); i >= 0 {
				on = strings.TrimSpace(on[:i])
			}
			return strings.TrimSpace(part[:w.at]), on
		}
	}
	return part, ""
}
