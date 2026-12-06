// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/culture"
)

func TestAPatternReadsAMonthWithoutADayAsTheFirstAndNeverADayZero(t *testing.T) {
	th, ok := culture.Lookup("th-TH")
	if !ok {
		t.Fatal("th-TH is unknown")
	}
	for _, c := range []struct {
		text, pat string
		y, m, d   int
		ok        bool
	}{
		{"มีนาคม 2569", th.Pat.YearMonth, 2026, 3, 1, true},
		{"6 มีนาคม 2569", "d MMMM yyyy", 2026, 3, 6, true},
		{"0/3/2569", "d/M/yyyy", 0, 0, 0, false},
		{"6/0/2569", "d/M/yyyy", 0, 0, 0, false},
		{"6/3/0543", "d/M/yyyy", 0, 0, 0, false},
		{"6/3/10543", "d/M/yyyy", 0, 0, 0, false},
		{"6/3/2569", "d/M/yyyy", 2026, 3, 6, true},
	} {
		got, found := matchPattern(c.text, c.pat, th)
		if found != c.ok || found && (got.y != c.y || got.mo != c.m || got.d != c.d) {
			t.Errorf("%q by %q is %d-%d-%d (%v), want %d-%d-%d (%v)", c.text, c.pat, got.y, got.mo, got.d, found, c.y, c.m, c.d, c.ok)
		}
	}
}
