// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package fold

import (
	"testing"
)

// Each answer is SQL Server 2022's for two varchar literals under the default collation.
func TestEqualAsSQLServerDoes(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"Smith", "SMITH", true},
		{"smith", "Smith", true},
		{"", "", true},
		{"Émile", "émile", true},
		{"Émile", "ÉMILE", true},
		{"straße", "STRASSE", false},
		{"@", "`", false},
		{"[", "{", false},
		{"Smith", "Smit", false},
		{"a", "a  ", true},
		{"Æ", "æ", true},
		{"ae", "æ", false},
		{"e", "é", false},
	}
	for _, c := range cases {
		if got := Equal(c.a, c.b); got != c.want {
			t.Errorf("Equal(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestCompareAsSQLServerDoes(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"a\x03", "a", -1},
		{"_", "a", -1},
		{"_", "A", -1},
		{"[", "1", -1},
		{"{", "z", -1},
		{"é", "f", -1},
		{"é", "e", 1},
		{"Z", "é", 1},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestCompareMatchesKey(t *testing.T) {
	vals := []string{"", "a", "A", "_", "Z", "z", "[", "`", "{", "ab", "AB", "aB", "Émile", "émile", "e", "é", "abc", "ABD", "ǅ", "ǆ", "Ωmega", "ωmega"}
	for _, a := range vals {
		for _, b := range vals {
			if got, want := Compare(a, b) == 0, Key(Pad(a)) == Key(Pad(b)); got != want {
				t.Errorf("Compare(%q, %q) = 0 is %v, Key says %v", a, b, got, want)
			}
		}
	}
}

func TestKey(t *testing.T) {
	if got := Key("HeLLo Émile"); got != "hello émile" {
		t.Errorf("Key = %q", got)
	}
	if got := Key("already"); got != "already" {
		t.Errorf("Key = %q", got)
	}
}

func TestRowKey(t *testing.T) {
	if RowKey([]any{"Boston", int64(1)}, nil) != RowKey([]any{"BOSTON", int64(1)}, nil) {
		t.Errorf("folded row keys differ")
	}
	if RowKey([]any{"Boston", int64(1)}, []bool{true}) == RowKey([]any{"BOSTON", int64(1)}, []bool{true}) {
		t.Errorf("exact part folded")
	}
	if RowKey([]any{"a", nil}, nil) == RowKey([]any{"A", int64(0)}, nil) {
		t.Errorf("non-string parts must stay distinct")
	}
}

func TestCaseSensitive(t *testing.T) {
	for name, want := range map[string]bool{
		"Latin1_General_CS_AS":         true,
		"SQL_Latin1_General_CP1_CS_AS": true,
		"latin1_general_100_cs_as_sc":  true,
		"SQL_Latin1_General_CP1_CI_AS": false,
		"Latin1_General_BIN2":          true,
		"Latin1_General_BIN":           true,
		"latin1_general_100_bin2_utf8": true,
		"Latin1_General_100_CI_AS":     false,
		"Latin1_General_BINARY":        false,
		"":                             false,
	} {
		if got := CaseSensitive(name); got != want {
			t.Errorf("CaseSensitive(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestBinary(t *testing.T) {
	for name, want := range map[string]bool{
		"Latin1_General_BIN":           true,
		"Latin1_General_BIN2":          true,
		"Latin1_General_100_BIN2":      true,
		"latin1_general_100_bin2_utf8": true,
		"SQL_Latin1_General_CP437_BIN": true,
		"Latin1_General_CS_AS":         false,
		"Latin1_General_CI_AS":         false,
		"Latin1_General_BINARY":        false,
		"BIN":                          true,
		"":                             false,
	} {
		if got := Binary(name); got != want {
			t.Errorf("Binary(%q) = %v, want %v", name, got, want)
		}
	}
}
