// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package units

import "testing"

func TestLenCountsACharacterAboveFFFFAsTwo(t *testing.T) {
	for _, c := range []struct {
		s    string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"é", 1},
		{"￿", 1},
		{"\U00010000", 2},
		{"\U0001F600", 2},
		{"\U0010FFFF", 2},
		{"a\U0001F600b", 4},
		{"\U0001F600\U0001F600 ", 5},
		{"\xff\xfe", 2},
	} {
		if got := Len(c.s); got != c.want {
			t.Errorf("Len(%q) = %d, want %d", c.s, got, c.want)
		}
	}
}

func TestOffsetIsTheCharacterThatBeginsAtTheUnitOrAfterIt(t *testing.T) {
	const s = "a\U0001F600b" // units: a, high, low, b
	for _, c := range []struct {
		n         int
		off, unit int
	}{
		{0, 0, 0},
		{1, 1, 1},
		{2, 5, 3}, // inside the pair: the next character
		{3, 5, 3},
		{4, 6, 4},
		{9, 6, 4},
		{-1, 0, 0},
	} {
		if off, unit := Offset(s, c.n); off != c.off || unit != c.unit {
			t.Errorf("Offset(%q, %d) = %d, %d, want %d, %d", s, c.n, off, unit, c.off, c.unit)
		}
	}
	if off, unit := Offset("\uffffb", 1); off != 3 || unit != 1 {
		t.Errorf("Offset of a character at U+FFFF = %d, %d, want 3, 1", off, unit)
	}
	if off, unit := Offset("", 0); off != 0 || unit != 0 {
		t.Errorf("Offset of the empty text = %d, %d", off, unit)
	}
}

func TestOfAndTextRoundTripAndReadALoneUnitAsFFFD(t *testing.T) {
	const s = "a\U0001F600b"
	u := Of(s)
	if len(u) != 4 || u[1] != 0xD83D || u[2] != 0xDE00 {
		t.Fatalf("Of(%q) = %x", s, u)
	}
	if got := Text(u); got != s {
		t.Errorf("Text(Of(s)) = %q", got)
	}
	if got := Text(u[:2]); got != "a�" {
		t.Errorf("a high unit with no partner = %q, want a and U+FFFD", got)
	}
	if got := Text(u[2:]); got != "�b" {
		t.Errorf("a low unit with no partner = %q, want U+FFFD and b", got)
	}
	if got := Text(nil); got != "" {
		t.Errorf("Text(nil) = %q", got)
	}
}
