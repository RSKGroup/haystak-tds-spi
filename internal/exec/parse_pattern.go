// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"
	"unicode"

	"github.com/RSKGroup/haystak-tds-spi/internal/culture"
)

type patTok struct {
	kind rune
	n    int
	lit  string
}

// patTokens splits a .NET date pattern into its runs of a format letter, its quoted and escaped text and its other characters.
func patTokens(p string) []patTok {
	rs := []rune(p)
	var out []patTok
	for i := 0; i < len(rs); {
		r := rs[i]
		switch r {
		case 'd', 'M', 'y', 'h', 'H', 'm', 's', 'f', 'F', 't', 'g':
			j := i
			for j < len(rs) && rs[j] == r {
				j++
			}
			out = append(out, patTok{kind: r, n: j - i})
			i = j
		case '\'', '"':
			j := i + 1
			var b strings.Builder
			for j < len(rs) && rs[j] != r {
				b.WriteRune(rs[j])
				j++
			}
			out = append(out, patTok{kind: 'l', lit: b.String()})
			i = j + 1
		case '\\':
			if i+1 < len(rs) {
				out = append(out, patTok{kind: 'l', lit: string(rs[i+1])})
			}
			i += 2
		case '/', ':':
			out = append(out, patTok{kind: r})
			i++
		default:
			out = append(out, patTok{kind: 'l', lit: string(r)})
			i++
		}
	}
	return out
}

type patMatch struct {
	rs  []rune
	pos int
	c   *culture.Culture
}

func (m *patMatch) number(lo, hi int) (int, bool) {
	start := m.pos
	for m.pos < len(m.rs) && m.pos-start < hi && m.rs[m.pos] >= '0' && m.rs[m.pos] <= '9' {
		m.pos++
	}
	if m.pos-start < lo {
		return 0, false
	}
	return atoiSafe(string(m.rs[start:m.pos])), true
}

func (m *patMatch) literal(s string) bool {
	lit := []rune(s)
	if m.pos+len(lit) > len(m.rs) {
		return false
	}
	for i, r := range lit {
		t := m.rs[m.pos+i]
		if t != r && !strings.EqualFold(string(t), string(r)) && (!unicode.IsSpace(t) || !unicode.IsSpace(r)) {
			return false
		}
	}
	m.pos += len(lit)
	return true
}

// name takes the longest of the names the text has at its place and returns its place in the list (mod).
func (m *patMatch) name(lists ...[]string) (int, bool) {
	best, idx := 0, -1
	for _, l := range lists {
		for i, n := range l {
			if len(n) > 0 && len([]rune(n)) > best && matchAt(m.rs, m.pos, []rune(n)) {
				best, idx = len([]rune(n)), i
			}
		}
	}
	if idx < 0 {
		return 0, false
	}
	m.pos += best
	return idx, true
}

// matchPattern reads the text as one of the standard patterns of a culture says it: the numbers of d, M, y, h, H, m and s with one or two digits, the names, the AM or PM, the quoted text as it is; false says the text is not that pattern.
func matchPattern(text, pat string, c *culture.Culture) (civil, bool) {
	m := &patMatch{rs: []rune(strings.TrimSpace(text)), c: c}
	n := c.Names
	var out civil
	month, day, weekday, year := -1, -1, -1, -1
	hour, designator := -1, 0
	shortYear := false
	fail := civil{}
	for _, t := range patTokens(pat) {
		var ok bool
		switch t.kind {
		case 'd':
			if t.n <= 2 {
				day, ok = m.number(1, 2)
			} else if weekday, ok = m.name(n.Days, n.DaysAbbr); ok {
				weekday %= 7
			}
		case 'M':
			if t.n <= 2 {
				month, ok = m.number(1, 2)
				ok = ok && month > 0
				month--
			} else if month, ok = m.name(n.Months, n.MonthsGen, n.MonthsAbbr, n.MonthsAbbrGen); ok {
				month %= 12
			}
		case 'y':
			start := m.pos
			if year, ok = m.number(1, 4); ok && m.pos-start <= 2 {
				year, shortYear = twoDigitYear(string(m.rs[start:m.pos]), c), true
			}
		case 'h', 'H':
			hour, ok = m.number(1, 2)
			out.hasClock = true
		case 'm':
			out.mi, ok = m.number(1, 2)
		case 's':
			out.s, ok = m.number(1, 2)
		case 'f', 'F':
			start := m.pos
			if _, ok = m.number(0, 9); ok && m.pos > start {
				out.ns = atoiSafe((string(m.rs[start:m.pos]) + "000000000")[:9])
			}
		case 't':
			if n.AM == "" && n.PM == "" {
				ok = true
				break
			}
			switch {
			case m.literal(n.PM):
				designator, ok = 2, true
			case m.literal(n.AM):
				designator, ok = 1, true
			}
		case 'g':
			ok = m.literal(n.Era) || true
		case '/':
			ok = m.literal("/") || m.literal(n.DateSep)
		case ':':
			ok = m.literal(":") || m.literal(n.TimeSep)
		default:
			ok = m.literal(t.lit)
		}
		if !ok {
			return fail, false
		}
	}
	if m.pos != len(m.rs) {
		return fail, false
	}
	if hour >= 0 {
		out.h = hour
		switch {
		case designator == 2 && hour < 12:
			out.h += 12
		case designator == 1 && hour == 12:
			out.h = 0
		}
		if out.h > 23 || out.mi > 59 || out.s > 59 {
			return fail, false
		}
	}
	if shortYear && month >= 0 && (day < 0 || leads(pat, 'd', 'y') != (strings.IndexByte(dateOrder(c), 'd') < strings.IndexByte(dateOrder(c), 'y'))) {
		return fail, false
	}
	if month >= 0 || day >= 0 || year >= 0 {
		out.full = month >= 0 && day >= 0 && year >= 0
		if year < 0 {
			year = nowYear(c)
		}
		if month < 0 {
			month = 0
		}
		if day < 0 {
			day = 1
		}
		date, found := c.Cal.Date(year, month+1, day)
		if !found || weekday >= 0 && int(date.Weekday()) != weekday {
			return fail, false
		}
		out.y, out.mo, out.d, out.hasDate = date.Year(), int(date.Month()), date.Day(), true
	}
	return out, out.hasDate || out.hasClock
}

// patternCivil reads the text as a date, a time or both written by a standard pattern of the culture.
func patternCivil(text string, c *culture.Culture) (civil, bool) {
	p := c.Pat
	dates := []string{p.ShortDate, p.LongDate, p.MonthDay, p.YearMonth}
	times := []string{p.ShortTime, p.LongTime}
	var list []string
	for _, d := range dates {
		list = append(list, d)
		for _, t := range times {
			list = append(list, d+" "+t)
		}
	}
	list = append(list, times...)
	for _, pat := range list {
		if out, ok := matchPattern(text, pat, c); ok {
			return out, true
		}
	}
	return civil{}, false
}
