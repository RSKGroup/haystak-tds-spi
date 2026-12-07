// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"fmt"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// EXEC of text kept in a variable, or built from variables with +, answers what SQL Server 2022 answers (1511).
func TestExecDynamicText(t *testing.T) {
	for _, c := range []struct{ sql, want string }{
		{"EXEC (N'SELECT 1')", "[[[1]]]"},
		{"EXEC(N'SELECT 1 AS a')", "[[[1]]]"},
		{"EXECUTE (N'SELECT 2')", "[[[2]]]"},
		{"EXEC ('SELECT 4')", "[[[4]]]"},
		{"EXEC (N'SELECT ' + N'5')", "[[[5]]]"},
		{"EXEC ('SELECT ' + '6' + ' AS six')", "[[[6]]]"},
		{"DECLARE @s nvarchar(50) = N'SELECT 7'; EXEC (@s)", "[[[7]]]"},
		{"DECLARE @s varchar(50) = 'SELECT 7'; EXEC (@s)", "[[[7]]]"},
		{"DECLARE @s nvarchar(50); SET @s = N'SELECT 8'; EXEC (@s)", "[[[8]]]"},
		{"DECLARE @a nvarchar(20) = N'SELECT ', @b nvarchar(20) = N'5'; EXEC (@a + @b)", "[[[5]]]"},
		{"DECLARE @a nvarchar(20) = N'SELECT ', @b nvarchar(20) = N'6'; EXEC (@a + @b + N' AS z')", "[[[6]]]"},
		{"DECLARE @v nvarchar(10) = N'6'; EXEC (N'SELECT ' + @v)", "[[[6]]]"},
		{"DECLARE @a varchar(20) = 'SELECT ', @b nvarchar(20) = N'9'; EXEC (@a + @b)", "[[[9]]]"},
		{"DECLARE @t sysname = N'depts', @s nvarchar(200); SET @s = N'SELECT COUNT(*) AS n FROM ' + QUOTENAME(@t); EXEC (@s)", "[[[3]]]"},
		{"DECLARE @t sysname = N'users'; DECLARE @s nvarchar(200) = N'SELECT COUNT(*) AS n FROM ' + QUOTENAME(@t); EXEC (@s)", "[[[2]]]"},
		{"DECLARE @s nvarchar(100) = N'SELECT ''a'', ''b'''; EXEC (@s)", "[[[a b]]]"},
		{"DECLARE @s nvarchar(100) = N'SELECT ' + N'4'; EXEC sp_executesql @s", "[[[4]]]"},
		{"DECLARE @s nvarchar(100); SET @s = N'SELECT ' + N'4'; EXEC sp_executesql @s", "[[[4]]]"},
		{"DECLARE @s nvarchar(100) = N'SELECT 5'; EXEC sp_executesql @stmt = @s", "[[[5]]]"},
		{"DECLARE @s nvarchar(100) = N'SELECT @x + 1'; DECLARE @v int = 41; EXEC sp_executesql @s, N'@x int', @x = @v", "[[[42]]]"},
		{"DECLARE @s nvarchar(100) = N'SELECT @x + 1'; EXEC sp_executesql @s, N'@x int', @x = 41", "[[[42]]]"},
		{"DECLARE @n int = 1 + 2; EXEC sp_executesql N'SELECT @x', N'@x int', @x = @n", "[[[3]]]"},
		{"DECLARE @p nvarchar(50) = N'@x int'; DECLARE @n int = 5; EXEC sp_executesql N'SELECT @x * 2', @p, @x = @n", "[[[10]]]"},
		{"DECLARE @p nvarchar(50) = N'@x int, @y int'; DECLARE @n int = 2; EXEC sp_executesql N'SELECT @x + @y', @p, @x = @n, @y = 5", "[[[7]]]"},
		{"DECLARE @s nvarchar(100) = N'SELECT 3 AS x'; IF 1 = 1 EXEC (@s)", "[[[3]]]"},
		{"DECLARE @s nvarchar(100) = N'SELECT ' + N'4'; IF 1 = 1 EXEC sp_executesql @s", "[[[4]]]"},
		{"DECLARE @s nvarchar(10) = NULL; EXEC (@s)", "[]"},
		{"EXEC ('')", "[]"},
		{"CREATE TABLE #t (a int); INSERT #t VALUES (1); EXEC (N'SELECT a FROM #t')", "[[[1]]]"},
		{"CREATE TABLE #t (a int); INSERT #t VALUES (1); DECLARE @s nvarchar(50) = N'SELECT a FROM #t'; EXEC (@s)", "[[[1]]]"},
		{"CREATE TABLE #t (a int); INSERT #t VALUES (1); EXEC sp_executesql N'SELECT a FROM #t'", "[[[1]]]"},
		{"EXEC (N'CREATE TABLE #u (a int); INSERT #u VALUES (2); SELECT a FROM #u')", "[[[2]]]"},
		{"SET ARITHABORT OFF; SET ANSI_WARNINGS OFF; EXEC (N'SELECT 1/0 AS a')", "[[[<nil>]]]"},
		{"SET ARITHABORT OFF; SET ANSI_WARNINGS OFF; EXEC sp_executesql N'SELECT 1/0 AS a'", "[[[<nil>]]]"},
		{"DECLARE @d decimal(10,2) = 1.5; EXEC sp_executesql N'SELECT @x AS v', N'@x decimal(10,2)', @x = @d", "[[[1.50]]]"},
		{"DECLARE @f bit = 1; EXEC sp_executesql N'SELECT @x AS v', N'@x bit', @x = @f", "[[[1]]]"},
		{"DECLARE @d datetime = '2026-01-02'; EXEC sp_executesql N'SELECT @x AS v', N'@x datetime', @x = @d", "[[[2026-01-02 00:00:00.000]]]"},
		{"DECLARE @t nvarchar(20) = N'ab'; EXEC sp_executesql N'SELECT LEN(@x) AS v', N'@x nvarchar(20)', @x = @t", "[[[2]]]"},
		{"DECLARE @n int = NULL; EXEC sp_executesql N'SELECT ISNULL(@x, -1) AS v', N'@x int', @x = @n", "[[[-1]]]"},
		{"EXEC (N'SELECT 1 AS a; SELECT 2 AS b')", "[[[1]] [[2]]]"},
		{"EXEC sp_executesql N'SELECT 1 AS a; SELECT 2 AS b'", "[[[1]] [[2]]]"},
		{"EXEC (N'DECLARE @i int = 5; SELECT @i')", "[[[5]]]"},
		{"EXEC ('SET NOCOUNT ON; SELECT 3')", "[[[3]]]"},
		{"EXEC sp_executesql N'DECLARE @x int = 1; SELECT @x'", "[[[1]]]"},
		{"EXEC sp_executesql N'SET NOCOUNT ON; SELECT COUNT(*) AS n FROM depts WHERE 1 = @i', N'@i int', @i = 1", "[[[3]]]"},
		{"DECLARE @s nvarchar(100) = N'DECLARE @i int = 6; SELECT @i AS i'; EXEC sp_executesql @s", "[[[6]]]"},
		{"EXEC ('CREATE TABLE dbo.tdyn (a int)'); SELECT COUNT(*) FROM dbo.tdyn", "[[[0]]]"},
	} {
		s := engine.NewSession(inmem.New(), "master")
		sets, err := runBatch(s, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := fmt.Sprint(sets); got != c.want {
			t.Errorf("%s = %s; want %s", c.sql, got, c.want)
		}
	}
}

func TestExecDynamicTextOfAProcedure(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	for _, sql := range []string{
		"CREATE PROCEDURE dbo.pEcho @n int AS SELECT @n AS n",
		"CREATE PROCEDURE dbo.pDyn @t sysname AS DECLARE @s nvarchar(200) = N'SELECT COUNT(*) AS n FROM ' + QUOTENAME(@t); EXEC (@s)",
	} {
		if _, err := runBatch(s, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, c := range []struct{ sql, want string }{
		{"DECLARE @k int = 2 + 3; EXEC dbo.pEcho @k", "[[[5]]]"},
		{"DECLARE @k int = 2 + 3; EXEC dbo.pEcho @n = @k", "[[[5]]]"},
		{"EXEC dbo.pDyn 'depts'", "[[[3]]]"},
		{"DECLARE @t sysname = N'users'; EXEC dbo.pDyn @t", "[[[2]]]"},
	} {
		sets, err := runBatch(s, c.sql)
		if err != nil || fmt.Sprint(sets) != c.want {
			t.Errorf("%s = %v, %v; want %s", c.sql, sets, err, c.want)
		}
	}
}

// An unknown procedure is Msg 2812 under the name as it was written, brackets left off.
func TestExecOfAnUnknownProcedureIsMsg2812(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	for sql, name := range map[string]string{
		"EXEC dbo.nosuchproc":                        "dbo.nosuchproc",
		"EXEC nosuchproc":                            "nosuchproc",
		"EXEC [dbo].[nosuchproc] 1, 'a'":             "dbo.nosuchproc",
		"EXECUTE foo.nosuchproc @x = 1":              "foo.nosuchproc",
		"DECLARE @k int = 2 + 3; EXEC nosuchproc @k": "nosuchproc",
	} {
		_, err := runBatch(s, sql)
		n, ok := err.(numbered)
		st, _ := err.(interface{ SQLState() uint8 })
		want := "Could not find stored procedure '" + name + "'."
		if err == nil || !ok || st == nil || n.SQLNumber() != 2812 || st.SQLState() != 62 || err.Error() != want {
			t.Errorf("%s answers %v; SQL Server answers Msg 2812 %q", sql, err, want)
		}
	}
}
