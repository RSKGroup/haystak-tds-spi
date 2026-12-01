// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"testing"
	"time"
)

func TestParseDateReadsTextAsConvertDoes(t *testing.T) {
	cases := []struct {
		in    string
		style int
		want  string
	}{
		{"05/01/1980", 101, "1980-05-01 00:00:00.000"},
		{"05/01/1980", 103, "1980-01-05 00:00:00.000"},
		{"05/01/1980", NoStyle, "1980-05-01 00:00:00.000"},
		{"1980.05.01", 102, "1980-05-01 00:00:00.000"},
		{"01 May 1980 3:04PM", 106, "1980-05-01 15:04:00.000"},
		{"May 1, 1980", 107, "1980-05-01 00:00:00.000"},
		{"19800501", 112, "1980-05-01 00:00:00.000"},
		{"2026-12-01T15:04:05.123", 126, "2026-12-01 15:04:05.123"},
		{"12:30 PM", NoStyle, "1900-01-01 12:30:00.000"},
		{"", NoStyle, "1900-01-01 00:00:00.000"},
		{"12/31/49", NoStyle, "2049-12-31 00:00:00.000"},
		{"12/31/50", NoStyle, "1950-12-31 00:00:00.000"},
	}
	for _, c := range cases {
		got, ok := ParseDate(c.in, c.style)
		if !ok {
			t.Errorf("ParseDate(%q, %d) refused, want %s", c.in, c.style, c.want)
			continue
		}
		if s, _ := FormatDate(got, 121); s != c.want {
			t.Errorf("ParseDate(%q, %d) = %s, want %s", c.in, c.style, s, c.want)
		}
	}
	for _, in := range []string{"2026-02-30", "13/45/2026", "not a date", "2026-12-01 25:00:00"} {
		if got, ok := ParseDate(in, NoStyle); ok {
			t.Errorf("ParseDate(%q) = %v, want a refusal", in, got)
		}
	}
}

func TestFormatDateWritesTextAsConvertDoes(t *testing.T) {
	at := time.Date(2026, 12, 1, 15, 4, 5, 123e6, time.UTC)
	want := map[int]string{
		9:   "Dec  1 2026  3:04:05:123PM",
		13:  "01 Dec 2026 15:04:05:123",
		14:  "15:04:05:123",
		22:  "12/01/26  3:04:05 PM",
		24:  "15:04:05",
		25:  "2026-12-01 15:04:05.123",
		101: "12/01/2026",
		103: "01/12/2026",
		106: "01 Dec 2026",
		112: "20261201",
		121: "2026-12-01 15:04:05.123",
		126: "2026-12-01T15:04:05.123",
		127: "2026-12-01T15:04:05.123Z",
	}
	for style, w := range want {
		if got, ok := FormatDate(at, style); !ok || got != w {
			t.Errorf("FormatDate(style %d) = %q, %v, want %q", style, got, ok, w)
		}
	}
	if _, ok := FormatDate(at, 999); ok {
		t.Errorf("FormatDate accepted style 999")
	}
}
