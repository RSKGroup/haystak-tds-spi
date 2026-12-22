// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "testing"

func TestCastSelectItemsWritesOnlyAnItemByItself(t *testing.T) {
	types := map[string]string{"d": "date", "t": "datetime2(3)"}
	for _, k := range []struct{ name, sql, want string }{
		{"the one item", "SELECT @d", "SELECT CAST(@d AS date)"},
		{"the lead word in lower case", "select @d", "select CAST(@d AS date)"},
		{"a name in another case", "SELECT @D", "SELECT CAST(@D AS date)"},
		{"an item with a name", "SELECT @d AS x", "SELECT CAST(@d AS date) AS x"},
		{"an item with a name and a column after", "SELECT @d AS x, a FROM t", "SELECT CAST(@d AS date) AS x, a FROM t"},
		{"after a column", "SELECT a, @d FROM t", "SELECT a, CAST(@d AS date) FROM t"},
		{"two items", "SELECT @d, @t", "SELECT CAST(@d AS date), CAST(@t AS datetime2(3))"},
		{"the same variable twice", "SELECT @d, @d", "SELECT CAST(@d AS date), CAST(@d AS date)"},
		{"before FROM", "SELECT @d FROM t", "SELECT CAST(@d AS date) FROM t"},
		{"before INTO", "SELECT @d INTO #m", "SELECT CAST(@d AS date) INTO #m"},
		{"after DISTINCT", "SELECT DISTINCT @d", "SELECT DISTINCT CAST(@d AS date)"},
		{"after ALL", "SELECT ALL @d", "SELECT ALL CAST(@d AS date)"},
		{"before a semicolon", "SELECT @d;", "SELECT CAST(@d AS date);"},
		{"in two statements", "SELECT @d; SELECT @t", "SELECT CAST(@d AS date); SELECT CAST(@t AS datetime2(3))"},
		{"in both sides of a union", "SELECT @d UNION ALL SELECT @d", "SELECT CAST(@d AS date) UNION ALL SELECT CAST(@d AS date)"},
		{"in a subquery", "SELECT x FROM (SELECT @d AS x) q", "SELECT x FROM (SELECT CAST(@d AS date) AS x) q"},
		{"in a subquery as the item", "SELECT (SELECT @d)", "SELECT (SELECT CAST(@d AS date))"},
		{"in a WITH", "WITH w AS (SELECT @d AS x) SELECT x FROM w", "WITH w AS (SELECT CAST(@d AS date) AS x) SELECT x FROM w"},
		{"a variable that has no type", "SELECT @n", "SELECT @n"},
		{"a variable written after a clause of the list", "SELECT a FROM t WHERE b = @d", "SELECT a FROM t WHERE b = @d"},
		{"an item and a test", "SELECT @d FROM t WHERE b = @d", "SELECT CAST(@d AS date) FROM t WHERE b = @d"},
		{"a test after an item of a subquery", "SELECT x FROM t WHERE y IN (SELECT @d) AND z = @d", "SELECT x FROM t WHERE y IN (SELECT CAST(@d AS date)) AND z = @d"},
		{"a list of values after a subquery", "SELECT x FROM t WHERE y IN (SELECT @d) AND z IN (1, @d)", "SELECT x FROM t WHERE y IN (SELECT CAST(@d AS date)) AND z IN (1, @d)"},
		{"two statements with no semicolon", "SELECT @d SELECT @t", "SELECT CAST(@d AS date) SELECT CAST(@t AS datetime2(3))"},
		{"a list of a call after a select", "SELECT 1; EXEC p 1, @d", "SELECT 1; EXEC p 1, @d"},
		{"a test against a string", "SELECT @d = 'x'", "SELECT @d = 'x'"},
		{"a sum with a string and a comma", "SELECT @d + 'x', a", "SELECT @d + 'x', a"},
		{"a sum", "SELECT @d + 1", "SELECT @d + 1"},
		{"a sum with a column before", "SELECT a, @d + 1", "SELECT a, @d + 1"},
		{"an argument of a call", "SELECT ISNULL(@d, 0)", "SELECT ISNULL(@d, 0)"},
		{"a second argument of a call", "SELECT DATEDIFF(day, @d, @t)", "SELECT DATEDIFF(day, @d, @t)"},
		{"a call that wraps it", "SELECT CAST(@d AS varchar(10))", "SELECT CAST(@d AS varchar(10))"},
		{"a CASE", "SELECT CASE WHEN @d > @t THEN 1 ELSE 0 END", "SELECT CASE WHEN @d > @t THEN 1 ELSE 0 END"},
		{"a test", "SELECT @d = @t", "SELECT @d = @t"},
		{"a name without AS", "SELECT @d x", "SELECT @d x"},
		{"an IS NULL", "SELECT @d IS NULL", "SELECT @d IS NULL"},
		{"in parentheses", "SELECT (@d)", "SELECT (@d)"},
		{"after a string", "SELECT 'a, @d', @d", "SELECT 'a, @d', CAST(@d AS date)"},
		{"in a comment", "SELECT /* @d */ @d", "SELECT /* @d */ CAST(@d AS date)"},
		{"an ORDER BY", "SELECT a FROM t ORDER BY @d", "SELECT a FROM t ORDER BY @d"},
		{"a GROUP BY after an item", "SELECT @d FROM t GROUP BY a, @d", "SELECT CAST(@d AS date) FROM t GROUP BY a, @d"},
		{"a list of values", "SELECT a FROM t WHERE a IN (1, @d)", "SELECT a FROM t WHERE a IN (1, @d)"},
		{"no select", "EXEC p @d", "EXEC p @d"},
		{"nothing", "", ""},
	} {
		if got := CastSelectItems(k.sql, types); got != k.want {
			t.Errorf("%s: %s\n  got  %q\n  want %q", k.name, k.sql, got, k.want)
		}
	}
}

func TestCastSelectItemsStopsAtEachWordThatEndsAList(t *testing.T) {
	types := map[string]string{"d": "date"}
	for _, kw := range []string{"FROM", "INTO", "WHERE", "GROUP", "ORDER", "HAVING", "UNION", "EXCEPT", "INTERSECT", "FOR", "OPTION"} {
		if got, want := CastSelectItems("SELECT @d "+kw+" x", types), "SELECT CAST(@d AS date) "+kw+" x"; got != want {
			t.Errorf("an item before %s\n  got  %q\n  want %q", kw, got, want)
		}
		if got, want := CastSelectItems("SELECT 1 "+kw+" @d", types), "SELECT 1 "+kw+" @d"; got != want {
			t.Errorf("a variable after %s\n  got  %q\n  want %q", kw, got, want)
		}
	}
}
