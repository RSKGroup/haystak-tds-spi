// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import "testing"

// e is a character above U+FFFF; SQL Server holds it as two UTF-16 units.
const e = "\U0001F600"

func TestCharIndexPositionsAreCodeUnits(t *testing.T) {
	for _, c := range []struct {
		find, s string
		start   int64
		want    int64
	}{
		{"b", "a" + e + "b", 1, 4},
		{"b", "a" + e + "b", 3, 4}, // the start is the second unit of the character
		{"b", "a" + e + "b", 4, 4},
		{"b", "a" + e + "b", 5, 0},
		{"b", "a" + e + "b", 0, 4},
		{"b", "a" + e + "b", -9, 4},
		{"a", "a" + e + "b", 2, 0},
		{"b", "a" + e + "b" + e + "b", 5, 7},
		{"B", "x" + e + "a", 1, 0},
		{"A", "x" + e + "a", 1, 4},
		{"ab", e + "ab" + e + "ab", 4, 7},
		{"", "abc", 1, 0},
		{"b", "", 1, 0},
		{"b", "abc", 1, 2},
		{"b", "abc", 3, 0},
		{"c", "abc", 9223372036854775807, 0},
		{"b", "abc", -9223372036854775808, 2},
	} {
		if got := registry["CHARINDEX"]([]any{c.find, c.s, c.start}); got != c.want {
			t.Errorf("CHARINDEX(%q, %q, %d) = %v, want %d", c.find, c.s, c.start, got, c.want)
		}
	}
}

func TestACutThroughACharacterKeepsTheUnitCount(t *testing.T) {
	s := "a" + e + "b"
	call := func(name string, args ...any) any { return registry[name](args) }
	for _, c := range []struct {
		name string
		got  any
		want string
	}{
		{"LEFT", call("LEFT", s, int64(2)), "a�"},
		{"RIGHT", call("RIGHT", s, int64(2)), "�b"},
		{"SUBSTRING", call("SUBSTRING", s, int64(3), int64(5)), "�b"},
		{"SUBSTRING mid", call("SUBSTRING", s, int64(2), int64(1)), "�"},
		{"STUFF", call("STUFF", s, int64(3), int64(1), "X"), "a�Xb"},
		{"STUFF delete", call("STUFF", s, int64(3), int64(1), ""), "a�b"},
		{"LEFT whole", call("LEFT", s, int64(3)), "a" + e},
		{"RIGHT whole", call("RIGHT", s, int64(3)), e + "b"},
		{"SUBSTRING whole", call("SUBSTRING", s, int64(2), int64(2)), e},
		{"STUFF whole", call("STUFF", s, int64(2), int64(2), "X"), "aXb"},
		{"STUFF in", call("STUFF", "abc", int64(2), int64(1), e), "a" + e + "c"},
		{"LEFT past the end", call("LEFT", s, int64(9)), s},
		{"RIGHT past the end", call("RIGHT", s, int64(9)), s},
		{"LEFT none", call("LEFT", s, int64(0)), ""},
		{"RIGHT negative", call("RIGHT", s, int64(-1)), ""},
		{"SUBSTRING from 0", call("SUBSTRING", e+e, int64(0), int64(3)), e},
		{"SUBSTRING past the end", call("SUBSTRING", s, int64(5), int64(1)), ""},
		{"SUBSTRING no length", call("SUBSTRING", s, int64(1), int64(0)), ""},
		{"SUBSTRING at the last unit", call("SUBSTRING", s, int64(4), int64(1)), "b"},
		{"STUFF insert", call("STUFF", s, int64(2), int64(0), "X"), "aX" + e + "b"},
		{"STUFF at the end", call("STUFF", s, int64(4), int64(9), e), "a" + e + e},
	} {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
	for _, c := range []struct {
		name string
		got  any
	}{
		{"STUFF start 0", call("STUFF", s, int64(0), int64(1), "X")},
		{"STUFF start past the end", call("STUFF", s, int64(5), int64(1), "X")},
		{"STUFF negative length", call("STUFF", s, int64(1), int64(-1), "X")},
	} {
		if c.got != nil {
			t.Errorf("%s = %v, want NULL", c.name, c.got)
		}
	}
}

func TestLenAndReverseOfACharacterAboveFFFF(t *testing.T) {
	if got := registry["LEN"]([]any{"a" + e + "b  "}); got != int64(4) {
		t.Errorf("LEN = %v, want 4", got)
	}
	if got := registry["LEN"]([]any{nil}); got != nil {
		t.Errorf("LEN(NULL) = %v", got)
	}
	s := "a" + e + "b"
	if got := registry["REVERSE"]([]any{registry["REVERSE"]([]any{s})}); got != s {
		t.Errorf("REVERSE(REVERSE(s)) = %q, want %q", got, s)
	}
	if got := registry["REVERSE"]([]any{s}); got != "b"+e+"a" {
		t.Errorf("REVERSE keeps the character whole, got %q", got)
	}
}

func TestPatindexPositionsAreCodeUnitsAndSetsAreRead(t *testing.T) {
	for _, c := range []struct {
		pattern, s string
		want       int64
	}{
		{"%b", "a" + e + "b", 4},
		{"%b", "\uffffb", 2},
		{"%b%", "x" + e + e + "b", 6},
		{"x%z", "x" + e + "y" + e + "z", 1},
		{"%[a-z]", "a" + e + "b", 4},
		{"%[^0-9]%", "123a45", 4},
		{"%[^]b", "^bBB ", 3},
		{"%[]b", "x", 0},
		{"%[b", "ab[", 0},
		{"[^]", "a", 1},
		{"%a ", "a", 0},
		{"a", "a   ", 1},
		{"%", "", 1},
		{"%%%", "abc", 1},
		{"%%b", "abc", 0},
		{"", "", 1},
		{"", "  ", 1},
		{"", "a", 0},
		{"%a%b%", "a\nb", 1},
		{"a_b", "a\nb", 1},
		{"a_b", "ab", 0},
		{"[a-]", "-", 1},
		{"[a-]", "a", 1},
		{"[-a]", "-", 1},
		{"[c-a]", "b", 0},
		{"[a-c-e]", "-", 1},
		{"[a-c-e]", "d", 0},
		{"[a-c-e]", "e", 1},
	} {
		if got := registry["PATINDEX"]([]any{c.pattern, c.s}); got != c.want {
			t.Errorf("PATINDEX(%q, %q) = %v, want %d", c.pattern, c.s, got, c.want)
		}
	}
}
