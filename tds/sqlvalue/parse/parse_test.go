// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package parse_test

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue/parse"
)

// Each reading is what SQL Server 2022 answers for TRY_PARSE of the text as the type under the culture; no text means TRY_PARSE answers NULL.
func TestTextReadsAsParseDoes(t *testing.T) {
	for _, c := range []struct{ target, s, culture, want string }{
		{"DATE", "2026-01-05", "", "2026-01-05"},
		{"DECIMAL", "1.234,5", "de-DE", "1234.5"},
		{"DECIMAL", "1.5", "", "1.5"},
		{"INT", "abc", "", ""},
		{"INT", "1", "xx-XX", "1"},
		{"DATE", "5. Januar 2026", "de-DE", "2026-01-05"},
		{"DATETIME", "31/12/2026 14:05", "en-GB", "2026-12-31T14:05:00.000"},
		{"FLOAT", "1 234,5", "fr-FR", ""},
		{"DATE", "2026-02-30", "", ""},
	} {
		got, ok := parse.Text(c.target, c.s, c.culture)
		if ok != (c.want != "") || got != c.want {
			t.Errorf("Text(%s, %q, %q) = %q, %v; want %q", c.target, c.s, c.culture, got, ok, c.want)
		}
	}
}

func TestCultureAndTargetAreAsSQLServerHasThem(t *testing.T) {
	for name, want := range map[string]bool{"en-US": true, "de-DE": true, "xx-XX": true, "": false, "de_DE": false, "xyzw-DE": false} {
		if got := parse.Culture(name); got != want {
			t.Errorf("Culture(%q) = %v, want %v", name, got, want)
		}
	}
	for name, want := range map[string]bool{"int": true, "DECIMAL": true, "datetimeoffset": true, "bit": false, "varchar": false, "uniqueidentifier": false} {
		if got := parse.Target(name); got != want {
			t.Errorf("Target(%q) = %v, want %v", name, got, want)
		}
	}
}

// A date outside a smalldatetime is error 6521 in PARSE and in TRY_PARSE.
func TestPastSmallDate(t *testing.T) {
	for s, want := range map[string]bool{"2100-01-01": true, "1899-12-31": true, "2026-01-01": false, "2079-06-06": false} {
		text, ok := parse.Text("SMALLDATETIME", s, "")
		if !ok {
			t.Fatalf("Text(SMALLDATETIME, %q) is no date", s)
		}
		if got := parse.PastSmallDate(text); got != want {
			t.Errorf("PastSmallDate(%q) = %v, want %v", text, got, want)
		}
	}
	if parse.SmalldateMessage == "" {
		t.Error("no message")
	}
}
