// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import "testing"

func TestParseAndTryParseAreMarkedApartFromTheTryCasts(t *testing.T) {
	for _, c := range []struct {
		fn         string
		parse, try bool
	}{
		{"CAST('1' AS int)", false, false},
		{"CONVERT(int, '1')", false, false},
		{"TRY_CAST('1' AS int)", false, true},
		{"TRY_CONVERT(int, '1')", false, true},
		{"PARSE('1' AS int)", true, false},
		{"parse('1' AS int)", true, false},
		{"TRY_PARSE('1' AS int)", true, true},
		{"try_parse('1' AS int)", true, true},
	} {
		q, err := Parse("SELECT " + c.fn)
		if err != nil {
			t.Fatalf("%s: %v", c.fn, err)
		}
		ve := q.Select[0].Expr
		if ve == nil || ve.Parse != c.parse || ve.Try != c.try {
			t.Errorf("%s: Parse %v, Try %v; want %v, %v", c.fn, ve.Parse, ve.Try, c.parse, c.try)
		}
	}
}

func TestParseUsingKeepsTheCultureExpression(t *testing.T) {
	for _, c := range []struct {
		sql     string
		culture bool
	}{
		{"PARSE('1' AS int)", false},
		{"PARSE('1' AS int USING 'de-DE')", true},
		{"TRY_PARSE('1' AS decimal(10,2) USING 'de-DE')", true},
		{"PARSE('1' AS int USING col)", true},
		{"PARSE('1' AS int USING NULL)", true},
	} {
		q, err := Parse("SELECT " + c.sql + " FROM t")
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		ve := q.Select[0].Expr
		if got := len(ve.Args) == 1; got != c.culture {
			t.Errorf("%s: culture argument %v, want %v", c.sql, got, c.culture)
		}
	}
	for _, sql := range []string{"PARSE('1' AS int USING)", "PARSE('1' AS int USING 'a' 'b')", "PARSE('1' USING 'de-DE')"} {
		if _, err := Parse("SELECT " + sql); err == nil {
			t.Errorf("%s: want a syntax error", sql)
		}
	}
}
