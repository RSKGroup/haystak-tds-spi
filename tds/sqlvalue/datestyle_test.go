// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"testing"
	"time"
)

func TestFormatDateAsWritesEachTypeAsSQLServerDoes(t *testing.T) {
	at := time.Date(2026, 3, 6, 16, 25, 13, 123456700, time.UTC)
	plus1 := time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.FixedZone("", 3600))
	cases := []struct {
		when  time.Time
		kind  string
		scale int
		style int
		want  string
	}{
		{at, "date", 0, 121, "2026-03-06"},
		{at, "date", 0, 101, "03/06/2026"},
		{at, "date", 0, 9, "Mar  6 2026"},
		{at, "time", 3, 121, "16:25:13.123"},
		{at, "time", 3, 8, "16:25:13"},
		{at, "time", 3, 9, "4:25:13.123PM"},
		{at, "time", 3, 22, " 4:25:13 PM"},
		{at, "time", 7, 14, "16:25:13.1234567"},
		{at, "datetime2", 3, 121, "2026-03-06 16:25:13.123"},
		{at, "datetime2", 3, 126, "2026-03-06T16:25:13.123"},
		{at, "datetime2", 3, 9, "Mar  6 2026  4:25:13.123PM"},
		{at, "datetime2", 7, 121, "2026-03-06 16:25:13.1234567"},
		{at, "datetime2", 7, 9, "Mar  6 2026  4:25:13.1234567PM"},
		{at, "datetime2", 3, 127, "2026-03-06T16:25:13.123"},
		{plus1, "datetimeoffset", 3, 121, "2026-03-06 16:25:13.123 +01:00"},
		{plus1, "datetimeoffset", 3, 126, "2026-03-06T16:25:13.123+01:00"},
		{plus1, "datetimeoffset", 3, 100, "Mar  6 2026  4:25PM +01:00"},
		{plus1, "datetimeoffset", 3, 9, "Mar  6 2026  4:25:13.123PM +01:00"},
		{plus1, "datetimeoffset", 3, 127, "2026-03-06T15:25:13.123Z"},
		{at.Truncate(time.Second), "smalldatetime", 0, 121, "2026-03-06 16:25:13.000"},
		{at, "datetime", 3, 9, "Mar  6 2026  4:25:13:123PM"},
	}
	for _, c := range cases {
		got, err := FormatDateAs(c.when, c.kind, c.scale, c.style, false)
		if err != nil || got != c.want {
			t.Errorf("FormatDateAs(%s(%d), %d) = %q, %v, want %q", c.kind, c.scale, c.style, got, err, c.want)
		}
	}
}

func TestFormatDateAsRefusesAStyleATypeHasNoFormFor(t *testing.T) {
	at := time.Date(2026, 3, 6, 16, 25, 13, 0, time.UTC)
	cases := []struct {
		kind  string
		style int
		want  string
	}{
		{"date", 108, "Error converting data type date to varchar."},
		{"date", 999, "999 is not a valid style number when converting from date to a character string."},
		{"date", 14, "14 is not a valid style number when converting from date to a character string."},
		{"time", 23, "Error converting data type time to varchar."},
	}
	for _, c := range cases {
		if got, err := FormatDateAs(at, c.kind, 0, c.style, false); err == nil || err.Error() != c.want {
			t.Errorf("FormatDateAs(%s, %d) = %q, %v, want the error %q", c.kind, c.style, got, err, c.want)
		}
	}
}
