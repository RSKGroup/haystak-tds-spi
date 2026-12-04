// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "testing"

// A value is written between the markers only in an ORDER BY list, so the text of every other statement is what it always was.
func TestAValueInAnOrderByListIsWrittenBetweenMarkers(t *testing.T) {
	vars := map[string]string{"v": "1", "n": "2", "s": "'a'"}
	o, c := VarOpen, VarClose
	for _, k := range []struct{ name, in, want string }{
		{"in the list", "SELECT id FROM W ORDER BY @v + 1", "SELECT id FROM W ORDER BY " + o + "1" + c + " + 1"},
		{"lower case", "select id from W order by @v", "select id from W order by " + o + "1" + c},
		{"a comment between the words", "SELECT id FROM W ORDER /* x */ BY @v", "SELECT id FROM W ORDER /* x */ BY " + o + "1" + c},
		{"every term", "SELECT id FROM W ORDER BY (@v + id) % 3, @n DESC, @s", "SELECT id FROM W ORDER BY (" + o + "1" + c + " + id) % 3, " + o + "2" + c + " DESC, " + o + "'a'" + c},
		{"a where before it", "SELECT id FROM W WHERE id > @v ORDER BY id + @n", "SELECT id FROM W WHERE id > 1 ORDER BY id + " + o + "2" + c},
		{"a where after a sub-select list", "SELECT (SELECT TOP 1 x FROM t ORDER BY @v) AS a FROM u WHERE y = @n", "SELECT (SELECT TOP 1 x FROM t ORDER BY " + o + "1" + c + ") AS a FROM u WHERE y = 2"},
		{"a window list ends at its parenthesis", "SELECT ROW_NUMBER() OVER (ORDER BY id) AS r FROM W WHERE x = @v", "SELECT ROW_NUMBER() OVER (ORDER BY id) AS r FROM W WHERE x = 1"},
		{"a window list holds its variable", "SELECT ROW_NUMBER() OVER (ORDER BY @v) AS r FROM W WHERE x = @n", "SELECT ROW_NUMBER() OVER (ORDER BY " + o + "1" + c + ") AS r FROM W WHERE x = 2"},
		{"an offset ends the list", "SELECT id FROM W ORDER BY id OFFSET @n ROWS FETCH NEXT @n ROWS ONLY", "SELECT id FROM W ORDER BY id OFFSET 2 ROWS FETCH NEXT 2 ROWS ONLY"},
		{"a fetch ends the list", "SELECT id FROM W ORDER BY id FETCH NEXT @n ROWS ONLY", "SELECT id FROM W ORDER BY id FETCH NEXT 2 ROWS ONLY"},
		{"a for ends the list", "SELECT id FROM W ORDER BY id FOR XML RAW, ROOT(@s)", "SELECT id FROM W ORDER BY id FOR XML RAW, ROOT('a')"},
		{"an option ends the list", "SELECT id FROM W ORDER BY id OPTION (MAXDOP @n)", "SELECT id FROM W ORDER BY id OPTION (MAXDOP 2)"},
		{"a semicolon ends the list", "SELECT id FROM W ORDER BY id; SELECT @v", "SELECT id FROM W ORDER BY id; SELECT 1"},
		{"the words in a string", "SELECT 'order by' AS a, @v AS b FROM W", "SELECT 'order by' AS a, 1 AS b FROM W"},
		{"the words in a comment", "SELECT id /* order by */ FROM W WHERE id = @v", "SELECT id /* order by */ FROM W WHERE id = 1"},
		{"the words in a line comment", "SELECT id FROM W -- order by\nWHERE id = @v", "SELECT id FROM W -- order by\nWHERE id = 1"},
		{"a name that starts with order", "SELECT order_id FROM W WHERE order_id = @v", "SELECT order_id FROM W WHERE order_id = 1"},
		{"a name in brackets", "SELECT [order] FROM W WHERE x = @v ORDER BY [by], @v", "SELECT [order] FROM W WHERE x = 1 ORDER BY [by], " + o + "1" + c},
		{"order and by apart", "SELECT id FROM W ORDER, BY @v", "SELECT id FROM W ORDER, BY 1"},
		{"order alone", "SELECT id FROM W WHERE order = @v", "SELECT id FROM W WHERE order = 1"},
		{"a variable the batch does not bind", "SELECT id FROM W ORDER BY @zz + @v", "SELECT id FROM W ORDER BY @zz + " + o + "1" + c},
		{"a variable in a string in the list", "SELECT id FROM W ORDER BY '@v', @v", "SELECT id FROM W ORDER BY '@v', " + o + "1" + c},
		{"an offset inside the list does not end it", "SELECT id FROM W ORDER BY (SELECT TOP 1 x FROM t OFFSET @n ROWS), @v", "SELECT id FROM W ORDER BY (SELECT TOP 1 x FROM t OFFSET " + o + "2" + c + " ROWS), " + o + "1" + c},
		{"a name that starts with an underscore", "SELECT id AS _order by @v", "SELECT id AS _order by 1"},
		{"no variable", "SELECT id FROM W ORDER BY id", "SELECT id FROM W ORDER BY id"},
	} {
		if got := Substitute(k.in, vars); got != k.want {
			t.Errorf("%s\n  got  %q\n  want %q", k.name, got, k.want)
		}
	}
}

func TestABatchWithNoVariableIsLeftAsItIs(t *testing.T) {
	const in = "SELECT id FROM W ORDER BY @v"
	if got := Substitute(in, nil); got != in {
		t.Errorf("got %q", got)
	}
}
