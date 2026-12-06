// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package culture

import "time"

// Calendar is the calendar a culture writes and reads its dates in.
type Calendar int

// The calendars of the cultures SQL Server 2022 knows: the Gregorian one of nearly all, the Thai Buddhist one (the Gregorian year plus 543), the Persian one and the Hijri one of Umm al-Qura.
const (
	Gregorian Calendar = iota
	Buddhist
	Persian
	UmAlQura
)

const buddhistOffset = 543

func calendarOf(name string) Calendar {
	switch name {
	case "buddhist":
		return Buddhist
	case "persian":
		return Persian
	case "umalqura":
		return UmAlQura
	}
	return Gregorian
}

// Fields is the year, month and day of the date t (as its own clock reads it) in the calendar; ok is false outside the calendar's range.
func (k Calendar) Fields(t time.Time) (y, m, d int, ok bool) {
	gy, gm, gd := t.Date()
	switch k {
	case Buddhist:
		return gy + buddhistOffset, int(gm), gd, true
	}
	return gy, int(gm), gd, true
}

// Date is the Gregorian day of the day y, m, d of the calendar; ok is false where the calendar has no such day.
func (k Calendar) Date(y, m, d int) (time.Time, bool) {
	gy := y
	if k == Buddhist {
		gy = y - buddhistOffset
	}
	if gy < 1 || gy > 9999 || m < 1 || m > 12 || d < 1 || d > gregorianDays(gy, m) {
		return time.Time{}, false
	}
	return time.Date(gy, time.Month(m), d, 0, 0, 0, 0, time.UTC), true
}

// Pivot is the last year a two-digit year can mean: the two digits read as the year of that hundred or the one before it, as .NET's TwoDigitYearMax of the calendar says.
func (k Calendar) Pivot() int {
	switch k {
	case Buddhist:
		return 2572
	}
	return 2029
}

func gregorianDays(y, m int) int {
	return time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}
