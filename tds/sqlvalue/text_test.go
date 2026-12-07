// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import "testing"

func TestTextFunctionsFoldCase(t *testing.T) {
	if got := Replace("Smith and SMITH, smithy", "smith", "Jones"); got != "Jones and Jones, Jonesy" {
		t.Errorf("Replace = %q", got)
	}
	if got := Replace("\u00c9mile \u00e9mile", "\u00e9mile", "x"); got != "x x" {
		t.Errorf("Replace must fold an accented capital, got %q", got)
	}
	if got := CharIndex("\u00c9", "caf\u00e9", 1); got != 4 {
		t.Errorf("CharIndex = %d, want 4", got)
	}
	if got := Replace("abc", "", "x"); got != "abc" {
		t.Errorf("Replace with an empty find must return the input, got %q", got)
	}
	if got := Replace("", "a", "x"); got != "" {
		t.Errorf("Replace of an empty text = %q", got)
	}
	if got := CharIndex("SMITH", "mr smith", 1); got != 4 {
		t.Errorf("CharIndex = %d, want 4", got)
	}
}

func TestTextFunctionsCountCharactersNotBytes(t *testing.T) {
	if got := Len("ab  "); got != 2 {
		t.Errorf("Len = %d, want 2", got)
	}
	if got := Len("  ab "); got != 4 {
		t.Errorf("Len = %d, want 4", got)
	}
	if got := Len("\u00e9"); got != 1 {
		t.Errorf("Len of one accented letter = %d", got)
	}
	if got := Reverse("h\u00e9llo"); got != "oll\u00e9h" {
		t.Errorf("Reverse = %q", got)
	}
	if got := CharIndex("\u00e9", "caf\u00e9\u00e9", 5); got != 5 {
		t.Errorf("CharIndex = %d, want 5", got)
	}
	for _, c := range []struct {
		find, s string
		start   int64
		want    int64
	}{{"b", "abcb", 1, 2}, {"B", "abcb", 3, 4}, {"b", "abcb", -4, 2}, {"", "abc", 1, 0}, {"b", "", 1, 0}, {"b", "abc", 10, 0}} {
		if got := CharIndex(c.find, c.s, c.start); got != c.want {
			t.Errorf("CharIndex(%q, %q, %d) = %d, want %d", c.find, c.s, c.start, got, c.want)
		}
	}
}

func TestTrimRemovesSpacesOnly(t *testing.T) {
	if got := Trim("\t a \t"); got != "\t a \t" {
		t.Errorf("Trim = %q, a tab is not a space", got)
	}
	if got := Trim("  a b  "); got != "a b" {
		t.Errorf("Trim = %q", got)
	}
	if got := LTrim("\t a "); got != "\t a " {
		t.Errorf("LTrim = %q", got)
	}
	if got := RTrim(" a \n"); got != " a \n" {
		t.Errorf("RTrim = %q", got)
	}
}

func TestCharIsCodePage1252(t *testing.T) {
	for n, want := range map[int64]string{65: "A", 200: "\u00c8", 128: "\u20ac", 159: "\u0178", 129: "\u0081"} {
		if got, ok := Char(n); !ok || got != want {
			t.Errorf("Char(%d) = %q, %v, want %q", n, got, ok, want)
		}
	}
	for _, n := range []int64{-1, 256} {
		if _, ok := Char(n); ok {
			t.Errorf("Char(%d) answered, want NULL", n)
		}
	}
}
