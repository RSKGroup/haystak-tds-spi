// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"regexp"
	"strings"
	"testing"
)

// A text or bytes longer than the column of a `#` table or a table variable is Msg 2628 and stores nothing, unless the session has ANSI_WARNINGS OFF (1524). Each answer is SQL Server 2022's (the number at the end of the table's name, which is SQL Server's own, reads <id>).
var truncationCases = []struct{ sql, want string }{
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES ('abcdef'); SELECT c FROM #t", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c nvarchar(2)); INSERT INTO #t VALUES (N'abcdef'); SELECT c FROM #t", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c char(3)); INSERT INTO #t VALUES ('abcdef'); SELECT c FROM #t", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'abc'."},
	{"CREATE TABLE #t (c nchar(3)); INSERT INTO #t VALUES (N'abcdef'); SELECT c FROM #t", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'abc'."},
	{"CREATE TABLE #t (c varbinary(2)); INSERT INTO #t VALUES (0x01020304); SELECT c FROM #t", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: ''."},
	{"CREATE TABLE #t (c binary(2)); INSERT INTO #t VALUES (0x01020304); SELECT c FROM #t", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: ''."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES ('a'); UPDATE #t SET c = 'abcdef'", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES ('ab'); SELECT c FROM #t", "ab"},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES ('ab   '); SELECT c, LEN(c) FROM #t", "ab|2"},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES ('abc   '); SELECT c FROM #t", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t SELECT s FROM D; SELECT c FROM #t", "a ; b ; c ; d ; a"},
	{"CREATE TABLE #t (c varchar(1)); INSERT INTO #t SELECT s FROM D; SELECT COUNT(*) FROM #t", "5"},
	{"CREATE TABLE #t (c varchar(1)); BEGIN TRY INSERT INTO #t SELECT 'abc' UNION ALL SELECT 'z' END TRY BEGIN CATCH SELECT 'caught' END CATCH; SELECT COUNT(*) FROM #t", "caught ; 0"},
	{"CREATE TABLE #t (c varchar(1)); BEGIN TRY INSERT INTO #t SELECT 'z' UNION ALL SELECT 'abc' END TRY BEGIN CATCH SELECT 'caught' END CATCH; SELECT COUNT(*) FROM #t", "caught ; 0"},
	{"CREATE TABLE #t (c varchar(2), d int); BEGIN TRY INSERT INTO #t VALUES ('abcdef', 1), ('x', 2) END TRY BEGIN CATCH SELECT 'caught' END CATCH; SELECT COUNT(*) FROM #t", "caught ; 0"},
	{"CREATE TABLE #t (c varchar(2), d int); BEGIN TRY INSERT INTO #t VALUES ('x', 2), ('abcdef', 1) END TRY BEGIN CATCH SELECT 'caught' END CATCH; SELECT COUNT(*) FROM #t", "caught ; 0"},
	{"CREATE TABLE #t (c varchar(2), d varchar(1)); INSERT INTO #t VALUES ('abc', 'xyz')", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(3), d nvarchar(2)); INSERT INTO #t VALUES ('abc', N'xyz')", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'd'. Truncated value: 'xy'."},
	{"CREATE TABLE #t (c varchar(3), d nvarchar(2)); INSERT INTO #t VALUES ('abcd', N'xyz')", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'abc'."},
	{"DECLARE @t TABLE (c varchar(2)); INSERT INTO @t VALUES ('abcdef'); SELECT c FROM @t", "2628 String or binary data would be truncated in table 'tempdb.dbo.#<var>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(2)); SET ANSI_WARNINGS OFF; INSERT INTO #t VALUES ('abcdef'); SELECT c FROM #t", "ab"},
	{"CREATE TABLE #t (c varchar(2)); SET ANSI_WARNINGS OFF; INSERT INTO #t VALUES ('a'); UPDATE #t SET c = 'abcdef'; SELECT c FROM #t", "ab"},
	{"CREATE TABLE #t (c varchar(2)); SET ANSI_WARNINGS OFF; INSERT INTO #t SELECT 'abcdef'; SELECT c FROM #t", "ab"},
	{"CREATE TABLE #t (c varchar(2)); SET ANSI_WARNINGS OFF; SET ANSI_WARNINGS ON; INSERT INTO #t VALUES ('abcdef')", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES (NULL); SELECT c FROM #t", "NULL"},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES (123456); SELECT c FROM #t", "*"},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES (12); SELECT c FROM #t", "12"},
	{"CREATE TABLE #t (c varchar(10)); INSERT INTO #t VALUES ('\u00E9'); SELECT c, LEN(c) FROM #t", "\u00E9|1"},
	{"CREATE TABLE #t (c varchar(1)); INSERT INTO #t VALUES (N'\u00E9'); SELECT c FROM #t", "\u00E9"},
	{"CREATE TABLE #t (c varchar(1)); INSERT INTO #t VALUES (N'\u00E9a')", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: '\u00E9'."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES ('abcdefghijklmnopqrstuvwxyz0123456789abcdefghijklmnopqrstuvwxyz0123456789abcdefghijklmnopqrstuvwxyz0123456789')", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(max)); INSERT INTO #t VALUES ('abc'); SELECT c FROM #t", "abc"},
	{"SELECT Id, s INTO #u FROM D; INSERT INTO #u VALUES (6, 'toolong'); SELECT COUNT(*) FROM #u", "6"},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t (c) VALUES ('abcdef')", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(2), d int); INSERT INTO #t VALUES ('a', 1); UPDATE #t SET c = c + 'xyz', d = 5", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ax'."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES ('a'),('b'); BEGIN TRY UPDATE #t SET c = 'abc' WHERE c = 'b' END TRY BEGIN CATCH SELECT 'caught' END CATCH; SELECT c FROM #t ORDER BY c", "caught ; a ; b"},
	{"CREATE TABLE #t (c varchar(2), d int); INSERT INTO #t VALUES ('a', 1), ('b', 2); BEGIN TRY UPDATE #t SET c = 'zzz', d = 9 WHERE d = 1 END TRY BEGIN CATCH SELECT 0 END CATCH; SELECT c, d FROM #t ORDER BY d", "0 ; a|1 ; b|2"},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES ('a'),('b'); BEGIN TRY INSERT INTO #t VALUES ('abc') END TRY BEGIN CATCH SELECT ERROR_MESSAGE() END CATCH; SELECT COUNT(*) FROM #t", "String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'. ; 2"},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES ('a' + 'bcd')", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES (REPLICATE('x', 5))", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'xx'."},
	{"CREATE TABLE #t (c varchar(2)); DECLARE @v varchar(10) = 'abcdef'; INSERT INTO #t VALUES (@v)", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t SELECT 'abc' WHERE 1 = 0; SELECT COUNT(*) FROM #t", "0"},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t EXEC('SELECT ''abcdef''')", "8152 String or binary data would be truncated."},
	{"CREATE TABLE #t (c varbinary(3)); INSERT INTO #t VALUES (0x01020300); SELECT COUNT(*) FROM #t", "1"},
	{"CREATE TABLE #tx (c varchar(2)); INSERT INTO #tx VALUES ('abc')", "2628 String or binary data would be truncated in table 'tempdb.dbo.#tx<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #Tx (c varchar(2)); INSERT INTO #tx VALUES ('abc')", "2628 String or binary data would be truncated in table 'tempdb.dbo.#Tx<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE ##g (c varchar(2)); INSERT INTO ##g VALUES ('abc')", "2628 String or binary data would be truncated in table 'tempdb.dbo.##g', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t SELECT s FROM D WHERE Id = 1; INSERT INTO #t SELECT 'abcd' UNION ALL SELECT 'z'", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(3)); INSERT INTO #t SELECT s FROM D WHERE Id = 1; UPDATE #t SET c = c + 'xyz' WHERE c = 'a'", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'axy'."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES (0x41424344); SELECT c FROM #t", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: ''."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES (0x4142); SELECT c FROM #t", "AB"},
	{"CREATE TABLE #t (c nvarchar(1)); INSERT INTO #t VALUES (N'\U0001F600'); SELECT c FROM #t", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: '\uFFFD'."},
	{"CREATE TABLE #t (c nvarchar(2)); INSERT INTO #t VALUES (N'a\U0001F600'); SELECT c FROM #t", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'a\uFFFD'."},
	{"CREATE TABLE #t (c nvarchar(2)); INSERT INTO #t VALUES (N'\U0001F600'); SELECT COUNT(*) FROM #t", "1"},
	{"CREATE TABLE #t (a int, c varchar(2), d geography); INSERT INTO #t (a, c) VALUES (1, 'ab'); SELECT a, c FROM #t", "1|ab"},
	{"CREATE TABLE #t (a int, b AS (a + 1), c varchar(2)); INSERT INTO #t (a, c) VALUES (1, 'ab'); SELECT a, c FROM #t", "1|ab"},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t SELECT 'abcdef' ORDER BY 1", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(2)); INSERT INTO #t SELECT TOP 5 'abcdef' ORDER BY 1", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (c varchar(2)); SET ANSI_WARNINGS OFF; SET ARITHABORT ON; IF 1 = 1 INSERT INTO #t VALUES ('abcdef'); SELECT c FROM #t", "ab"},
	{"CREATE TABLE #t (c varchar(2)); SET ANSI_WARNINGS OFF; SET ARITHABORT ON; INSERT INTO #t VALUES ('abcdef'); SELECT c FROM #t", "ab"},
	{"CREATE TABLE #t (c varchar(2)); SET ARITHABORT OFF; INSERT INTO #t VALUES ('abcdef')", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"CREATE TABLE #t (a int, b AS (a + 1), c varchar(2)); INSERT INTO #t (a, c) VALUES (1, 'ab'); SELECT a, c FROM #t", "1|ab"},
	{"CREATE TABLE #t (c nvarchar(2)); INSERT INTO #t VALUES (0x410042004300)", "2628 String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: ''."},
	{"CREATE TABLE #t (c nvarchar(2)); INSERT INTO #t VALUES (0x41004200); SELECT c FROM #t", "AB"},
	{"CREATE TABLE #t (c varchar(2)); EXEC('CREATE PROCEDURE dbo.p407 AS INSERT INTO #t VALUES (''abcdef'')'); SET ANSI_WARNINGS OFF; SET ARITHABORT ON; EXEC dbo.p407; SELECT c FROM #t; DROP PROCEDURE dbo.p407", "ab"},
	{"CREATE TABLE #t (c varchar(2)); SET ANSI_WARNINGS OFF; SET ARITHABORT ON; EXEC('INSERT INTO #t VALUES (''abcdef'')'); SELECT c FROM #t", "ab"},
	{"CREATE TABLE #t (c varchar(2)); SET ANSI_WARNINGS OFF; EXEC('INSERT INTO #t VALUES (''abcdef'')'); SELECT c FROM #t", "ab"},
	{"CREATE TABLE #t (c varchar(2)); SET ANSI_WARNINGS OFF; SET ARITHABORT ON; EXEC sp_executesql N'INSERT INTO #t VALUES (''abcdef'')'; SELECT c FROM #t", "ab"},
	{"CREATE TABLE #t (c varchar(2)); BEGIN TRY EXEC('INSERT INTO #t VALUES (''abcdef'')') END TRY BEGIN CATCH SELECT ERROR_MESSAGE() END CATCH", "String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
	{"EXEC('CREATE PROCEDURE dbo.p407 AS SELECT 1/0'); SET ANSI_WARNINGS OFF; SET ARITHABORT ON; BEGIN TRY EXEC dbo.p407 END TRY BEGIN CATCH SELECT ERROR_MESSAGE() END CATCH; DROP PROCEDURE dbo.p407", "Divide by zero error encountered."},
	{"SET ANSI_WARNINGS OFF; SET ARITHABORT ON; BEGIN TRY EXEC('SELECT 1/0') END TRY BEGIN CATCH SELECT ERROR_MESSAGE() END CATCH", "Divide by zero error encountered."},
	{"CREATE TABLE #t (c varchar(2)); EXEC('CREATE PROCEDURE dbo.p407 AS INSERT INTO #t VALUES (''abcdef'')'); BEGIN TRY EXEC dbo.p407 END TRY BEGIN CATCH SELECT ERROR_MESSAGE() END CATCH; DROP PROCEDURE dbo.p407", "String or binary data would be truncated in table 'tempdb.dbo.#t<id>', column 'c'. Truncated value: 'ab'."},
}

var (
	tableNumber   = regexp.MustCompile(`_+[0-9A-F]{12}'`)
	tableVariable = regexp.MustCompile(`tempdb\.dbo\.#[0-9A-F]{8}'`)
)

func TestATextPastItsColumnIsMsg2628(t *testing.T) {
	for _, c := range truncationCases {
		got := modifyAnswer(t, storedFixture(t, outerBareSetup...), c.sql)
		got = tableNumber.ReplaceAllString(got, "<id>'")
		got = tableVariable.ReplaceAllString(got, "tempdb.dbo.#<var>'")
		if got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestTheTableOfMsg2628IsNamedAsSQLServerNamesIt(t *testing.T) {
	got := modifyAnswer(t, storedFixture(t, outerBareSetup...), "CREATE TABLE #t (c varchar(2)); INSERT INTO #t VALUES ('abc')")
	if strings.Count(got, "'") < 2 {
		t.Fatalf("answer %q names no table", got)
	}
	name := got[strings.Index(got, "'")+1:]
	name = name[:strings.Index(name, "'")]
	if !strings.HasPrefix(name, "tempdb.dbo.#t__") || len(name)-len("tempdb.dbo.") != 128 || !strings.HasSuffix(name, "000000000001") {
		t.Errorf("table named %q (%d characters after tempdb.dbo.), want the name padded to 116 with _ and 12 digits", name, len(name)-len("tempdb.dbo."))
	}
}
