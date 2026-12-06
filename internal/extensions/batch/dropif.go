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
