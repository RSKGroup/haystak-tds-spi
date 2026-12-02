// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"errors"
	"testing"
)

func TestISOWeekIsADatepartInEveryCaseAndSpelling(t *testing.T) {
	for _, word := range []string{"iso_week", "isowk", "isoww", "ISO_WEEK", "IsoWk", "ISOWW"} {
		if got, ok := DatePartName(word); !ok || got != "iso_week" {
			t.Errorf("DatePartName(%q) = %q, %v, want iso_week", word, got, ok)
		}
	}
	for _, word := range []string{"iso", "isoweek", "iso_wk", "isoyear"} {
		if _, ok := DatePartName(word); ok {
			t.Errorf("DatePartName accepted %q", word)
		}
	}
}

func TestISOWeekAsSQLServerCountsIt(t *testing.T) {
	cases := map[string]int64{
		"2026-03-06": 10, "2024-12-29": 52, "2024-12-30": 1, "2026-01-01": 1, "2021-01-03": 53, "2021-01-04": 1,
		"2020-12-31": 53, "2027-01-01": 53, "2026-12-28": 53, "2026-12-31": 53, "2016-01-03": 53, "2015-12-31": 53,
		"2019-12-30": 1, "2026-03-08": 10, "2026-03-02": 10, "0001-01-01": 1, "9999-12-31": 52, "2026-03-08 23:59:59.997": 10,
	}
	for when, want := range cases {
		for _, part := range []string{"iso_week", "isowk", "isoww"} {
			if got, ok := DatePart(part, at(when)); !ok || got != want {
				t.Errorf("DatePart(%s, %s) = %d, %v, want %d", part, when, got, ok, want)
			}
		}
	}
}

func TestISOWeekIsNoUnitOfDateaddOrDatediff(t *testing.T) {
	if _, err := DateAdd("iso_week", 1, at("2026-03-06")); !errors.Is(err, ErrDatePart) {
		t.Errorf("DateAdd(iso_week) err = %v, want ErrDatePart", err)
	}
	if _, err := DateDiff("isowk", at("2026-03-06"), at("2026-03-13")); !errors.Is(err, ErrDatePart) {
		t.Errorf("DateDiff(isowk) err = %v, want ErrDatePart", err)
	}
	if _, err := DateAdd("week", 1, at("2026-03-06")); err != nil {
		t.Errorf("DateAdd(week) err = %v", err)
	}
}
