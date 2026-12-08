// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

// Each answer is SQL Server 2022's for the same batch of the same connection, as a driver reads it.
var rowCountGrid = []nameGridCase{
	{"u1561_r1", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @v int = 5; SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r2", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @v int; SET @v = 5; SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r3", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @v int; SELECT @v = 5; SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r4", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @a int = 1, @b int = 2; SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r5", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @v int; SELECT @v = 1, @v = 2; SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r6", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @v int = 1; SELECT 3 AS b UNION ALL SELECT 4 UNION ALL SELECT 5; SET @v += 1; SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[3] | AFF 3 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r7", []nameGridStep{
		{"CREATE TABLE #t (a int)", ""},
		{"INSERT #t VALUES (1), (2), (3)", "AFF 3"},
		{"SELECT 1 AS z UNION ALL SELECT 2; DECLARE @v int; SELECT @v = a FROM #t; SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[3] | AFF 1"},
		{"SELECT 1 AS z UNION ALL SELECT 2; DECLARE @v int; SELECT @v = a FROM #t WHERE a > 9; SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[0] | AFF 1"},
		{"SELECT 1 AS z UNION ALL SELECT 2; DECLARE @v int = (SELECT COUNT(*) FROM #t); SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r10", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; IF 1 = 1 BEGIN DECLARE @v int = 5; SELECT @@ROWCOUNT AS n END", "ROWS[1] | AFF 2 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r11", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @i int = 0; WHILE @i < 2 BEGIN SET @i = @i + 1; SELECT @@ROWCOUNT AS n END", "ROWS[1] | AFF 2 | ROWS[1] | AFF 1 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r12", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @v int = 5", "ROWS[1] | AFF 2"},
		{"SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 1"},
	}},
	{"u1561_r13", []nameGridStep{
		{"BEGIN TRY SELECT 1 AS a UNION ALL SELECT 2; DECLARE @v int; SET @v = 5; SELECT @@ROWCOUNT AS n END TRY BEGIN CATCH SELECT 0 AS c END CATCH", "ROWS[1] | AFF 2 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r14", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @v int = 5; SELECT @v AS x; SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[5] | AFF 1 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r15", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; EXEC('DECLARE @v int = 5'); SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[1] | AFF 1"},
	}},
	{"u1561_r16", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @v int; SET @v = @@ROWCOUNT; SELECT @v AS x, @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[2|1] | AFF 1"},
	}},
	{"u1561_r17", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @t TABLE (a int); SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[2] | AFF 1"},
	}},
	{"u1561_s1", []nameGridStep{
		{"SELECT 1/0; DECLARE @v int = 5; SELECT @@ERROR AS e", "ERR 8134 s1 c16 Divide by zero error encountered. | ROWS[0] | AFF 1"},
	}},
	{"u1561_s2", []nameGridStep{
		{"SELECT 1/0; DECLARE @v int; SELECT @@ERROR AS e", "ERR 8134 s1 c16 Divide by zero error encountered. | ROWS[8134] | AFF 1"},
	}},
	{"u1561_s3", []nameGridStep{
		{"SELECT 1/0; DECLARE @v int; SET @v = 5; SELECT @@ERROR AS e", "ERR 8134 s1 c16 Divide by zero error encountered. | ROWS[0] | AFF 1"},
	}},
	{"u1561_s4", []nameGridStep{
		{"SELECT 1/0; DECLARE @v int; SELECT @v = 5; SELECT @@ERROR AS e", "ERR 8134 s1 c16 Divide by zero error encountered. | ROWS[0] | AFF 1"},
	}},
	{"u1561_s5", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; DECLARE @v int = 5, @w int = 1", "ROWS[1] | AFF 2"},
		{"SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 1"},
	}},
	{"u1561_s6", []nameGridStep{
		{"SELECT 1 AS a UNION ALL SELECT 2; EXEC('SELECT 5 AS q'); SELECT @@ROWCOUNT AS n", "ROWS[1] | AFF 2 | ROWS[5] | AFF 1 | ROWS[1] | AFF 1"},
	}},
}
