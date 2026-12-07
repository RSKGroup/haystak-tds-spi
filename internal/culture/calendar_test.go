// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package culture

import (
	"slices"
	"testing"
	"time"
)

func TestBuddhistYearIsTheGregorianYearPlus543(t *testing.T) {
	for _, c := range []struct {
		g       time.Time
		y, m, d int
	}{
		{time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), 544, 1, 1},
		{time.Date(2026, 3, 6, 14, 5, 9, 0, time.UTC), 2569, 3, 6},
		{time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), 10542, 12, 31},
	} {
		y, m, d, ok := Buddhist.Fields(c.g)
		if !ok || y != c.y || m != c.m || d != c.d {
			t.Errorf("%s is %d/%d/%d (%v), want %d/%d/%d", c.g.Format("2006-01-02"), d, m, y, ok, c.d, c.m, c.y)
		}
		back, found := Buddhist.Date(c.y, c.m, c.d)
		if !found || !back.Equal(time.Date(c.g.Year(), c.g.Month(), c.g.Day(), 0, 0, 0, 0, time.UTC)) {
			t.Errorf("%d/%d/%d reads back as %s (%v)", c.d, c.m, c.y, back.Format("2006-01-02"), found)
		}
	}
	for _, c := range [][3]int{{543, 12, 31}, {0, 1, 1}, {10543, 1, 1}, {2570, 2, 29}, {2569, 13, 1}, {2569, 0, 1}, {2569, 1, 0}, {2569, 4, 31}} {
		if day, ok := Buddhist.Date(c[0], c[1], c[2]); ok {
			t.Errorf("%d/%d/%d is no Buddhist day, read as %s", c[2], c[1], c[0], day.Format("2006-01-02"))
		}
	}
	if _, ok := Buddhist.Date(2571, 2, 29); !ok {
		t.Error("29 February 2571 (Gregorian 2028) is a day")
	}
	if Buddhist.Pivot() != 2572 || Gregorian.Pivot() != 2029 {
		t.Errorf("pivots %d %d", Buddhist.Pivot(), Gregorian.Pivot())
	}
}

func TestPersianCalendarFollowsTheSqlServerYears(t *testing.T) {
	for _, c := range []struct {
		g       time.Time
		y, m, d int
	}{
		{time.Date(622, 3, 22, 0, 0, 0, 0, time.UTC), 1, 1, 1},
		{time.Date(623, 3, 21, 0, 0, 0, 0, time.UTC), 1, 12, 29},
		{time.Date(2025, 3, 20, 0, 0, 0, 0, time.UTC), 1403, 12, 30},
		{time.Date(2025, 3, 21, 0, 0, 0, 0, time.UTC), 1404, 1, 1},
		{time.Date(2026, 3, 6, 14, 5, 9, 0, time.UTC), 1404, 12, 15},
		{time.Date(2026, 3, 21, 0, 0, 0, 0, time.UTC), 1405, 1, 1},
		{time.Date(2026, 9, 23, 0, 0, 0, 0, time.UTC), 1405, 7, 1},
		{time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), 9378, 10, 13},
	} {
		y, m, d, ok := Persian.Fields(c.g)
		if !ok || y != c.y || m != c.m || d != c.d {
			t.Errorf("%s is %d/%d/%d (%v), want %d/%d/%d", c.g.Format("2006-01-02"), y, m, d, ok, c.y, c.m, c.d)
		}
		back, found := Persian.Date(c.y, c.m, c.d)
		if !found || back.Format("2006-01-02") != c.g.Format("2006-01-02") {
			t.Errorf("%d/%d/%d reads back as %s (%v)", c.y, c.m, c.d, back.Format("2006-01-02"), found)
		}
	}
	if _, _, _, ok := Persian.Fields(time.Date(622, 3, 21, 0, 0, 0, 0, time.UTC)); ok {
		t.Error("the day before 1 Farvardin 1 is outside the calendar")
	}
	for _, c := range [][3]int{{0, 1, 1}, {1404, 12, 30}, {1403, 13, 1}, {1403, 0, 1}, {1403, 1, 0}, {1403, 1, 32}, {1403, 7, 31}, {9378, 10, 14}, {9378, 11, 1}, {9379, 1, 1}} {
		if day, ok := Persian.Date(c[0], c[1], c[2]); ok {
			t.Errorf("%d/%d/%d is no Persian day, read as %s", c[2], c[1], c[0], day.Format("2006-01-02"))
		}
	}
	var leaps []int
	for y := 1; y <= 45; y++ {
		if _, ok := Persian.Date(y, 12, 30); ok {
			leaps = append(leaps, y)
		}
	}
	if want := []int{5, 9, 13, 17, 21, 25, 29, 33, 38, 42}; !slices.Equal(leaps, want) {
		t.Errorf("the leap years of 1 to 45 are %v, want %v", leaps, want)
	}
	if Persian.Pivot() != 1409 {
		t.Errorf("pivot %d", Persian.Pivot())
	}
}

func TestPersianTableHoldsEveryYear(t *testing.T) {
	if len(persianLeapBits) != 2*((persianYears+7)/8) {
		t.Fatalf("the table is %d hex digits", len(persianLeapBits))
	}
	n := 0
	for y := 1; y <= persianYears; y++ {
		if persianLeap(y) {
			n++
		}
	}
	if n != 2270 {
		t.Errorf("%d leap years, SQL Server has 2270", n)
	}
}

func TestUmAlQuraCalendarIsTheSqlServerTable(t *testing.T) {
	if len(umAlQuraMonths) != 3*umAlQuraYears {
		t.Fatalf("the table is %d hex digits", len(umAlQuraMonths))
	}
	if n := umAlQuraStarts()[umAlQuraYears]; n != 64850 {
		t.Errorf("the table holds %d days, SQL Server's range has 64850", n)
	}
	for _, c := range []struct {
		g       time.Time
		y, m, d int
	}{
		{time.Date(1900, 4, 30, 0, 0, 0, 0, time.UTC), 1318, 1, 1},
		{time.Date(2026, 3, 6, 14, 5, 9, 0, time.UTC), 1447, 9, 17},
		{time.Date(2077, 11, 16, 0, 0, 0, 0, time.UTC), 1500, 12, 30},
	} {
		y, m, d, ok := UmAlQura.Fields(c.g)
		if !ok || y != c.y || m != c.m || d != c.d {
			t.Errorf("%s is %d/%d/%d (%v), want %d/%d/%d", c.g.Format("2006-01-02"), y, m, d, ok, c.y, c.m, c.d)
		}
		back, found := UmAlQura.Date(c.y, c.m, c.d)
		if !found || back.Format("2006-01-02") != c.g.Format("2006-01-02") {
			t.Errorf("%d/%d/%d reads back as %s (%v)", c.y, c.m, c.d, back.Format("2006-01-02"), found)
		}
	}
	for _, g := range []time.Time{time.Date(1900, 4, 29, 0, 0, 0, 0, time.UTC), time.Date(2077, 11, 17, 0, 0, 0, 0, time.UTC), time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)} {
		if _, _, _, ok := UmAlQura.Fields(g); ok {
			t.Errorf("%s is outside the calendar", g.Format("2006-01-02"))
		}
	}
	for _, c := range [][3]int{{1317, 12, 29}, {1501, 1, 1}, {1318, 0, 1}, {1318, 13, 1}, {1318, 1, 0}, {1318, 1, 31}, {1500, 12, 31}} {
		if day, ok := UmAlQura.Date(c[0], c[1], c[2]); ok {
			t.Errorf("%d/%d/%d is no Hijri day, read as %s", c[2], c[1], c[0], day.Format("2006-01-02"))
		}
	}
	if UmAlQura.Pivot() != 1451 {
		t.Errorf("pivot %d", UmAlQura.Pivot())
	}
}
