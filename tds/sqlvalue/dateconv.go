// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// NoStyle is the style of a conversion written without one (CAST, or CONVERT with two arguments).
const NoStyle = -1

var (
	reYearFirst = regexp.MustCompile(`^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})(?:[ T]+(.+))?$`)
	reNumeric   = regexp.MustCompile(`^(\d{1,2})[-/.](\d{1,2})[-/.](\d{4}|\d{2})(?:\s+(.+))?$`)
	reUnsep     = regexp.MustCompile(`^(\d{8}|\d{6}|\d{4})(?:\s+(.+))?$`)
	reMonYear   = regexp.MustCompile(`^([A-Za-z]{3,9}),?\s+(\d{4})(?:\s+(.+))?$`)
	reYearMon   = regexp.MustCompile(`^(\d{4})\s+([A-Za-z]{3,9})(?:\s+(.+))?$`)
	reMonFirst  = regexp.MustCompile(`^([A-Za-z]{3,9})\.?\s+(\d{1,2}),?\s+(\d{4}|\d{2})(?:\s+(.+))?$`)
	reDayFirst  = regexp.MustCompile(`^(\d{1,2})\s+([A-Za-z]{3,9})\.?,?\s+(\d{4}|\d{2})(?:\s+(.+))?$`)
	reClock     = regexp.MustCompile(`^(\d{1,2})(?::(\d{1,2}))?(?::(\d{1,2}))?(?:[.:](\d{1,9}))?\s*([AaPp][Mm])?Z?$`)
)

var monthAbbr = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

var monthFull = [...]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

// monthExact is the month a text names in full or by its three-letter abbreviation, which is what a month and a year read.
func monthExact(s string) (int, bool) {
	for i := range monthAbbr {
		if strings.EqualFold(s, monthAbbr[i]) || strings.EqualFold(s, monthFull[i]) {
			return i + 1, true
		}
	}
	return 0, false
}

// styleOrder is the field order a style reads m/d/y text in; year-first text reads the same under every style.
func styleOrder(style int) string {
	switch style {
	case 3, 103, 4, 104, 5, 105, 6, 106, 13, 113, 130, 131:
		return "dmy"
	case 2, 102, 11, 111, 12, 112, 20, 120, 21, 121, 23, 25, 126, 127:
		return "ymd"
	}
	return "mdy" // us_english's DATEFORMAT, which is also what an unstyled conversion uses
}

// ParseDate reads text as CONVERT does with style (NoStyle: the mdy default); empty text is 1900-01-01, as in SQL Server.
func ParseDate(s string, style int) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC), true
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, true
	}
	if m := reYearFirst.FindStringSubmatch(s); m != nil {
		return dateAt(atoi(m[1]), atoi(m[2]), atoi(m[3]), m[4])
	}
	if m := reNumeric.FindStringSubmatch(s); m != nil {
		a, b, y := atoi(m[1]), atoi(m[2]), fullYear(m[3])
		switch styleOrder(style) {
		case "mdy":
			return dateAt(y, a, b, m[4])
		case "dmy":
			return dateAt(y, b, a, m[4])
		}
		if len(m[3]) == 2 { // yy/mm/dd under a year-first style
			return dateAt(fullYear(m[1]), b, atoi(m[3]), m[4])
		}
		return time.Time{}, false
	}
	if m := reYearMon.FindStringSubmatch(s); m != nil {
		if mon, ok := monthExact(m[2]); ok {
			return dateAt(atoi(m[1]), mon, 1, m[3])
		}
	}
	if m := reUnsep.FindStringSubmatch(s); m != nil {
		d := m[1]
		switch len(d) {
		case 8:
			return dateAt(atoi(d[:4]), atoi(d[4:6]), atoi(d[6:]), m[2])
		case 6:
			return dateAt(fullYear(d[:2]), atoi(d[2:4]), atoi(d[4:]), m[2])
		}
		return dateAt(atoi(d), 1, 1, m[2])
	}
	if m := reMonFirst.FindStringSubmatch(s); m != nil {
		if mon, ok := monthNumber(m[1]); ok {
			return dateAt(fullYear(m[3]), mon, atoi(m[2]), m[4])
		}
	}
	if m := reDayFirst.FindStringSubmatch(s); m != nil {
		if mon, ok := monthNumber(m[2]); ok {
			return dateAt(fullYear(m[3]), mon, atoi(m[1]), m[4])
		}
	}
	if m := reMonYear.FindStringSubmatch(s); m != nil {
		if mon, ok := monthExact(m[1]); ok {
			return dateAt(atoi(m[2]), mon, 1, m[3])
		}
	}
	if strings.Contains(s, ":") || strings.HasSuffix(strings.ToUpper(s), "M") {
		return dateAt(1900, 1, 1, s) // a time alone falls on SQL Server's base date
	}
	return time.Time{}, false
}

func dateAt(y, m, d int, clock string) (time.Time, bool) {
	if y < 1 || y > 9999 || m < 1 || m > 12 || d < 1 || d > daysInMonth(y, time.Month(m)) {
		return time.Time{}, false
	}
	var h, mi, sec, ns int
	if clock = strings.TrimSpace(clock); clock != "" {
		c := reClock.FindStringSubmatch(clock)
		if c == nil || (c[2] == "" && c[5] == "") {
			return time.Time{}, false
		}
		h, mi, sec = atoi(c[1]), atoi(c[2]), atoi(c[3])
		if c[4] != "" {
			frac := (c[4] + "000000000")[:9]
			ns = atoi(frac)
		}
		switch strings.ToUpper(c[5]) {
		case "AM":
			if h == 12 {
				h = 0
			}
		case "PM":
			if h < 12 {
				h += 12
			}
		}
		if h > 23 || mi > 59 || sec > 59 {
			return time.Time{}, false
		}
	}
	return time.Date(y, time.Month(m), d, h, mi, sec, ns, time.UTC), true
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// fullYear widens a two-digit year by SQL Server's default cutoff: 00-49 are 20xx, 50-99 are 19xx.
func fullYear(s string) int {
	y := atoi(s)
	if len(s) == 2 {
		if y < 50 {
			return 2000 + y
		}
		return 1900 + y
	}
	return y
}

func monthNumber(s string) (int, bool) {
	if len(s) < 3 {
		return 0, false
	}
	for i, m := range monthAbbr {
		if strings.EqualFold(s[:3], m) {
			return i + 1, true
		}
	}
	return 0, false
}

// FormatDate writes t as CONVERT(varchar, t, style) does for a datetime; ok is false for a style it does not know.
func FormatDate(t time.Time, style int) (string, bool) {
	s, err := FormatDateAs(t, "datetime", 3, style, false)
	return s, err == nil
}

func daysInMonth(y int, m time.Month) int { return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day() }
