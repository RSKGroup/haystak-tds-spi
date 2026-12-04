// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"math"
	"strconv"
	"strings"
	"time"
)

func init() {
	register("DATEFROMPARTS", func(a []any) any { return buildDate(a) })
	register("DATETIMEFROMPARTS", func(a []any) any { return buildDatetime(a) })
	register("SMALLDATETIMEFROMPARTS", func(a []any) any { return buildSmalldatetime(a) })
	register("TIMEFROMPARTS", func(a []any) any { return buildTime(a) })
	register("DATETIME2FROMPARTS", func(a []any) any { return buildDatetime2(a) })
	register("DATETIMEOFFSETFROMPARTS", func(a []any) any { return buildDatetimeOffset(a) })
}

func cannotConstruct(typ string) error {
	return &raised{289, "Cannot construct data type " + typ + ", some of the arguments have values which are not valid."}
}

// partInts reads the arguments of a FROMPARTS function as whole numbers: a number is cut toward zero and a text is read as an int; a NULL makes the answer NULL (ok false, err nil), and a text that is no number is error 245.
func partInts(a []any, n int) (ints []int64, ok bool, err error) {
	if len(a) < n {
		return nil, false, nil
	}
	ints = make([]int64, n)
	null := false
	for i := range n {
		switch v := a[i].(type) {
		case nil:
			null = true
		case string:
			x, perr := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if perr != nil {
				return nil, false, &raised{245, "Conversion failed when converting the varchar value '" + v + "' to data type int."}
			}
			ints[i] = x
		case bool:
			if v {
				ints[i] = 1
			}
		case float64:
			ints[i] = int64(v)
		default:
			x, isInt := argInt(a, i)
			if !isInt {
				null = true
			}
			ints[i] = x
		}
	}
	return ints, !null, nil
}

func validDay(y, m, d int64) bool {
	return y >= 1 && y <= 9999 && m >= 1 && m <= 12 && d >= 1 && d <= int64(daysInMonth(int(y), time.Month(m)))
}

func validClock(h, mi, s int64) bool {
	return h >= 0 && h <= 23 && mi >= 0 && mi <= 59 && s >= 0 && s <= 59
}

func buildDate(a []any) any {
	v, ok, err := partInts(a, 3)
	switch {
	case err != nil:
		return err
	case !ok:
		return nil
	case !validDay(v[0], v[1], v[2]):
		return cannotConstruct("date")
	}
	return time.Date(int(v[0]), time.Month(v[1]), int(v[2]), 0, 0, 0, 0, time.UTC)
}

// buildDatetime is DATETIMEFROMPARTS: the milliseconds are counted in the 1/300 s ticks a datetime keeps (5 is .007, 999 is the next second), and a result outside 1753 to the last tick of 9999 is error 289.
func buildDatetime(a []any) any {
	v, ok, err := partInts(a, 7)
	switch {
	case err != nil:
		return err
	case !ok:
		return nil
	case !validDay(v[0], v[1], v[2]) || v[0] < 1753 || !validClock(v[3], v[4], v[5]) || v[6] < 0 || v[6] > 999:
		return cannotConstruct("datetime")
	}
	ticks := (v[6]*3 + 5) / 10
	sec := time.Date(int(v[0]), time.Month(v[1]), int(v[2]), int(v[3]), int(v[4]), int(v[5]), 0, time.UTC)
	if ticks == 300 {
		sec, ticks = sec.Add(time.Second), 0
	}
	if sec.Year() > 9999 {
		return cannotConstruct("datetime")
	}
	return sec.Add(time.Duration((ticks*10+1)/3) * time.Millisecond)
}

func buildSmalldatetime(a []any) any {
	v, ok, err := partInts(a, 5)
	switch {
	case err != nil:
		return err
	case !ok:
		return nil
	case !validDay(v[0], v[1], v[2]) || !validClock(v[3], v[4], 0):
		return cannotConstruct("smalldatetime")
	}
	t := time.Date(int(v[0]), time.Month(v[1]), int(v[2]), int(v[3]), int(v[4]), 0, 0, time.UTC)
	if t.Before(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)) || t.After(time.Date(2079, 6, 6, 23, 59, 0, 0, time.UTC)) {
		return cannotConstruct("smalldatetime")
	}
	return t
}

// fractionNanos is the nanoseconds of fractions counted in the 10^-precision seconds a type of that precision holds; ok is false for a count outside 0 to 10^precision - 1.
func fractionNanos(fractions, precision int64) (int64, bool) {
	if precision < 0 || precision > 7 {
		return 0, false
	}
	unit := int64(math.Pow10(int(precision)))
	if fractions < 0 || fractions >= unit {
		return 0, false
	}
	return fractions * (1000000000 / unit), true
}

func buildTime(a []any) any {
	v, ok, err := partInts(a, 5)
	switch {
	case err != nil:
		return err
	case !ok:
		return nil
	}
	ns, fits := fractionNanos(v[3], v[4])
	if !validClock(v[0], v[1], v[2]) || !fits {
		return cannotConstruct("time")
	}
	return time.Date(1900, 1, 1, int(v[0]), int(v[1]), int(v[2]), int(ns), time.UTC)
}

func buildDatetime2(a []any) any {
	v, ok, err := partInts(a, 8)
	switch {
	case err != nil:
		return err
	case !ok:
		return nil
	}
	ns, fits := fractionNanos(v[6], v[7])
	if !validDay(v[0], v[1], v[2]) || !validClock(v[3], v[4], v[5]) || !fits {
		return cannotConstruct("datetime2")
	}
	return time.Date(int(v[0]), time.Month(v[1]), int(v[2]), int(v[3]), int(v[4]), int(v[5]), int(ns), time.UTC)
}

// buildDatetimeOffset is DATETIMEOFFSETFROMPARTS: an offset of up to 14 hours, whose hours and minutes agree in sign, and an instant (the wall clock less the offset) inside years 1 to 9999.
func buildDatetimeOffset(a []any) any {
	v, ok, err := partInts(a, 10)
	switch {
	case err != nil:
		return err
	case !ok:
		return nil
	}
	ns, fits := fractionNanos(v[6], v[9])
	hours, minutes := v[7], v[8]
	minutesOff := hours*60 + minutes
	if !validDay(v[0], v[1], v[2]) || !validClock(v[3], v[4], v[5]) || !fits || hours*minutes < 0 || minutes < -59 || minutes > 59 || minutesOff < -840 || minutesOff > 840 {
		return cannotConstruct("datetimeoffset")
	}
	local := time.Date(int(v[0]), time.Month(v[1]), int(v[2]), int(v[3]), int(v[4]), int(v[5]), int(ns), time.UTC)
	if utc := local.Add(-time.Duration(minutesOff) * time.Minute); utc.Year() < 1 || utc.Year() > 9999 {
		return cannotConstruct("datetimeoffset")
	}
	return time.Date(int(v[0]), time.Month(v[1]), int(v[2]), int(v[3]), int(v[4]), int(v[5]), int(ns), time.FixedZone("", int(minutesOff)*60))
}
