// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// Each expectation is SQL Server 2022's answer to the same expression.
var sqlServerTextScalars = []struct{ expr, want string }{
	{"LEN('ab  ')", "2"},
	{"LEN(N'  ab ')", "4"},
	{"LEN('')", "0"},
	{"'[' + TRIM('  a b  ') + ']'", "[a b]"},
	{"'[' + TRIM(' a ') + ']'", "[a]"},
	{"'[' + LTRIM(CHAR(9) + ' a ') + ']'", "[\t a ]"},
	{"'[' + RTRIM(' a ' + CHAR(10)) + ']'", "[ a \n]"},
	{"'[' + TRIM(CHAR(9) + ' a ' + CHAR(9)) + ']'", "[\t a \t]"},
	{"REPLACE('Hello hello HELLO', 'hello', 'x')", "x x x"},
	{"REPLACE('abc', '', 'x')", "abc"},
	{"REPLACE('aaa', 'aa', 'b')", "ba"},
	{"REVERSE('abc')", "cba"},
	{"REVERSE('h\u00e9llo')", "oll\u00e9h"},
	{"CHARINDEX('b', 'abcb')", "2"},
	{"CHARINDEX('B', 'abcb', 3)", "4"},
	{"CHARINDEX('b', 'abcb', -4)", "2"},
	{"CHARINDEX('', 'abc')", "0"},
	{"CHARINDEX('b', '')", "0"},
	{"CHARINDEX('b', 'abc', 10)", "0"},
	{"CHARINDEX('\u00e9', 'caf\u00e9\u00e9', 5)", "5"},
	{"CHAR(65)", "A"},
	{"CHAR(200)", "\u00c8"},
	{"CHAR(128)", "\u20ac"},
	{"CHAR(256)", "NULL"},
	{"CHAR(-1)", "NULL"},
}

func TestTextFunctionsAnswerAsSQLServerDoes(t *testing.T) {
	for _, c := range sqlServerTextScalars {
		rows := qry(t, "SELECT "+c.expr)
		got := "NULL"
		if v := rows[0][0]; v != nil {
			got = cell(v)
		}
		if got != c.want {
			t.Errorf("%s = %q, want %q", c.expr, got, c.want)
		}
	}
}
