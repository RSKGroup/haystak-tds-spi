// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"strings"
	"testing"
)

// SET @v op= e binds the variable to the operation on its value: for each of the eight operators, on a variable that holds a value and on one that holds NULL, with a plain = and a negative number left as they are.
func TestResolveACompoundSet(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"plus", "DECLARE @i int = 5; SET @i += 2; SELECT @i", "SELECT CAST(((CAST((5) AS int)) + (2)) AS int)"},
		{"minus", "DECLARE @i int = 5; SET @i -= 2; SELECT @i", "SELECT CAST(((CAST((5) AS int)) - (2)) AS int)"},
		{"times", "DECLARE @i int = 5; SET @i *= 2; SELECT @i", "SELECT CAST(((CAST((5) AS int)) * (2)) AS int)"},
		{"divide", "DECLARE @i int = 5; SET @i /= 2; SELECT @i", "SELECT CAST(((CAST((5) AS int)) / (2)) AS int)"},
		{"modulo", "DECLARE @i int = 5; SET @i %= 2; SELECT @i", "SELECT CAST(((CAST((5) AS int)) % (2)) AS int)"},
		{"and", "DECLARE @i int = 5; SET @i &= 2; SELECT @i", "SELECT CAST(((CAST((5) AS int)) & (2)) AS int)"},
		{"or", "DECLARE @i int = 5; SET @i |= 2; SELECT @i", "SELECT CAST(((CAST((5) AS int)) | (2)) AS int)"},
		{"xor", "DECLARE @i int = 5; SET @i ^= 2; SELECT @i", "SELECT CAST(((CAST((5) AS int)) ^ (2)) AS int)"},
		{"no space", "DECLARE @i int = 5; SET @i+=2; SELECT @i", "SELECT CAST(((CAST((5) AS int)) + (2)) AS int)"},
		{"negative", "DECLARE @i int = 5; SET @i -= -2; SELECT @i", "SELECT CAST(((CAST((5) AS int)) - (-2)) AS int)"},
		{"twice", "DECLARE @i int = 5; SET @i += 1; SET @i *= 3; SELECT @i", "SELECT CAST(((CAST(((CAST((5) AS int)) + (1)) AS int)) * (3)) AS int)"},
		{"of a variable", "DECLARE @i int = 1, @j int = 2; SET @i += @j * 3; SELECT @i", "SELECT CAST(((CAST((1) AS int)) + (CAST((2) AS int) * 3)) AS int)"},
		{"text", "DECLARE @s varchar(10) = 'a'; SET @s += 'b'; SELECT @s", "SELECT CAST((('a') + ('b')) AS varchar(10))"},
		{"no value", "DECLARE @i int; SET @i += 1; SELECT @i", "SELECT CAST(((CAST(NULL AS int)) + (1)) AS int)"},
		{"no type for the NULL", "DECLARE @n sysname; SET @n += 'b'; SELECT @n", "SELECT ((NULL) + ('b'))"},
		{"plain no space", "DECLARE @i int = 5; SET @i=2; SELECT @i", "SELECT CAST((2) AS int)"},
		{"plain", "DECLARE @i int = 5; SET @i = 2; SELECT @i", "SELECT CAST((2) AS int)"},
		{"plain negative", "DECLARE @i int = 5; SET @i = -2; SELECT @i", "SELECT CAST((-2) AS int)"},
		{"plain negative no space", "DECLARE @i int = 5; SET @i=-2; SELECT @i", "SELECT CAST((-2) AS int)"},
	}
	for _, c := range cases {
		got, err := Resolve(c.in)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if strings.TrimSpace(got) != c.want {
			t.Errorf("%s:\n  got  %q\n  want %q", c.name, strings.TrimSpace(got), c.want)
		}
	}
}
