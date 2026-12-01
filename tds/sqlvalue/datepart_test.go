// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"errors"
	"testing"
	"time"
)

func at(s string) time.Time {
	t, ok := ParseDate(s, 21)
	if !ok {
		panic("bad test date " + s)
	}
	return t
}

func TestDatePartNameFoldsEveryKeyword(t *testing.T) {
	for word, want := range map[string]string{"YY": "year", "qq": "quarter", "M": "month", "dy": "dayofyear", "d": "day", "WK": "week", "w": "weekday", "dw": "weekday", "hh": "hour", "n": "minute", "s": "second", "ms": "millisecond", "mcs": "microsecond", "NS": "nanosecond"} {
		if got, ok := DatePartName(word); !ok || got != want {
			t.Errorf("DatePartName(%q) = %q, %v, want %q", word, got, ok, want)
		}
	}
	if _, ok := DatePartName("fortnight"); ok {
		t.Errorf("DatePartName accepted fortnight")
	}
}

func TestDatePartAsSQLServerDoes(t *testing.T) {
	cases := []struct {
		part, when string
		want       int64
	}{
		{"week", "2026-01-01", 1}, {"week", "2026-12-31", 53}, {"week", "2024-12-29", 53}, {"week", "2023-01-01", 1},
		{"weekday", "2026-12-06", 1}, {"weekday", "2026-12-05", 7}, {"dayofyear", "2024-12-31", 366}, {"quarter", "2026-05-31", 2},
		{"ms", "2026-12-01 15:04:05.123", 123}, {"microsecond", "2026-12-01 15:04:05.123456", 123456}, {"nanosecond", "2026-12-01 15:04:05.1234567", 123456700},
		{"hour", "2026-12-01 15:04:05", 15}, {"minute", "2026-12-01 15:04:05", 4}, {"second", "2026-12-01 15:04:05", 5},
	}
	for _, c := range cases {
		if got, ok := DatePart(c.part, at(c.when)); !ok || got != c.want {
			t.Errorf("DatePart(%s, %s) = %d, %v, want %d", c.part, c.when, got, ok, c.want)
		}
	}
	if _, ok := DatePart("fortnight", at("2026-01-01")); ok {
		t.Errorf("DatePart accepted fortnight")
	}
}

func TestDateDiffCountsBoundaries(t *testing.T) {
	cases := []struct {
		part, from, to string
		want           int64
	}{
		{"week", "2026-12-05", "2026-12-06", 1}, {"week", "2026-12-05", "2026-12-12", 1}, {"week", "2026-12-06", "2026-12-12", 0}, {"week", "2026-12-13", "2026-12-06", -1},
		{"quarter", "2026-03-31", "2026-04-01", 1}, {"year", "2025-12-31", "2026-01-01", 1}, {"month", "2026-01-31", "2026-02-01", 1},
		{"ms", "2026-12-01 15:04:05.123", "2026-12-01 15:04:06.456", 1333},
		{"hour", "2026-12-01 23:59:59", "2026-12-02 00:00:01", 1}, {"second", "2026-12-01 23:59:59.9", "2026-12-02 00:00:00.1", 1},
		{"day", "2026-12-02 23:59:59", "2026-12-01 00:00:01", -1}, {"weekday", "2026-12-01", "2026-12-08", 7}, {"dayofyear", "2026-12-01", "2026-12-08", 7},
		{"minute", "1969-12-31 23:59:59", "1970-01-01 00:00:01", 1},
	}
	for _, c := range cases {
		if got, err := DateDiff(c.part, at(c.from), at(c.to)); err != nil || got != c.want {
			t.Errorf("DateDiff(%s, %s, %s) = %d, %v, want %d", c.part, c.from, c.to, got, err, c.want)
		}
	}
	if _, err := DateDiff("fortnight", at("2026-01-01"), at("2026-01-02")); !errors.Is(err, ErrDatePart) {
		t.Errorf("DateDiff of an unknown part: %v", err)
	}
	if _, err := DateDiff("ns", at("0002-01-01"), at("9998-01-01")); !errors.Is(err, ErrDateRange) {
		t.Errorf("DateDiff in nanoseconds across 9996 years: %v", err)
	}
}

func TestDateAddAsSQLServerDoes(t *testing.T) {
	cases := []struct {
		part  string
		n     int64
		start string
		want  string
	}{
		{"week", 1, "2026-12-01", "2026-12-08 00:00:00.000"},
		{"month", 1, "2026-01-31", "2026-02-28 00:00:00.000"},
		{"month", -1, "2026-03-31", "2026-02-28 00:00:00.000"},
		{"year", 1, "2024-02-29", "2025-02-28 00:00:00.000"},
		{"quarter", 1, "2026-11-30", "2027-02-28 00:00:00.000"},
		{"weekday", 3, "2026-12-01", "2026-12-04 00:00:00.000"},
		{"w", 1, "2026-12-01", "2026-12-02 00:00:00.000"},
		{"ms", 1500, "2026-12-01 15:04:05.123", "2026-12-01 15:04:06.623"},
		{"ms", -1, "2026-12-01 00:00:00.000", "2026-11-30 23:59:59.999"},
		{"hour", 2000000, "2026-01-01", "2254-02-28 08:00:00.000"},
		{"minute", -1, "2026-12-01", "2026-11-30 23:59:00.000"},
		{"second", 86400, "2026-12-01", "2026-12-02 00:00:00.000"},
		{"day", -1, "0002-01-01", "0001-12-31 00:00:00.000"},
	}
	for _, c := range cases {
		got, err := DateAdd(c.part, c.n, at(c.start))
		if err != nil {
			t.Errorf("DateAdd(%s, %d, %s): %v", c.part, c.n, c.start, err)
			continue
		}
		if s, _ := FormatDate(got, 121); s != c.want {
			t.Errorf("DateAdd(%s, %d, %s) = %s, want %s", c.part, c.n, c.start, s, c.want)
		}
	}
	for _, c := range []struct {
		part  string
		n     int64
		start string
	}{{"year", 10000, "2026-12-01"}, {"day", -1, "0001-01-01"}, {"day", 1, "9999-12-31"}, {"hour", 1 << 60, "2026-01-01"}, {"month", 1 << 40, "2026-01-01"}, {"week", 1 << 40, "2026-01-01"}} {
		if _, err := DateAdd(c.part, c.n, at(c.start)); !errors.Is(err, ErrDateRange) {
			t.Errorf("DateAdd(%s, %d, %s): %v, want ErrDateRange", c.part, c.n, c.start, err)
		}
	}
	if _, err := DateAdd("fortnight", 1, at("2026-01-01")); !errors.Is(err, ErrDatePart) {
		t.Errorf("DateAdd of an unknown part: %v", err)
	}
}
