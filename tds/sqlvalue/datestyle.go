// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"fmt"
	"strings"
	"time"
)

// dateStyle is one CONVERT style of a date or time: the Go layout of its date part, the kind of its clock part, and whether the text carries the date and the clock of a datetime.
type dateStyle struct {
	date  string
	clock string
}

// The clock kinds of a style: the 12-hour clock without seconds (0), with seconds and fraction (9), with seconds and a space before AM or PM (22), the 24-hour clock with a fraction after a colon for a datetime (13, 14) or always after a point (21, 25 to 30), without (8, 20, 24, 126), and the six digits of 115.
const (
	clockNone    = ""
	clockAMPM    = "ampm"
	clockAMPMSec = "ampmsec"
	clockAMPMSp  = "ampmsp"
	clockFrac    = "frac"
	clockDot     = "dot"
	clockSec     = "sec"
	clockCompact = "compact"
)

var dateStyles = map[int]dateStyle{
	0: {"Jan _2 2006", clockAMPM}, 1: {"01/02/06", ""}, 2: {"06.01.02", ""}, 3: {"02/01/06", ""}, 4: {"02.01.06", ""}, 5: {"02-01-06", ""}, 6: {"02 Jan 06", ""}, 7: {"Jan 02, 06", ""},
	8: {"", clockSec}, 9: {"Jan _2 2006", clockAMPMSec}, 10: {"01-02-06", ""}, 11: {"06/01/02", ""}, 12: {"060102", ""}, 13: {"02 Jan 2006", clockFrac}, 14: {"", clockFrac},
	20: {"2006-01-02", clockSec}, 21: {"2006-01-02", clockDot}, 22: {"01/02/06", clockAMPMSp}, 23: {"2006-01-02", ""}, 24: {"", clockSec}, 25: {"2006-01-02", clockDot},
	26: {"2006-02-01", clockDot}, 27: {"01-02-2006", clockDot}, 28: {"01-2006-02", clockDot}, 29: {"02-01-2006", clockDot}, 30: {"02-2006-01", clockDot},
	31: {"2006-02-01", ""}, 32: {"01-02-2006", ""}, 33: {"01-2006-02", ""}, 34: {"02-01-2006", ""}, 35: {"02-2006-01", ""},
	101: {"01/02/2006", ""}, 102: {"2006.01.02", ""}, 103: {"02/01/2006", ""}, 104: {"02.01.2006", ""}, 105: {"02-01-2006", ""}, 106: {"02 Jan 2006", ""}, 107: {"Jan 02, 2006", ""},
	110: {"01-02-2006", ""}, 111: {"2006/01/02", ""}, 112: {"20060102", ""}, 115: {"", clockCompact},
	126: {"2006-01-02T", clockSec}, 127: {"2006-01-02T", clockSec}, 130: {"hijri130", clockAMPMSec}, 131: {"hijri131", clockAMPMSec},
}

// hijriNames are the Arabic month names of the Hijri styles as SQL Server writes them to an nvarchar and an nchar; a varchar or a char holds a question mark for each letter.
var hijriNames = []string{"\u0645\u062d\u0631\u0645", "\u0635\u0641\u0631", "\u0631\u0628\u064a\u0639 \u0627\u0644\u0627\u0648\u0644", "\u0631\u0628\u064a\u0639 \u0627\u0644\u062b\u0627\u0646\u064a", "\u062c\u0645\u0627\u062f\u0649 \u0627\u0644\u0627\u0648\u0644\u0649", "\u062c\u0645\u0627\u062f\u0649 \u0627\u0644\u062b\u0627\u0646\u064a\u0629", "\u0631\u062c\u0628", "\u0634\u0639\u0628\u0627\u0646", "\u0631\u0645\u0636\u0627\u0646", "\u0634\u0648\u0627\u0644", "\u0630\u0648 \u0627\u0644\u0642\u0639\u062f\u0629", "\u0630\u0648 \u0627\u0644\u062d\u062c\u0629"}

func hijriMonthName(month int, wide bool) string {
	name := hijriNames[month-1]
	if wide {
		return name
	}
	return strings.Map(func(r rune) rune {
		if r == ' ' {
			return r
		}
		return '?'
	}, name)
}

// hijriStart is the first day of the Hijri calendar in the proleptic Gregorian calendar, which SQL Server's Kuwaiti algorithm starts at.
var hijriStart = time.Date(622, 7, 18, 0, 0, 0, 0, time.UTC)

// hijriLeapResidues are the years of each 30 that have 355 days in SQL Server's Kuwaiti algorithm (the year modulo 30).
var hijriLeapResidues = [...]int{2, 5, 7, 10, 13, 15, 18, 21, 24, 26, 29}

// hijriLeapsThrough is how many leap years the years 1 to n hold.
func hijriLeapsThrough(n int) int {
	k := n / 30 * len(hijriLeapResidues)
	for _, r := range hijriLeapResidues {
		if r <= n%30 {
			k++
		}
	}
	return k
}

func hijriLeap(year int) bool { return hijriLeapsThrough(year) != hijriLeapsThrough(year-1) }

// hijriMonthDays is the length of a Hijri month: odd months 30, even months 29, the last 30 in a leap year.
func hijriMonthDays(year, month int) int {
	if month%2 == 1 || (month == 12 && hijriLeap(year)) {
		return 30
	}
	return 29
}

// hijriDaysBefore is the days from the start of the calendar to the first day of year.
func hijriDaysBefore(year int) int { return (year-1)*354 + hijriLeapsThrough(year-1) }

// hijriParts is the day, month and year the Kuwaiti algorithm gives a Gregorian date; false before the calendar starts.
func hijriParts(t time.Time) (day, month, year int, ok bool) {
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	if t.Before(hijriStart) {
		return 0, 0, 0, false
	}
	days := int((t.Unix() - hijriStart.Unix()) / 86400)
	year = days*30/10631 + 1
	for hijriDaysBefore(year) > days {
		year--
	}
	for hijriDaysBefore(year+1) <= days {
		year++
	}
	rest := days - hijriDaysBefore(year)
	for month = 1; rest >= hijriMonthDays(year, month); month++ {
		rest -= hijriMonthDays(year, month)
	}
	return rest + 1, month, year, true
}

// hijriDate is a date in the Kuwaiti algorithm SQL Server uses for styles 130 and 131: the day padded to two places, then the month name or its two digits, then the year.
func hijriDate(t time.Time, layout string, wide bool) (string, error) {
	day, month, year, ok := hijriParts(t)
	if !ok {
		return "", sqlServerError("The date provided is before the start of the Hijri calendar which in Microsoft's 'Kuwaiti Algorithm' is July 15th, 622 C.E. (Julian calendar) or July 18th, 622 C.E (proleptic Gregorian calendar).")
	}
	if layout == "hijri131" {
		return fmt.Sprintf("%2d/%02d/%04d", day, month, year), nil
	}
	return fmt.Sprintf("%2d %s %04d", day, hijriMonthName(month, wide), year), nil
}

// stylePart is the date part of a style for a time.
func stylePart(t time.Time, layout string, wide bool) (string, error) {
	if strings.HasPrefix(layout, "hijri") {
		return hijriDate(t, layout, wide)
	}
	return t.Format(strings.TrimSuffix(layout, "T")), nil
}

func init() {
	for style, want := range map[int]int{100: 0, 108: 8, 109: 9, 113: 13, 114: 14, 120: 20, 121: 21} {
		dateStyles[style] = dateStyles[want]
	}
}

// sqlServerError is the text SQL Server gives an error, which keeps its capital and its full stop.
type sqlServerError string

func (e sqlServerError) Error() string { return string(e) }

// HijriToGregorian is the Gregorian day the Kuwaiti algorithm gives a Hijri day; false for a day the calendar does not have.
func HijriToGregorian(year, month, day int) (time.Time, bool) {
	if year < 1 || month < 1 || month > 12 || day < 1 || day > hijriMonthDays(year, month) {
		return time.Time{}, false
	}
	days := hijriDaysBefore(year) + day - 1
	for m := 1; m < month; m++ {
		days += hijriMonthDays(year, m)
	}
	return hijriStart.AddDate(0, 0, days), true
}

// HijriMonthNumber is the number of the month an Arabic name of the Hijri styles gives, 0 for a word that is no month.
func HijriMonthNumber(name string) int {
	for i, n := range hijriNames {
		if n == name {
			return i + 1
		}
	}
	return 0
}

// FormatDateAs is CONVERT(varchar, value, style) of a value of SQL type kind (date, time, datetime, smalldatetime, datetime2 or datetimeoffset) with scale fraction digits; wide is nvarchar, which writes the Hijri months in Arabic letters. The error is SQL Server's own text for a style the type has no form for.
func FormatDateAs(t time.Time, kind string, scale, style int, wide bool) (string, error) {
	zone := " +00:00"
	if kind == "datetimeoffset" {
		if style == 127 {
			t = t.UTC()
		} else if _, off := t.Zone(); off != 0 {
			sign := '+'
			if off < 0 {
				sign, off = '-', -off
			}
			zone = fmt.Sprintf(" %c%02d:%02d", sign, off/3600, off%3600/60)
		}
	}
	spec, known := dateStyles[style]
	if !known {
		return "", sqlServerError(fmt.Sprintf("%d is not a valid style number when converting from %s to a character string.", style, kind))
	}
	hasDate, hasClock := spec.date != "", spec.clock != clockNone
	digits := scale
	if kind == "datetime" || kind == "smalldatetime" {
		digits = 3
	}
	switch kind {
	case "date":
		switch {
		case style == 14 || style == 114:
			return "", sqlServerError(fmt.Sprintf("%d is not a valid style number when converting from date to a character string.", style))
		case spec.clock == clockCompact:
			return "000000", nil
		case !hasDate:
			return "", sqlServerError("Error converting data type date to varchar.")
		}
		return stylePart(t, spec.date, wide)
	case "time":
		if !hasClock || spec.clock == clockCompact {
			return "", sqlServerError("Error converting data type time to varchar.")
		}
		return clockText(t, kind, spec, style, digits, true), nil
	}
	if spec.clock == clockCompact {
		return t.Format("150405"), nil
	}
	out := ""
	if hasDate {
		var err error
		if out, err = stylePart(t, spec.date, wide); err != nil {
			return "", err
		}
		if strings.HasSuffix(spec.date, "T") {
			out += "T"
		}
	}
	if hasClock {
		if hasDate && !strings.HasSuffix(spec.date, "T") {
			out += " "
		}
		out += clockText(t, kind, spec, style, digits, false)
	}
	if kind == "datetimeoffset" && hasClock {
		switch style {
		case 126:
			out += strings.TrimPrefix(zone, " ")
		case 127:
			out += "Z"
		default:
			out += zone
		}
	}
	return out, nil
}

// clockText is the clock part of a style: a datetime and a smalldatetime separate the fraction with a colon where the others use a point, a 12-hour clock pads its hour with a space except for the time type's own default, and a fraction of 126 and 127 is written only where it is not zero.
func clockText(t time.Time, kind string, spec dateStyle, style, digits int, timeType bool) string {
	frac := func(sep string) string {
		if digits <= 0 {
			return ""
		}
		return sep + fmt.Sprintf("%09d", t.Nanosecond())[:min(digits, 9)] + strings.Repeat("0", max(0, digits-9))
	}
	sep := "."
	if kind == "datetime" || kind == "smalldatetime" {
		sep = ":"
	}
	hour := t.Hour() % 12
	if hour == 0 {
		hour = 12
	}
	pad := fmt.Sprintf("%2d", hour)
	if timeType && style != 22 {
		pad = fmt.Sprintf("%d", hour)
	}
	if style == 130 || style == 131 {
		pad = fmt.Sprintf("%2d", hour)
	}
	switch spec.clock {
	case clockAMPM:
		return pad + t.Format(":04PM")
	case clockAMPMSec:
		return pad + t.Format(":04:05") + frac(sep) + t.Format("PM")
	case clockAMPMSp:
		return pad + t.Format(":04:05 PM")
	case clockFrac:
		return t.Format("15:04:05") + frac(sep)
	case clockDot:
		return t.Format("15:04:05") + frac(".")
	}
	out := t.Format("15:04:05")
	if (style == 126 || style == 127) && t.Nanosecond() != 0 {
		out += frac(".")
	}
	return out
}
