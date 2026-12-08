// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

// Each answer is SQL Server 2022's for the same batch of the same connection, as a driver reads it: ROWS[a|b;c|d], INFO number class state text, ERR number state class text; the counts of rows affected are left out.
var nameGrid = []nameGridCase{
	{"u1555_a1", []nameGridStep{
		{"CREATE TABLE #r (a int); DROP TABLE #r; CREATE TABLE #r (a int)", "ERR 2714 s1 c16 There is already an object named '#r' in the database."},
	}},
	{"u1555_a2", []nameGridStep{
		{"IF 1=1 CREATE TABLE #a (a int) ELSE CREATE TABLE #a (b int)", "ERR 2714 s1 c16 There is already an object named '#a' in the database."},
	}},
	{"u1555_a3", []nameGridStep{
		{"SELECT 1 AS a INTO #w; SELECT 2 AS a INTO #w", "ERR 2714 s1 c16 There is already an object named '#w' in the database."},
	}},
	{"u1555_a4", []nameGridStep{
		{"CREATE TABLE #a5 (a int); SELECT 1 AS a INTO #a5", "ERR 2714 s1 c16 There is already an object named '#a5' in the database."},
	}},
	{"u1555_a5", []nameGridStep{
		{"CREATE TABLE #Cc (a int); CREATE TABLE #cc (a int)", "ERR 2714 s1 c16 There is already an object named '#cc' in the database."},
	}},
	{"u1555_a6c", []nameGridStep{
		{"CREATE TABLE dbo.#q3 (a int); CREATE TABLE #q3 (a int)", "ERR 2714 s1 c16 There is already an object named '#q3' in the database."},
	}},
	{"u1555_a7", []nameGridStep{
		{"CREATE TABLE #z (a int); INSERT INTO #z VALUES (1); INSERT INTO #z VALUES (2); SELECT COUNT(*) FROM #z", "ROWS[2]"},
	}},
	{"u1555_a8", []nameGridStep{
		{"IF OBJECT_ID('tempdb..#t8') IS NOT NULL DROP TABLE #t8; CREATE TABLE #t8 (a int); SELECT COUNT(*) FROM #t8", "ROWS[0]"},
		{"IF OBJECT_ID('tempdb..#t8') IS NOT NULL DROP TABLE #t8; CREATE TABLE #t8 (a int); SELECT COUNT(*) FROM #t8", "ROWS[0]"},
	}},
	{"u1555_a9", []nameGridStep{
		{"SELECT 'CREATE TABLE #s (a int)' AS x; CREATE TABLE #s (a int); SELECT COUNT(*) FROM #s", "ROWS[CREATE TABLE #s (a int)] | ROWS[0]"},
	}},
	{"u1555_a9b", []nameGridStep{
		{"-- CREATE TABLE #c2 (a int)\nCREATE TABLE #c2 (a int); SELECT COUNT(*) FROM #c2", "ROWS[0]"},
	}},
	{"u1555_a9c", []nameGridStep{
		{"/* CREATE TABLE #c3 (a int) */ CREATE TABLE #c3 (a int); SELECT COUNT(*) FROM #c3", "ROWS[0]"},
	}},
	{"u1555_a10", []nameGridStep{
		{"CREATE TABLE [#b] (a int); CREATE TABLE #b (a int)", "ERR 2714 s1 c16 There is already an object named '#b' in the database."},
	}},
	{"u1555_a11", []nameGridStep{
		{"DECLARE @i int = 0; WHILE @i < 2 BEGIN CREATE TABLE #h (a int); SET @i = @i + 1 END", "ERR 2714 s6 c16 There is already an object named '#h' in the database."},
		{"SELECT COUNT(*) FROM #h", "ROWS[0]"},
	}},
	{"u1555_a12", []nameGridStep{
		{"EXEC('CREATE TABLE #e (a int); CREATE TABLE #e (a int)')", "ERR 2714 s1 c16 There is already an object named '#e' in the database."},
	}},
	{"u1555_a12b", []nameGridStep{
		{"CREATE TABLE #o (a int); EXEC('CREATE TABLE #o (a int); SELECT COUNT(*) FROM #o')", "ROWS[0]"},
	}},
	{"u1555_a13", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p_dup AS BEGIN CREATE TABLE #p (a int); CREATE TABLE #p (a int) END", "ERR 2714 s1 c16 There is already an object named '#p' in the database."},
		{"EXEC dbo.t408p_dup", "ERR 2812 s62 c16 Could not find stored procedure 'dbo.t408p_dup'."},
		{"DROP PROCEDURE IF EXISTS dbo.t408p_dup", ""},
	}},
	{"u1555_a14", []nameGridStep{
		{"IF 1=1 SELECT 1 AS a INTO #w14 ELSE SELECT 2 AS a INTO #w14", "ERR 2714 s1 c16 There is already an object named '#w14' in the database."},
	}},
	{"u1555_a15", []nameGridStep{
		{"CREATE TABLE ##gg15 (a int); CREATE TABLE ##gg15 (a int)", "ERR 2714 s1 c16 There is already an object named '##gg15' in the database."},
	}},
	{"u1555_a16", []nameGridStep{
		{"CREATE TABLE #d16 (a int); INSERT #d16 VALUES (1); SELECT a FROM #d16; CREATE TABLE #d16 (a int)", "ERR 2714 s1 c16 There is already an object named '#d16' in the database."},
	}},
	{"u1555_a17", []nameGridStep{
		{"SELECT 1 AS first; CREATE TABLE #d17 (a int); CREATE TABLE #d17 (a int); SELECT 2 AS second", "ERR 2714 s1 c16 There is already an object named '#d17' in the database."},
	}},
	{"u1555_a18", []nameGridStep{
		{"SELECT 1 AS a INTO #d18; DROP TABLE #d18; SELECT 2 AS a INTO #d18", "ERR 2714 s1 c16 There is already an object named '#d18' in the database."},
	}},
	{"u1555_a19", []nameGridStep{
		{"CREATE TABLE #d19 (a int)", ""},
		{"CREATE TABLE #d19 (a int)", "ERR 2714 s6 c16 There is already an object named '#d19' in the database."},
	}},
	{"u1555_a20", []nameGridStep{
		{"CREATE TABLE #d20 (a int); INSERT #d20 SELECT 1 AS a; SELECT * INTO #d20b FROM #d20; SELECT * INTO #d20c FROM #d20; SELECT COUNT(*) FROM #d20c", "ROWS[1]"},
	}},
	{"u1555_a21", []nameGridStep{
		{"BEGIN TRY CREATE TABLE #d21 (a int); CREATE TABLE #d21 (a int) END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n END CATCH", "ERR 2714 s1 c16 There is already an object named '#d21' in the database."},
	}},
	{"u1555_a22", []nameGridStep{
		{"CREATE TABLE #d22 (a int); IF 1 = 0 CREATE TABLE #d22 (b int)", "ERR 2714 s1 c16 There is already an object named '#d22' in the database."},
	}},
	{"u1555_a24", []nameGridStep{
		{"CREATE TABLE #d24 (a int)\nCREATE TABLE #d24 (a int)", "ERR 2714 s1 c16 There is already an object named '#d24' in the database."},
	}},
	{"u1555_a25", []nameGridStep{
		{"DROP TABLE IF EXISTS #d25; CREATE TABLE #d25 (a int); DROP TABLE IF EXISTS #d25; CREATE TABLE #d25 (a int)", "ERR 2714 s1 c16 There is already an object named '#d25' in the database."},
	}},
	{"u1555_t1", []nameGridStep{
		{"BEGIN TRAN", ""},
		{"CREATE TABLE #t1 (a int); CREATE TABLE #t1 (a int)", "ERR 2714 s1 c16 There is already an object named '#t1' in the database."},
		{"SELECT @@TRANCOUNT AS tc, XACT_STATE() AS xs", "ROWS[1|1]"},
		{"ROLLBACK", ""},
	}},
	{"u1555_t2", []nameGridStep{
		{"BEGIN TRAN; CREATE TABLE #t2 (a int); INSERT #t2 VALUES (1)", ""},
		{"CREATE TABLE #t2b (a int); CREATE TABLE #t2b (a int)", "ERR 2714 s1 c16 There is already an object named '#t2b' in the database."},
		{"SELECT @@TRANCOUNT AS tc, XACT_STATE() AS xs, COUNT(*) AS n FROM #t2", "ROWS[1|1|1]"},
		{"ROLLBACK", ""},
	}},
	{"u1555_t3", []nameGridStep{
		{"SET XACT_ABORT ON; BEGIN TRAN", ""},
		{"CREATE TABLE #t3 (a int); CREATE TABLE #t3 (a int)", "ERR 2714 s1 c16 There is already an object named '#t3' in the database."},
		{"SELECT @@TRANCOUNT AS tc", "ROWS[1]"},
		{"IF @@TRANCOUNT > 0 ROLLBACK", ""},
		{"SET XACT_ABORT OFF", ""},
	}},
	{"u1555_t4", []nameGridStep{
		{"BEGIN TRAN; CREATE TABLE #t4 (a int)", ""},
		{"CREATE TABLE #t4 (a int)", "ERR 2714 s6 c16 There is already an object named '#t4' in the database."},
		{"SELECT @@TRANCOUNT AS tc, XACT_STATE() AS xs", "ROWS[0|0]"},
		{"ROLLBACK", "ERR 3903 s1 c16 The ROLLBACK TRANSACTION request has no corresponding BEGIN TRANSACTION."},
	}},
	{"u1555_p1", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p_p1 @a int AS DECLARE @a int; SELECT 1 AS x", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
		{"EXEC dbo.t408p_p1 @a = 1", "ERR 2812 s62 c16 Could not find stored procedure 'dbo.t408p_p1'."},
	}},
	{"u1555_p2", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p_p2 @a int, @a int AS SELECT 1 AS x", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1555_p3", []nameGridStep{
		{"CREATE FUNCTION dbo.t408f_p3 (@a int) RETURNS int AS BEGIN DECLARE @a int; RETURN 1 END", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1555_p4", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p_p4 @A int AS DECLARE @a int = 1; SELECT @a AS x", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1555_p5", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p_p5 @a int AS BEGIN DECLARE @b int = @a; SELECT @b AS x END", ""},
		{"EXEC dbo.t408p_p5 @a = 3", "ROWS[3]"},
		{"DROP PROCEDURE dbo.t408p_p5", ""},
	}},
	{"u1555_v1", []nameGridStep{
		{"IF 1 = 1 DECLARE @z int ELSE DECLARE @z int", "ERR 134 s1 c15 The variable name '@z' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1555_v2", []nameGridStep{
		{"DECLARE @c CURSOR; DECLARE @c CURSOR", "ERR 134 s1 c15 The variable name '@c' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1555_v3", []nameGridStep{
		{"DECLARE @v int; DECLARE @v TABLE (a int)", "ERR 134 s1 c15 The variable name '@v' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1555_v4", []nameGridStep{
		{"DECLARE @v1 int = 1, @v2 int = @v1 + 1; SELECT @v1 AS a, @v2 AS b", "ERR 137 s2 c15 Must declare the scalar variable \"@v1\"."},
	}},
	{"u1555_v5", []nameGridStep{
		{"DECLARE @s varchar(20) = 'DECLARE @s int'; SELECT @s AS x", "ROWS[DECLARE @s int]"},
	}},
	{"u1555_v6", []nameGridStep{
		{"DECLARE @a int\nDECLARE @a int", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1555_v7", []nameGridStep{
		{"DECLARE @a int = (SELECT 1), @a int = 2", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1555_v8", []nameGridStep{
		{"DECLARE @a int; SELECT @a = 1; DECLARE @b int; SELECT @a AS a, @b AS b", "ROWS[1|NULL]"},
	}},
	{"u1555_o2", []nameGridStep{
		{"CREATE TABLE #o3 (a int); INSERT INTO #o3 VALUES (1); INSERT INTO #o3 VALUES (2); INSERT INTO #o3 SELECT a + 10 FROM #o3; SELECT COUNT(*) AS n FROM #o3", "ROWS[4]"},
	}},
	{"u1555_o3", []nameGridStep{
		{"SELECT 1 AS a INTO #o4; SELECT a INTO #o5 FROM #o4; SELECT a INTO #o6 FROM #o4 UNION ALL SELECT 2; SELECT COUNT(*) AS n FROM #o6", "ROWS[2]"},
	}},
	{"u1555_n1", []nameGridStep{
		{"CREATE TABLE #n1 (a int); SELECT a INTO #n2 FROM #n1; SELECT * INTO #n3 FROM #n2; DROP TABLE #n3; DROP TABLE #n2", ""},
	}},
	{"u1555_n2", []nameGridStep{
		{"DECLARE @x int = 0; IF @x = 0 BEGIN CREATE TABLE #n4 (a int) END ELSE BEGIN CREATE TABLE #n4 (a int, b int) END", "ERR 2714 s1 c16 There is already an object named '#n4' in the database."},
	}},
	{"u1555_n4", []nameGridStep{
		{"CREATE TABLE #n6 (a int)", ""},
		{"CREATE TABLE #n6b (a int); SELECT 1 AS a INTO #n6c; CREATE TABLE #n6d (a int)", ""},
	}},
	{"u1555_n6", []nameGridStep{
		{"CREATE TABLE #n8 (a int) ; CREATE TABLE\n#n8\n(a int)", "ERR 2714 s1 c16 There is already an object named '#n8' in the database."},
	}},
	{"u1555_n7", []nameGridStep{
		{"SELECT 1 AS a INTO #n9 FROM (SELECT 1 AS a) AS d; SELECT 2 AS b INTO #n10; SELECT 3 AS c INTO #n9", "ERR 2714 s1 c16 There is already an object named '#n9' in the database."},
	}},
	{"u1561_x1", []nameGridStep{
		{"DECLARE @a int = CASE WHEN 1 = 1 THEN 1 ELSE 2 END, @b int; DECLARE @b int", "ERR 134 s1 c15 The variable name '@b' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1561_x2", []nameGridStep{
		{"DECLARE @a int = 1 DECLARE @b int = 2 SELECT @a + @b AS s", "ROWS[3]"},
	}},
	{"u1561_x3", []nameGridStep{
		{"DECLARE @a int; IF 1 = 1 BEGIN DECLARE @b int END; DECLARE @b int", "ERR 134 s1 c15 The variable name '@b' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1561_x4", []nameGridStep{
		{"DECLARE @a int = (SELECT 1), @b int = (SELECT @a)", "ERR 137 s2 c15 Must declare the scalar variable \"@a\"."},
	}},
	{"u1561_x5", []nameGridStep{
		{"DECLARE @a int = 1; DECLARE @b int = @a; SELECT @b AS k", "ROWS[1]"},
	}},
	{"u1561_x6", []nameGridStep{
		{"CREATE OR ALTER PROCEDURE dbo.t408p_x6 @a int AS DECLARE @a int", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
		{"EXEC dbo.t408p_x6 @a = 1", "ERR 2812 s62 c16 Could not find stored procedure 'dbo.t408p_x6'."},
	}},
	{"u1561_x7", []nameGridStep{
		{"CREATE FUNCTION dbo.t408f_x7 () RETURNS @t TABLE (c int) AS BEGIN DECLARE @t int; RETURN END", "ERR 134 s1 c15 The variable name '@t' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1561_x8", []nameGridStep{
		{"DECLARE @t TABLE (a int); CREATE UNIQUE CLUSTERED INDEX ix ON @t (a)", "ERR 102 s1 c15 Incorrect syntax near '@t'."},
	}},
	{"u1561_x10", []nameGridStep{
		{"CREATE FUNCTION dbo.t408f_x10 (@a int, @b int) RETURNS int AS BEGIN DECLARE @b int; RETURN 1 END", "ERR 134 s1 c15 The variable name '@b' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1561_x11", []nameGridStep{
		{"DECLARE @a int -- , @a int\n; SELECT 1 AS k", "ROWS[1]"},
	}},
	{"u1561_x12", []nameGridStep{
		{"DECLARE @a int /* DECLARE @a int */; SELECT 2 AS k", "ROWS[2]"},
	}},
	{"u1561_x13", []nameGridStep{
		{"DECLARE @a int = 1, @b int = 2, @c int = 3; SELECT @a + @b + @c AS s", "ROWS[6]"},
	}},
	{"u1561_x14", []nameGridStep{
		{"DECLARE @a int = 1, @b int = 2, @a int = 3", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1561_x15", []nameGridStep{
		{"DECLARE @t TABLE (a int, b int DEFAULT 0, c varchar(10)); INSERT @t (a) VALUES (1); DECLARE @u TABLE (a int); SELECT COUNT(*) AS n FROM @t", "ROWS[1]"},
	}},
	{"u1561_x16", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p_x16 @a int, @b int = 5 OUTPUT AS SELECT @a + @b AS s", ""},
		{"EXEC dbo.t408p_x16 @a = 1", "ROWS[6]"},
		{"DROP PROCEDURE dbo.t408p_x16", ""},
	}},
	{"u1561_x17", []nameGridStep{
		{"SELECT 1 AS a INTO #x17; SELECT 2 AS a INTO #X17b; SELECT 3 AS a INTO #x17c; SELECT COUNT(*) AS n FROM #x17c", "ROWS[1]"},
	}},
	{"u1561_x18", []nameGridStep{
		{"SELECT 1 AS a INTO #x18; SELECT 2 AS a INTO #X18", "ERR 2714 s1 c16 There is already an object named '#X18' in the database."},
	}},
	{"u1561_x19", []nameGridStep{
		{"CREATE TABLE #x19 (a int); INSERT INTO #x19 SELECT 1 AS a; SELECT a INTO #x19b FROM #x19; INSERT INTO #x19 SELECT a FROM #x19b; SELECT COUNT(*) AS n FROM #x19", "ROWS[2]"},
	}},
	{"u1561_x20", []nameGridStep{
		{"DECLARE @s varchar(50) = 'x'; CREATE TABLE #x20 (a int); DECLARE @t TABLE (a int); CREATE TABLE #x20b (a int); SELECT 1 AS k", "ROWS[1]"},
	}},
	{"u1561_x21", []nameGridStep{
		{"SELECT 1 AS a INTO #x21 WHERE 1 = 0; IF 1 = 1 SELECT 2 AS a INTO #x21b", ""},
	}},
	{"u1561_x22", []nameGridStep{
		{"SELECT 1 AS a INTO #x22 SELECT 2 AS a INTO #x22", "ERR 2714 s1 c16 There is already an object named '#x22' in the database."},
	}},
	{"u1561_x23", []nameGridStep{
		{"CREATE TABLE #x23 (a int) INSERT INTO #x23 VALUES (1) SELECT a INTO #x23 FROM #x23", "ERR 2714 s1 c16 There is already an object named '#x23' in the database."},
	}},
	{"u1563_z1", []nameGridStep{
		{"EXEC('CREATE TABLE #e1 (a int); CREATE TABLE #e1 (a int)'); SELECT 1 AS after", "ERR 2714 s1 c16 There is already an object named '#e1' in the database. | ROWS[1]"},
	}},
	{"u1563_z2", []nameGridStep{
		{"SET XACT_ABORT ON; EXEC('CREATE TABLE #e2 (a int); CREATE TABLE #e2 (a int)'); SELECT 2 AS after", "ERR 2714 s1 c16 There is already an object named '#e2' in the database. | ROWS[2]"},
		{"SELECT @@TRANCOUNT AS tc", "ROWS[0]"},
		{"SET XACT_ABORT OFF", ""},
	}},
	{"u1563_z3", []nameGridStep{
		{"BEGIN TRY EXEC('CREATE TABLE #e3 (a int); CREATE TABLE #e3 (a int)') END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_STATE() AS s END CATCH; SELECT 3 AS after", "ROWS[2714|1] | ROWS[3]"},
	}},
	{"u1563_z4", []nameGridStep{
		{"EXEC('DECLARE @x int; DECLARE @x int'); SELECT 4 AS after", "ERR 134 s1 c15 The variable name '@x' has already been declared. Variable names must be unique within a query batch or stored procedure. | ROWS[4]"},
	}},
	{"u1563_z5", []nameGridStep{
		{"EXEC sp_executesql N'CREATE TABLE #e5 (a int); CREATE TABLE #e5 (a int)'; SELECT 5 AS after", "ERR 2714 s1 c16 There is already an object named '#e5' in the database. | ROWS[5]"},
	}},
	{"u1563_z6", []nameGridStep{
		{"BEGIN TRAN; EXEC('CREATE TABLE #e6 (a int); CREATE TABLE #e6 (a int)'); SELECT @@TRANCOUNT AS tc, XACT_STATE() AS xs", "ERR 2714 s1 c16 There is already an object named '#e6' in the database. | ROWS[1|1]"},
		{"ROLLBACK", ""},
	}},
	{"u1563_z7", []nameGridStep{
		{"SET XACT_ABORT ON; BEGIN TRAN; EXEC('DECLARE @x int; DECLARE @x int'); SELECT @@TRANCOUNT AS tc", "ERR 134 s1 c15 The variable name '@x' has already been declared. Variable names must be unique within a query batch or stored procedure. | ROWS[1]"},
		{"IF @@TRANCOUNT > 0 ROLLBACK", ""},
		{"SET XACT_ABORT OFF", ""},
	}},
	{"u1563_z8", []nameGridStep{
		{"CREATE TABLE #e8 (a int); BEGIN TRY SELECT 1 AS a INTO #e8 END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_STATE() AS s END CATCH", "ERR 2714 s1 c16 There is already an object named '#e8' in the database."},
	}},
	{"u1563_z9", []nameGridStep{
		{"BEGIN TRY DECLARE @x int; DECLARE @x int END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n END CATCH; SELECT 9 AS after", "ERR 134 s1 c15 The variable name '@x' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1563_z10", []nameGridStep{
		{"SELECT @@ERROR AS before; DECLARE @q int; DECLARE @q int", "ERR 134 s1 c15 The variable name '@q' has already been declared. Variable names must be unique within a query batch or stored procedure."},
		{"SELECT @@ERROR AS after", "ROWS[134]"},
	}},
	{"u1566_w1", []nameGridStep{
		{"CREATE TABLE #w1 (a int)", ""},
		{"SELECT 1 AS first; CREATE TABLE #w1 (a int); SELECT 2 AS second", "ROWS[1] | ERR 2714 s6 c16 There is already an object named '#w1' in the database."},
		{"SELECT 3 AS third", "ROWS[3]"},
	}},
	{"u1566_w2", []nameGridStep{
		{"SELECT 1 AS a INTO #w2", ""},
		{"SELECT 1 AS first; SELECT 2 AS a INTO #w2; SELECT 2 AS second", "ROWS[1] | ERR 2714 s6 c16 There is already an object named '#w2' in the database."},
	}},
	{"u1566_w3", []nameGridStep{
		{"SET XACT_ABORT ON; CREATE TABLE #w3 (a int)", ""},
		{"CREATE TABLE #w3 (a int); SELECT 2 AS second", "ERR 2714 s6 c16 There is already an object named '#w3' in the database."},
		{"SELECT 3 AS third", "ROWS[3]"},
		{"SET XACT_ABORT OFF", ""},
	}},
	{"u1566_w4", []nameGridStep{
		{"CREATE TABLE #w4 (a int)", ""},
		{"BEGIN TRY CREATE TABLE #w4 (a int) END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n, ERROR_STATE() AS s END CATCH", "ROWS[2714|6]"},
	}},
	{"u1566_w5", []nameGridStep{
		{"CREATE TABLE #w5 (a int)", ""},
		{"IF 1 = 1 BEGIN SELECT 1 AS first; CREATE TABLE #w5 (a int); SELECT 2 AS second END", "ROWS[1] | ERR 2714 s6 c16 There is already an object named '#w5' in the database."},
	}},
	{"u1566_w6", []nameGridStep{
		{"CREATE TABLE #w6 (a int)", ""},
		{"SELECT @@ERROR AS before; CREATE TABLE #w6 (a int)", "ROWS[0] | ERR 2714 s6 c16 There is already an object named '#w6' in the database."},
		{"SELECT @@ERROR AS after", "ROWS[2714]"},
	}},
	{"u1567_m1", []nameGridStep{
		{"CREATE TABLE #m1 (a int); CREATE TABLE #m1 (a int); DECLARE @x int; DECLARE @x int", "ERR 2714 s1 c16 There is already an object named '#m1' in the database."},
	}},
	{"u1567_m2", []nameGridStep{
		{"DECLARE @x int; DECLARE @x int; CREATE TABLE #m2 (a int); CREATE TABLE #m2 (a int)", "ERR 134 s1 c15 The variable name '@x' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1567_m3", []nameGridStep{
		{"DECLARE @a int; DECLARE @a int; DECLARE @b int; DECLARE @b int", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1567_m4", []nameGridStep{
		{"CREATE TABLE #m4 (a int); CREATE TABLE #m4 (a int); CREATE TABLE #m5 (a int); CREATE TABLE #m5 (a int)", "ERR 2714 s1 c16 There is already an object named '#m4' in the database."},
	}},
	{"u1567_m5", []nameGridStep{
		{"DECLARE @t TABLE (a int); CREATE NONCLUSTERED INDEX ix ON @t (a)", "ERR 102 s1 c15 Incorrect syntax near '@t'."},
	}},
	{"u1567_m7", []nameGridStep{
		{"DECLARE @a int = 1, @b int SET @b = @a SELECT @b AS k", "ROWS[1]"},
		{"DECLARE @a int = 1, @b int IF @a = 1 SELECT 1 AS k", "ROWS[1]"},
		{"DECLARE @a int = 1, @b int WHILE @a < 0 SELECT 1 AS k", ""},
		{"DECLARE @a int = 1, @b int BEGIN SELECT @a AS k END", "ROWS[1]"},
		{"DECLARE @a int = 1, @b int PRINT @a", "INFO 0 c0 s1 1"},
		{"DECLARE @a int = 1, @b int EXEC sp_executesql N'SELECT @x AS k', N'@x int', @x = @a", "ROWS[1]"},
		{"DECLARE @a int = 1, @b int EXECUTE sp_executesql N'SELECT @x AS k', N'@x int', @x = @a", "ROWS[1]"},
		{"CREATE TABLE #m7 (a int); DECLARE @a int = 1, @b int INSERT #m7 VALUES (@a) UPDATE #m7 SET a = @a + 1 SELECT a AS k FROM #m7 DELETE FROM #m7 WHERE a = @a + 1 SELECT COUNT(*) AS n FROM #m7", "ROWS[2] | ROWS[0]"},
		{"DECLARE @m varchar(10) = 'x', @n int RAISERROR(@m, 16, 1)", "ERR 50000 s1 c16 x"},
	}},
	{"u1568_m6b", []nameGridStep{
		{"DECLARE @t TABLE (a int); DECLARE @u TABLE (a int); DROP TABLE @u; CREATE INDEX ix ON @t (a)", "ERR 102 s1 c15 Incorrect syntax near '@u'."},
	}},
	{"u1568_m9", []nameGridStep{
		{"DECLARE @a int = 1; DECLARE @b int = 2, @c int = (SELECT @b)", "ERR 137 s2 c15 Must declare the scalar variable \"@b\"."},
		{"DECLARE @a int = 1, @b int = 2; SELECT @a + @b AS s", "ROWS[3]"},
	}},
	{"u1568_m10", []nameGridStep{
		{"DECLARE @a int; SELECT @a = 1; DECLARE @b int = @a; SELECT @b AS k", "ROWS[1]"},
	}},
	{"u1569_q1", []nameGridStep{
		{"CREATE PROC dbo.t408p_q1 @a int AS DECLARE @a int", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1569_q2", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p_q2 @a int AS SELECT COALESCE(@a, 1) AS x, @a AS y", ""},
		{"EXEC dbo.t408p_q2 @a = 4", "ROWS[4|4]"},
		{"DROP PROCEDURE dbo.t408p_q2", ""},
	}},
	{"u1569_q3", []nameGridStep{
		{"DECLARE @a varchar(10) = REPLACE('x', 'y', 'z'), @b int; DECLARE @b int", "ERR 134 s1 c15 The variable name '@b' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1569_q4", []nameGridStep{
		{"DECLARE @a int = (1), @b int; DECLARE @b int", "ERR 134 s1 c15 The variable name '@b' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1569_q8", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p_q8 AS SELECT 1 AS x", ""},
		{"ALTER PROCEDURE dbo.t408p_q8 @a int AS DECLARE @a int", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
		{"EXEC dbo.t408p_q8", "ROWS[1]"},
		{"DROP PROCEDURE dbo.t408p_q8", ""},
	}},
	{"u1569_q9", []nameGridStep{
		{"CREATE TABLE #q9 (a int); INSERT INTO #q9 VALUES (1); INSERT INTO #q9 VALUES (2); SELECT a INTO #q9b FROM #q9; INSERT INTO #q9b SELECT a FROM #q9; INSERT INTO #q9b SELECT a FROM #q9; SELECT COUNT(*) AS n FROM #q9b", "ROWS[6]"},
	}},
	{"u1570_s1", []nameGridStep{
		{"DECLARE @a int = 1, @b int SELECT @a AS k", "ROWS[1]"},
		{"CREATE TABLE #s2 (a int); INSERT #s2 VALUES (1)", ""},
		{"DECLARE @a int = 1, @b int UPDATE #s2 SET a = @a + 1", ""},
		{"DECLARE @a int = 2, @b int DELETE FROM #s2 WHERE a = @a", ""},
		{"SELECT COUNT(*) AS n FROM #s2", "ROWS[0]"},
	}},
	{"u1571_oa1", []nameGridStep{
		{"CREATE OR ALTER PROCEDURE dbo.t408_oa1 @a int AS SELECT @a AS a", ""},
		{"EXEC dbo.t408_oa1 5", "ROWS[5]"},
		{"CREATE OR ALTER PROCEDURE dbo.t408_oa1 @a int, @b int AS SELECT @a + @b AS s", ""},
		{"EXEC dbo.t408_oa1 5, 6", "ROWS[11]"},
		{"ALTER PROCEDURE dbo.t408_oa1 @a int AS SELECT @a * 2 AS d", ""},
		{"EXEC dbo.t408_oa1 5", "ROWS[10]"},
		{"DROP PROCEDURE dbo.t408_oa1", ""},
	}},
	{"u1562_x9b", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p_x9b @a int = 1, @b int AS DECLARE @b int", "ERR 134 s1 c15 The variable name '@b' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1562_y1", []nameGridStep{
		{"SELECT 1 AS a INTO #y1", ""},
		{"SELECT 2 AS a INTO #y1", "ERR 2714 s6 c16 There is already an object named '#y1' in the database."},
		{"SELECT a FROM #y1", "ROWS[1]"},
	}},
	{"u1562_y2", []nameGridStep{
		{"CREATE TABLE #y2 (a int)", ""},
		{"SELECT 2 AS a INTO #y2", "ERR 2714 s6 c16 There is already an object named '#y2' in the database."},
	}},
	{"u1562_y3", []nameGridStep{
		{"SELECT 1 AS a INTO #y3", ""},
		{"CREATE TABLE #y3 (a int)", "ERR 2714 s6 c16 There is already an object named '#y3' in the database."},
	}},
	{"u1562_y4", []nameGridStep{
		{"CREATE TABLE ##y4 (a int)", ""},
		{"CREATE TABLE ##y4 (a int)", "ERR 2714 s6 c16 There is already an object named '##y4' in the database."},
		{"DROP TABLE ##y4", ""},
	}},
	{"u1562_y5", []nameGridStep{
		{"BEGIN TRAN; CREATE TABLE #y5 (a int); INSERT #y5 VALUES (1)", ""},
		{"SELECT 2 AS a INTO #y5", "ERR 2714 s6 c16 There is already an object named '#y5' in the database."},
		{"SELECT @@TRANCOUNT AS tc", "ROWS[0]"},
	}},
	{"u1556_b1", []nameGridStep{
		{"DECLARE @t TABLE (a int); INSERT @t VALUES (1); DECLARE @t TABLE (a int); SELECT COUNT(*) FROM @t", "ERR 134 s1 c15 The variable name '@t' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1556_b2", []nameGridStep{
		{"DECLARE @x int = 1; SELECT @x AS first; DECLARE @x int = 2; SELECT @x AS second", "ERR 134 s1 c15 The variable name '@x' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1556_b3", []nameGridStep{
		{"DECLARE @a int, @a int", "ERR 134 s1 c15 The variable name '@a' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1556_b4", []nameGridStep{
		{"DECLARE @t TABLE (a int); DROP TABLE @t", "ERR 102 s1 c15 Incorrect syntax near '@t'."},
	}},
	{"u1556_b5", []nameGridStep{
		{"DECLARE @t TABLE (a int); SELECT 1 AS before_drop; DROP TABLE @t; SELECT 2 AS after", "ERR 102 s1 c15 Incorrect syntax near '@t'."},
	}},
	{"u1556_b6", []nameGridStep{
		{"DECLARE @i int = 0; WHILE @i < 2 BEGIN DECLARE @y int = @i; DECLARE @tv TABLE (a int); INSERT @tv VALUES (@i); SELECT COUNT(*) AS c FROM @tv; SET @i = @i + 1 END", "ROWS[1] | ROWS[2]"},
	}},
	{"u1556_b7", []nameGridStep{
		{"DECLARE @t TABLE (a int); IF 1 = 1 BEGIN DECLARE @t TABLE (b int) END", "ERR 134 s1 c15 The variable name '@t' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1556_b8", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408p_b8 @x int AS BEGIN DECLARE @x int = 2; SELECT @x END", "ERR 134 s1 c15 The variable name '@x' has already been declared. Variable names must be unique within a query batch or stored procedure."},
		{"EXEC dbo.t408p_b8 @x = 1", "ERR 2812 s62 c16 Could not find stored procedure 'dbo.t408p_b8'."},
		{"DROP PROCEDURE IF EXISTS dbo.t408p_b8", ""},
	}},
	{"u1556_b9", []nameGridStep{
		{"EXEC('DECLARE @x int; DECLARE @x int')", "ERR 134 s1 c15 The variable name '@x' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1556_b10", []nameGridStep{
		{"DECLARE @x int; BEGIN TRY DECLARE @x int END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n END CATCH", "ERR 134 s1 c15 The variable name '@x' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1556_b11", []nameGridStep{
		{"DECLARE @X int = 1; DECLARE @x int = 2", "ERR 134 s1 c15 The variable name '@x' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1556_b12", []nameGridStep{
		{"SELECT 1 AS first; DECLARE @t TABLE (a int); DECLARE @t TABLE (a int); SELECT 2 AS second", "ERR 134 s1 c15 The variable name '@t' has already been declared. Variable names must be unique within a query batch or stored procedure."},
	}},
	{"u1556_b13", []nameGridStep{
		{"DECLARE @t TABLE (a int)", ""},
		{"DECLARE @t TABLE (a int); SELECT COUNT(*) AS c FROM @t", "ROWS[0]"},
	}},
	{"u1556_b14", []nameGridStep{
		{"DROP TABLE @t", "ERR 102 s1 c15 Incorrect syntax near '@t'."},
	}},
	{"u1556_b15", []nameGridStep{
		{"DECLARE @t TABLE (a int); DROP TABLE IF EXISTS @t", "ERR 102 s1 c15 Incorrect syntax near '@t'."},
	}},
	{"u1556_b16", []nameGridStep{
		{"DECLARE @t TABLE (a int); TRUNCATE TABLE @t", "ERR 102 s1 c15 Incorrect syntax near '@t'."},
	}},
	{"u1556_b18", []nameGridStep{
		{"DECLARE @t TABLE (a int); CREATE INDEX ix ON @t (a)", "ERR 102 s1 c15 Incorrect syntax near '@t'."},
	}},
}
