// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

// Each answer is SQL Server 2022's for the same batch of the same connection, as a driver reads it: the first row of each set of rows, the AFF n of each DONE that carries a count, INFO number class state text.
var controlGrid = []nameGridCase{
	{"f15_a1", []nameGridStep{
		{"DECLARE @i int = 0; WHILE @i < 3 BEGIN PRINT @i; SET @i += 1 END", "INFO 0 c0 s1 0 | INFO 0 c0 s1 1 | INFO 0 c0 s1 2"},
	}},
	{"f15_a2", []nameGridStep{
		{"DECLARE @i int = 5; SET @i += 2; SELECT @i AS i", "ROWS[7] | AFF 1"},
	}},
	{"f15_a3", []nameGridStep{
		{"DECLARE @i int = 5; SET @i -= 2; SET @i *= 3; SELECT @i AS i", "ROWS[9] | AFF 1"},
	}},
	{"f15_a4", []nameGridStep{
		{"DECLARE @i int = 5; SELECT @i += 2; SELECT @i AS i", "ROWS[7] | AFF 1"},
	}},
	{"f15_a5", []nameGridStep{
		{"DECLARE @i int = 5; IF @i > 1 SET @i += 2; SELECT @i AS i", "ROWS[7] | AFF 1"},
	}},
	{"f15_b3", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 1e-5 AS f", "ROWS[1e-05] | AFF 1"},
	}},
	{"f15_b4", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 1.5e+3 AS f, 2E5 AS g, 1.5E-2 AS h", "ROWS[1500|200000|0.015] | AFF 1"},
	}},
	{"f15_c1", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 1 AS a UNION ALL SELECT 2", "ROWS[1] | AFF 2"},
	}},
	{"f15_c8", []nameGridStep{
		{"DECLARE @i int = 1; WHILE @i < 3 BEGIN SELECT @i AS i UNION ALL SELECT 9; SET @i = @i + 1 END", "ROWS[1] | AFF 2 | ROWS[2] | AFF 2"},
	}},
	{"u1559_g1", []nameGridStep{
		{"CREATE PROCEDURE dbo.t8p1 AS BEGIN DECLARE @i int = 1; SET @i += 4; SELECT @i AS i END", ""},
		{"EXEC dbo.t8p1", "ROWS[5] | AFF 1"},
		{"DROP PROCEDURE dbo.t8p1", ""},
	}},
	{"u1559_g2", []nameGridStep{
		{"CREATE PROCEDURE dbo.t8p2 AS DECLARE @s varchar(10) = 'a'; SET @s += 'b'; SELECT @s AS s", ""},
		{"EXEC dbo.t8p2", "ROWS[ab] | AFF 1"},
		{"DROP PROCEDURE dbo.t8p2", ""},
	}},
	{"u1559_g3", []nameGridStep{
		{"CREATE PROCEDURE dbo.t8p3 @n int AS IF @n = 1 SELECT 1 AS a UNION ALL SELECT 2 ELSE SELECT 3 AS a", ""},
		{"EXEC dbo.t8p3 1", "ROWS[1] | AFF 2"},
		{"EXEC dbo.t8p3 2", "ROWS[3] | AFF 1"},
		{"DROP PROCEDURE dbo.t8p3", ""},
	}},
	{"u1559_g4", []nameGridStep{
		{"CREATE PROCEDURE dbo.t8p4 AS IF 1 = 1 SELECT 1.5e+3 AS f", ""},
		{"EXEC dbo.t8p4", "ROWS[1500] | AFF 1"},
		{"DROP PROCEDURE dbo.t8p4", ""},
	}},
	{"u1559_g5", []nameGridStep{
		{"EXEC('DECLARE @i int = 2; SET @i *= 5; SELECT @i AS i')", "ROWS[10] | AFF 1"},
	}},
	{"u1559_g5b", []nameGridStep{
		{"EXEC sp_executesql N'DECLARE @i int = 2; IF 1 = 1 SET @i *= 5; SELECT @i AS i UNION ALL SELECT 1'", "ROWS[10] | AFF 2"},
	}},
	{"u1559_g6", []nameGridStep{
		{"DECLARE @i int = 0, @s int = 0; WHILE @i < 4 BEGIN SET @i += 1; SET @s += @i END; SELECT @s AS s", "ROWS[10] | AFF 1"},
	}},
	{"u1559_g7", []nameGridStep{
		{"DECLARE @i int = 12, @m int = 5; SET @i &= @m; SELECT @i AS i", "ROWS[4] | AFF 1"},
	}},
	{"u1559_g8", []nameGridStep{
		{"DECLARE @s varchar(3) = 'ab'; SET @s += 'cde'; SELECT @s AS s", "ROWS[abc] | AFF 1"},
	}},
	{"u1559_g9", []nameGridStep{
		{"DECLARE @i int = 1; SET @i += NULL; SELECT @i AS i", "ROWS[NULL] | AFF 1"},
	}},
	{"u1559_g10", []nameGridStep{
		{"DECLARE @i int = 1; SET @i += (SELECT 4); SELECT @i AS i", "ROWS[5] | AFF 1"},
	}},
	{"u1559_g11", []nameGridStep{
		{"DECLARE @f float = 1.5; SET @f *= 1e+2; SELECT @f AS f", "ROWS[150] | AFF 1"},
	}},
	{"u1559_g12", []nameGridStep{
		{"DECLARE @i int = 1; SET @i += 1 SET @i += 1; SELECT @i AS i", "ROWS[3] | AFF 1"},
	}},
	{"u1559_g13", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 BEGIN TRY SET @i += 1; SET @i += 1/0 END TRY BEGIN CATCH SELECT @i AS i END CATCH", "ROWS[2] | AFF 1"},
	}},
	{"u1559_d1", []nameGridStep{
		{"DECLARE @s varchar(10) = 'a'; SET @s += 'b'; SET @s += 'c'; SELECT @s AS s", "ROWS[abc] | AFF 1"},
	}},
	{"u1559_d2", []nameGridStep{
		{"DECLARE @i int = 10; SET @i /= 2; SET @i %= 3; SELECT @i AS i", "ROWS[2] | AFF 1"},
	}},
	{"u1559_d3", []nameGridStep{
		{"DECLARE @i int = 6; SET @i &= 3; SET @i |= 8; SET @i ^= 1; SELECT @i AS i", "ROWS[11] | AFF 1"},
	}},
	{"u1559_d4", []nameGridStep{
		{"DECLARE @i int = 5; IF 1 = 1 BEGIN SET @i += 1 + 2 END; SELECT @i AS i", "ROWS[8] | AFF 1"},
	}},
	{"u1559_d5", []nameGridStep{
		{"DECLARE @i int = 1, @j int = 2; SET @i += @j * 3; SELECT @i AS i", "ROWS[7] | AFF 1"},
	}},
	{"u1559_d6", []nameGridStep{
		{"DECLARE @d decimal(5,2) = 1.5; SET @d *= 2; SELECT @d AS d", "ROWS[3.00] | AFF 1"},
	}},
	{"u1559_d7", []nameGridStep{
		{"DECLARE @i int; SET @i += 1; SELECT @i AS i", "ROWS[NULL] | AFF 1"},
	}},
	{"u1559_d8", []nameGridStep{
		{"DECLARE @i int = 1; SET @i+=1; SELECT @i AS i", "ROWS[2] | AFF 1"},
	}},
	{"u1559_d9", []nameGridStep{
		{"BEGIN TRY DECLARE @i int = 1; SET @i += 1; SELECT @i AS i END TRY BEGIN CATCH SELECT 0 AS c END CATCH", "ROWS[2] | AFF 1"},
	}},
	{"u1559_d10", []nameGridStep{
		{"DECLARE @i int = 1; WHILE @i < 5 SET @i += 2; SELECT @i AS i", "ROWS[5] | AFF 1"},
	}},
	{"u1559_d11", []nameGridStep{
		{"DECLARE @i int = 1; WHILE @i < 4 BEGIN PRINT @i; SET @i -= -1 END", "INFO 0 c0 s1 1 | INFO 0 c0 s1 2 | INFO 0 c0 s1 3"},
	}},
	{"u1559_d12", []nameGridStep{
		{"DECLARE @i int = 4; IF @i > 1 SET @i -= 1; SELECT @i AS i", "ROWS[3] | AFF 1"},
	}},
	{"u1559_d13", []nameGridStep{
		{"DECLARE @i int = 7; SET @i *= (2 + 1); SELECT @i AS i", "ROWS[21] | AFF 1"},
	}},
	{"u1559_d14", []nameGridStep{
		{"DECLARE @s varchar(10) = 'a'; IF 1 = 1 SET @s += ' = ' + 'b'; SELECT @s AS s", "ROWS[a = b] | AFF 1"},
	}},
	{"u1559_e1", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 3e0 AS a, 0.5e1 AS b, 7E+2 AS c", "ROWS[3|5|700] | AFF 1"},
	}},
	{"u1559_e2", []nameGridStep{
		{"DECLARE @e int = 3; IF 1 = 1 SELECT @e-1 AS a, 5-3 AS b, 2e+1 AS c", "ROWS[2|2|20] | AFF 1"},
	}},
	{"u1559_e3", []nameGridStep{
		{"DECLARE @i int = 1; WHILE @i < 2 BEGIN SELECT 1.5e-1 AS f; SET @i = @i + 1 END", "ROWS[0.15] | AFF 1"},
	}},
	{"u1559_f1", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 1 AS a UNION ALL SELECT 2 UNION ALL SELECT 3", "ROWS[1] | AFF 3"},
	}},
	{"u1559_f2", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 1 AS a EXCEPT SELECT 2", "ROWS[1] | AFF 1"},
	}},
	{"u1559_f3", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 1 AS a INTERSECT SELECT 1", "ROWS[1] | AFF 1"},
	}},
	{"u1559_f4", []nameGridStep{
		{"DECLARE @i int = 1; WHILE @i < 3 BEGIN SELECT @i AS i UNION SELECT 9; SET @i = @i + 1 END", "ROWS[1] | AFF 2 | ROWS[2] | AFF 2"},
	}},
	{"u1559_f5", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 1 AS a UNION ALL SELECT 2 ELSE SELECT 3 AS b", "ROWS[1] | AFF 2"},
	}},
	{"u1559_f6", []nameGridStep{
		{"DECLARE @i int = 1; BEGIN TRY SELECT 1 AS a UNION ALL SELECT 2 END TRY BEGIN CATCH SELECT 0 AS c END CATCH", "ROWS[1] | AFF 2"},
	}},
	{"u1559_f7", []nameGridStep{
		{"CREATE TABLE #p (a int)", ""},
		{"DECLARE @i int = 1; IF @i = 1 INSERT #p SELECT 5 UNION ALL SELECT 6; SELECT COUNT(*) AS c FROM #p", "AFF 2 | ROWS[2] | AFF 1"},
	}},
	{"u1559_f8", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 1 AS a UNION ALL (SELECT 2)", "ROWS[1] | AFF 2"},
	}},
	{"u1559_f9", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 2 AS a UNION ALL SELECT 1 ORDER BY a", "ROWS[1] | AFF 2"},
	}},
	{"u1559_f10", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 1 AS a UNION ALL SELECT 2; SELECT 7 AS z", "ROWS[1] | AFF 2 | ROWS[7] | AFF 1"},
	}},
	{"u1559_f11", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 SELECT 1 AS a UNION SELECT 2\nELSE SELECT 3 AS b", "ROWS[1] | AFF 2"},
	}},
	{"u1559_f12", []nameGridStep{
		{"DECLARE @i int = 1; IF @i = 1 BEGIN SELECT 1 AS a UNION ALL SELECT 2 END ELSE BEGIN SELECT 3 AS b END", "ROWS[1] | AFF 2"},
	}},
}
