// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"strconv"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/culture"
)

// Moment is a date or a datetime argument of FORMAT; Zone says it is a datetimeoffset, which keeps its offset.
type Moment struct {
	T    time.Time
	Zone bool
}

// TimeOfDay is a time argument of FORMAT, which .NET reads as a TimeSpan: only the hour, minute, second and fraction of T count.
type TimeOfDay struct{ T time.Time }

var invariantNames = func() culture.Names {
	n := culture.Names{
		Months:     []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
		MonthsAbbr: []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
		Days:       []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
		DaysAbbr:   []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
		AM:         "AM", PM: "PM", DateSep: "/", TimeSep: ":", Era: "A.D.",
	}
	n.MonthsGen, n.MonthsAbbrGen = n.Months, n.MonthsAbbr
	return n
}()

// standardDate is the pattern of a one-letter date format and the moment it reads; ok is false for a letter .NET has no date format for.
func standardDate(ch byte, m Moment, c *culture.Culture) (string, Moment, bool) {
	p := c.Pat
	switch ch {
	case 'd':
		return p.ShortDate, m, true
	case 'D':
		return p.LongDate, m, true
	case 'f':
		return p.LongDate + " " + p.ShortTime, m, true
	case 'F':
		return p.LongDate + " " + p.LongTime, m, true
	case 'g':
		return p.ShortDate + " " + p.ShortTime, m, true
	case 'G':
		return p.ShortDate + " " + p.LongTime, m, true
	case 'm', 'M':
		return p.MonthDay, m, true
	case 'y', 'Y':
		return p.YearMonth, m, true
	case 't':
		return p.ShortTime, m, true
	case 'T':
		return p.LongTime, m, true
	case 's':
		return "yyyy'-'MM'-'dd'T'HH':'mm':'ss", m, true
	case 'o', 'O':
		return "yyyy'-'MM'-'dd'T'HH':'mm':'ss'.'fffffffK", m, true
	case 'u':
		return "yyyy'-'MM'-'dd HH':'mm':'ss'Z'", utc(m), true
	case 'U':
		if m.Zone {
			return "", m, false
		}
		return p.LongDate + " " + p.LongTime, m, true
	case 'r', 'R':
		return "ddd, dd MMM yyyy HH':'mm':'ss 'GMT'", utc(m), true
	}
	return "", m, false
}

func utc(m Moment) Moment {
	if m.Zone {
		m.T = m.T.UTC()
	}
	return m
}

func formatMoment(m Moment, f string, c *culture.Culture) any {
	if f == "" {
		f = "G"
		if m.Zone {
			return orNil(customDate(m, c.Pat.ShortDate+" "+c.Pat.LongTime+" zzz", c))
		}
	}
	if len(f) == 1 {
		pat, mm, ok := standardDate(f[0], m, c)
		if !ok {
			return nil
		}
		switch f[0] {
		case 'r', 'R':
			c = &culture.Culture{Names: invariantNames, Pat: c.Pat}
		case 'o', 'O', 's', 'u':
			gc := *c
			gc.Cal = culture.Gregorian
			c = &gc
		}
		return orNil(customDate(mm, pat, c))
	}
	return orNil(customDate(m, f, c))
}

func orNil(s string, ok bool) any {
	if !ok {
		return nil
	}
	return s
}

// repeat is the length of the run of ch that starts at i.
func repeat(f []rune, i int) int {
	n := 1
	for i+n < len(f) && f[i+n] == f[i] {
		n++
	}
	return n
}

// genitive is whether a month name written at f[i:i+n] takes its genitive form: the nearest day token (d or dd) before it or, failing that, after it.
func genitive(f []rune, i, n int) bool {
	j := i - 1
	for j >= 0 && f[j] != 'd' {
		j--
	}
	if j >= 0 {
		run := 0
		for k := j - 1; k >= 0 && f[k] == 'd'; k-- {
			run++
		}
		if run <= 1 {
			return true
		}
	}
	for j = i + n; j < len(f); j++ {
		if f[j] == 'd' {
			run := 1
			for j+run < len(f) && f[j+run] == 'd' {
				run++
			}
			return run <= 2
		}
	}
	return false
}

func digits(v, n int) string {
	return pad2(strconv.Itoa(v), n)
}

func offsetText(m Moment, n int) string {
	_, off := m.T.Zone()
	if !m.Zone {
		off = 0
	}
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	h, mi := off/3600, off%3600/60
	switch n {
	case 1:
		return sign + strconv.Itoa(h)
	case 2:
		return sign + digits(h, 2)
	}
	return sign + digits(h, 2) + ":" + digits(mi, 2)
}

// customDate is a .NET custom date format: the tokens it names, the separators of the culture for / and :, quoted text as it is; ok is false where .NET raises a format error.
func customDate(m Moment, format string, c *culture.Culture) (string, bool) {
	f := []rune(format)
	t := m.T
	var b strings.Builder
	n := c.Names
	var cy, cm, cd int
	read, inRange := false, true
	fields := func() bool {
		if !read {
			read = true
			cy, cm, cd, inRange = c.Cal.Fields(t)
		}
		return inRange
	}
	for i := 0; i < len(f); {
		ch := f[i]
		run := 1
		switch ch {
		case 'g':
			run = repeat(f, i)
			if !fields() {
				return "", false
			}
			b.WriteString(n.Era)
		case 'h':
			run = repeat(f, i)
			h := t.Hour() % 12
			if h == 0 {
				h = 12
			}
			b.WriteString(digits(h, min(run, 2)))
		case 'H':
			run = repeat(f, i)
			b.WriteString(digits(t.Hour(), min(run, 2)))
		case 'm':
			run = repeat(f, i)
			b.WriteString(digits(t.Minute(), min(run, 2)))
		case 's':
			run = repeat(f, i)
			b.WriteString(digits(t.Second(), min(run, 2)))
		case 'f', 'F':
			run = repeat(f, i)
			if run > 7 {
				return "", false
			}
			frac := digits(t.Nanosecond()/100, 7)[:run]
			if ch == 'F' {
				if frac = strings.TrimRight(frac, "0"); frac == "" {
					s := b.String()
					if strings.HasSuffix(s, ".") {
						b.Reset()
						b.WriteString(s[:len(s)-1])
					}
					break
				}
			}
			b.WriteString(frac)
		case 't':
			run = repeat(f, i)
			d := n.AM
			if t.Hour() >= 12 {
				d = n.PM
			}
			if run == 1 {
				d = firstRune(d)
			}
			b.WriteString(d)
		case 'd':
			run = repeat(f, i)
			switch {
			case run <= 2:
				if !fields() {
					return "", false
				}
				b.WriteString(digits(cd, run))
			case run == 3:
				b.WriteString(n.DaysAbbr[t.Weekday()])
			default:
				b.WriteString(n.Days[t.Weekday()])
			}
		case 'M':
			run = repeat(f, i)
			if !fields() {
				return "", false
			}
			mo := cm - 1
			switch {
			case run <= 2:
				b.WriteString(digits(mo+1, run))
			case run == 3:
				if genitive(f, i, run) {
					b.WriteString(n.MonthsAbbrGen[mo])
				} else {
					b.WriteString(n.MonthsAbbr[mo])
				}
			default:
				if genitive(f, i, run) {
					b.WriteString(n.MonthsGen[mo])
				} else {
					b.WriteString(n.Months[mo])
				}
			}
		case 'y':
			run = repeat(f, i)
			if !fields() {
				return "", false
			}
			if run <= 2 {
				b.WriteString(digits(cy%100, run))
			} else {
				b.WriteString(digits(cy, run))
			}
		case 'z':
			run = repeat(f, i)
			b.WriteString(offsetText(m, min(run, 3)))
		case 'K':
			if m.Zone {
				b.WriteString(offsetText(m, 3))
			}
		case ':':
			b.WriteString(n.TimeSep)
		case '/':
			b.WriteString(n.DateSep)
		case '\'', '"':
			j := i + 1
			for j < len(f) && f[j] != ch {
				b.WriteRune(f[j])
				j++
			}
			if j >= len(f) {
				return "", false
			}
			run = j + 1 - i
		case '%':
			if i+1 >= len(f) || f[i+1] == '%' {
				return "", false
			}
			s, ok := customDate(m, string(f[i+1]), c)
			if !ok {
				return "", false
			}
			b.WriteString(s)
			run = 2
		case '\\':
			if i+1 >= len(f) {
				return "", false
			}
			b.WriteRune(f[i+1])
			run = 2
		default:
			b.WriteRune(ch)
		}
		i += run
	}
	return b.String(), true
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}

// formatClock is a time formatted as .NET formats a TimeSpan: the standard c, t, T, g and G, or a custom pattern of h, m, s, f, F and quoted text.
func formatClock(k TimeOfDay, f string, c *culture.Culture) any {
	if f == "" {
		f = "c"
	}
	if len(f) > 1 {
		return orNil(clockCustom(k, f))
	}
	t := k.T
	h, mi, s, ticks := t.Hour(), t.Minute(), t.Second(), t.Nanosecond()/100
	frac7 := digits(ticks, 7)
	switch f {
	case "c", "t", "T":
		out := digits(h, 2) + ":" + digits(mi, 2) + ":" + digits(s, 2)
		if ticks != 0 {
			out += "." + frac7
		}
		return out
	case "g":
		out := strconv.Itoa(h) + ":" + digits(mi, 2) + ":" + digits(s, 2)
		if ticks != 0 {
			out += c.Num.Dec + strings.TrimRight(frac7, "0")
		}
		return out
	case "G":
		return "0:" + digits(h, 2) + ":" + digits(mi, 2) + ":" + digits(s, 2) + c.Num.Dec + frac7
	}
	return nil
}

func clockCustom(k TimeOfDay, f string) (string, bool) {
	t := k.T
	frac7 := digits(t.Nanosecond()/100, 7)
	fr := []rune(f)
	var b strings.Builder
	for i := 0; i < len(fr); {
		ch := fr[i]
		var run int
		switch ch {
		case 'h', 'm', 's', 'd':
			run = repeat(fr, i)
			v := 0
			switch ch {
			case 'h':
				v = t.Hour()
			case 'm':
				v = t.Minute()
			case 's':
				v = t.Second()
			}
			if run > 2 && ch != 'd' || run > 8 {
				return "", false
			}
			b.WriteString(digits(v, run))
		case 'f', 'F':
			run = repeat(fr, i)
			if run > 7 {
				return "", false
			}
			frac := frac7[:run]
			if ch == 'F' {
				frac = strings.TrimRight(frac, "0")
			}
			b.WriteString(frac)
		case '\'', '"':
			j := i + 1
			for j < len(fr) && fr[j] != ch {
				b.WriteRune(fr[j])
				j++
			}
			if j >= len(fr) {
				return "", false
			}
			run = j + 1 - i
		case '%':
			if i+1 >= len(fr) || fr[i+1] == '%' {
				return "", false
			}
			s, ok := clockCustom(k, string(fr[i+1]))
			if !ok {
				return "", false
			}
			b.WriteString(s)
			run = 2
		case '\\':
			if i+1 >= len(fr) {
				return "", false
			}
			b.WriteRune(fr[i+1])
			run = 2
		default:
			return "", false
		}
		i += run
	}
	return b.String(), true
}
