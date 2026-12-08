// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

// Each answer is SQL Server 2022's for the same batch of the same connection, as a driver reads it: ROWS[a|b;c|d], INFO number class state text, ERR number state class text; the counts of rows affected are left out.
var bindGrid = []nameGridCase{
	{"u1556_c1", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('CREATE TABLE #c (x varchar(3)); SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1556_c3", []nameGridStep{
		{"CREATE TABLE #c3 (a int)", ""},
		{"EXEC('CREATE TABLE #c3 (a int, x int); INSERT #c3 (a, x) VALUES (1, 2); SELECT a, x FROM #c3')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1556_c6", []nameGridStep{
		{"CREATE TABLE #c6 (a int)", ""},
		{"EXEC('DROP TABLE #c6; CREATE TABLE #c6 (x int); SELECT x FROM #c6')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1556_c7", []nameGridStep{
		{"CREATE TABLE #c7 (a int)", ""},
		{"EXEC('SELECT 1 AS first; CREATE TABLE #c7 (x int); SELECT x FROM #c7')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1556_c8", []nameGridStep{
		{"CREATE TABLE #c8 (a int)", ""},
		{"EXEC sp_executesql N'CREATE TABLE #c8 (x int); SELECT x FROM #c8'", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1556_c9", []nameGridStep{
		{"CREATE TABLE #c9 (a int)", ""},
		{"CREATE PROCEDURE dbo.t408p_c9 AS BEGIN CREATE TABLE #c9 (x int); SELECT x FROM #c9 END", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"EXEC dbo.t408p_c9", "ERR 2812 s62 c16 Could not find stored procedure 'dbo.t408p_c9'."},
		{"DROP PROCEDURE IF EXISTS dbo.t408p_c9", ""},
	}},
	{"u1556_c10", []nameGridStep{
		{"CREATE TABLE #c10 (a int)", ""},
		{"EXEC('CREATE TABLE #c10 (x int); INSERT #c10 (x) VALUES (1); UPDATE #c10 SET x = 2; SELECT x FROM #c10')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1556_c11", []nameGridStep{
		{"CREATE TABLE #c11 (a int)", ""},
		{"EXEC('CREATE TABLE #c11 (x int); SELECT 1 AS k WHERE EXISTS (SELECT x FROM #c11)')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1556_c13", []nameGridStep{
		{"CREATE TABLE ##c13 (a int)", ""},
		{"EXEC('CREATE TABLE ##c13 (x int); SELECT x FROM ##c13')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1556_c14", []nameGridStep{
		{"CREATE TABLE #c14 (a int)", ""},
		{"EXEC('BEGIN TRY CREATE TABLE #c14 (x int); SELECT x FROM #c14 END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n END CATCH')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1557_hg1", []nameGridStep{
		{"CREATE TABLE ##hg1 (a int)", ""},
		{"CREATE TABLE #z (a int); SELECT x FROM ##hg1", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1557_hg2", []nameGridStep{
		{"CREATE TABLE ##hg2 (a int)", ""},
		{"IF 1 = 1 BEGIN SELECT x FROM ##hg2 END", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1557_hg3", []nameGridStep{
		{"CREATE TABLE ##hg3 (a int)", ""},
		{"CREATE TABLE #z (a int); UPDATE ##hg3 SET x = 1", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1557_hg4", []nameGridStep{
		{"CREATE TABLE ##hg4 (a int)", ""},
		{"INSERT ##hg4 (a) VALUES (1); SELECT a FROM ##hg4", "ROWS[1]"},
	}},
	{"u1557_hg5", []nameGridStep{
		{"CREATE TABLE ##hg5 (a int)", ""},
		{"EXEC('CREATE TABLE ##hg5 (x int); SELECT x FROM ##hg5')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1557_hg6", []nameGridStep{
		{"CREATE TABLE ##hg6 (a int)", ""},
		{"CREATE TABLE #z (a int); INSERT #z SELECT x FROM ##hg6", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1557_hg7", []nameGridStep{
		{"CREATE TABLE ##hg7 (a int)", ""},
		{"CREATE TABLE #z (a int); SELECT x FROM [##hg7]", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1557_hg8", []nameGridStep{
		{"CREATE TABLE ##hg8 (a int)", ""},
		{"DROP TABLE ##hg8; CREATE TABLE ##hg8 (x int); SELECT x FROM ##hg8", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1557_hg9", []nameGridStep{
		{"CREATE TABLE ##hg9 (a int)", ""},
		{"CREATE TABLE #z (a int); SELECT 'x FROM ##hg9' AS s; SELECT a FROM ##hg9", "ROWS[x FROM ##hg9]"},
		{"SELECT 1 FROM #z", ""},
	}},
	{"u1557_g1", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('CREATE TABLE #c (x varchar(3)); SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g2", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g3", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('CREATE TABLE #c (a varchar(3)); INSERT #c VALUES (''abc''); SELECT a FROM #c')", "ROWS[abc]"},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g4", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g5", []nameGridStep{
		{"EXEC('CREATE TABLE #c2 (x int); SELECT x FROM #c2')", ""},
	}},
	{"u1557_g6", []nameGridStep{
		{"CREATE TABLE #c (a int, x int)", ""},
		{"EXEC('CREATE TABLE #c (x varchar(3)); SELECT x FROM #c')", ""},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g7", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT 1 AS k; CREATE TABLE #c (x int); SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g8", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT 1 AS k; DROP TABLE #c; CREATE TABLE #c (x int); SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g9", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC sp_executesql N'DROP TABLE #c; CREATE TABLE #c (x int); SELECT x FROM #c'", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g10", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); INSERT #c VALUES (1); SELECT * FROM #c')", "ROWS[1]"},
	}},
	{"u1557_g11", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); INSERT #c (x) VALUES (1)')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g12", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); UPDATE #c SET x = 2')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g13", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); DELETE FROM #c WHERE x = 1')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g14", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (a varchar(3)); SELECT a FROM #c')", ""},
	}},
	{"u1557_g15", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; SELECT x INTO #c FROM (SELECT 1 AS x) q; SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g16", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); SELECT COUNT(*) AS n FROM #c')", "ROWS[0]"},
	}},
	{"u1557_g17", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); SELECT #c.x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g18", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); SELECT t.x FROM #c t')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g19", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"CREATE PROCEDURE dbo.t408_p19 AS BEGIN DROP TABLE #c; CREATE TABLE #c (x int); SELECT x FROM #c END", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"EXEC dbo.t408_p19", "ERR 2812 s62 c16 Could not find stored procedure 'dbo.t408_p19'."},
		{"SELECT a FROM #c", ""},
		{"DROP PROCEDURE dbo.t408_p19", "ERR 3701 s5 c11 Cannot drop the procedure 'dbo.t408_p19', because it does not exist or you do not have permission."},
	}},
	{"u1557_g20", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408_p20 AS BEGIN CREATE TABLE #c (x int); SELECT x FROM #c END", ""},
		{"EXEC dbo.t408_p20", ""},
		{"DROP PROCEDURE dbo.t408_p20", ""},
	}},
	{"u1557_g21", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"CREATE PROCEDURE dbo.t408_p21 AS BEGIN SELECT x FROM #c END", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"EXEC dbo.t408_p21", "ERR 2812 s62 c16 Could not find stored procedure 'dbo.t408_p21'."},
		{"DROP PROCEDURE dbo.t408_p21", "ERR 3701 s5 c11 Cannot drop the procedure 'dbo.t408_p21', because it does not exist or you do not have permission."},
	}},
	{"u1557_g22", []nameGridStep{
		{"CREATE PROCEDURE dbo.t408_p22 AS BEGIN CREATE TABLE #c (x int); SELECT x FROM #c END", ""},
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC dbo.t408_p22", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"DROP PROCEDURE dbo.t408_p22", ""},
	}},
	{"u1557_g23", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"CREATE PROCEDURE dbo.t408_p23 AS BEGIN CREATE TABLE #c (x int); SELECT x FROM #c END", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"EXEC dbo.t408_p23", "ERR 2812 s62 c16 Could not find stored procedure 'dbo.t408_p23'."},
		{"DROP PROCEDURE dbo.t408_p23", "ERR 3701 s5 c11 Cannot drop the procedure 'dbo.t408_p23', because it does not exist or you do not have permission."},
	}},
	{"u1557_g24", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT a FROM #c; DROP TABLE #c; CREATE TABLE #c (x int); SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1557_g25", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('IF 1 = 1 SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1557_g26", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); IF 1 = 1 SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g27", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('BEGIN TRY DROP TABLE #c; CREATE TABLE #c (x int); SELECT x FROM #c END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS e END CATCH')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g28", []nameGridStep{
		{"CREATE TABLE #c (a int); CREATE TABLE #d (b int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); SELECT x FROM #c; SELECT b FROM #d')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g29", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); SELECT x FROM #c WHERE x > 0 ORDER BY x')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g30", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); SELECT * FROM #c WHERE x > 0')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1557_g31", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); SELECT a FROM #c')", "ERR 207 s1 c16 Invalid column name 'a'."},
	}},
	{"u1573_h1", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT 7 AS after", "ROWS[7]"},
	}},
	{"u1573_h2", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"BEGIN TRY SELECT x FROM #c END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS e END CATCH", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT 7 AS after", "ROWS[7]"},
	}},
	{"u1573_h3", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"BEGIN TRY SELECT 1 AS k; SELECT x FROM #c END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS e END CATCH", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT 7 AS after", "ROWS[7]"},
	}},
	{"u1573_h4", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"IF 1 = 1 SELECT 1 AS k; SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h5", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"PRINT 'a'; SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h6", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @i int = 1; WHILE @i < 2 BEGIN SELECT 5 AS w; SELECT x FROM #c; SET @i += 1 END", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h8", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; INSERT #c (a, x) VALUES (1, 2)", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h9", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; UPDATE #c SET x = 1", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h10", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; DELETE FROM #c WHERE x = 1", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h11", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT x FROM #c WHERE a = 1", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h12", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"CREATE TABLE #d (b int)", ""},
		{"SELECT 1 AS k; SELECT c.x FROM #c c JOIN #d d ON c.a = d.b", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h13", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; EXEC('SELECT x FROM #c')", "ROWS[1] | ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h14", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
	}},
	{"u1573_h15", []nameGridStep{
		{"CREATE TABLE #e (a int); SELECT 1 AS k; SELECT x FROM #e", "ROWS[1] | ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h16", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT * FROM #c WHERE x = 1", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h17", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT a FROM #c ORDER BY x", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h18", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT a FROM #c GROUP BY x", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h19", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT a FROM #c WHERE a IN (SELECT x FROM #c)", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h22", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT x FROM #c; SELECT y FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h23", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT x, y FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h24", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT TOP 1 x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h25", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT c.a FROM #c c WHERE c.x = 1", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h26", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT zz.a FROM #c", "ERR 4104 s1 c16 The multi-part identifier \"zz.a\" could not be bound."},
	}},
	{"u1573_h27", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT x INTO #n FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h28", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT * INTO #n2 FROM #c WHERE x = 1", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1573_h29", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; INSERT #c SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1574_i1", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"INSERT #c VALUES (5); SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT COUNT(*) AS n FROM #c", "ROWS[0]"},
	}},
	{"u1574_i2", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('INSERT #c VALUES (5); SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT COUNT(*) AS n FROM #c", "ROWS[0]"},
	}},
	{"u1574_i3", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"INSERT #c VALUES (5); UPDATE #c SET a = 6; SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT COUNT(*) AS n FROM #c", "ROWS[0]"},
	}},
	{"u1574_i6", []nameGridStep{
		{"DECLARE @t TABLE (a int); SELECT 1 AS k; SELECT x FROM @t", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1574_i9", []nameGridStep{
		{"CREATE TABLE #c (a int, b varchar(3))", ""},
		{"EXEC('SELECT 1 AS k; SELECT b FROM #c')", "ROWS[1]"},
	}},
	{"u1574_i10", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('CREATE TABLE #c (a int); SELECT a FROM #c')", ""},
	}},
	{"u1574_i12", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('CREATE TABLE #c2 (b int); INSERT #c2 SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1574_i13", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT a FROM #c; SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1574_i15", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT 1 AS k; SELECT #c.x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1574_i16", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('INSERT #c VALUES (1); SELECT 1 AS k; SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT COUNT(*) AS n FROM #c", "ROWS[0]"},
	}},
	{"u1574_i17", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT 1 AS k; DROP TABLE #c; SELECT 2 AS j')", "ROWS[1] | ROWS[2]"},
	}},
	{"u1574_i18", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; DROP TABLE #c; CREATE TABLE #c (x int); SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", ""},
	}},
	{"u1574_i19", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DROP TABLE #c; CREATE TABLE #c (x int); SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1574_i21", []nameGridStep{
		{"CREATE TABLE #c (a int, b int)", ""},
		{"EXEC('SELECT a, b FROM #c WHERE a IN (SELECT a FROM #c WHERE b = 1)')", ""},
	}},
	{"u1574_i22", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"CREATE TABLE #d (b int)", ""},
		{"EXEC('SELECT c.a, d.x FROM #c c, #d d')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1574_i23", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT a FROM #c UNION SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1574_i24", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('WITH q AS (SELECT x FROM #c) SELECT * FROM q')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1574_i25", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT (SELECT x FROM #c) AS v')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1574_i26", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT a FROM #c WHERE EXISTS (SELECT 1 FROM #c WHERE x = 1)')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1577_k1", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @i int = 1; SELECT 1 AS k; SELECT x FROM #c WHERE a = @i", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT 7 AS after", "ROWS[7]"},
	}},
	{"u1577_k2", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @i int = 1; IF @i = 1 SELECT 1 AS k; SELECT a FROM #c WHERE x = @i", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1577_k3", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @t TABLE (a int); SELECT 5 AS k; IF 1 = 1 SELECT x FROM @t", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1577_k4", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @i int = 0; WHILE @i < 2 BEGIN SELECT @i AS i; SELECT a FROM #c ORDER BY x; SET @i += 1 END", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1577_k5", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @v int; SELECT @v = x FROM #c; SELECT 1 AS k", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1577_k7", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"IF EXISTS (SELECT 1 FROM #c WHERE x = 1) SELECT 1 AS k", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1577_k9", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @i int = 1; INSERT #c VALUES (@i); IF @i = 1 SELECT a FROM #c WHERE a = @i", "ROWS[1]"},
	}},
	{"u1577_k11", []nameGridStep{
		{"CREATE TABLE #n (a int); INSERT #n VALUES (1); IF EXISTS (SELECT 1 FROM #n) SELECT a FROM #n", "ROWS[1]"},
	}},
	{"u1577_k12", []nameGridStep{
		{"SELECT 1 AS x INTO #m; IF 1 = 1 SELECT x FROM #m", "ROWS[1]"},
	}},
	{"u1577_k13", []nameGridStep{
		{"DECLARE @t TABLE (a int); INSERT @t VALUES (1); IF 1 = 1 SELECT a FROM @t", "ROWS[1]"},
	}},
	{"u1577_k14", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"BEGIN TRY SELECT 1 AS k; SELECT x FROM #c END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS e END CATCH", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT 7 AS after", "ROWS[7]"},
	}},
	{"u1577_k15", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"BEGIN TRY SELECT a FROM #c END TRY BEGIN CATCH SELECT x FROM #c END CATCH", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1577_k16", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('IF 1 = 1 BEGIN SELECT 1 AS k; SELECT x FROM #c END')", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT 7 AS after", "ROWS[7]"},
	}},
	{"u1577_k17", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @s varchar(20) = 'q'; SELECT @s AS s; SELECT a FROM #c WHERE a = 1 AND x = @s", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1578_m1", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('CREATE TABLE #c (x int); EXEC(''SELECT 1 AS k; SELECT x FROM #c'')')", "ROWS[1]"},
	}},
	{"u1578_m2", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SET FMTONLY ON", ""},
		{"SELECT 1 AS k; SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SET FMTONLY OFF", ""},
		{"SELECT 7 AS after", "ROWS[7]"},
	}},
	{"u1578_n1", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"CREATE PROCEDURE dbo.t408_n1 @a int AS BEGIN SELECT x FROM #c WHERE a = @a END", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"EXEC dbo.t408_n1 1", "ERR 2812 s62 c16 Could not find stored procedure 'dbo.t408_n1'."},
		{"DROP PROCEDURE dbo.t408_n1", "ERR 3701 s5 c11 Cannot drop the procedure 'dbo.t408_n1', because it does not exist or you do not have permission."},
	}},
	{"u1578_n2", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"INSERT #c VALUES (1)", ""},
		{"UPDATE #c SET a = 9; SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT a FROM #c", "ROWS[1]"},
	}},
	{"u1578_n3", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"INSERT #c VALUES (1)", ""},
		{"DELETE FROM #c; SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT COUNT(*) AS n FROM #c", "ROWS[1]"},
	}},
	{"u1578_n4", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"INSERT #c VALUES (1)", ""},
		{"UPDATE #c SET a = 9; SELECT 1 AS k", "ROWS[1]"},
		{"SELECT a FROM #c", "ROWS[9]"},
	}},
	{"u1578_k18", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @v int; SET @v = (SELECT MAX(x) FROM #c); IF 1 = 1 SELECT 1 AS k", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1578_k19", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"IF 1 = 0 SELECT 1 AS k ELSE SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1578_k20", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @i int = 0; WHILE EXISTS (SELECT 1 FROM #c WHERE x = 1) BEGIN SET @i = @i + 1 END", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1578_k21", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @v int = (SELECT MAX(x) FROM #c); IF 1 = 1 SELECT 1 AS k", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1578_e1", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"CREATE TABLE #d (a int)", ""},
		{"EXEC('DROP TABLE #d; CREATE TABLE #d (b int); SELECT a FROM #c, #d')", "ERR 209 s1 c16 Ambiguous column name 'a'."},
	}},
	{"u1578_e2", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('INSERT #c VALUES (1); SELECT zz.a FROM #c')", "ERR 4104 s1 c16 The multi-part identifier \"zz.a\" could not be bound."},
		{"SELECT COUNT(*) AS n FROM #c", "ROWS[0]"},
	}},
	{"u1578_e3", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT 1 AS k; SELECT a FROM #c; SELECT c.a FROM #c c WHERE c.a = 1')", "ROWS[1]"},
	}},
	{"u1578_e4", []nameGridStep{
		{"CREATE TABLE #c (a int, b varchar(5))", ""},
		{"EXEC('INSERT #c (a, b) VALUES (1, ''q''); UPDATE #c SET b = ''z'' WHERE a = 1; DELETE FROM #c WHERE b = ''y''; SELECT a, b FROM #c')", "ROWS[1|z]"},
	}},
	{"u1578_e5", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('SELECT * INTO #c3 FROM #c; INSERT #c3 SELECT a FROM #c; SELECT a FROM #c3')", ""},
	}},
	{"u1581_n5", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"CREATE PROCEDURE dbo.t408_n5 @a int AS SELECT x FROM #c WHERE a = @a", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"EXEC dbo.t408_n5 1", "ERR 2812 s62 c16 Could not find stored procedure 'dbo.t408_n5'."},
		{"DROP PROCEDURE dbo.t408_n5", "ERR 3701 s5 c11 Cannot drop the procedure 'dbo.t408_n5', because it does not exist or you do not have permission."},
	}},
	{"u1581_n6", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"CREATE PROCEDURE dbo.t408_n6 AS SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"EXEC dbo.t408_n6", "ERR 2812 s62 c16 Could not find stored procedure 'dbo.t408_n6'."},
		{"DROP PROCEDURE dbo.t408_n6", "ERR 3701 s5 c11 Cannot drop the procedure 'dbo.t408_n6', because it does not exist or you do not have permission."},
	}},
	{"u1581_n7", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"CREATE PROCEDURE dbo.t408_n7 AS SELECT 1 AS v", ""},
		{"ALTER PROCEDURE dbo.t408_n7 AS SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"EXEC dbo.t408_n7", "ROWS[1]"},
		{"DROP PROCEDURE dbo.t408_n7", ""},
	}},
	{"u1581_n8", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"CREATE PROCEDURE dbo.t408_n8 AS SELECT 1 AS v", ""},
		{"CREATE OR ALTER PROCEDURE dbo.t408_n8 AS SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"EXEC dbo.t408_n8", "ROWS[1]"},
		{"DROP PROCEDURE dbo.t408_n8", ""},
	}},
	{"u1581_n9", []nameGridStep{
		{"CREATE TABLE #c (a int, b int)", ""},
		{"CREATE PROC dbo.t408_n9 @p int, @q int AS SELECT 1 AS k; SELECT b FROM #c WHERE a = @p AND b = @q", ""},
		{"EXEC dbo.t408_n9 1, 2", "ROWS[1]"},
		{"DROP PROC dbo.t408_n9", ""},
	}},
	{"u1581_w1", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); SELECT x INTO #n FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1581_w2", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); WITH q AS (SELECT x FROM #c) SELECT * FROM q')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1581_w3", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); CREATE TABLE #d2 (x int); INSERT #d2 SELECT x FROM #c')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1581_w4", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); INSERT INTO #c (x) VALUES (1)')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1581_w5", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); INSERT #c (x) VALUES (1); SELECT 1 AS k')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1581_v1", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; DECLARE @v int = (SELECT MAX(x) FROM #c); IF 1 = 1 SELECT 2 AS j", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1581_v2", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @v int; SELECT 1 AS k; SET @v = (SELECT MAX(x) FROM #c); IF 1 = 1 SELECT 2 AS j", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1581_v3", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; IF EXISTS (SELECT 1 FROM #c WHERE x = 1) SELECT 2 AS j", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1581_v4", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; IF 1 = 1 SELECT 2 AS j ELSE SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1581_v5", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; WHILE EXISTS (SELECT 1 FROM #c WHERE x = 1) BEGIN SELECT 2 AS j END", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1581_v6", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"DECLARE @v int; SELECT 1 AS k; IF 1 = 1 SELECT @v = x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1581_v7", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('DROP TABLE #c; CREATE TABLE #c (x int); DECLARE @v int = (SELECT MAX(x) FROM #c); IF 1 = 1 SELECT 2 AS j')", "ERR 207 s1 c16 Invalid column name 'x'."},
	}},
	{"u1582_w6", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('CREATE TABLE #d3 (x int); INSERT #d3 (x) VALUES (1); SELECT x FROM #d3')", "ROWS[1]"},
	}},
	{"u1582_w7", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"EXEC('CREATE TABLE #d4 (x int); INSERT #d4 (x) SELECT a FROM #c; INSERT INTO #d4 (x) SELECT a FROM #c; SELECT x FROM #d4')", ""},
	}},
	{"u1576_j1", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"BEGIN TRAN", ""},
		{"SET XACT_ABORT ON", ""},
		{"SELECT 1 AS k; SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT @@TRANCOUNT AS tc, XACT_STATE() AS xs", "ROWS[0|0]"},
	}},
	{"u1576_j2", []nameGridStep{
		{"BEGIN TRAN", ""},
		{"SET XACT_ABORT ON", ""},
		{"CREATE TABLE #n (a int); SELECT 1 AS k; SELECT x FROM #n", "ROWS[1] | ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT @@TRANCOUNT AS tc, XACT_STATE() AS xs", "ROWS[0|0]"},
	}},
	{"u1576_j3", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"BEGIN TRAN", ""},
		{"SELECT 1 AS k; SELECT x FROM #c", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT @@TRANCOUNT AS tc, XACT_STATE() AS xs", "ROWS[1|1]"},
	}},
	{"u1576_j4", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"BEGIN TRAN", ""},
		{"EXEC('SELECT 1 AS k; SELECT x FROM #c'); SELECT 9 AS after", "ERR 207 s1 c16 Invalid column name 'x'. | ROWS[9]"},
		{"SELECT @@TRANCOUNT AS tc, XACT_STATE() AS xs", "ROWS[1|1]"},
	}},
	{"u1576_j5", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"BEGIN TRAN", ""},
		{"SET XACT_ABORT ON", ""},
		{"EXEC('SELECT 1 AS k; SELECT x FROM #c'); SELECT 9 AS after", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT @@TRANCOUNT AS tc, XACT_STATE() AS xs", "ROWS[0|0]"},
	}},
	{"u1576_j6", []nameGridStep{
		{"CREATE TABLE #c (a int)", ""},
		{"SELECT 1 AS k; SELECT x FROM #c; SELECT @@ERROR AS e", "ERR 207 s1 c16 Invalid column name 'x'."},
		{"SELECT @@ERROR AS e2", "ROWS[207]"},
	}},
}
