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

func TestCastSelectItemsReadsAnItemWithANameAndTheFirstItemAfterTop(t *testing.T) {
	types := map[string]string{"d": "date", "t": "datetime2(3)"}
	for _, k := range []struct{ name, sql, want string }{
		{"a name without AS", "SELECT @d asof", "SELECT CAST(@d AS date) asof"},
		{"a name without AS, in lower case, before FROM", "select @d x from t", "select CAST(@d AS date) x from t"},
		{"a name without AS after a column", "SELECT a, @d x FROM t", "SELECT a, CAST(@d AS date) x FROM t"},
		{"a name without AS before a comma", "SELECT @d x, a FROM t", "SELECT CAST(@d AS date) x, a FROM t"},
		{"a name without AS before a semicolon", "SELECT @d x;", "SELECT CAST(@d AS date) x;"},
		{"a name without AS before INTO", "SELECT @d x INTO #m", "SELECT CAST(@d AS date) x INTO #m"},
		{"a name without AS in a subquery", "SELECT q.x FROM (SELECT @d x) q", "SELECT q.x FROM (SELECT CAST(@d AS date) x) q"},
		{"two items with a name", "SELECT @d x, @t y", "SELECT CAST(@d AS date) x, CAST(@t AS datetime2(3)) y"},
		{"a name of one letter at the end", "SELECT @d x", "SELECT CAST(@d AS date) x"},
		{"a name that starts with an underscore", "SELECT @d _x", "SELECT CAST(@d AS date) _x"},
		{"a name with AS that is a lead word", "SELECT @d AS throw", "SELECT CAST(@d AS date) AS throw"},
		{"AS with no name", "SELECT @d AS", "SELECT @d AS"},
		{"a name in brackets without AS", "SELECT @d [as of]", "SELECT CAST(@d AS date) [as of]"},
		{"a name in quotes", "SELECT @d 'asof'", "SELECT CAST(@d AS date) 'asof'"},
		{"a name in quotes that holds a quote", "SELECT a, @d 'as''of' FROM t", "SELECT a, CAST(@d AS date) 'as''of' FROM t"},
		{"a name in double quotes", `SELECT @d "as of"`, `SELECT CAST(@d AS date) "as of"`},
		{"a name after a comment", "SELECT @d /* c */ x", "SELECT CAST(@d AS date) /* c */ x"},
		{"a name on the next line", "SELECT @d\n  x\nFROM t", "SELECT CAST(@d AS date)\n  x\nFROM t"},
		{"a name with an equals sign", "SELECT asof = @d", "SELECT asof = CAST(@d AS date)"},
		{"a name that starts with an underscore and an equals sign", "SELECT _x = @d", "SELECT _x = CAST(@d AS date)"},
		{"a name with an equals sign and no space", "SELECT asof=@d", "SELECT asof=CAST(@d AS date)"},
		{"a name with an equals sign after a column", "SELECT a, asof = @d FROM t", "SELECT a, asof = CAST(@d AS date) FROM t"},
		{"a name in brackets with an equals sign", "SELECT [as of] = @d", "SELECT [as of] = CAST(@d AS date)"},
		{"two names with an equals sign", "SELECT x = @d, y = @t", "SELECT x = CAST(@d AS date), y = CAST(@t AS datetime2(3))"},
		{"a name with AS, as before", "SELECT @d AS [x y], a FROM t", "SELECT CAST(@d AS date) AS [x y], a FROM t"},
		{"the first item after TOP", "SELECT TOP 1 @d FROM t", "SELECT TOP 1 CAST(@d AS date) FROM t"},
		{"the first item after TOP in lower case", "select top 10 @d x from t", "select top 10 CAST(@d AS date) x from t"},
		{"the first item after TOP in parentheses", "SELECT TOP (1) @d FROM t", "SELECT TOP (1) CAST(@d AS date) FROM t"},
		{"the first item after TOP of an expression", "SELECT TOP (ABS(1)) @d FROM t", "SELECT TOP (ABS(1)) CAST(@d AS date) FROM t"},
		{"the first item after TOP and DISTINCT", "SELECT DISTINCT TOP 3 @d FROM t", "SELECT DISTINCT TOP 3 CAST(@d AS date) FROM t"},
		{"the first item after TOP in a subquery", "SELECT x FROM (SELECT TOP 1 @d AS x) q", "SELECT x FROM (SELECT TOP 1 CAST(@d AS date) AS x) q"},
		{"the second item after TOP", "SELECT TOP 1 a, @d FROM t", "SELECT TOP 1 a, CAST(@d AS date) FROM t"},
		{"a name with an equals sign after TOP", "SELECT TOP 1 asof = @d", "SELECT TOP 1 asof = CAST(@d AS date)"},
		{"a word that is no number before a variable", "SELECT TOP a @d", "SELECT TOP a @d"},
		{"a number with an equals sign", "SELECT 1 = @d", "SELECT 1 = @d"},
		{"a comparison", "SELECT a >= @d", "SELECT a >= @d"},
		{"a variable in the count of TOP", "SELECT TOP (@d) a FROM t", "SELECT TOP (@d) a FROM t"},
		{"a sum after TOP", "SELECT TOP 1 @d + 1", "SELECT TOP 1 @d + 1"},
		{"a sum after TOP in parentheses", "SELECT TOP (1) @d + 1", "SELECT TOP (1) @d + 1"},
		{"a sum after a name", "SELECT @d x + 1", "SELECT @d x + 1"},
		{"a sum with a name on both sides", "SELECT asof = @d + 1", "SELECT asof = @d + 1"},
		{"two names", "SELECT @d x y", "SELECT @d x y"},
		{"a name and a string", "SELECT @d 'x' + 'y'", "SELECT @d 'x' + 'y'"},
		{"a name given to a variable", "SELECT @t = @d", "SELECT @t = @d"},
		{"a name given to a variable, no space", "SELECT @t=@d", "SELECT @t=@d"},
		{"a test inside a CASE", "SELECT CASE WHEN a = @d THEN 1 ELSE 0 END", "SELECT CASE WHEN a = @d THEN 1 ELSE 0 END"},
		{"a test in a CASE that has no more", "SELECT CASE WHEN a = @d", "SELECT CASE WHEN a = @d"},
		{"a test in a CASE after an item", "SELECT a, CASE WHEN b = @d THEN 1 END", "SELECT a, CASE WHEN b = @d THEN 1 END"},
		{"a test after FROM", "SELECT a FROM t WHERE b = @d", "SELECT a FROM t WHERE b = @d"},
		{"a count of TOP before a name", "SELECT TOP 1 x FROM t WHERE y = @d", "SELECT TOP 1 x FROM t WHERE y = @d"},
		{"a number before a variable", "SELECT 1 @d", "SELECT 1 @d"},
		{"a parenthesis before a variable", "SELECT (1) @d", "SELECT (1) @d"},
		{"a subquery with TOP before a variable", "SELECT (SELECT TOP 1 1) @d", "SELECT (SELECT TOP 1 1) @d"},
	} {
		if got := CastSelectItems(k.sql, types); got != k.want {
			t.Errorf("%s: %s\n  got  %q\n  want %q", k.name, k.sql, got, k.want)
		}
	}
}
