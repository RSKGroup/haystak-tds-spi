// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

// Each answer is SQL Server 2022's for the same batch of the same connection, as a driver reads it, with the AFF n of each DONE that carries a count: ROWS[a|b;c|d], AFF n, INFO number class state text, ERR number state class text.
var doneGrid = []nameGridCase{
	{"u1558._d1", []nameGridStep{
		{"CREATE TABLE #c1 (a int)", ""},
		{"DROP TABLE #c1", ""},
	}},
	{"u1558._d2", []nameGridStep{
		{"DECLARE @t TABLE (a int)", ""},
		{"DECLARE @x int", ""},
		{"DECLARE @x int = 1; SET @x = 2", ""},
	}},
	{"u1558._d4", []nameGridStep{
		{"BEGIN TRAN; COMMIT", ""},
		{"BEGIN TRAN; ROLLBACK", ""},
	}},
	{"u1558._d5", []nameGridStep{
		{"IF 1 = 1 CREATE TABLE #c6 (a int)", ""},
		{"WHILE 1 = 0 SELECT 1", ""},
		{"IF 1 = 1 SELECT 1 AS a", "ROWS[1] | AFF 1"},
	}},
	{"u1558._d6", []nameGridStep{
		{"EXEC('CREATE TABLE #c7 (a int)')", ""},
		{"EXEC sp_executesql N'CREATE TABLE #c8 (a int)'", ""},
		{"EXEC sp_executesql N'SELECT 1 AS a'", "ROWS[1] | AFF 1"},
	}},
	{"u1558._d7", []nameGridStep{
		{"SELECT 1 AS a INTO #c9", "AFF 1"},
		{"INSERT #c9 VALUES (1)", "AFF 1"},
		{"INSERT #c9 SELECT 2", "AFF 1"},
	}},
	{"u1558._d9", []nameGridStep{
		{"CREATE TABLE #c10 (a int); CREATE TABLE #c11 (a int); SELECT 1 AS a", "ROWS[1] | AFF 1"},
		{"CREATE TABLE #c12 (a int); SELECT 1 AS a; DROP TABLE #c12", "ROWS[1] | AFF 1"},
	}},
	{"u1558._d10", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p_d AS CREATE TABLE #p (a int); SELECT 1 AS a", ""},
		{"EXEC dbo.t408p_d", "ROWS[1] | AFF 1"},
		{"DROP PROCEDURE dbo.t408p_d", ""},
		{"CREATE VIEW dbo.t408v_d AS SELECT 1 AS a", ""},
		{"DROP VIEW dbo.t408v_d", ""},
	}},
	{"u1558b_a1", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2)", "AFF 2"},
		{"CREATE TABLE #x (a int); SELECT @@ROWCOUNT AS n", "ROWS[0] | AFF 1"},
		{"INSERT #s VALUES (1), (2); DROP TABLE #x; SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
	}},
	{"u1558b_a2", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); DECLARE @t TABLE (a int); SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[2] | AFF 1"},
	}},
	{"u1558b_a3", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); EXEC('CREATE TABLE #y (a int)'); SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
	}},
	{"u1558b_a4", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); DROP TABLE IF EXISTS #nosuch; SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
	}},
	{"u1558b_a5", []nameGridStep{
		{"CREATE TABLE ##g19 (a int)", ""},
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); DROP TABLE ##g19; SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
	}},
	{"u1558b_a7", []nameGridStep{
		{"CREATE TABLE #z (a int)", ""},
		{"INSERT #z VALUES (1), (2), (3)", "AFF 3"},
		{"SELECT @@ROWCOUNT AS n", "ROWS[3] | AFF 1"},
		{"CREATE TABLE #z2 (a int)", ""},
		{"SELECT @@ROWCOUNT AS n", "ROWS[0] | AFF 1"},
	}},
	{"u1558b_a8", []nameGridStep{
		{"CREATE TABLE #q1 (a int); CREATE TABLE #q2 (a int); SELECT 5 AS k", "ROWS[5] | AFF 1"},
		{"SELECT 1 AS a; CREATE TABLE #q3 (a int); DROP TABLE #q3", "ROWS[1] | AFF 1"},
		{"SELECT 1 AS a; CREATE TABLE #q4 (a int); SELECT 2 AS b", "ROWS[1] | AFF 1 | ROWS[2] | AFF 1"},
	}},
	{"u1558b_a9", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p19 AS CREATE TABLE #pp (a int)", ""},
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); EXEC dbo.t408p19; SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
		{"DROP PROCEDURE dbo.t408p19", ""},
	}},
	{"u1558b_b1", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2)", "AFF 2"},
		{"CREATE VIEW dbo.t408v19 AS SELECT 1 AS a", ""},
		{"SELECT @@ROWCOUNT AS n", "ROWS[0] | AFF 1"},
		{"INSERT #s VALUES (1), (2)", "AFF 2"},
		{"DROP VIEW dbo.t408v19", ""},
		{"SELECT @@ROWCOUNT AS n", "ROWS[0] | AFF 1"},
	}},
	{"u1558b_b2", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2)", "AFF 2"},
		{"CREATE PROCEDURE dbo.t408p19b AS SELECT 1 AS a", ""},
		{"SELECT @@ROWCOUNT AS n", "ROWS[0] | AFF 1"},
		{"INSERT #s VALUES (1), (2)", "AFF 2"},
		{"DROP PROCEDURE dbo.t408p19b", ""},
		{"SELECT @@ROWCOUNT AS n", "ROWS[0] | AFF 1"},
	}},
	{"u1558b_b5", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); CREATE TABLE #o (a int); DROP TABLE IF EXISTS #o; SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
	}},
	{"u1558b_b6", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); SELECT 5 AS a INTO #sx; SELECT @@ROWCOUNT AS n", "AFF 2 | AFF 1 | ROWS[1] | AFF 1"},
	}},
	{"u1558b_b7", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); CREATE TABLE #d1 (a int); CREATE TABLE #d2 (a int)", "AFF 2"},
		{"INSERT #s VALUES (1), (2); DROP TABLE #d1, #d2; SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
	}},
	{"u1558b_b9", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); SET NOCOUNT ON; SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0]"},
		{"SELECT @@ROWCOUNT AS n", "ROWS[1]"},
		{"SET NOCOUNT OFF", ""},
	}},
	{"u1558c_n1", []nameGridStep{
		{"CREATE TABLE #n (a int); INSERT #n VALUES (1), (2)", "AFF 2"},
		{"SET NOCOUNT ON", ""},
		{"SELECT a FROM #n WHERE a = 2", "ROWS[2]"},
		{"INSERT #n VALUES (3)", ""},
		{"SELECT a FROM #n WHERE a = 1; SELECT a FROM #n WHERE a = 3", "ROWS[1] | ROWS[3]"},
		{"UPDATE #n SET a = a + 1", ""},
		{"SET NOCOUNT OFF", ""},
		{"SELECT a FROM #n WHERE a = 2", "ROWS[2] | AFF 1"},
	}},
	{"u1558c_n2", []nameGridStep{
		{"SET NOCOUNT ON; SELECT 1 AS a; SET NOCOUNT OFF; SELECT 2 AS b", "ROWS[1] | ROWS[2] | AFF 1"},
		{"SELECT 3 AS c; SET NOCOUNT ON; SELECT 4 AS d", "ROWS[3] | AFF 1 | ROWS[4]"},
		{"SELECT 5 AS e", "ROWS[5]"},
		{"SET NOCOUNT OFF", ""},
	}},
	{"u1558c_n3", []nameGridStep{
		{"SET NOCOUNT ON; IF 1 = 1 SELECT 1 AS a; SELECT 2 AS b", "ROWS[1] | ROWS[2]"},
		{"SELECT 3 AS c", "ROWS[3]"},
		{"SET NOCOUNT OFF; IF 1 = 1 SELECT 4 AS d", "ROWS[4] | AFF 1"},
		{"SELECT 5 AS e", "ROWS[5] | AFF 1"},
	}},
	{"u1558c_n4", []nameGridStep{
		{"SET NOCOUNT ON; EXEC('SELECT 1 AS a'); SELECT 2 AS b", "ROWS[1] | ROWS[2]"},
		{"EXEC sp_executesql N'SELECT 3 AS c'", "ROWS[3]"},
		{"SET NOCOUNT OFF; EXEC('SELECT 4 AS d')", "ROWS[4] | AFF 1"},
	}},
	{"u1558c_n5", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p22 AS SELECT 1 AS a", ""},
		{"SET NOCOUNT ON; EXEC dbo.t408p22", "ROWS[1]"},
		{"SET NOCOUNT OFF; EXEC dbo.t408p22", "ROWS[1] | AFF 1"},
		{"DROP PROCEDURE dbo.t408p22", ""},
	}},
	{"u1558c_n6", []nameGridStep{
		{"SET NOCOUNT ON; SELECT 1 AS a; SELECT @@ROWCOUNT AS n", "ROWS[1] | ROWS[1]"},
		{"SET NOCOUNT OFF", ""},
	}},
	{"f22b.o_n7", []nameGridStep{
		{"EXEC('SET NOCOUNT ON; SELECT 1 AS a'); SELECT 2 AS b", "ROWS[1] | ROWS[2] | AFF 1"},
		{"SELECT 3 AS c", "ROWS[3] | AFF 1"},
		{"SET NOCOUNT OFF", ""},
	}},
	{"f22b.o_n8", []nameGridStep{
		{"EXEC sp_executesql N'SET NOCOUNT ON; SELECT 1 AS a'; SELECT 2 AS b", "ROWS[1] | ROWS[2] | AFF 1"},
		{"SELECT 3 AS c", "ROWS[3] | AFF 1"},
		{"SET NOCOUNT OFF", ""},
	}},
	{"f22b.o_n9", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p22b AS SET NOCOUNT ON; SELECT 1 AS a", ""},
		{"EXEC dbo.t408p22b; SELECT 2 AS b", "ROWS[1] | ROWS[2] | AFF 1"},
		{"SELECT 3 AS c", "ROWS[3] | AFF 1"},
		{"DROP PROCEDURE dbo.t408p22b", ""},
	}},
	{"f22b.o_n10", []nameGridStep{
		{"SET NOCOUNT ON", ""},
		{"EXEC('SET NOCOUNT OFF; SELECT 1 AS a'); SELECT 2 AS b", "ROWS[1] | AFF 1 | ROWS[2]"},
		{"SELECT 3 AS c", "ROWS[3]"},
		{"SET NOCOUNT OFF", ""},
	}},
	{"f22b.o_n11", []nameGridStep{
		{"SET NOCOUNT ON; BEGIN TRY SELECT 1 AS a END TRY BEGIN CATCH SELECT 2 AS b END CATCH", "ROWS[1]"},
		{"WHILE 1 = 0 SELECT 1; SELECT 4 AS d", "ROWS[4]"},
		{"SET NOCOUNT OFF", ""},
	}},
	{"u1558d_c1", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); CREATE TABLE dbo.t408r19 (a int); SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
		{"INSERT #s VALUES (1), (2); ALTER TABLE dbo.t408r19 ADD b int; SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
		{"INSERT #s VALUES (1), (2); DROP TABLE dbo.t408r19; SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
	}},
	{"u1558d_c2", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); CREATE DATABASE t408dbx; SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
		{"INSERT #s VALUES (1), (2); DROP DATABASE t408dbx; SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
	}},
	{"u1558d_c3", []nameGridStep{
		{"CREATE TABLE dbo.t408r20 (a int)", ""},
		{"ALTER TABLE dbo.t408r20 ADD b int", ""},
		{"DROP TABLE dbo.t408r20", ""},
	}},
	{"u1558e_e1", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"DECLARE @i int = 0; WHILE @i < 2 BEGIN SET @i = @i + 1; INSERT #s VALUES (1), (2); DECLARE @t TABLE (a int); SELECT @@ROWCOUNT AS n END", "AFF 2 | ROWS[2] | AFF 1 | AFF 2 | ROWS[2] | AFF 1"},
	}},
	{"u1558e_e2", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"IF 1 = 1 INSERT #s VALUES (1), (2)", "AFF 2"},
		{"IF 1 = 1 BEGIN INSERT #s VALUES (3); UPDATE #s SET a = a + 1; DELETE #s WHERE a = 2 END", "AFF 1 | AFF 3 | AFF 1"},
		{"SELECT COUNT(*) AS c FROM #s", "ROWS[2] | AFF 1"},
	}},
	{"u1558e_e3", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"INSERT #s VALUES (1), (2); IF 1 = 1 CREATE TABLE #o (a int); SELECT @@ROWCOUNT AS n", "AFF 2 | ROWS[0] | AFF 1"},
	}},
	{"u1558e_e4", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"EXEC('INSERT #s VALUES (1), (2)')", "AFF 2"},
		{"EXEC sp_executesql N'UPDATE #s SET a = a + 1'", "AFF 2"},
		{"EXEC('INSERT #s VALUES (7); DELETE #s WHERE a = 7; SELECT 1 AS k')", "AFF 1 | AFF 1 | ROWS[1] | AFF 1"},
	}},
	{"u1558e_e5", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"CREATE PROCEDURE dbo.t408p23 AS INSERT #s VALUES (1), (2); SELECT COUNT(*) AS c FROM #s; DELETE #s", ""},
		{"EXEC dbo.t408p23", "AFF 2 | ROWS[2] | AFF 1 | AFF 2"},
		{"SET NOCOUNT ON; EXEC dbo.t408p23", "ROWS[2]"},
		{"DROP PROCEDURE dbo.t408p23", ""},
	}},
	{"u1558e_e6", []nameGridStep{
		{"CREATE TABLE #s (a int)", ""},
		{"BEGIN TRY INSERT #s VALUES (1), (2) END TRY BEGIN CATCH SELECT 0 AS x END CATCH", "AFF 2"},
		{"SET NOCOUNT ON; IF 1 = 1 INSERT #s VALUES (5)", ""},
		{"SET NOCOUNT OFF; WHILE 1 = 0 INSERT #s VALUES (5)", ""},
	}},
}
