// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import "testing"

func TestRoundTimeAsSQLServerHoldsEachType(t *testing.T) {
	cases := []struct {
		when  string
		kind  string
		scale int
		want  string
	}{
		{"2026-03-06 16:25:13.987654321", "datetime2", 3, "2026-03-06 16:25:13.988000000"},
		{"2026-03-06 16:25:13.123456789", "datetime2", 7, "2026-03-06 16:25:13.123456800"},
		{"2026-03-06 16:25:13.1234565", "datetime2", 6, "2026-03-06 16:25:13.123457000"},
		{"2026-03-06 16:25:13.5", "datetime2", 0, "2026-03-06 16:25:14.000000000"},
		{"2026-03-06 23:59:59.9999999", "time", 3, "2026-03-06 23:59:59.999000000"},
		{"2026-03-06 23:59:59.9996", "time", 3, "2026-03-06 23:59:59.999000000"},
		{"2026-03-06 16:25:29.998", "smalldatetime", 0, "2026-03-06 16:25:00.000000000"},
		{"2026-03-06 16:25:30", "smalldatetime", 0, "2026-03-06 16:26:00.000000000"},
		{"2026-12-31 23:59:45", "smalldatetime", 0, "2027-01-01 00:00:00.000000000"},
		{"2026-03-06 16:25:13.987654321", "datetime", 3, "2026-03-06 16:25:13.987654321"},
		{"2026-03-06 16:25:13.987654321", "date", 0, "2026-03-06 16:25:13.987654321"},
	}
	for _, c := range cases {
		in, ok := ParseDate(c.when, 21)
		if !ok {
			t.Fatalf("bad test date %s", c.when)
		}
		if got := RoundTime(in, c.kind, c.scale).Format("2006-01-02 15:04:05.000000000"); got != c.want {
			t.Errorf("RoundTime(%s, %s(%d)) = %s, want %s", c.when, c.kind, c.scale, got, c.want)
		}
	}
	if in, _ := ParseDate("9999-12-31 23:59:59.9999999", 21); RoundTime(in, "datetime2", 0).Year() != 9999 {
		t.Errorf("a datetime2(0) at the end of 9999 rounded into year 10000")
	}
}
