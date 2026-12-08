// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"
	"unicode"
)

// UPDATE of a # table or a table variable that sets a variable from the rows it visits (SET @v = column, SET @v = column = expr) takes the value of the last row, as SQL Server does; the answers and the number, class and state of each error were read on SQL Server 2022.

var wN6Cases = []struct{ sql, want string }{
	{"DECLARE @v int; CREATE TABLE #t (a int); INSERT #t VALUES (5); UPDATE #t SET @v = a; SELECT @v", "5"},
	{"DECLARE @v int; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a; SELECT @v", "3"},
	{"DECLARE @v int = 9; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a WHERE a > 5; SELECT @v", "9"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a = a + 10; SELECT @v, a FROM #t ORDER BY a", "13|11 ; 13|12 ; 13|13"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET a = @v = a + 10; SELECT @v, a FROM #t ORDER BY a", "102 Incorrect syntax near '='."},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,5),(2,6); UPDATE #t SET @v = a, b = a * 2; SELECT @v, a, b FROM #t ORDER BY a", "2|1|2 ; 2|2|4"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,5),(2,6); UPDATE #t SET b = a * 2, @v = b; SELECT @v, a, b FROM #t ORDER BY a", "6|1|2 ; 6|2|4"},
	{"DECLARE @v int = 0, @w varchar(10); CREATE TABLE #t (a int, s varchar(5)); INSERT #t VALUES (1,'x'),(2,'y'); UPDATE #t SET @v = a, @w = s; SELECT @v, @w", "2|y"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET @v = a OUTPUT inserted.a; SELECT @v", "1 ; 2 ; 2"},
	{"DECLARE @v int = 0; DECLARE @t TABLE (a int); INSERT @t VALUES (4),(7); UPDATE @t SET @v = a; SELECT @v", "7"},
	{"DECLARE @v varchar(3) = ''; CREATE TABLE #t (a int); INSERT #t VALUES (123456); UPDATE #t SET @v = a; SELECT @v", "*"},
	{"DECLARE @v int; CREATE TABLE #t (a varchar(5)); INSERT #t VALUES ('abc'); UPDATE #t SET @v = a; SELECT @v", "245 Conversion failed when converting the varchar value 'abc' to data type int."},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET @v = 3; SELECT @v", "3"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); UPDATE #t SET @v = a; SELECT @v", "0"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (5); UPDATE #t SET @v = a; SET @v = @v + 1; SELECT @v", "6"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a; SELECT @@ROWCOUNT", "3"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,1),(2,2); UPDATE t SET @v = t.b FROM #t t JOIN #t u ON u.a = t.a; SELECT @v", "2"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,1),(2,2); UPDATE t SET @v = b FROM #t t JOIN #t u ON u.a = t.a; SELECT @v", "209 Ambiguous column name 'b'."},
	{"DECLARE @v int = 0, @w varchar(5) = 'z'; CREATE TABLE #t (a int, s varchar(5)); INSERT #t VALUES (1,'x'),(2,'y'); UPDATE #t SET @v = a, @w = s WHERE a = 1; SELECT @v, @w", "1|x"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (4),(5),(6); UPDATE TOP (1) #t SET @v = a; SELECT @v", "4"},
	{"DECLARE @v int = 7; CREATE TABLE #t (a int); INSERT #t VALUES (NULL); UPDATE #t SET @v = a; SELECT ISNULL(CAST(@v AS varchar(5)), 'null')", "null"},
	{"DECLARE @d decimal(5,2) = 0; CREATE TABLE #t (a decimal(9,4)); INSERT #t VALUES (1.2345); UPDATE #t SET @d = a; SELECT @d", "1.23"},
	{"DECLARE @v int = 0, @lim int = 1; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a WHERE a > @lim; SELECT @v", "3"},
	{"DECLARE @v int = 0, @lim int = 40; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,1),(2,2); UPDATE #t SET b = @lim, @v = a; SELECT @v, b FROM #t ORDER BY a", "2|40 ; 2|40"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); IF 1 = 1 UPDATE #t SET @v = a; SELECT @v", "2"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a WHERE a = 2; UPDATE #t SET a = @v + 100; SELECT a FROM #t ORDER BY a", "102 ; 102 ; 102"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int NOT NULL, b int NOT NULL); INSERT #t VALUES (1,1); UPDATE #t SET @v = a, b = NULL", "515 Cannot insert the value NULL into column 'b', table 'tempdb.dbo.#t<id>'; column does not allow nulls. UPDATE fails."},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET @v = 1 / 0", "8134 Divide by zero error encountered."},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET @v = zz", "207 Invalid column name 'zz'."},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET @v = (SELECT MAX(a) FROM #t)", "(no rows)"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,5),(2,6); UPDATE #t SET @v = b = a + 100; SELECT @v, a, b FROM #t ORDER BY a", "102|1|101 ; 102|2|102"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,5),(2,6); UPDATE #t SET @v = CASE WHEN a = 1 THEN 10 ELSE 20 END; SELECT @v", "20"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int identity, b int); INSERT #t (b) VALUES (5),(6); UPDATE #t SET @v = a; SELECT @v", "2"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, s varchar(5)); INSERT #t VALUES (1,'x'),(2,'y'); UPDATE #t SET s = 'q', @v = a; SELECT @v, s FROM #t ORDER BY a", "2|q ; 2|q"},
	{"DECLARE @v sysname = N''; CREATE TABLE #t (a nvarchar(20)); INSERT #t VALUES (N'abc'); UPDATE #t SET @v = a; SELECT @v", "abc"},
	{"DECLARE @v int = 0, @w int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,5),(2,6); UPDATE #t SET @v = a + b, b = 0, @w = b; SELECT @v, @w, b FROM #t ORDER BY a", "8|6|0 ; 8|6|0"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, s varchar(5)); INSERT #t VALUES (1,'x'),(2,'y'); UPDATE #t SET @v = a, s = 'toolongvalue'", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 's'. Truncated value: 'toolo'."},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET @v = [a] = a + 1; SELECT @v, a FROM #t ORDER BY a", "3|2 ; 3|3"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE t SET @v = t.a = t.a + 1 FROM #t t; SELECT @v, a FROM #t ORDER BY a", "3|2 ; 3|3"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); CREATE TABLE #u (k int, m int); INSERT #t VALUES (1),(2); INSERT #u VALUES (1,10),(2,20); UPDATE t SET @v = t.a OUTPUT inserted.a, u.m FROM #t t JOIN #u u ON u.k = t.a; SELECT @v", "1|10 ; 2|20 ; 2"},
}

var wN6Levels = []struct{ sql, want string }{
	{"DECLARE @v int; CREATE TABLE #t (a int); INSERT #t VALUES (5); UPDATE #t SET @v = a; SELECT @v", "ok"},
	{"DECLARE @v int; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a; SELECT @v", "ok"},
	{"DECLARE @v int = 9; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a WHERE a > 5; SELECT @v", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a = a + 10; SELECT @v, a FROM #t ORDER BY a", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET a = @v = a + 10; SELECT @v, a FROM #t ORDER BY a", "102/15/1"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,5),(2,6); UPDATE #t SET @v = a, b = a * 2; SELECT @v, a, b FROM #t ORDER BY a", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,5),(2,6); UPDATE #t SET b = a * 2, @v = b; SELECT @v, a, b FROM #t ORDER BY a", "ok"},
	{"DECLARE @v int = 0, @w varchar(10); CREATE TABLE #t (a int, s varchar(5)); INSERT #t VALUES (1,'x'),(2,'y'); UPDATE #t SET @v = a, @w = s; SELECT @v, @w", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET @v = a OUTPUT inserted.a; SELECT @v", "ok"},
	{"DECLARE @v int = 0; DECLARE @t TABLE (a int); INSERT @t VALUES (4),(7); UPDATE @t SET @v = a; SELECT @v", "ok"},
	{"DECLARE @v varchar(3) = ''; CREATE TABLE #t (a int); INSERT #t VALUES (123456); UPDATE #t SET @v = a; SELECT @v", "ok"},
	{"DECLARE @v int; CREATE TABLE #t (a varchar(5)); INSERT #t VALUES ('abc'); UPDATE #t SET @v = a; SELECT @v", "245/16/1"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET @v = 3; SELECT @v", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); UPDATE #t SET @v = a; SELECT @v", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (5); UPDATE #t SET @v = a; SET @v = @v + 1; SELECT @v", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a; SELECT @@ROWCOUNT", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,1),(2,2); UPDATE t SET @v = t.b FROM #t t JOIN #t u ON u.a = t.a; SELECT @v", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,1),(2,2); UPDATE t SET @v = b FROM #t t JOIN #t u ON u.a = t.a; SELECT @v", "209/16/1"},
	{"DECLARE @v int = 0, @w varchar(5) = 'z'; CREATE TABLE #t (a int, s varchar(5)); INSERT #t VALUES (1,'x'),(2,'y'); UPDATE #t SET @v = a, @w = s WHERE a = 1; SELECT @v, @w", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (4),(5),(6); UPDATE TOP (1) #t SET @v = a; SELECT @v", "ok"},
	{"DECLARE @v int = 7; CREATE TABLE #t (a int); INSERT #t VALUES (NULL); UPDATE #t SET @v = a; SELECT ISNULL(CAST(@v AS varchar(5)), 'null')", "ok"},
	{"DECLARE @d decimal(5,2) = 0; CREATE TABLE #t (a decimal(9,4)); INSERT #t VALUES (1.2345); UPDATE #t SET @d = a; SELECT @d", "ok"},
	{"DECLARE @v int = 0, @lim int = 1; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a WHERE a > @lim; SELECT @v", "ok"},
	{"DECLARE @v int = 0, @lim int = 40; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,1),(2,2); UPDATE #t SET b = @lim, @v = a; SELECT @v, b FROM #t ORDER BY a", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); IF 1 = 1 UPDATE #t SET @v = a; SELECT @v", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET @v = a WHERE a = 2; UPDATE #t SET a = @v + 100; SELECT a FROM #t ORDER BY a", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int NOT NULL, b int NOT NULL); INSERT #t VALUES (1,1); UPDATE #t SET @v = a, b = NULL", "515/16/2"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET @v = 1 / 0", "8134/16/1"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET @v = zz", "207/16/1"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET @v = (SELECT MAX(a) FROM #t)", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,5),(2,6); UPDATE #t SET @v = b = a + 100; SELECT @v, a, b FROM #t ORDER BY a", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,5),(2,6); UPDATE #t SET @v = CASE WHEN a = 1 THEN 10 ELSE 20 END; SELECT @v", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int identity, b int); INSERT #t (b) VALUES (5),(6); UPDATE #t SET @v = a; SELECT @v", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, s varchar(5)); INSERT #t VALUES (1,'x'),(2,'y'); UPDATE #t SET s = 'q', @v = a; SELECT @v, s FROM #t ORDER BY a", "ok"},
	{"DECLARE @v sysname = N''; CREATE TABLE #t (a nvarchar(20)); INSERT #t VALUES (N'abc'); UPDATE #t SET @v = a; SELECT @v", "ok"},
	{"DECLARE @v int = 0, @w int = 0; CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,5),(2,6); UPDATE #t SET @v = a + b, b = 0, @w = b; SELECT @v, @w, b FROM #t ORDER BY a", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int, s varchar(5)); INSERT #t VALUES (1,'x'),(2,'y'); UPDATE #t SET @v = a, s = 'toolongvalue'", "2628/16/1"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET @v = [a] = a + 1; SELECT @v, a FROM #t ORDER BY a", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE t SET @v = t.a = t.a + 1 FROM #t t; SELECT @v, a FROM #t ORDER BY a", "ok"},
	{"DECLARE @v int = 0; CREATE TABLE #t (a int); CREATE TABLE #u (k int, m int); INSERT #t VALUES (1),(2); INSERT #u VALUES (1,10),(2,20); UPDATE t SET @v = t.a OUTPUT inserted.a, u.m FROM #t t JOIN #u u ON u.k = t.a; SELECT @v", "ok"},
}

func TestUpdateThatSetsAVariableAnswersAsSQLServerAnswersIt(t *testing.T) {
	checkW(t, wN6Cases)
}

func TestUpdateThatSetsAVariableIsRefusedWithTheNumberClassAndStateOfSQLServer(t *testing.T) {
	checkLevels(t, wN6Levels)
}

// A statement that reads a variable it sets, or sets one that is not declared, is not entered: it ends with an error at once and is not sent back to the runner over and over.
func TestUpdateThatReadsAVariableItSetsEndsWithAnError(t *testing.T) {
	for _, sql := range []string{
		"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET @v = @v + a",
		"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET @v += a",
		"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET @v = a WHERE a > @v",
		"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET @nope = a",
		"DECLARE @v int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET @v =",
	} {
		if got := wAnswer(t, sql); got == "" || !unicode.IsDigit(rune(got[0])) {
			t.Errorf("%s\n got %s\nwant an error", sql, got)
		}
	}
}
