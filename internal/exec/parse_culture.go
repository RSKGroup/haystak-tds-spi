// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/RSKGroup/haystak-tds-spi/internal/culture"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// civil is the date and the time a text spells; what it leaves out is false, and the offset is in seconds.
type civil struct {
	y, mo, d     int
	hasDate      bool
	h, mi, s, ns int
	hasClock     bool
	offset       int
	hasOffset    bool
	noYear       bool
	full         bool
}

var (
	reParseClock    = regexp.MustCompile(`(\d{1,2}):(\d{2})(?::(\d{2})(?:\.(\d{1,9}))?)?`)
	reParseDotTime  = regexp.MustCompile(`^(\d{1,2})\.(\d{1,2})(?:\.(\d{1,2})(?:\.(\d{1,9}))?)?$`)
	reParseDotRun   = regexp.MustCompile(`\d+(?:\s*\.\s*\d+)+`)
	reParseDotOnly  = regexp.MustCompile(`^\d+(?:\s*\.\s*\d+)+(\s*\.)?$`)
	reParseDotSplit = regexp.MustCompile(`\s*\.\s*`)
	reParseCJKClock = regexp.MustCompile(`(\d{1,2})\s*[\x{6642}\x{65F6}](?:\s*(\d{1,2})\s*\x{5206}(?:\s*(\d{1,2})\s*\x{79D2})?)?`)
	reParseOffset   = regexp.MustCompile(`\s*([+-])(?:(\d{1,2}):(\d{1,2})|(\d{1,4}))$`)
	reParseWord     = regexp.MustCompile(`\S+`)
	reParseISOT     = regexp.MustCompile(`(\d)[Tt](\d)`)
	reParseFloat    = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)
)

const (
	monthMark   = '\x01'
	weekdayMark = '\x02'
	digitMark   = '\x03'
	yearSuffix  = '\x04'
	monthSuffix = '\x05'
	daySuffix   = '\x06'
	whiteSpace  = " \t\n\v\f\r"
)

type nameRef struct {
	runes []rune
	idx   int
	mark  rune
	mod   int
}

// refsOf is the names of the lists with the place each has in its list, the longest first so that a short name never cuts into a long one.
func refsOf(mark rune, mod int, lists ...[]string) []nameRef {
	var out []nameRef
	for _, l := range lists {
		for i, n := range l {
			if strings.IndexFunc(n, unicode.IsLetter) >= 0 {
				m := mark
				if mark == monthMark && unicode.IsDigit([]rune(n)[0]) {
					m = digitMark
				}
				out = append(out, nameRef{[]rune(n), i, m, mod})
			}
		}
	}
	return out
}

func longestFirst(refs []nameRef) []nameRef {
	sort.SliceStable(refs, func(a, b int) bool { return len(refs[a].runes) > len(refs[b].runes) })
	return refs
}

func matchAt(rs []rune, i int, name []rune) bool {
	if i+len(name) > len(rs) {
		return false
	}
	for k, r := range name {
		if o := rs[i+k]; o != r && (noCase(o) || noCase(r) || !strings.EqualFold(string(o), string(r))) {
			return false
		}
	}
	return true
}

// noCase is whether .NET's casing tables of SQL Server 2022 do not know the letter has a case: the small Cherokee letters and the Georgian capitals, which Unicode added after them.
func noCase(r rune) bool {
	return r >= 0x1C90 && r <= 0x1CBF || r >= 0xAB70 && r <= 0xABBF
}

func wholeWord(rs []rune, i, n int) bool {
	joins := func(next, edge rune) bool {
		return unicode.IsLetter(next) || unicode.IsDigit(next) && unicode.IsDigit(edge)
	}
	return (i == 0 || !joins(rs[i-1], rs[i])) && (i+n == len(rs) || !joins(rs[i+n], rs[i+n-1]))
}

// replaceNames puts a mark and the place of the name for every whole word of rs that is a name, without regard to case; a word is whole where no letter stands beside it. A mark of 0 puts a space.
func replaceNames(rs []rune, refs []nameRef) []rune {
	for _, e := range refs {
		for i := 0; i+len(e.runes) <= len(rs); {
			if matchAt(rs, i, e.runes) && wholeWord(rs, i, len(e.runes)) {
				rep := []rune(" ")
				if e.mark != 0 {
					rep = []rune(fmt.Sprintf(" %c%02d ", e.mark, e.idx%e.mod))
				}
				out := append([]rune{}, rs[:i]...)
				out = append(out, rep...)
				rs = append(out, rs[i+len(e.runes):]...)
				i += len(rep)
				continue
			}
			i++
		}
	}
	return rs
}

// patternWords are the words a culture's patterns quote between the numbers of a date (the de of a Spanish date, the m of a Lithuanian one), which a text spells there.
func patternWords(c *culture.Culture) []string {
	var out []string
	for _, p := range []string{c.Pat.ShortDate, c.Pat.LongDate, c.Pat.MonthDay, c.Pat.YearMonth, c.Pat.ShortTime, c.Pat.LongTime} {
		rs := []rune(p)
		for i := 0; i < len(rs); i++ {
			switch rs[i] {
			case '\'', '"':
				q := rs[i]
				j := i + 1
				var b strings.Builder
				for j < len(rs) && rs[j] != q {
					b.WriteRune(rs[j])
					j++
				}
				for _, f := range strings.Fields(b.String()) {
					if w := strings.Trim(f, ".,"); w != "" && strings.IndexFunc(w, unicode.IsLetter) >= 0 {
						out = append(out, w)
					}
				}
				i = j
			case '\\':
				i++
			}
		}
	}
	return out
}

// dateOrder is the order the numbers of the short date of a culture stand in: dmy, mdy or ymd.
func dateOrder(c *culture.Culture) string {
	var out []byte
	for _, r := range c.Pat.ShortDate {
		if r == 'd' || r == 'M' || r == 'y' {
			ch := byte(r)
			if r == 'M' {
				ch = 'm'
			}
			if len(out) == 0 || out[len(out)-1] != ch {
				out = append(out, ch)
			}
		}
	}
	if len(out) != 3 {
		return "mdy"
	}
	return string(out)
}

func atoiSafe(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// twoDigitYear is the year of a number text: a text of one or two digits is the year of the hundred that ends at the calendar's pivot (2000 to 2029 or 1930 to 1999 in the Gregorian calendar).
func twoDigitYear(s string, c *culture.Culture) int {
	n := atoiSafe(s)
	if len(s) > 2 {
		return n
	}
	p := c.Cal.Pivot()
	if y := p/100*100 + n; y <= p {
		return y
	} else {
		return y - 100
	}
}

func first(l []string, n int) []string {
	if len(l) > n {
		return l[:n]
	}
	return l
}

// dotClock finds the last word of the text that is a clock written with points, as the cultures that put a point between hours and minutes write it, as the indexes of a submatch of reParseDotTime in the whole text.
func dotClock(text string) []int {
	words := reParseWord.FindAllStringIndex(text, -1)
	for i := len(words) - 1; i >= 0; i-- {
		w := words[i]
		if m := reParseDotTime.FindStringSubmatchIndex(text[w[0]:w[1]]); m != nil {
			m[0], m[1] = w[0], w[1]
			for j := 2; j < len(m); j++ {
				if m[j] >= 0 {
					m[j] += w[0]
				}
			}
			return m
		}
	}
	return nil
}

func nowYear(c *culture.Culture) int {
	y, _, _, _ := c.Cal.Fields(functions.Clock())
	return y
}

// takeClock reads the clock and its AM or PM out of the text and returns the text without them.
func takeClock(text string, c *culture.Culture) (string, civil, bool) {
	var out civil
	m := reParseClock.FindStringSubmatchIndex(text)
	if m == nil && c.Names.TimeSep == "." {
		m = dotClock(text)
	}
	if m == nil {
		return text, out, true
	}
	out.h, out.mi = atoiSafe(text[m[2]:m[3]]), atoiSafe(text[m[4]:m[5]])
	if m[6] >= 0 {
		out.s = atoiSafe(text[m[6]:m[7]])
	}
	if len(m) > 8 && m[8] >= 0 {
		out.ns = atoiSafe((text[m[8]:m[9]] + "000000000")[:9])
	}
	out.hasClock = true
	if out.h > 23 || out.mi > 59 || out.s > 59 {
		return "", out, false
	}
	rs := []rune(text[:m[0]] + " " + text[m[1]:])
	found, pm := false, false
	for _, d := range []struct {
		text string
		pm   bool
	}{{c.Names.PM, true}, {c.Names.AM, false}, {"PM", true}, {"AM", false}} {
		name := []rune(d.text)
		for i := 0; d.text != "" && !found && i+len(name) <= len(rs); i++ {
			if matchAt(rs, i, name) && wholeWord(rs, i, len(name)) {
				rs = append(append([]rune{}, rs[:i]...), append([]rune{' '}, rs[i+len(name):]...)...)
				found, pm = true, d.pm
			}
		}
	}
	switch {
	case found && pm && out.h < 12:
		out.h += 12
	case found && !pm && out.h == 12:
		out.h = 0
	}
	return string(rs), out, true
}

// withoutEra puts a space for each era word of the culture, as it writes it (g in a custom format) or abbreviates it, wherever it stands as a whole word and whatever its case; .NET reads the date beside it and drops the word.
func withoutEra(rs []rune, c *culture.Culture) []rune {
	n := c.Names
	var words []string
	if n.Era != "" {
		words = append(words, n.Era)
		if strings.EqualFold(n.Era, "A.D.") {
			words = append(words, "AD")
		}
	}
	words = append(words, n.EraAlt...)
	clock := strings.ContainsAny(string(rs), ":"+n.TimeSep)
	kept := words[:0]
	for _, w := range words {
		if !clock || !strings.EqualFold(w, n.AM) && !strings.EqualFold(w, n.PM) {
			kept = append(kept, w)
		}
	}
	return replaceNames(rs, longestFirst(refsOf(0, 1, kept)))
}

// parseCivil reads a date and a time as .NET reads them under a culture: the numbers in the order of the culture, the names of its months and days, the words its patterns put between them, the clock before or after the date with an AM or a PM, a Z or an offset.
func parseCivil(text string, c *culture.Culture) (civil, bool) {
	s := strings.Trim(text, whiteSpace)
	if s == "" {
		return civil{}, false
	}
	s = cjkClock(strings.TrimSpace(string(withoutEra([]rune(s), c))))
	if c.Names.TimeSep == "." {
		if out, ok, done := dottedText(s, c); done {
			return out, ok
		}
		if !dotRunsOK(s, c) {
			return civil{}, false
		}
	}
	if out, ok := patternCivil(s, c); ok {
		return out, true
	}
	cal := c.Cal
	if reParseISOT.MatchString(s) {
		cal = culture.Gregorian
	}
	s = reParseISOT.ReplaceAllString(s, "$1 $2")
	var out civil
	if strings.HasPrefix(s, "Z") && len(s) > 1 {
		s, out.hasOffset = strings.TrimSpace(s[1:]), true
	}
	if strings.HasSuffix(s, "Z") && len(s) > 1 {
		if r := s[len(s)-2]; r >= '0' && r <= '9' || r == ' ' {
			s, out.hasOffset = strings.TrimSpace(s[:len(s)-1]), true
		}
	}
	if m := reParseOffset.FindStringSubmatch(s); m != nil {
		before := s[:len(s)-len(m[0])]
		if offsetFollows(before, c) || dateFollows(before, c) {
			off, ok := offsetOf(m)
			if !ok {
				return civil{}, false
			}
			out.offset, out.hasOffset = off, true
			s = before
		}
	}
	rest, clock, ok := takeClock(s, c)
	if !ok {
		return civil{}, false
	}
	out.h, out.mi, out.s, out.ns, out.hasClock = clock.h, clock.mi, clock.s, clock.ns, clock.hasClock
	n := c.Names
	rs := markSuffixes([]rune(rest))
	words := append(refsOf(weekdayMark, 7, n.Days, n.DaysAbbr), refsOf(monthMark, 12, first(n.Months, 12), first(n.MonthsGen, 12), first(n.MonthsAbbr, 12), first(n.MonthsAbbrGen, 12))...)
	rs = replaceNames(rs, longestFirst(words))
	rs = replaceNames(rs, englishNames())
	rs = replaceNames(rs, longestFirst(refsOf(0, 1, patternWords(c))))
	month, weekday, beforeMonth, strict := -1, -1, 0, false
	var nums, gaps []string
	roles := map[int]rune{}
	gap := ""
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case r == monthMark || r == weekdayMark || r == digitMark:
			gap = ""
			j := i + 1
			for j < len(rs) && rs[j] >= '0' && rs[j] <= '9' {
				j++
			}
			idx := atoiSafe(string(rs[i+1 : j]))
			if r != weekdayMark {
				if month >= 0 && month != idx {
					return civil{}, false
				}
				month, beforeMonth, strict = idx, len(nums), strict || r == digitMark
			} else {
				if weekday >= 0 && weekday != idx {
					return civil{}, false
				}
				weekday = idx
			}
			i = j
		case r == yearSuffix || r == monthSuffix || r == daySuffix:
			roles[len(nums)-1] = r
			i++
		case r >= '0' && r <= '9':
			j := i
			for j < len(rs) && rs[j] >= '0' && rs[j] <= '9' {
				j++
			}
			nums, gaps = append(nums, string(rs[i:j])), append(gaps, gap)
			gap = ""
			i = j
		case unicode.IsLetter(r):
			return civil{}, false
		default:
			gap += string(r)
			i++
		}
	}
	if strict && (beforeMonth != 1 || len(nums[0]) < 3) {
		return civil{}, false
	}
	if month >= 0 || len(nums) > 0 {
		var y, mo, d int
		var given, ok bool
		if len(roles) > 0 && month < 0 {
			y, mo, d, given, ok = suffixDate(nums, gaps, roles, c)
		} else {
			y, mo, d, given, ok = assignDate(nums, month, beforeMonth > 0, c)
		}
		if !ok {
			return civil{}, false
		}
		if !given {
			y, out.noYear = nowYear(c), true
		}
		out.full = wholeNumbers(month, len(nums), len(roles))
		day, found := cal.Date(y, mo, d)
		if !found || weekday >= 0 && int(day.Weekday()) != weekday {
			return civil{}, false
		}
		out.y, out.mo, out.d, out.hasDate = day.Year(), int(day.Month()), day.Day(), true
	} else if weekday >= 0 || !out.hasClock {
		return civil{}, false
	}
	return out, true
}

// leads is whether the letter a comes before the letter b in a pattern, outside its quoted text.
func leads(pattern string, a, b rune) bool {
	in := false
	for _, r := range pattern {
		switch {
		case r == '\'' || r == '"':
			in = !in
		case !in && r == a:
			return true
		case !in && r == b:
			return false
		}
	}
	return false
}

// lonelyNumberIsDay is whether the one number beside a month name is the day: it is where the culture's month and day pattern puts the day on that side of the name, else the year where the year and month pattern puts the year there, else the day.
func lonelyNumberIsDay(before bool, c *culture.Culture) bool {
	return before == leads(c.Pat.MonthDay, 'd', 'M') || before != leads(c.Pat.YearMonth, 'y', 'M')
}

// assignDate gives the numbers of a date text, and the month a name gave (-1 for none), their year, month and day by the order of the culture; given is whether the text has a year.
func assignDate(nums []string, month int, before bool, c *culture.Culture) (y, mo, d int, given, ok bool) {
	long := func(s string) bool { return len(s) >= 3 }
	switch {
	case month >= 0:
		mo = month + 1
		switch len(nums) {
		case 1:
			if long(nums[0]) {
				return twoDigitYear(nums[0], c), mo, 1, true, true
			}
			if lonelyNumberIsDay(before, c) {
				return 0, mo, atoiSafe(nums[0]), false, true
			}
			return twoDigitYear(nums[0], c), mo, 1, true, true
		case 2:
			if long(nums[0]) || strings.HasPrefix(dateOrder(c), "y") && !long(nums[1]) {
				return twoDigitYear(nums[0], c), mo, atoiSafe(nums[1]), true, true
			}
			return twoDigitYear(nums[1], c), mo, atoiSafe(nums[0]), true, true
		}
	case len(nums) == 3:
		order := dateOrder(c)
		if long(nums[0]) {
			order = "ymd"
		} else if long(nums[2]) && order == "ymd" {
			order = "mdy"
		} else if long(nums[1]) && !long(nums[2]) {
			order = "myd"
		}
		vals := map[byte]string{}
		for i := 0; i < 3; i++ {
			vals[order[i]] = nums[i]
		}
		return twoDigitYear(vals['y'], c), atoiSafe(vals['m']), atoiSafe(vals['d']), true, true
	case len(nums) == 2:
		switch {
		case long(nums[0]):
			return twoDigitYear(nums[0], c), atoiSafe(nums[1]), 1, true, true
		case long(nums[1]):
			return twoDigitYear(nums[1], c), atoiSafe(nums[0]), 1, true, true
		}
		if leads(c.Pat.MonthDay, 'd', 'M') {
			return 0, atoiSafe(nums[1]), atoiSafe(nums[0]), false, true
		}
		return 0, atoiSafe(nums[0]), atoiSafe(nums[1]), false, true
	}
	return 0, 0, 0, false, false
}

// parseDateText is the text CAST reads for the date a PARSE text spells under a culture, in the type PARSE asks for; false says the text is no date.
func parseDateText(target, s string, c *culture.Culture) (string, bool) {
	cv, ok := parseCivil(s, c)
	if !ok {
		return "", false
	}
	if cv.hasOffset && cv.noYear && target == "DATETIMEOFFSET" {
		return "", false
	}
	y, mo, d := cv.y, cv.mo, cv.d
	if !cv.hasDate {
		now := functions.Clock()
		y, mo, d = now.Year(), int(now.Month()), now.Day()
	}
	t := time.Date(y, time.Month(mo), d, cv.h, cv.mi, cv.s, cv.ns, time.UTC)
	if cv.hasOffset && target != "DATETIMEOFFSET" {
		t = t.Add(-time.Duration(cv.offset) * time.Second)
	}
	switch target {
	case "DATE":
		return t.Format("2006-01-02"), true
	case "TIME":
		return t.Format("15:04:05.0000000"), true
	case "DATETIME", "SMALLDATETIME":
		ticks := (t.Nanosecond()*300 + 500000000) / 1000000000
		t = t.Add(-time.Duration(t.Nanosecond()))
		if target == "SMALLDATETIME" {
			if t.Second() >= 30 || ticks == 300 && t.Second() == 29 {
				t = t.Add(time.Minute)
			}
			return t.Format("2006-01-02T15:04:00"), true
		}
		if ticks == 300 {
			t, ticks = t.Add(time.Second), 0
		}
		return t.Format("2006-01-02T15:04:05") + fmt.Sprintf(".%03d", (ticks*1000+150)/300), true
	case "DATETIME2":
		return t.Format("2006-01-02T15:04:05.0000000"), true
	case "DATETIMEOFFSET":
		off, sign := cv.offset, "+"
		if off < 0 {
			sign, off = "-", -off
		}
		return t.Format("2006-01-02T15:04:05.0000000") + fmt.Sprintf("%s%02d:%02d", sign, off/3600, off%3600/60), true
	}
	return "", false
}

// numberBody reads the digits of a number text: the group separator where groups is set (anywhere after a digit), a fraction after dec, and where exponent is set the exponent that ends a float.
func numberBody(t string, dec, grp, altDec, altGrp string, groups, exponent bool) (whole, frac, exp string, seenDec, ok bool) {
	var w, f strings.Builder
	digits := false
	rest := t
	take := func(a, b string) string {
		switch {
		case a != "" && strings.HasPrefix(rest, a):
			return a
		case b != "" && strings.HasPrefix(rest, b):
			return b
		}
		return ""
	}
	for rest != "" {
		d, g := take(dec, altDec), take(grp, altGrp)
		if g == "" && rest[0] == ' ' && (grp == "\u00a0" || altGrp == "\u00a0") {
			g = " "
		}
		switch {
		case rest[0] >= '0' && rest[0] <= '9':
			if seenDec {
				f.WriteByte(rest[0])
			} else {
				w.WriteByte(rest[0])
			}
			digits = true
			rest = rest[1:]
		case d != "" && !seenDec:
			seenDec = true
			rest = rest[len(d):]
		case groups && !seenDec && digits && g != "":
			rest = rest[len(g):]
		case exponent && digits && (rest[0] == 'e' || rest[0] == 'E'):
			exp, rest = rest, ""
		default:
			return "", "", "", false, false
		}
	}
	return w.String(), f.String(), exp, seenDec, digits
}

// parseNumberText is the text CAST reads for the number a PARSE text spells under a culture, as .NET reads it for the type: a whole number and a decimal take the group separator anywhere and a sign before or after, a float takes an exponent and no groups, a money takes the currency symbol of its culture and parentheses; false says the text is no number.
func parseNumberText(target, s string, c *culture.Culture) (string, bool) {
	t := strings.Trim(s, whiteSpace)
	money := target == "MONEY" || target == "SMALLMONEY"
	float := target == "FLOAT" || target == "REAL"
	dec, grp, altDec, altGrp := c.Num.Dec, c.Num.Grp, "", ""
	neg, symLead := false, false
	if money {
		dec, grp, altDec, altGrp = c.Cur.Dec, c.Cur.Grp, c.Num.Dec, c.Num.Grp
		if sym := c.Cur.Sym; sym != "" && strings.Contains(t, sym) {
			i := strings.Index(t, sym)
			before, after := t[:i], t[i+len(sym):]
			if strings.ContainsAny(before, "0123456789") && strings.ContainsAny(after, "0123456789") {
				return "", false
			}
			if symLead = !strings.ContainsAny(before, "0123456789"); symLead {
				if k := strings.IndexAny(before, "+-"); k >= 0 && k < len(before)-1 {
					return "", false
				}
			}
			t = strings.TrimSpace(before) + strings.TrimSpace(after)
			if symLead {
				altDec, altGrp = "", ""
			}
		}
		if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
			neg, t = true, strings.TrimSpace(t[1:len(t)-1])
		}
	}
	signs := []string{"-", "+"}
	lead, trail := "", ""
	for _, sg := range signs {
		if sg != "" && strings.HasPrefix(t, sg) {
			lead, t = sg, t[len(sg):]
			if symLead {
				t = strings.TrimLeft(t, whiteSpace)
			}
			break
		}
	}
	for _, sg := range signs {
		if !float && sg != "" && strings.HasSuffix(t, sg) {
			trail, t = sg, strings.TrimRight(t[:len(t)-len(sg)], whiteSpace)
			break
		}
	}
	if lead != "" && trail != "" || neg && (lead != "" || trail != "") {
		return "", false
	}
	if lead == "-" || trail == "-" {
		neg = true
	}
	whole, frac, exp, seenDec, ok := numberBody(t, dec, grp, altDec, altGrp, !float, float)
	if !ok {
		return "", false
	}
	sign := ""
	if neg {
		sign = "-"
	}
	switch target {
	case "INT", "SMALLINT", "TINYINT", "BIGINT":
		if whole == "" || strings.Trim(frac, "0") != "" {
			return "", false
		}
		return sign + whole, true
	case "FLOAT", "REAL":
		text := sign + whole
		if seenDec {
			text += "." + frac
		}
		text += exp
		return text, reParseFloat.MatchString(text)
	}
	if whole == "" {
		whole = "0"
	}
	if frac != "" {
		return sign + whole + "." + frac, true
	}
	return sign + whole, true
}

// parseText is the text CAST reads for what a PARSE text spells under a culture, or false where PARSE does not read it.
func parseText(ve *tds.ValueExpr, s string, c *culture.Culture) (string, bool) {
	switch ve.Cast {
	case "DATE", "TIME", "DATETIME", "SMALLDATETIME", "DATETIME2", "DATETIMEOFFSET":
		return parseDateText(ve.Cast, s, c)
	}
	return parseNumberText(ve.Cast, s, c)
}
