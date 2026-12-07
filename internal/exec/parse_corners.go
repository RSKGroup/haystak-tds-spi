// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/internal/culture"
)

var (
	englishMonths     = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	englishMonthsAbbr = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	englishDays       = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	englishDaysAbbr   = []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
)

// englishNames are the English names of the months and days, which .NET reads in every culture after the names of the culture itself.
func englishNames() []nameRef {
	out := refsOf(monthMark, 12, englishMonths, englishMonthsAbbr)
	out = append(out, refsOf(weekdayMark, 7, englishDays, englishDaysAbbr)...)
	return longestFirst(out)
}

// dotClockOf is the clock a text of dotted digit groups spells (hours, minutes, seconds, a fraction), as the cultures that put a point between hours and minutes read it.
func dotClockOf(g []string) (civil, bool) {
	if len(g) < 2 || len(g) > 4 {
		return civil{}, false
	}
	var v [3]int
	for i, x := range g {
		if i < 3 && len(x) > 2 || len(x) > 9 {
			return civil{}, false
		}
		if i < 3 {
			v[i] = atoiSafe(x)
		}
	}
	if v[0] > 23 || v[1] > 59 || v[2] > 59 {
		return civil{}, false
	}
	out := civil{h: v[0], mi: v[1], s: v[2], hasClock: true}
	if len(g) == 4 {
		out.ns = atoiSafe((g[3] + "000000000")[:9])
	}
	return out, true
}

// dotShape is whether the dotted groups can be a date: two or three groups of which exactly one is a four digit year.
func dotShape(g []string) bool {
	years := 0
	for _, x := range g {
		if len(x) == 4 {
			years++
		}
	}
	return (len(g) == 2 || len(g) == 3) && years == 1
}

func dotDate(g []string, c *culture.Culture) (civil, bool) {
	if !dotShape(g) {
		return civil{}, false
	}
	y, mo, d, _, ok := assignDate(g, -1, false, c)
	if !ok {
		return civil{}, false
	}
	day, found := c.Cal.Date(y, mo, d)
	if !found {
		return civil{}, false
	}
	return civil{y: day.Year(), mo: int(day.Month()), d: day.Day(), hasDate: true, full: len(g) == 3}, true
}

// dottedText reads a text of dotted digit groups alone, as a culture whose time separator is a point reads it: a clock when the groups make one, else a date where its date separator is a point too (a four digit year in it), else nothing. done is false for any other text.
func dottedText(s string, c *culture.Culture) (out civil, ok, done bool) {
	m := reParseDotOnly.FindStringSubmatch(s)
	if m == nil {
		return civil{}, false, false
	}
	dateDot := c.Names.DateSep == "."
	core := s
	if m[1] != "" {
		if !dateDot {
			return civil{}, false, true
		}
		core = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "."))
	}
	g := reParseDotSplit.Split(core, -1)
	if out, ok := dotClockOf(g); ok {
		return out, true, true
	}
	if dateDot {
		if out, ok := dotDate(g, c); ok {
			return out, true, true
		}
	}
	return civil{}, false, true
}

// dotRunsOK says whether the dotted digit runs of a text can be read in a culture whose time separator is a point: no run, one clock or one date (where the date separator is a point too), or a clock and a date.
func dotRunsOK(s string, c *culture.Culture) bool {
	runs := reParseDotRun.FindAllString(reParseClock.ReplaceAllString(s, " "), -1)
	dateDot := c.Names.DateSep == "."
	clocks, dates := 0, 0
	for _, r := range runs {
		g := reParseDotSplit.Split(r, -1)
		if _, ok := dotClockOf(g); ok {
			clocks++
		} else if dateDot && dotShape(g) {
			dates++
		} else {
			return false
		}
	}
	return clocks <= 1 && dates <= 1
}

// cjkClock puts a clock written with the characters for hour, minute and second (14, hour, 30, minute) as hours and minutes with a colon.
func cjkClock(s string) string {
	return reParseCJKClock.ReplaceAllStringFunc(s, func(t string) string {
		m := reParseCJKClock.FindStringSubmatch(t)
		out := fmt.Sprintf("%s:%02d", m[1], atoiSafe(m[2]))
		if m[3] != "" {
			out += fmt.Sprintf(":%02d", atoiSafe(m[3]))
		}
		return out
	})
}

func suffixMark(r rune) rune {
	switch r {
	case '\u5e74', '\ub144':
		return yearSuffix
	case '\u6708', '\uc6d4':
		return monthSuffix
	case '\u65e5', '\uc77c':
		return daySuffix
	}
	return 0
}

// markSuffixes puts a mark for each year, month or day character (CJK or Korean) that follows a number, which tells the number its place in the date whatever the culture.
func markSuffixes(rs []rune) []rune {
	out := make([]rune, 0, len(rs))
	for _, r := range rs {
		if k := suffixMark(r); k != 0 {
			j := len(out)
			for j > 0 && out[j-1] == ' ' {
				j--
			}
			if j > 0 && out[j-1] >= '0' && out[j-1] <= '9' {
				out = append(out[:j], k)
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

// monthBeside reads the number of a month character with the plain numbers beside it: the one after it (with nothing, a space, a point or a comma between) is the day, the one before it (with a space, a point or a comma between, or a dash or a slash if it has three digits or more) is the year.
func monthBeside(nums, gaps []string, at int, c *culture.Culture) (y, mo, d int, given, ok bool) {
	mo, d = atoiSafe(nums[at]), 1
	before, after := "", ""
	if at > 0 {
		before = nums[at-1]
	}
	if at+1 < len(nums) {
		after = nums[at+1]
	}
	if len(before) > 0 && len(before) < 3 && len(after) > 0 && len(after) < 3 && !strings.HasPrefix(dateOrder(c), "y") {
		before, after = after, before
	}
	if after != "" {
		if g := strings.TrimSpace(gaps[at+1]); g != "" && g != "." && g != "," {
			return 0, 0, 0, false, false
		}
		d = atoiSafe(after)
	}
	if before != "" {
		g := strings.TrimSpace(gaps[at])
		if (g == "-" || g == "/") && len(before) < 3 || g != "" && g != "." && g != "," && g != "-" && g != "/" {
			return 0, 0, 0, false, false
		}
		y, given = twoDigitYear(before, c), true
	}
	return y, mo, d, given, true
}

// suffixDate gives the year, month and day of the numbers a text marked by their characters (a last number with none is the day); what the text leaves out is the current year, January and the first.
func suffixDate(nums, gaps []string, roles map[int]rune, c *culture.Culture) (y, mo, d int, given, ok bool) {
	if len(roles) == 1 && len(nums) <= 3 {
		for at, r := range roles {
			if r == monthSuffix && at <= 1 && len(nums) <= at+2 {
				return monthBeside(nums, gaps, at, c)
			}
		}
	}
	last := len(nums) - 1
	if len(roles) == last {
		hasDay := false
		for _, r := range roles {
			hasDay = hasDay || r == daySuffix
		}
		if _, marked := roles[last]; !marked && !hasDay {
			roles[last] = daySuffix
		}
	}
	if len(roles) != len(nums) {
		return 0, 0, 0, false, false
	}
	mo, d = 1, 1
	seen := map[rune]bool{}
	for i, n := range nums {
		r := roles[i]
		if seen[r] {
			return 0, 0, 0, false, false
		}
		seen[r] = true
		switch r {
		case yearSuffix:
			y, given = twoDigitYear(n, c), true
		case monthSuffix:
			mo = atoiSafe(n)
		case daySuffix:
			d = atoiSafe(n)
		}
	}
	return y, mo, d, given, true
}

// offsetOf is the zone offset in seconds of a match of reParseOffset: the hours, the hours and the minutes after a colon, or three or four digits of hours and minutes; ok is false for a minute past 59.
func offsetOf(m []string) (int, bool) {
	hh, mm := m[2], m[3]
	if run := m[4]; run != "" {
		hh, mm = run, "0"
		if len(run) > 2 {
			hh, mm = run[:len(run)-2], run[len(run)-2:]
		}
	}
	if atoiSafe(mm) > 59 {
		return 0, false
	}
	off := atoiSafe(hh)*3600 + atoiSafe(mm)*60
	if m[1] == "-" {
		off = -off
	}
	return off, true
}

func endsWithDesignator(t string, c *culture.Culture) bool {
	low := strings.ToLower(t)
	for _, d := range []string{c.Names.AM, c.Names.PM, "AM", "PM"} {
		if d != "" && strings.HasSuffix(low, strings.ToLower(d)) {
			return true
		}
	}
	return false
}

func endsInDigit(s string) bool {
	return s != "" && s[len(s)-1] >= '0' && s[len(s)-1] <= '9'
}

// offsetFollows is whether a zone offset can come after the text: after a clock (with its AM or PM) or after a year, month or day character.
func offsetFollows(before string, c *culture.Culture) bool {
	t := strings.TrimRight(before, whiteSpace)
	if t == "" {
		return false
	}
	if c.Names.TimeSep == "." && dotClock(before) != nil {
		return true
	}
	if last, size := utf8.DecodeLastRuneInString(t); last < '0' || last > '9' {
		return strings.Contains(t, ":") && endsWithDesignator(t, c) || suffixMark(last) != 0 && endsInDigit(strings.TrimRight(t[:len(t)-size], whiteSpace))
	}
	ms := reParseClock.FindAllStringIndex(t, -1)
	return len(ms) > 0 && ms[len(ms)-1][1] == len(t)
}

// dateFollows is whether a zone offset can follow the text because the text has a whole date (day, month and year, with a clock before it or none): the offset moves the day it names.
func dateFollows(before string, c *culture.Culture) bool {
	d, ok := parseCivil(before, c)
	return ok && d.full && !d.hasOffset
}

// wholeNumbers is whether the numbers of a date text give a day, a month and a year: three numbers, or two beside a month name; a text with year, month and day characters has three.
func wholeNumbers(month, nums, roles int) bool {
	if roles > 0 {
		return nums == 3
	}
	return month >= 0 && nums == 2 || month < 0 && nums == 3
}
