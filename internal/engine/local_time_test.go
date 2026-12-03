// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
)

func atClock(t *testing.T, now time.Time) {
	t.Helper()
	was := functions.Clock
	functions.Clock = func() time.Time { return now }
	t.Cleanup(func() { functions.Clock = was })
}

// The host's zone shows in the local functions only: 9:15 AM at Eastern time is 14:15 UTC.
func TestCurrentTimeFunctionsFollowTheHostZone(t *testing.T) {
	est := time.FixedZone("EST", -5*3600)
	atClock(t, time.Date(2026, 12, 3, 9, 15, 30, 500000000, est))
	cases := []struct{ sql, want string }{
		{"SELECT CONVERT(varchar(30), GETDATE(), 121)", "2026-12-03 09:15:30.500"},
		{"SELECT CURRENT_TIMESTAMP", "2026-12-03 09:15:30.5 +0000 UTC"},
		{"SELECT CONVERT(varchar(30), SYSDATETIME(), 121)", "2026-12-03 09:15:30.5000000"},
		{"SELECT CONVERT(varchar(30), GETUTCDATE(), 121)", "2026-12-03 14:15:30.500"},
		{"SELECT CONVERT(varchar(30), SYSUTCDATETIME(), 121)", "2026-12-03 14:15:30.5000000"},
		{"SELECT CAST(SYSDATETIMEOFFSET() AS varchar(40))", "2026-12-03 09:15:30.5000000 -05:00"},
		{"SELECT CAST(SWITCHOFFSET(SYSDATETIMEOFFSET(), '+00:00') AS varchar(40))", "2026-12-03 14:15:30.5000000 +00:00"},
		{"SELECT CAST(SWITCHOFFSET(SYSDATETIMEOFFSET(), '+05:30') AS varchar(40))", "2026-12-03 19:45:30.5000000 +05:30"},
		{"SELECT DATEDIFF(hour, GETUTCDATE(), GETDATE())", "-5"},
		{"SELECT DATEDIFF(minute, SYSUTCDATETIME(), SYSDATETIME())", "-300"},
		{"SELECT DATEDIFF(minute, SYSDATETIME(), CAST(SYSDATETIMEOFFSET() AS datetime2))", "0"},
		{"SELECT DATEPART(hour, GETDATE())", "9"},
		{"SELECT DATEPART(hour, GETUTCDATE())", "14"},
		{"SELECT DATEPART(tzoffset, SYSDATETIMEOFFSET())", "-300"},
		{"SELECT CAST(GETDATE() AS date)", "2026-12-03 00:00:00 +0000 UTC"},
		{"SELECT x FROM (VALUES (CAST('2026-12-03 08:00:00' AS datetime)), (CAST('2026-12-03 10:00:00' AS datetime))) v(x) WHERE x < GETDATE()", "2026-12-03 08:00:00 +0000 UTC"},
		{"SELECT x FROM (VALUES (CAST('2026-12-03 08:00:00' AS datetime)), (CAST('2026-12-03 10:00:00' AS datetime))) v(x) WHERE x > GETUTCDATE()", "<none>"},
		{"SELECT DATEDIFF(day, '2026-12-03', GETDATE())", "0"},
	}
	for _, c := range cases {
		rows := qry(t, c.sql)
		got := "<none>"
		if len(rows) > 0 {
			got = cell(rows[0][0])
		}
		if got != c.want {
			t.Errorf("%s = %q, want %q", c.sql, got, c.want)
		}
	}
}

func TestTheLocalDateNearMidnightIsTheLocalDay(t *testing.T) {
	atClock(t, time.Date(2026, 12, 31, 23, 30, 0, 0, time.FixedZone("EST", -5*3600)))
	cases := []struct{ sql, want string }{
		{"SELECT YEAR(GETDATE())", "2026"},
		{"SELECT YEAR(GETUTCDATE())", "2027"},
		{"SELECT CAST(GETDATE() AS date)", "2026-12-31 00:00:00 +0000 UTC"},
		{"SELECT CAST(GETUTCDATE() AS date)", "2027-01-01 00:00:00 +0000 UTC"},
		{"SELECT DATEPART(dayofyear, SYSDATETIME())", "365"},
	}
	for _, c := range cases {
		if got := cell(qry(t, c.sql)[0][0]); got != c.want {
			t.Errorf("%s = %q, want %q", c.sql, got, c.want)
		}
	}
}

func TestCurrentTimeAtAZoneEastOfUTCIsTheLocalWallClock(t *testing.T) {
	atClock(t, time.Date(2026, 12, 4, 4, 15, 30, 0, time.FixedZone("LINT", 14*3600)))
	for sql, want := range map[string]string{
		"SELECT CONVERT(varchar(30), GETDATE(), 121)":     "2026-12-04 04:15:30.000",
		"SELECT CONVERT(varchar(30), GETUTCDATE(), 121)":  "2026-12-03 14:15:30.000",
		"SELECT CAST(SYSDATETIMEOFFSET() AS varchar(40))": "2026-12-04 04:15:30.0000000 +14:00",
		"SELECT DATEPART(tzoffset, SYSDATETIMEOFFSET())":  "840",
		"SELECT DATEDIFF(hour, GETUTCDATE(), GETDATE())":  "14",
		"SELECT DATEDIFF(day, GETUTCDATE(), GETDATE())":   "1",
		"SELECT DATENAME(tzoffset, SYSDATETIMEOFFSET())":  "+14:00",
		"SELECT DATENAME(weekday, GETDATE())":             "Friday",
		"SELECT DATENAME(weekday, GETUTCDATE())":          "Thursday",
	} {
		if got := cell(qry(t, sql)[0][0]); got != want {
			t.Errorf("%s = %q, want %q", sql, got, want)
		}
	}
}
