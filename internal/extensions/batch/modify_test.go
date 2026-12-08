// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"reflect"
	"testing"
)

// ParseModify cuts an UPDATE or a DELETE at its clauses.
func TestParseModifyCutsAnUpdateAndADeleteAtItsClauses(t *testing.T) {
	for _, c := range []struct {
		sql  string
		want Modify
		ok   bool
	}{
		{"UPDATE #t SET a = 1", Modify{Update: true, Target: "#t", Sets: []string{"a = 1"}}, true},
		{"update #t set a = 1, b = 'x, y' where c = 2", Modify{Update: true, Target: "#t", Sets: []string{"a = 1", "b = 'x, y'"}, Where: "c = 2"}, true},
		{"UPDATE #t SET a = (SELECT MAX(n) FROM D WHERE k = 1), b = f(1, 2) WHERE a IN (SELECT Id FROM R)", Modify{Update: true, Target: "#t", Sets: []string{"a = (SELECT MAX(n) FROM D WHERE k = 1)", "b = f(1, 2)"}, Where: "a IN (SELECT Id FROM R)"}, true},
		{"UPDATE TOP (2) #t SET a = 0", Modify{Update: true, Top: "2", Target: "#t", Sets: []string{"a = 0"}}, true},
		{"UPDATE TOP (@n + 1) #t SET a = 0", Modify{Update: true, Top: "@n + 1", Target: "#t", Sets: []string{"a = 0"}}, true},
		{"UPDATE TOP (10) PERCENT #t SET a = 0", Modify{Update: true, Top: "10", Percent: true, Target: "#t", Sets: []string{"a = 0"}}, true},
		{"UPDATE TOP 3 #t SET a = 0", Modify{Update: true, Top: "3", Target: "#t", Sets: []string{"a = 0"}}, true},
		{"UPDATE #t WITH (TABLOCK) SET a = 0 WHERE a = 1", Modify{Update: true, Target: "#t", Sets: []string{"a = 0"}, Where: "a = 1", Hinted: true, Hints: "TABLOCK"}, true},
		{"UPDATE [#t] SET [a] = 4 WHERE [a] = 3", Modify{Update: true, Target: "[#t]", Sets: []string{"[a] = 4"}, Where: "[a] = 3"}, true},
		{"UPDATE t SET b = d.n FROM #t t JOIN D d ON d.Id = t.a", Modify{Update: true, Target: "t", Sets: []string{"b = d.n"}, From: "#t t JOIN D d ON d.Id = t.a"}, true},
		{"UPDATE t SET b = d.n FROM #t t JOIN D d ON d.Id = t.a WHERE d.n > 5 OPTION (RECOMPILE)", Modify{Update: true, Target: "t", Sets: []string{"b = d.n"}, From: "#t t JOIN D d ON d.Id = t.a", Where: "d.n > 5"}, true},
		{"UPDATE #t SET a = 1 OPTION (MAXDOP 1)", Modify{Update: true, Target: "#t", Sets: []string{"a = 1"}}, true},
		{"UPDATE #t SET a = /* where */ 1 -- from\nWHERE a = 2", Modify{Update: true, Target: "#t", Sets: []string{"a =   1"}, Where: "a = 2"}, true},
		{"UPDATE #t SET a = 1;", Modify{Update: true, Target: "#t", Sets: []string{"a = 1"}}, true},
		{"DELETE FROM #t", Modify{Target: "#t"}, true},
		{"DELETE #t", Modify{Target: "#t"}, true},
		{"delete from #t where a > 1", Modify{Target: "#t", Where: "a > 1"}, true},
		{"DELETE TOP (2) FROM #t WHERE a > 1", Modify{Top: "2", Target: "#t", Where: "a > 1"}, true},
		{"DELETE FROM #t WITH (TABLOCK) WHERE a = 3", Modify{Target: "#t", Where: "a = 3", Hinted: true, Hints: "TABLOCK"}, true},
		{"DELETE FROM #t WITH(ROWLOCK, UPDLOCK)", Modify{Target: "#t", Hinted: true, Hints: "ROWLOCK, UPDLOCK"}, true},
		{"DELETE FROM #t WITH (TABLOCK", Modify{Target: "#t", Unclosed: true, Hints: "TABLOCK"}, true},
		{"DELETE t FROM #t t JOIN D d ON d.Id = t.a WHERE d.Id > 1", Modify{Target: "t", From: "#t t JOIN D d ON d.Id = t.a", Where: "d.Id > 1"}, true},
		{"DELETE FROM #t FROM #t t WHERE t.a = 1", Modify{Target: "#t", From: "#t t", Where: "t.a = 1"}, true},
		{"DELETE FROM #t WHERE a IN (SELECT Id FROM R)", Modify{Target: "#t", Where: "a IN (SELECT Id FROM R)"}, true},
		{"UPDATE #t SET a = 1 OUTPUT inserted.a", Modify{Update: true, Target: "#t", Sets: []string{"a = 1"}, Output: "inserted.a"}, true},
		{"DELETE FROM #t OUTPUT deleted.a", Modify{Target: "#t", Output: "deleted.a"}, true},
		{"UPDATE #t SET a = a + 1, b = 'output' OUTPUT deleted.a, inserted.a AS n INTO #l (o, n) WHERE a > 1", Modify{Update: true, Target: "#t", Sets: []string{"a = a + 1", "b = 'output'"}, Output: "deleted.a, inserted.a AS n", Into: "#l (o, n)", Where: "a > 1"}, true},
		{"UPDATE t SET a = d.n OUTPUT inserted.a, d.s FROM #t t JOIN D d ON d.Id = t.a WHERE d.n > 1", Modify{Update: true, Target: "t", Sets: []string{"a = d.n"}, Output: "inserted.a, d.s", From: "#t t JOIN D d ON d.Id = t.a", Where: "d.n > 1"}, true},
		{"DELETE TOP (1) FROM #t OUTPUT deleted.* INTO @l WHERE a = 1 OPTION (MAXDOP 1)", Modify{Top: "1", Target: "#t", Output: "deleted.*", Into: "@l", Where: "a = 1"}, true},
		{"DELETE #t OUTPUT deleted.a INTO #l FROM #t JOIN D ON D.Id = #t.a", Modify{Target: "#t", Output: "deleted.a", Into: "#l", From: "#t JOIN D ON D.Id = #t.a"}, true},
		{"UPDATE #t SET a = 1 OUTPUT", Modify{}, false},
		{"UPDATE #t SET a = 1 OUTPUT inserted.a INTO", Modify{}, false},
		{"DELETE #t OUTPUT deleted.a INTO WHERE a = 1", Modify{}, false},
		{"UPDATE #t SET a = 1 INTO #x OUTPUT inserted.a", Modify{Update: true, Target: "#t", Sets: []string{"a = 1 INTO #x"}, Output: "inserted.a"}, true},
		{"UPDATE #t SET a = 1 WHERE a = 2 OUTPUT inserted.a", Modify{}, false},
		{"DELETE #t FROM #t OUTPUT deleted.a", Modify{}, false},
		{"UPDATE #t a = 1", Modify{}, false},
		{"UPDATE #t SET a = 1,", Modify{}, false},
		{"UPDATE", Modify{}, false},
		{"UPDATE TOP", Modify{}, false},
		{"DELETE FROM", Modify{}, false},
		{"DELETE TOP (1)", Modify{}, false},
		{"UPDATE FROM #t SET a = 1", Modify{}, false},
		{"UPDATE #t SET a = 1 FROM #u OPTION (RECOMPILE)", Modify{Update: true, Target: "#t", Sets: []string{"a = 1"}, From: "#u"}, true},
		{"DELETE FROM #t WHERE a = 1 OPTION (RECOMPILE)", Modify{Target: "#t", Where: "a = 1"}, true},
		{"UPDATE #t SET [option] = 1", Modify{Update: true, Target: "#t", Sets: []string{"[option] = 1"}}, true},
		{"SELECT 1", Modify{}, false},
		{"INSERT #t VALUES (1)", Modify{}, false},
		{"", Modify{}, false},
	} {
		got, ok := ParseModify(c.sql)
		if ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q:\n got %+v %v\nwant %+v %v", c.sql, got, ok, c.want, c.ok)
		}
	}
}

// FromTable finds the table that a name of a FROM list is: the table itself, or the one it is the alias of.
func TestFromTableFindsTheTableAnAliasStandsFor(t *testing.T) {
	for _, c := range []struct {
		from, name, want string
		ok               bool
	}{
		{"#t t JOIN D d ON d.Id = t.a", "t", "#t", true},
		{"#t t JOIN D d ON d.Id = t.a", "d", "D", true},
		{"#t AS t JOIN D AS d ON d.Id = t.a", "t", "#t", true},
		{"#t JOIN D d ON d.Id = #t.a", "#t", "#t", true},
		{"D d JOIN #t ON d.Id = #t.a", "#t", "#t", true},
		{"D d, #t t", "t", "#t", true},
		{"D d CROSS JOIN #t", "#t", "#t", true},
		{"D d LEFT JOIN [#t] x ON 1 = 1", "x", "[#t]", true},
		{"D d CROSS APPLY #t", "#t", "#t", true},
		{"#t t JOIN D d ON d.Id = t.a", "x", "", false},
		{"", "t", "", false},
	} {
		got, ok := FromTable(c.from, c.name)
		if got != c.want || ok != c.ok {
			t.Errorf("%q in %q: %q %v, want %q %v", c.name, c.from, got, ok, c.want, c.ok)
		}
	}
}

// SplitAssignment reads `column = value`, `column += value` and a value with an `=` of its own.
func TestSplitAssignmentCutsAColumnItsOperatorAndItsValue(t *testing.T) {
	for _, c := range []struct {
		set, col, op, value string
		ok                  bool
	}{
		{"a = 1", "a", "", "1", true},
		{"a=1", "a", "", "1", true},
		{"[a b] = 'x = y'", "[a b]", "", "'x = y'", true},
		{"t.a = (SELECT 1 WHERE 1 = 1)", "t.a", "", "(SELECT 1 WHERE 1 = 1)", true},
		{"a += 5", "a", "+", "5", true},
		{"a -= 5", "a", "-", "5", true},
		{"a *= 5", "a", "*", "5", true},
		{"a /= 5", "a", "/", "5", true},
		{"a %= 5", "a", "%", "5", true},
		{"a |= 5", "a", "|", "5", true},
		{"a &= 5", "a", "&", "5", true},
		{"a ^= 5", "a", "^", "5", true},
		{"@v = a", "@v", "", "a", true},
		{"a = b = c", "a", "", "b = c", true},
		{"= 1", "", "", "", false},
		{"a =", "", "", "", false},
		{"a", "", "", "", false},
		{"", "", "", "", false},
	} {
		col, op, value, ok := SplitAssignment(c.set)
		if col != c.col || op != c.op || value != c.value || ok != c.ok {
			t.Errorf("%q: %q %q %q %v, want %q %q %q %v", c.set, col, op, value, ok, c.col, c.op, c.value, c.ok)
		}
	}
}

// FromAlias is the alias a FROM list gives a table, or the table's own name.
func TestFromAliasIsTheNameTheListGivesTheTable(t *testing.T) {
	for _, c := range []struct{ from, table, want string }{
		{"#t t JOIN D d ON d.Id = t.a", "#t", "t"},
		{"#t AS t JOIN D d ON d.Id = t.a", "#t", "t"},
		{"#t JOIN D d ON d.Id = #t.a", "#t", "#t"},
		{"D d JOIN #t ON d.Id = #t.a", "#t", "#t"},
		{"D d, #t x", "#t", "x"},
		{"D d, #t, R r", "#t", "#t"},
		{"D d LEFT JOIN #t x ON 1 = 1", "#t", "x"},
		{"#t WITH (NOLOCK)", "#t", "#t"},
		{"(SELECT a FROM #t) q JOIN #t t ON q.a = t.a", "#t", "t"},
		{"#t INNER JOIN D d ON 1 = 1", "#t", "#t"},
		{"#t RIGHT JOIN D d ON 1 = 1", "#t", "#t"},
		{"#t FULL JOIN D d ON 1 = 1", "#t", "#t"},
		{"#t CROSS JOIN D d", "#t", "#t"},
		{"#t OUTER APPLY (SELECT 1 x) d", "#t", "#t"},
		{"#t TABLESAMPLE (10 PERCENT)", "#t", "#t"},
		{"#t", "#t", "#t"},
		{"D d", "#t", "#t"},
		{"", "#t", "#t"},
	} {
		if got := FromAlias(c.from, c.table); got != c.want {
			t.Errorf("%q in %q: %q, want %q", c.table, c.from, got, c.want)
		}
	}
}

// FromSources names each source of a FROM list as a column of it is qualified.
func TestFromSourcesNamesEachSourceOfAFromList(t *testing.T) {
	for _, c := range []struct {
		from string
		want []string
	}{
		{"#t t JOIN D d ON d.Id = t.a", []string{"t", "d"}},
		{"#t JOIN dbo.D ON D.Id = #t.a", []string{"#t", "D"}},
		{"#t AS t, D AS [d x]", []string{"t", "d x"}},
		{"#t t LEFT OUTER JOIN D d ON d.Id = t.a INNER JOIN R ON R.Id = d.Id", []string{"t", "d", "R"}},
		{"[#t] WITH (NOLOCK) CROSS JOIN D", []string{"#t", "D"}},
		{"#t", []string{"#t"}},
		{"#t, D", []string{"#t", "D"}},
		{"#t t JOIN (SELECT Id FROM D) d ON d.Id = t.a", []string{"t", "d"}},
		{"#t t JOIN (SELECT Id FROM D) AS d ON d.Id = t.a", []string{"t", "d"}},
		{"(SELECT Id FROM D) d JOIN #t ON d.Id = #t.a", []string{"d", "#t"}},
		{"#t t, (SELECT 1 a) d, R", []string{"t", "d", "R"}},
		{"#t t CROSS APPLY (SELECT 1 a) c", []string{"t", "c"}},
		{"#t t JOIN (SELECT 1 a) ON 1 = 1", []string{"t"}},
		{"#t t JOIN dbo.fn(1) ON fn.a = t.a", []string{"t", "fn"}},
		{"#t t WITH (NOLOCK, INDEX(1)) JOIN D ON D.Id IN (1, 2)", []string{"t", "D"}},
		{"", nil},
	} {
		if got := FromSources(c.from); !reflect.DeepEqual(got, c.want) {
			t.Errorf("FromSources(%q) = %q, want %q", c.from, got, c.want)
		}
	}
}
