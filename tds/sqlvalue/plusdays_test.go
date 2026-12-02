// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"errors"
	"math"
	"testing"
)

func TestPlusDaysIsTheDateaddThatDatetimePlusANumberIs(t *testing.T) {
	base := at("2026-03-06 16:25:13.123")
	cases := []struct {
		n    float64
		want string
	}{
		{1, "2026-03-07 16:25:13.123"},
		{-1, "2026-03-05 16:25:13.123"},
		{0, "2026-03-06 16:25:13.123"},
		{365, "2027-03-06 16:25:13.123"},
		{0.5, "2026-03-07 04:25:13.123"},
		{-1.25, "2026-03-05 10:25:13.123"},
		{0.25, "2026-03-06 22:25:13.123"},
		{1e-6, "2026-03-06 16:25:13.123"},
		{0.3334, "2026-03-07 00:25:19.123"},
		{-0.3334, "2026-03-06 08:25:07.123"},
	}
	for _, c := range cases {
		part, count := PlusDays(c.n)
		got, err := DateAdd(part, count, base)
		if err != nil || got.Format("2006-01-02 15:04:05.000") != c.want {
			t.Errorf("PlusDays(%v) = %s %d, DateAdd gives %s, %v, want %s", c.n, part, count, got.Format("2006-01-02 15:04:05.000"), err, c.want)
		}
	}
	if part, count := PlusDays(2); part != "day" || count != 2 {
		t.Errorf("PlusDays(2) = %s %d, want day 2", part, count)
	}
	if part, count := PlusDays(0.5); part != "second" || count != 43200 {
		t.Errorf("PlusDays(0.5) = %s %d, want second 43200", part, count)
	}
}

func TestPlusDaysPastTheRangeOfDatesIsARangeError(t *testing.T) {
	for _, n := range []float64{1e12, -1e12, math.Inf(1), math.Inf(-1), 2958466 * 2} {
		part, count := PlusDays(n)
		if _, err := DateAdd(part, count, at("2026-03-06")); !errors.Is(err, ErrDateRange) {
			t.Errorf("PlusDays(%v) = %s %d, DateAdd err %v, want ErrDateRange", n, part, count, err)
		}
	}
}

func TestPlusDaysOfNaNIsNoDays(t *testing.T) {
	if part, count := PlusDays(math.NaN()); part != "day" || count != 0 {
		t.Errorf("PlusDays(NaN) = %s %d, want day 0", part, count)
	}
}
