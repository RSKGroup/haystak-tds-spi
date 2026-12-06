// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"
)

// Each sequence is SQL Server 2022's for TRIM with the characters to remove: the word LEADING, TRAILING or BOTH is the end to trim and takes the characters and FROM after it.
func TestTrimWithCharactersReadsItsSyntaxAsSQLServerDoes(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT TRIM(LEADING FROM ' a ')", "156 Incorrect syntax near the keyword 'FROM'."},
		{"SELECT TRIM(TRAILING FROM ' a ')", "156 Incorrect syntax near the keyword 'FROM'."},
		{"SELECT TRIM(BOTH FROM ' a ')", "156 Incorrect syntax near the keyword 'FROM'."},
		{"SELECT TRIM(FROM 'a')", "156 Incorrect syntax near the keyword 'FROM'."},
		{"SELECT TRIM(LEADING 'x')", "102 Incorrect syntax near ')'."},
		{"SELECT TRIM(LEADING)", "102 Incorrect syntax near ')'."},
		{"SELECT TRIM(leading)", "102 Incorrect syntax near ')'."},
		{"SELECT TRIM(both)", "102 Incorrect syntax near ')'."},
		{"SELECT TRIM(leading, 'x')", "102 Incorrect syntax near ','."},
		{"SELECT TRIM(LEADING 'x' FROM)", "102 Incorrect syntax near ')'."},
		{"SELECT TRIM('x' FROM)", "102 Incorrect syntax near ')'."},
		{"SELECT TRIM(LEADING 'x' FROM 'a', 'b')", "102 Incorrect syntax near ','."},
		{"SELECT TRIM('x' FROM 'a', 'b')", "102 Incorrect syntax near ','."},
		{"SELECT TRIM('x' FROM 'xa' FROM 'b')", "156 Incorrect syntax near the keyword 'FROM'."},
		{"SELECT TRIM(LEADING 'x' FROM 'a' FROM 'b')", "156 Incorrect syntax near the keyword 'FROM'."},
		{"SELECT TRIM(LEADING 'x' 'y' FROM 'a')", "102 Incorrect syntax near 'y'."},
		{"SELECT TRIM('x', 'y')", "174 The trim function requires 1 argument(s)."},
		{"SELECT TRIM('x', 'y', 'z')", "174 The trim function requires 1 argument(s)."},
		{"SELECT TRIM()", "189 The Trim function requires 1 to 3 arguments."},
	}
	for _, c := range cases {
		_, err := runToError(c.sql)
		if err == nil {
			t.Errorf("%s: no error, want %s", c.sql, c.want)
			continue
		}
		if got := errorSequence(err); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// Each answer is SQL Server 2022's: the characters and the string may be columns, and a word that is a column of the name LEADING is read when it is written in brackets.
func TestTrimWithCharactersOverColumns(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT id, TRIM('a' FROM name) FROM users ORDER BY id", "1|d ; 2|lan"},
		{"SELECT id, TRIM(LEADING 'a' FROM name) FROM users ORDER BY id", "1|da ; 2|lan"},
		{"SELECT id, TRIM(TRAILING 'a' FROM name) FROM users ORDER BY id", "1|ad ; 2|alan"},
		{"SELECT id, TRIM(LEADING name FROM 'adax') FROM users ORDER BY id", "1|x ; 2|dax"},
		{"SELECT id FROM users WHERE TRIM('a' FROM name) = 'd'", "1"},
		{"SELECT TRIM([leading]) FROM (SELECT ' a ' AS [leading]) t", "a"},
		{"SELECT TRIM(t.leading) FROM (SELECT ' a ' AS leading) t", "a"},
		{"SELECT TRIM(BOTH 'x' FROM t.leading) FROM (SELECT 'xax' AS leading) t", "a"},
		{"SELECT CASE WHEN 1 = 1 THEN TRIM(0x78 FROM 'x7x') ELSE CAST(1 AS int) END", "7"},
		{"SELECT COALESCE(CAST(NULL AS int), TRIM(0x78 FROM 'x7x'))", "7"},
		{"SELECT COALESCE(CAST(NULL AS int), TRIM(LEADING 'x' FROM 'x12'))", "12"},
		{"SELECT CASE WHEN 1 = 1 THEN TRIM(BOTH 'x' FROM 'x7x') ELSE CAST(1 AS int) END", "7"},
		{"SELECT TRIM(LEADING 'x' FROM 0x7878) + '|'", "|"},
	}
	for _, c := range cases {
		rows, err := runToError(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.sql, got, c.want)
		}
	}
}

// TRIM, LTRIM and RTRIM with the characters to remove answer an nvarchar when either side is nvarchar, and the plain text type otherwise, as SQL Server does.
func TestTrimWithCharactersIsNationalWhenEitherSideIs(t *testing.T) {
	for _, c := range []struct{ sql, want string }{
		{"SELECT TRIM(N'x' FROM 'xa')", "nvarchar"},
		{"SELECT TRIM('x' FROM N'xa')", "nvarchar"},
		{"SELECT TRIM(LEADING N'x' FROM 'xa')", "nvarchar"},
		{"SELECT TRIM(BOTH 'x' FROM N'xa')", "nvarchar"},
		{"SELECT LTRIM('xa', N'x')", "nvarchar"},
		{"SELECT LTRIM(N'xa', 'x')", "nvarchar"},
		{"SELECT RTRIM('ax', N'x')", "nvarchar"},
		{"SELECT RTRIM(N'ax', 'x')", "nvarchar"},
		{"SELECT LTRIM('xa', 'x')", ""},
		{"SELECT RTRIM('ax', 'x')", ""},
		{"SELECT TRIM('x' FROM 'xa')", ""},
		{"SELECT TRIM(BOTH 'x' FROM 'xa')", ""},
	} {
		rs, err := queryText(c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		if got := rs.Columns()[0].Type.Name; got != c.want {
			t.Errorf("%s: type %q, want %q", c.sql, got, c.want)
		}
		rs.Close()
	}
}

// TRIM with characters is a varchar operand of a date and of a function that takes no text, as SQL Server names it.
func TestTrimWithCharactersIsATextOperand(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT TRIM(0x78 FROM 'x7x') + CAST('2026-03-06' AS date)", "402 The data types varchar and date are incompatible in the add operator."},
		{"SELECT TRIM(BOTH 'x' FROM 'x7x') + CAST('2026-03-06' AS date)", "402 The data types varchar and date are incompatible in the add operator."},
		{"SELECT DATEADD(day, TRIM(0x78 FROM 'x7x'), CAST('2026-03-06' AS date))", "8116 Argument data type varchar is invalid for argument 2 of dateadd function."},
		{"SELECT DATEADD(day, TRIM(BOTH 'x' FROM 'x7x'), CAST('2026-03-06' AS date))", "8116 Argument data type varchar is invalid for argument 2 of dateadd function."},
	}
	for _, c := range cases {
		_, err := runToError(c.sql)
		if err == nil {
			t.Errorf("%s: no error, want %s", c.sql, c.want)
			continue
		}
		if got := errorSequence(err); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
