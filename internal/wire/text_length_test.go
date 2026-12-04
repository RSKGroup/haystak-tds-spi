// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func textColumn(maxLen int) []catalog.Column {
	return []catalog.Column{{Name: "t", Type: types.Type{Kind: types.String, MaxLen: maxLen}}}
}

// A client reads a text no longer than the length its column is declared with, so a value past it widens the column.
func TestATextLongerThanItsColumnWidensTheColumn(t *testing.T) {
	cases := []struct {
		name     string
		declared int
		value    string
		as       int
	}{
		{"a value past the length", 3, "abcdef", 6},
		{"a value of the length", 6, "abcdef", 6},
		{"a value under the length", 10, "abc", 10},
		{"a value past a sized nvarchar", 255, strings.Repeat("x", 300), 300},
		{"a value past 4000 is a max", 255, strings.Repeat("x", 4001), -1},
		{"a value of 4000 is sized", 255, strings.Repeat("x", 4000), 4000},
		{"an astral character counts twice", 2, "a\U0001F600b", 4},
		{"a max stays a max", -1, "abcdef", -1},
		{"an unknown length stays unknown", 0, "abcdef", 0},
	}
	for _, c := range cases {
		got := BuildResultSet(textColumn(c.declared), [][]any{{c.value}}, false)
		want := buildResultSet(textColumn(c.as), [][]any{{c.value}}, false)
		if !bytes.Equal(got, want) {
			t.Errorf("%s: declared %d, the answer differs from one declared %d", c.name, c.declared, c.as)
		}
	}
}

func TestAWidenedColumnIsNotWrittenBackToTheCaller(t *testing.T) {
	cols := textColumn(3)
	BuildResultSet(cols, [][]any{{"abcdef"}}, false)
	if cols[0].Type.MaxLen != 3 {
		t.Errorf("the column of the caller is now %d long, want 3", cols[0].Type.MaxLen)
	}
}

func TestAWidenedColumnTakesTheLongestValueOfItsRows(t *testing.T) {
	rows := [][]any{{"ab"}, {nil}, {"abcdefg"}, {"abcd"}}
	got := BuildResultSet(textColumn(3), rows, false)
	want := buildResultSet(textColumn(7), rows, false)
	if !bytes.Equal(got, want) {
		t.Error("the column is not as long as the longest of its rows")
	}
}
