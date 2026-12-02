// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"errors"
	"testing"
	"time"
)

func TestTzoffsetIsTheMinutesOfTheOffsetATimeCarries(t *testing.T) {
	for _, c := range []struct {
		off  int
		want int64
	}{{3600, 60}, {-19800, -330}, {0, 0}, {50400, 840}, {-1800, -30}, {20700, 345}} {
		when := time.Date(2026, 3, 6, 10, 0, 0, 0, time.FixedZone("", c.off))
		for _, part := range []string{"tzoffset", "tz", "TZOFFSET"} {
			if got, ok := DatePart(part, when); !ok || got != c.want {
				t.Errorf("DatePart(%s, offset %d) = %d, %v, want %d", part, c.off, got, ok, c.want)
			}
		}
	}
	if got, _ := DatePart("tzoffset", time.Date(2026, 3, 6, 10, 0, 0, 0, time.UTC)); got != 0 {
		t.Errorf("a UTC time has offset %d", got)
	}
}

func TestTzoffsetIsNoUnitOfDateaddOrDatediffAndIsWrittenAsSQLServerWritesIt(t *testing.T) {
	now := time.Date(2026, 3, 6, 10, 0, 0, 0, time.UTC)
	if _, err := DateAdd("tzoffset", 1, now); !errors.Is(err, ErrDatePart) {
		t.Errorf("DateAdd(tzoffset) err = %v", err)
	}
	if _, err := DateDiff("tz", now, now); !errors.Is(err, ErrDatePart) {
		t.Errorf("DateDiff(tz) err = %v", err)
	}
	for minutes, want := range map[int64]string{60: "+01:00", -330: "-05:30", 0: "+00:00", 840: "+14:00", -30: "-00:30", 345: "+05:45", 5: "+00:05"} {
		if got := OffsetText(minutes); got != want {
			t.Errorf("OffsetText(%d) = %s, want %s", minutes, got, want)
		}
	}
}

func TestParseDateWithOffsetReadsTheOffsetATextEndsIn(t *testing.T) {
	for text, want := range map[string]int{
		"2026-03-06 10:00 +01:00": 3600, "2026-03-06 10:00:00.123 -03:00": -10800, "2026-03-06T10:00:00Z": 0, "2026-03-06 10:00 +05:45": 20700, "2026-03-06 10:00 -00:30": -1800, "2026-03-06 10:00+14:00": 50400,
	} {
		got, ok := ParseDateWithOffset(text)
		if _, off := got.Zone(); !ok || off != want {
			t.Errorf("ParseDateWithOffset(%q) = %v, %v, offset %d, want %d", text, got, ok, off, want)
		}
	}
	got, _ := ParseDateWithOffset("2026-03-06 10:00 +01:00")
	if got.Hour() != 10 || got.Day() != 6 {
		t.Errorf("the wall clock is kept: %v", got)
	}
	for _, text := range []string{"2026-03-06 10:00", "nope +01:00", "2026-03-06 10:00 +15:00", "2026-03-06 10:00 +01:60", ""} {
		if _, ok := ParseDateWithOffset(text); ok {
			t.Errorf("ParseDateWithOffset(%q) accepted", text)
		}
	}
}
