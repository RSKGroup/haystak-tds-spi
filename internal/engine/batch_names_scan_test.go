// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import "testing"

// SQL Server finds a real table taken as the batch runs (Msg 2714 state 6, with the first CREATE having run), and only the name of a # table before it runs, so a batch that names one real table twice is not refused here (1555).
func TestOnlyATempTableNameIsRefusedBeforeTheBatchRuns(t *testing.T) {
	for _, sql := range []string{
		"CREATE TABLE dbo.t408_r1 (a int); CREATE TABLE dbo.t408_r1 (a int)",
		"CREATE TABLE t408_r2 (a int); CREATE TABLE dbo.t408_r2 (a int)",
		"SELECT 1 AS a INTO t408_r3; SELECT 2 AS a INTO t408_r3",
		"CREATE TABLE T408_R4 (a int); SELECT 1 AS a INTO t408_r4",
	} {
		if err := batchNameError(sql); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
	}
}

// Batches that SQL Server 2022 runs, with names the scan must let through: a table written by OUTPUT or MERGE INTO is not made, and an ALTER of a table is not a CREATE of it. The gateway does not run some of them yet, so they are tried here and not in the grid.
func TestABatchSQLServerRunsIsNotRefusedForItsNames(t *testing.T) {
	for _, sql := range []string{
		"CREATE TABLE #o1 (a int); CREATE TABLE #o2 (a int); INSERT #o1 OUTPUT inserted.a INTO #o2 VALUES (1); INSERT #o1 OUTPUT inserted.a INTO #o2 VALUES (2); SELECT COUNT(*) AS n FROM #o2",
		"CREATE TABLE #o7 (a int); DELETE FROM #o7 OUTPUT deleted.a INTO #o7; DELETE FROM #o7 OUTPUT deleted.a INTO #o7",
		"CREATE TABLE #q5 (a int); ALTER TABLE #q5 ADD b int; INSERT #q5 (a, b) VALUES (1, 2); SELECT a, b FROM #q5",
		"CREATE TABLE #q6 (a int); CREATE TABLE #q6l (a int); INSERT #q6 VALUES (0); UPDATE #q6 SET a = (SELECT 1) OUTPUT inserted.a INTO #q6l; UPDATE #q6 SET a = (SELECT 2) OUTPUT inserted.a INTO #q6l; SELECT a FROM #q6l ORDER BY a",
		"CREATE OR ALTER PROCEDURE dbo.t408_oa1 @a int AS SELECT @a AS a",
		"CREATE OR ALTER FUNCTION dbo.t408_oa2 (@a int) RETURNS int AS BEGIN RETURN @a + 1 END",
		"SELECT 1 AS a INTO #m1; MERGE INTO #m1 AS t USING (SELECT 1 AS a) AS s ON t.a = s.a WHEN MATCHED THEN UPDATE SET a = 2",
		"CREATE TABLE #q7 (a int); MERGE INTO #q7 AS t USING (SELECT 1 AS a) AS s ON t.a = s.a WHEN NOT MATCHED THEN INSERT (a) VALUES (s.a); MERGE INTO #q7 AS t USING (SELECT 2 AS a) AS s ON t.a = s.a WHEN NOT MATCHED THEN INSERT (a) VALUES (s.a); SELECT a FROM #q7 ORDER BY a",
	} {
		if err := batchNameError(sql); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
	}
}

// The object a name stands for is its last part, whatever database and schema come before it (1555).
func TestAnObjectNameIsItsLastPart(t *testing.T) {
	for _, first := range []string{"#a", "[#a]", "dbo.#a", "tempdb..#a", "tempdb.dbo.#a", "[tempdb]..[#A]", "[tempdb].[dbo].[#a]"} {
		sql := "CREATE TABLE " + first + " (a int); SELECT 1 AS a INTO #A"
		err := batchNameError(sql)
		if err == nil || err.Error() != "There is already an object named '#A' in the database." {
			t.Errorf("%s: %v", sql, err)
		}
	}
}

// A batch that ends in the middle of a statement is read as far as it goes and refused for nothing (the engine answers its own syntax error).
func TestAShortBatchIsReadWithoutAnError(t *testing.T) {
	for _, sql := range []string{
		"", "CREATE", "CREATE TABLE", "CREATE PROCEDURE", "CREATE PROCEDURE p", "CREATE PROCEDURE p @a", "CREATE FUNCTION f (@a int) RETURNS",
		"CREATE INDEX", "CREATE UNIQUE INDEX ix ON", "DROP TABLE", "DROP TABLE IF EXISTS", "TRUNCATE TABLE", "TRUNCATE",
		"SELECT 1 INTO", "DECLARE", "DECLARE @a", "DECLARE @a int =", "DECLARE @a int = (", "ALTER", "CREATE OR ALTER",
	} {
		if err := batchNameError(sql); err != nil {
			t.Errorf("%q: %v", sql, err)
		}
	}
}

// A statement after a DECLARE with no semicolon, in which a comma and a variable stand, is not a variable of the DECLARE (a FETCH into two variables, which SQL Server 2022 runs).
func TestAVariableAfterACommaOfAnotherStatementIsNotDeclared(t *testing.T) {
	sql := "DECLARE @a int, @b int; DECLARE c CURSOR FOR SELECT 1, 2; DECLARE @n int OPEN c FETCH NEXT FROM c INTO @a, @b SELECT @a AS a, @b AS b CLOSE c DEALLOCATE c"
	if err := batchNameError(sql); err != nil {
		t.Errorf("%v", err)
	}
}
