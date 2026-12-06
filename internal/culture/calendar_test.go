// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package culture

import (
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
