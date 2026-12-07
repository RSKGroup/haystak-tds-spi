// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

func rowLens(rows []string) []int {
	var n []int
	for _, r := range rows {
		n = append(n, len(utf16.Encode([]rune(r))))
	}
	return n
}

func TestHelpTextRowsEndAtCRLF(t *testing.T) {
	got := helpTextRows("CREATE PROCEDURE dbo.hh1 AS\r\nSELECT 1\r\nSELECT 2\r\n\r\nSELECT 3\nSELECT 4\r\n")
	want := []string{"CREATE PROCEDURE dbo.hh1 AS\r\n", "SELECT 1\r\n", "SELECT 2\r\n", "\r\n", "SELECT 3\nSELECT 4\r\n"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	if got := helpTextRows("CREATE VIEW v AS\nSELECT 1\nSELECT 2"); len(got) != 1 {
		t.Errorf("a text with no CR LF is %d rows, want 1", len(got))
	}
	if got := helpTextRows(""); len(got) != 0 {
		t.Errorf("an empty text is %d rows", len(got))
	}
}

func TestHelpTextRowsCutAt255(t *testing.T) {
	head := "CREATE PROCEDURE dbo.hl AS\r\n"
	cases := []struct {
		name string
		text string
		want []int
	}{
		{"a line of 600", head + "SELECT '" + strings.Repeat("a", 600) + "'", []int{28, 255, 255, 99}},
		{"253 and its CR LF", head + "-- " + strings.Repeat("b", 250) + "\r\nSELECT 1\r\n", []int{28, 255, 10}},
		{"254 and its CR LF", head + "-- " + strings.Repeat("b", 251) + "\r\nSELECT 1\r\n", []int{28, 255, 1, 10}},
		{"255 and its CR LF", head + "-- " + strings.Repeat("b", 252) + "\r\nSELECT 1\r\n", []int{28, 255, 2, 10}},
		{"256 and its CR LF", head + "-- " + strings.Repeat("b", 253) + "\r\nSELECT 1\r\n", []int{28, 255, 3, 10}},
	}
	for _, c := range cases {
		got := helpTextRows(c.text)
		if !reflect.DeepEqual(rowLens(got), c.want) {
			t.Errorf("%s: row lengths %v, want %v", c.name, rowLens(got), c.want)
		}
		if strings.Join(got, "") != c.text {
			t.Errorf("%s: the rows do not join to the text", c.name)
		}
	}
}

func TestHelpTextRowsAcrossThe4000Chunk(t *testing.T) {
	head := "CREATE PROCEDURE dbo.hu AS\r\n"
	fill := func(upto int) string { return head + "--" + strings.Repeat("c", upto-len(head)-2) }
	tails := map[int][]int{3998: {147, 10, 10}, 3999: {255, 158, 10}, 4000: {149, 10, 10}, 4001: {150, 10, 10}}
	for upto, want := range tails {
		text := fill(upto) + "\r\nSELECT 1\r\nSELECT 2\r\n"
		got := helpTextRows(text)
		if strings.Join(got, "") != text {
			t.Errorf("CR LF after position %d: the rows do not join to the text", upto)
		}
		if n := rowLens(got); !reflect.DeepEqual(n[len(n)-3:], want) {
			t.Errorf("CR LF after position %d: last rows %v, want %v", upto, n[len(n)-3:], want)
		}
	}
	spaced := fill(3990) + "\r\nSELECT 1" + strings.Repeat(" ", 30) + "\r\nSELECT 2\r\n"
	if n := rowLens(helpTextRows(spaced)); !reflect.DeepEqual(n[len(n)-4:], []int{255, 139, 40, 10}) {
		t.Errorf("spaces across the chunk end: last rows %v", n[len(n)-4:])
	}
	run := "CREATE PROCEDURE dbo.hs AS\r\nSELECT 1" + strings.Repeat(" ", 5000) + "SELECT 2"
	if got, want := rowLens(helpTextRows(run)), []int{28, 255, 255, 255, 255, 33}; !reflect.DeepEqual(got, want) {
		t.Errorf("a run of spaces over two chunks: row lengths %v, want %v", got, want)
	}
}

func TestHelpTextRowsKeepASpaceAddedAtAChunkEnd(t *testing.T) {
	head := "CREATE PROCEDURE dbo.hb AS\r\n"
	spaced := head + "SELECT 1" + strings.Repeat(" ", 3964)
	cases := []struct {
		name string
		text string
		want []int
	}{
		{"a long line after", spaced + "--" + strings.Repeat("z", 600) + "\r\nSELECT 2\r\n", []int{28, 255, 255, 103, 10}},
		{"a short line, then a long one", spaced + "y\r\n--" + strings.Repeat("z", 600) + "\r\nSELECT 2\r\n", []int{28, 12, 254, 255, 95, 10}},
		{"short lines after", spaced + "y\r\nSELECT 2\r\n", []int{28, 12, 10}},
	}
	for _, c := range cases {
		if got := rowLens(helpTextRows(c.text)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: row lengths %v, want %v", c.name, got, c.want)
		}
	}
}
