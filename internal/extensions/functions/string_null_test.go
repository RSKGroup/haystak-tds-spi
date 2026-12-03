// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"sync"
	"testing"
)

// Each want is SQL Server 2022's answer: NULL where an argument is NULL, except where the function has a rule of its own.
func TestStringFunctionsAnswerNullForANull(t *testing.T) {
	cases := []struct {
		fn   string
		args []any
		want any
	}{
		{"UPPER", []any{nil}, nil},
		{"LOWER", []any{nil}, nil},
		{"SUBSTRING", []any{nil, int64(1), int64(2)}, nil},
		{"SUBSTRING", []any{"abc", nil, int64(2)}, nil},
		{"SUBSTRING", []any{"abc", int64(1), nil}, nil},
		{"LEFT", []any{nil, int64(2)}, nil},
		{"LEFT", []any{"abc", nil}, nil},
		{"RIGHT", []any{nil, int64(2)}, nil},
		{"REPLICATE", []any{nil, int64(2)}, nil},
		{"REPLICATE", []any{"a", nil}, nil},
		{"STUFF", []any{nil, int64(1), int64(1), "x"}, nil},
		{"STUFF", []any{"abc", nil, int64(1), "x"}, nil},
		{"STUFF", []any{"abc", int64(1), nil, "x"}, nil},
		{"STUFF", []any{"abc", int64(1), int64(1), nil}, "bc"},
		{"SPACE", []any{nil}, nil},
		{"QUOTENAME", []any{nil}, nil},
		{"QUOTENAME", []any{"a", nil}, nil},
		{"PATINDEX", []any{nil, "abc"}, nil},
		{"PATINDEX", []any{"%b%", nil}, nil},
		{"CHARINDEX", []any{"a", "abc", nil}, nil},
		{"TRANSLATE", []any{nil, "a", "b"}, nil},
		{"TRANSLATE", []any{"abc", nil, "b"}, nil},
		{"TRANSLATE", []any{"abc", "a", nil}, nil},
		{"STR", []any{float64(1.5), nil}, nil},
		{"SOUNDEX", []any{nil}, nil},
		{"DIFFERENCE", []any{nil, "a"}, nil},
		{"DIFFERENCE", []any{"a", nil}, nil},
		{"CONCAT", []any{nil, "a", nil}, "a"},
		{"CONCAT", []any{nil, nil}, ""},
		{"CONCAT_WS", []any{",", nil, "a", nil, "b"}, "a,b"},
	}
	for _, c := range cases {
		if got := registry[c.fn](c.args); got != c.want {
			t.Errorf("%s(%v) = %#v, want %#v", c.fn, c.args, got, c.want)
		}
	}
}

func TestStringFunctionsReadANumberAsItsText(t *testing.T) {
	cases := []struct {
		fn   string
		args []any
		want any
	}{
		{"UPPER", []any{int64(12)}, "12"},
		{"LOWER", []any{float64(1.5)}, "1.5"},
		{"LEFT", []any{int64(12345), int64(2)}, "12"},
		{"RIGHT", []any{int64(12345), int64(2)}, "45"},
		{"REPLICATE", []any{int64(12), int64(2)}, "1212"},
		{"STUFF", []any{int64(12345), int64(2), int64(2), int64(99)}, "19945"},
		{"TRANSLATE", []any{int64(12345), "2", "9"}, "19345"},
		{"CONCAT", []any{int64(1), "x", float64(2.5)}, "1x2.5"},
		{"CONCAT_WS", []any{"-", int64(1), float64(2.5)}, "1-2.5"},
		{"ASCII", []any{int64(123)}, int64(49)},
		{"SOUNDEX", []any{int64(123)}, "0000"},
	}
	for _, c := range cases {
		if got := registry[c.fn](c.args); got != c.want {
			t.Errorf("%s(%v) = %#v, want %#v", c.fn, c.args, got, c.want)
		}
	}
}

func TestQuoteNameTakesTheQuoteCharactersSQLServerTakes(t *testing.T) {
	cases := []struct {
		args []any
		want any
	}{
		{[]any{"a]b"}, "[a]]b]"},
		{[]any{"a]b", "]"}, "[a]]b]"},
		{[]any{"abc", "("}, "(abc)"},
		{[]any{"a)b", ")"}, "(a))b)"},
		{[]any{"abc", "<"}, "<abc>"},
		{[]any{"a>b", ">"}, "<a>>b>"},
		{[]any{"abc", "{"}, "{abc}"},
		{[]any{"a`b", "`"}, "`a``b`"},
		{[]any{"a\"b", "\""}, "\"a\"\"b\""},
		{[]any{"a'b", "'"}, "'a''b'"},
		{[]any{"abc", ""}, "[abc]"},
		{[]any{"abc", "(("}, "(abc)"},
		{[]any{"abc", "x"}, nil},
		{[]any{"abc", " "}, nil},
		{[]any{string(make([]rune, 129)), "["}, nil},
	}
	for _, c := range cases {
		if got := registry["QUOTENAME"](c.args); got != c.want {
			t.Errorf("QUOTENAME(%q) = %#v, want %#v", c.args, got, c.want)
		}
	}
}

func TestSoundexAsSQLServerCodesIt(t *testing.T) {
	for in, want := range map[string]string{
		"": "0000", "1a": "0000", " r": "0000", "a": "A000", "Robert": "R163", "Rupert": "R163",
		"Ashcraft": "A226", "Tymczak": "T522", "Pfister": "P236", "Washington": "W252", "Honeyman": "H555",
	} {
		if got := soundex(in); got != want {
			t.Errorf("soundex(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStringFunctionsRunConcurrently(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if registry["UPPER"]([]any{nil}) != nil || registry["QUOTENAME"]([]any{"a", "("}) != "(a)" || registry["TRANSLATE"]([]any{"abc", "a", "x"}) != "xbc" {
					t.Error("a string function answered wrongly under concurrent calls")
					return
				}
			}
		}()
	}
	wg.Wait()
}
