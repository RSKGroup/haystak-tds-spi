// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// wCommentCases are statements on a # table with a comment inside or at the end, as a script leaves them.
var wCommentCases = []struct{ sql, want string }{
	{"CREATE TABLE #t (a int); INSERT #t SELECT 1 -- c\n; SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int); INSERT #t SELECT 1 /* c */; SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int); INSERT #t SELECT 1 WHERE 1 = 1 -- c\n; SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int); INSERT #t SELECT Id FROM D WHERE Id < 3 -- c\n; SELECT a FROM #t ORDER BY a", "1 ; 2"},
	{"CREATE TABLE #t (a int); INSERT #t (a) -- c\nSELECT 5 -- d\n; SELECT a FROM #t", "5"},
	{"CREATE TABLE #t (a int); INSERT INTO #t -- c\n(a) SELECT 7; SELECT a FROM #t", "7"},
	{"CREATE TABLE #t (a int); INSERT #t /* c */ SELECT 'x -- not a comment' WHERE 1 = 0 -- c\n; SELECT COUNT(*) FROM #t", "0"},
	{"CREATE TABLE #t (a varchar(20)); INSERT #t SELECT 'x -- kept' -- c\n; SELECT a FROM #t", "x -- kept"},
	{"CREATE TABLE #t (a int); INSERT #t OUTPUT inserted.a SELECT 3 -- c\n", "3"},
	{"CREATE TABLE #t (a int); INSERT #t EXEC('SELECT 4') -- c\n; SELECT a FROM #t", "4"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1) -- c\n; SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int); INSERT #t SELECT 1 UNION ALL SELECT 2 -- c\n; SELECT a FROM #t ORDER BY a", "1 ; 2"},
	{"CREATE TABLE #t (a int); INSERT #t SELECT 1; UPDATE #t SET a = 2 -- c\n; SELECT a FROM #t", "2"},
	{"CREATE TABLE #t (a int); INSERT #t SELECT 1; DELETE #t WHERE a = 1 -- c\n; SELECT COUNT(*) FROM #t", "0"},
	{"SELECT 1 AS a INTO #u -- c\n; SELECT a FROM #u", "1"},
	{"SELECT IDENTITY(int, 1, 1) AS id, 5 AS v INTO #u -- c\n; SELECT id, v FROM #u", "1|5"},
}

func TestAStatementOfATempTableWithACommentRunsAsWithoutIt(t *testing.T) {
	checkW(t, wCommentCases)
}
