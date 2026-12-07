// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// An INSERT ... SELECT followed by another statement with no ';' is two statements, in a batch and in the body of an IF, a WHILE and a TRY, as SQL Server reads them. Each answer is SQL Server 2022's for the same batch over the rows of outerBareSetup.
var insertSelectSplitCases = []struct{ sql, want string }{
	{"CREATE TABLE #t (a int) INSERT INTO #t (a) SELECT Id FROM D SELECT a FROM #t ORDER BY a", "1 ; 2 ; 3 ; 4 ; 5"},
	{"CREATE TABLE #t (a int) INSERT #t SELECT Id FROM D WHERE n > 5 SELECT a FROM #t ORDER BY a", "1 ; 2 ; 3"},
	{"CREATE TABLE #t (a int) INSERT INTO #t SELECT Id FROM D UNION ALL SELECT 9 SELECT COUNT(*) FROM #t", "6"},
	{"CREATE TABLE #t (a int) INSERT INTO #t SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.Id = D.Id) SELECT COUNT(*) FROM #t", "3"},
	{"CREATE TABLE #t (a int) INSERT INTO #t SELECT TOP 2 WITH TIES n FROM D ORDER BY n DESC SELECT COUNT(*) FROM #t", "2"},
	{"CREATE TABLE #t (a int) INSERT INTO #t SELECT Id FROM D WITH (NOLOCK) SELECT COUNT(*) FROM #t", "5"},
	{"CREATE TABLE #t (a int) INSERT INTO #t SELECT Id FROM D EXCEPT SELECT Id FROM R SELECT COUNT(*) FROM #t", "2"},
	{"CREATE TABLE #t (a int) INSERT INTO #t SELECT Id FROM D WHERE Id IN (SELECT Id FROM R) SELECT COUNT(*) FROM #t", "3"},
	{"CREATE TABLE #t (a int) INSERT INTO #t SELECT Id FROM D WHERE Id > ALL (SELECT Id FROM R WHERE Id > 99) SELECT COUNT(*) FROM #t", "5"},
	{"CREATE TABLE #t (a int) INSERT INTO #t EXEC('SELECT 4') SELECT a FROM #t", "4"},
	{"CREATE TABLE #t (a int) INSERT INTO #t SELECT 1 INSERT INTO #t SELECT 2 SELECT SUM(a) FROM #t", "3"},
	{"CREATE TABLE #t (a int) INSERT INTO #t SELECT 1 UNION SELECT 2 SELECT SUM(a) FROM #t", "3"},
	{"CREATE TABLE #t (a int) IF 1 = 1 BEGIN INSERT INTO #t SELECT Id FROM D SELECT COUNT(*) FROM #t END", "5"},
	{"CREATE TABLE #t (a int) DECLARE @i int = 1 WHILE @i < 3 BEGIN INSERT INTO #t SELECT @i SELECT @i AS cur SET @i = @i + 1 END SELECT COUNT(*) FROM #t", "2"},
	{"CREATE TABLE #t (a int) IF 1 = 1 BEGIN INSERT INTO #t SELECT 1 UNION ALL SELECT 2 SELECT COUNT(*) FROM #t END", "2"},
	{"CREATE TABLE #t (a int) BEGIN TRY INSERT INTO #t SELECT Id FROM D SELECT COUNT(*) FROM #t END TRY BEGIN CATCH SELECT -1 END CATCH", "5"},
	{"DECLARE @t TABLE (a int) INSERT @t SELECT Id FROM D SELECT COUNT(*) FROM @t", "5"},
	{"DECLARE @t TABLE (a int) INSERT @t SELECT Id FROM D WHERE Id IN (SELECT Id FROM R) SELECT COUNT(*) FROM @t", "3"},
}

func TestAnInsertSelectAndTheStatementAfterItAreTwoStatements(t *testing.T) {
	for _, c := range insertSelectSplitCases {
		b := storedFixture(t, outerBareSetup...)
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
