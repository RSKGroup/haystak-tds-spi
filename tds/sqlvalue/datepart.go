// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ErrDateRange is the error of a date function whose result lies outside years 1 to 9999 or outside what the count can hold.
var ErrDateRange = errors.New("the result is outside the range of dates SQL Server holds")

// ErrDatePart is the error of a datepart that T-SQL does not know.
var ErrDatePart = errors.New("unknown datepart")

var dateParts = map[string]string{
	"year": "year", "yy": "year", "yyyy": "year",
	"quarter": "quarter", "qq": "quarter", "q": "quarter",
	"month": "month", "mm": "month", "m": "month",
	"dayofyear": "dayofyear", "dy": "dayofyear", "y": "dayofyear",
	"day": "day", "dd": "day", "d": "day",
	"week": "week", "wk": "week", "ww": "week",
	"weekday": "weekday", "dw": "weekday", "w": "weekday",
	"hour": "hour", "hh": "hour",
	"minute": "minute", "mi": "minute", "n": "minute",
	"second": "second", "ss": "second", "s": "second",
	"millisecond": "millisecond", "ms": "millisecond",
	"microsecond": "microsecond", "mcs": "microsecond",
	"nanosecond": "nanosecond", "ns": "nanosecond",
	"iso_week": "iso_week", "isowk": "iso_week", "isoww": "iso_week",
	"tzoffset": "tzoffset", "tz": "tzoffset",
}

// DatePartName is the canonical name of a datepart keyword or abbreviation, in any case; false for a word that is no datepart.
// iso_week is a datepart of DATEPART, DATENAME and DATETRUNC only, and tzoffset of DATEPART and DATENAME: DateAdd and DateDiff refuse them, as SQL Server does.
func DatePartName(word string) (string, bool) {
	name, ok := dateParts[strings.ToLower(word)]
	return name, ok
}

// DatePart is DATEPART(part, t) with DATEFIRST 7: Sunday is weekday 1 and week 1 is the week that holds January 1.
func DatePart(part string, t time.Time) (int64, bool) {
	name, ok := DatePartName(part)
	if !ok {
		return 0, false
	}
	switch name {
	case "year":
		return int64(t.Year()), true
	case "quarter":
		return int64((t.Month()-1)/3 + 1), true
	case "month":
		return int64(t.Month()), true
	case "dayofyear":
		return int64(t.YearDay()), true
	case "day":
		return int64(t.Day()), true
	case "week":
		jan1 := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC).Weekday()
		return int64((t.YearDay()-1+int(jan1))/7 + 1), true
	case "weekday":
		return int64(t.Weekday()) + 1, true
	case "iso_week":
		_, week := t.ISOWeek()
		return int64(week), true
	case "tzoffset":
		_, off := t.Zone()
		return int64(off / 60), true
	case "hour":
		return int64(t.Hour()), true
	case "minute":
		return int64(t.Minute()), true
	case "second":
		return int64(t.Second()), true
	case "millisecond":
		return int64(t.Nanosecond() / 1e6), true
	case "microsecond":
		return int64(t.Nanosecond() / 1e3), true
	}
	return int64(t.Nanosecond()), true
}

// maxDays bounds the days a DATEADD may move a date, past which the year is outside 1 to 9999 whatever the date.
const maxDays = 4000000

// DateAdd is DATEADD(part, n, t): a month, quarter or year clamps to the last day of the month it lands in, and a result outside years 1 to 9999 is ErrDateRange.
func DateAdd(part string, n int64, t time.Time) (time.Time, error) {
	name, ok := DatePartName(part)
	if !ok || name == "iso_week" || name == "tzoffset" {
		return time.Time{}, ErrDatePart
	}
	var out time.Time
	switch name {
	case "year", "quarter", "month":
		per := map[string]int64{"year": 12, "quarter": 3, "month": 1}[name]
		if n > math.MaxInt32 || n < math.MinInt32 {
			return time.Time{}, ErrDateRange
		}
		total := int64(t.Year())*12 + int64(t.Month()-1) + n*per
		y, m := total/12, time.Month(total%12+1)
		if total < 0 || y < 1 || y > 9999 {
			return time.Time{}, ErrDateRange
		}
		d := t.Day()
		if dim := daysInMonth(int(y), m); d > dim {
			d = dim
		}
		out = time.Date(int(y), m, d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	case "week", "day", "dayofyear", "weekday":
		days := n
		if name == "week" {
			if n > maxDays || n < -maxDays {
				return time.Time{}, ErrDateRange
			}
			days = n * 7
		}
		if days > maxDays || days < -maxDays {
			return time.Time{}, ErrDateRange
		}
		out = t.AddDate(0, 0, int(days))
	default:
		perSecond := map[string]int64{"hour": 0, "minute": 0, "second": 1, "millisecond": 1e3, "microsecond": 1e6, "nanosecond": 1e9}[name]
		var secs, nanos int64
		switch name {
		case "hour":
			if n > math.MaxInt64/3600 || n < math.MinInt64/3600 {
				return time.Time{}, ErrDateRange
			}
			secs = n * 3600
		case "minute":
			if n > math.MaxInt64/60 || n < math.MinInt64/60 {
				return time.Time{}, ErrDateRange
			}
			secs = n * 60
		default:
			secs = floorDiv(n, perSecond)
			nanos = (n - secs*perSecond) * (1e9 / perSecond)
		}
		days := floorDiv(secs, 86400)
		if days > maxDays || days < -maxDays {
			return time.Time{}, ErrDateRange
		}
		out = t.AddDate(0, 0, int(days)).Add(time.Duration(secs-days*86400)*time.Second + time.Duration(nanos))
	}
	if out.Year() < 1 || out.Year() > 9999 {
		return time.Time{}, ErrDateRange
	}
	return out, nil
}

// ticksPerDay is the 1/300 s ticks a datetime counts in a day.
const ticksPerDay = 86400 * 300

// dayTicks is the ticks since midnight of t's own day, to the nearest tick; it is ticksPerDay for a time within half a tick of the next midnight.
func dayTicks(t time.Time) int64 {
	secs := int64(t.Hour()*3600 + t.Minute()*60 + t.Second())
	return secs*300 + (int64(t.Nanosecond())*300+5e8)/1e9
}

// atTicks is the instant that many ticks after midnight of the day of day, a datetime's own millisecond (1, 2, 3 ticks are .003, .007, .010); ticks may run past either end of the day.
func atTicks(day time.Time, ticks int64) time.Time {
	shift := floorDiv(ticks, ticksPerDay)
	rem := ticks - shift*ticksPerDay
	sec, frac := rem/300, rem%300
	ms := int((frac*10 + 1) / 3)
	return time.Date(day.Year(), day.Month(), day.Day()+int(shift), int(sec/3600), int(sec%3600/60), int(sec%60), ms*1e6, day.Location())
}

// AddDays is datetime + n: the whole days of n move the date, and a fraction of a day counts in the 1/300 s ticks a datetime holds (round(n * 86400 * 300), 3.333 ms each), so 0.3333 is 07:59:57.120; a result outside years 1 to 9999, or an n past them, is ErrDateRange.
func AddDays(t time.Time, n float64) (time.Time, error) {
	if math.IsNaN(n) {
		n = 0
	}
	if n > maxDays || n < -maxDays {
		return time.Time{}, ErrDateRange
	}
	ticks := int64(math.Round(n * ticksPerDay))
	var out time.Time
	if ticks%ticksPerDay == 0 {
		out = time.Date(t.Year(), t.Month(), t.Day()+int(ticks/ticksPerDay), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	} else {
		out = atTicks(t, dayTicks(t)+ticks)
	}
	if out.Year() < 1 || out.Year() > 9999 {
		return time.Time{}, ErrDateRange
	}
	return out, nil
}

// PlusDays is the DATEADD that datetime + n is with the fraction of a day counted in whole seconds; AddDays is SQL Server's rule, which counts it in ticks.
//
// Deprecated: use AddDays.
func PlusDays(n float64) (part string, count int64) {
	switch {
	case math.IsNaN(n):
		return "day", 0
	case n > 1e9:
		return "day", 1e9
	case n < -1e9:
		return "day", -1e9
	case n == math.Trunc(n):
		return "day", int64(n)
	}
	return "second", int64(math.Round(n * 86400))
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// DateDiff is DATEDIFF_BIG(part, from, to): the datepart boundaries crossed on the wall clock, not the whole units elapsed; a week begins on Sunday whatever DATEFIRST is.
func DateDiff(part string, from, to time.Time) (int64, error) {
	name, ok := DatePartName(part)
	if !ok || name == "iso_week" || name == "tzoffset" {
		return 0, ErrDatePart
	}
	wall := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	}
	a, b := wall(from), wall(to)
	day := func(t time.Time) int64 { return floorDiv(t.Unix(), 86400) }
	switch name {
	case "year":
		return int64(b.Year() - a.Year()), nil
	case "quarter":
		return int64((b.Year()-a.Year())*4 + (int(b.Month())-1)/3 - (int(a.Month())-1)/3), nil
	case "month":
		return int64((b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())), nil
	case "dayofyear", "day", "weekday":
		return day(b) - day(a), nil
	case "week":
		return floorDiv(day(b)-3, 7) - floorDiv(day(a)-3, 7), nil // 1970-01-04 was a Sunday
	case "hour":
		return floorDiv(b.Unix(), 3600) - floorDiv(a.Unix(), 3600), nil
	case "minute":
		return floorDiv(b.Unix(), 60) - floorDiv(a.Unix(), 60), nil
	case "second":
		return b.Unix() - a.Unix(), nil
	case "millisecond":
		return (b.Unix()-a.Unix())*1e3 + int64(floorDiv(int64(b.Nanosecond()), 1e6)-floorDiv(int64(a.Nanosecond()), 1e6)), nil
	case "microsecond":
		return (b.Unix()-a.Unix())*1e6 + int64(floorDiv(int64(b.Nanosecond()), 1e3)-floorDiv(int64(a.Nanosecond()), 1e3)), nil
	}
	secs := b.Unix() - a.Unix()
	if limit := int64(math.MaxInt64/1_000_000_000 - 1); secs > limit || secs < -limit {
		return 0, ErrDateRange
	}
	return secs*1e9 + int64(b.Nanosecond()-a.Nanosecond()), nil
}

// OffsetText is a UTC offset in minutes as DATENAME(tzoffset, ...) writes it: +01:00, -05:30.
func OffsetText(minutes int64) string {
	sign := "+"
	if minutes < 0 {
		sign, minutes = "-", -minutes
	}
	return sign + twoDigits(minutes/60) + ":" + twoDigits(minutes%60)
}

func twoDigits(n int64) string {
	if n < 10 {
		return "0" + strconv.FormatInt(n, 10)
	}
	return strconv.FormatInt(n, 10)
}

var reTextOffset = regexp.MustCompile(`^(.*?)\s*(Z|[+-]\d{1,2}:\d{2})$`)

// ParseDateWithOffset reads a date text that ends in an offset (+01:00, -05:30, Z) as the time it names in that offset, which DATEPART(tzoffset, ...) reads back; false for a text with no offset or no date.
func ParseDateWithOffset(text string) (time.Time, bool) {
	m := reTextOffset.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return time.Time{}, false
	}
	t, ok := ParseDate(m[1], NoStyle)
	if !ok {
		return time.Time{}, false
	}
	off := 0
	if m[2] != "Z" {
		sign := 1
		if m[2][0] == '-' {
			sign = -1
		}
		h, mm, _ := strings.Cut(m[2][1:], ":")
		hh, _ := strconv.Atoi(h)
		mi, _ := strconv.Atoi(mm)
		if hh > 14 || mi > 59 {
			return time.Time{}, false
		}
		off = sign * (hh*3600 + mi*60)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.FixedZone("", off)), true
}
