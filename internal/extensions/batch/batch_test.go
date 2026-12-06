// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"errors"
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"simple int", `declare @loanId int = 1; SELECT id FROM t WHERE id = @loanId`, "SELECT id FROM t WHERE id = CAST((1) AS int)"},
		{"string literal untouched", `declare @x int = 5; SELECT '@x' AS a, id FROM t WHERE id = @x`, "SELECT '@x' AS a, id FROM t WHERE id = CAST((5) AS int)"},
		{"multi declare", `declare @a int = 1, @b int = 2; SELECT @a, @b`, "SELECT CAST((1) AS int), CAST((2) AS int)"},
		{"string value", `declare @n varchar(50) = 'Acme'; SELECT name FROM t WHERE name = @n`, "SELECT name FROM t WHERE name = 'Acme'"},
		{"no vars passthrough", `SELECT 1`, "SELECT 1"},
	}
	for _, c := range cases {
		got, err := Resolve(c.in)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if strings.TrimSpace(got) != c.want {
			t.Errorf("%s:\n  got  %q\n  want %q", c.name, strings.TrimSpace(got), c.want)
		}
	}
}

func TestResolveComments(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"line comment before DECLARE", "DECLARE @x int = 1; -- a\nDECLARE @y int = 2;\nSELECT @x + @y AS z", "SELECT CAST((1) AS int) + CAST((2) AS int) AS z"},
		{"block comment before DECLARE", "DECLARE @x int = 1; /* a */ DECLARE @y int = 2; SELECT @y", "SELECT CAST((2) AS int)"},
		{"apostrophe in a comment", "DECLARE @n int = 7; /* the user's id; */ SELECT @n AS a -- it's\n", "SELECT CAST((7) AS int) AS a -- it's"},
		{"variable in a comment", "DECLARE @n int = 7; SELECT @n /* @n */", "SELECT CAST((7) AS int) /* @n */"},
		{"comment after the value", "DECLARE @n int = 7 /* seven */; SELECT @n", "SELECT CAST((7) AS int)"},
		{"nested block comment", "DECLARE @n int = 7; /* a /* b; */ c; */ SELECT @n", "SELECT CAST((7) AS int)"},
	}
	for _, c := range cases {
		got, err := Resolve(c.in)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if strings.TrimSpace(got) != c.want {
			t.Errorf("%s:\n  got  %q\n  want %q", c.name, strings.TrimSpace(got), c.want)
		}
	}
}

func TestSplitComments(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"SELECT 1 AS x /* a; b */", []string{"SELECT 1 AS x /* a; b */"}},
		{"SELECT 1 AS x -- a; b", []string{"SELECT 1 AS x -- a; b"}},
		{"SELECT 1 -- a\n;\nSELECT 2", []string{"SELECT 1 -- a", "SELECT 2"}},
		{"-- lead\nSELECT ';' AS s; /* x */ SELECT [a;b] FROM t", []string{"SELECT ';' AS s", "SELECT [a;b] FROM t"}},
		{"/* only */ ; -- only", nil},
	}
	for _, c := range cases {
		got := Split(c.in)
		if strings.Join(got, "|") != strings.Join(c.want, "|") || len(got) != len(c.want) {
			t.Errorf("Split(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSplitWithoutSemicolons(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"DECLARE @x int = 1 SELECT @x", []string{"DECLARE @x int = 1", "SELECT @x"}},
		{"DECLARE @x int = 1\nDECLARE @y int = 2\nSELECT @x + @y", []string{"DECLARE @x int = 1", "DECLARE @y int = 2", "SELECT @x + @y"}},
		{"DECLARE @x int = CASE WHEN 1 = 1 THEN (SELECT 1) ELSE 2 END SELECT @x", []string{"DECLARE @x int = CASE WHEN 1 = 1 THEN (SELECT 1) ELSE 2 END", "SELECT @x"}},
		{"DECLARE @s varchar(20) = 'SELECT x' -- SET y\nSELECT @s", []string{"DECLARE @s varchar(20) = 'SELECT x' -- SET y", "SELECT @s"}},
		{"SET NOCOUNT ON\nSELECT 1", []string{"SET NOCOUNT ON", "SELECT 1"}},
		{"USE [db one] SELECT 1", []string{"USE [db one]", "SELECT 1"}},
		{"SELECT 1 SELECT 2", []string{"SELECT 1", "SELECT 2"}},
		{"SELECT 1 UNION ALL SELECT 2 UNION /* x */ SELECT 3", []string{"SELECT 1 UNION ALL SELECT 2 UNION /* x */ SELECT 3"}},
		{"WITH c AS (SELECT 1 AS a) SELECT a FROM c", []string{"WITH c AS (SELECT 1 AS a) SELECT a FROM c"}},
		{"WITH c AS (SELECT 1 AS a) SELECT a FROM c SELECT 2", []string{"WITH c AS (SELECT 1 AS a) SELECT a FROM c", "SELECT 2"}},
		{"SELECT TOP 1 WITH TIES a FROM t WITH (NOLOCK) ORDER BY a", []string{"SELECT TOP 1 WITH TIES a FROM t WITH (NOLOCK) ORDER BY a"}},
		{"UPDATE t SET a = 1 WHERE b = 2 DECLARE @x int = 1", []string{"UPDATE t SET a = 1 WHERE b = 2", "DECLARE @x int = 1"}},
		{"INSERT INTO t SELECT a FROM u WHERE a IN (SELECT b FROM v)", []string{"INSERT INTO t SELECT a FROM u WHERE a IN (SELECT b FROM v)"}},
		{"CREATE PROCEDURE p AS DECLARE @x int = 1 SELECT @x", []string{"CREATE PROCEDURE p AS DECLARE @x int = 1 SELECT @x"}},
		{"EXEC p @a = 1 SELECT 2", []string{"EXEC p @a = 1", "SELECT 2"}},
		{"INSERT INTO t VALUES (1), (2) SELECT a FROM t", []string{"INSERT INTO t VALUES (1), (2)", "SELECT a FROM t"}},
		{"INSERT INTO t (a) SELECT b FROM u", []string{"INSERT INTO t (a) SELECT b FROM u"}},
	}
	for _, c := range cases {
		got := Split(c.in)
		if strings.Join(got, "|") != strings.Join(c.want, "|") || len(got) != len(c.want) {
			t.Errorf("Split(%q)\n  = %q\n  want %q", c.in, got, c.want)
		}
	}
	got, err := Resolve("DECLARE @x int = 1\nDECLARE @y int = 2\nSELECT @x + @y AS z")
	if err != nil || strings.TrimSpace(got) != "SELECT CAST((1) AS int) + CAST((2) AS int) AS z" {
		t.Errorf("Resolve without semicolons = %q, %v", got, err)
	}
}

func TestResolveFitsDeclaredTextTypes(t *testing.T) {
	cases := []struct{ in, want string }{
		{"DECLARE @x varchar = 'abc'; SELECT @x", "SELECT 'a'"},
		{"DECLARE @x nvarchar(2) = N'it''s'; SELECT @x", "SELECT N'it'"},
		{"DECLARE @x char(3) = 'a'; SELECT @x", "SELECT 'a  '"},
		{"DECLARE @x varchar(2) = 12345; SELECT @x", "SELECT '*'"},
		{"DECLARE @x varchar(3) = UPPER(@y); SELECT @x", "SELECT CAST((UPPER(@y)) AS varchar(3))"},
		{"DECLARE @x varchar(1); SET @x = 'zz'; SELECT @x", "SELECT 'z'"},
		{"DECLARE @x varchar(max) = 'abc'; SELECT @x", "SELECT 'abc'"},
		{"DECLARE @n int = 12345; SELECT @n", "SELECT CAST((12345) AS int)"},
		{"DECLARE @x varchar(3) = NULL; SELECT @x", "SELECT CAST(NULL AS varchar(3))"},
		{"DECLARE @x int = NULL; SELECT @x", "SELECT CAST(NULL AS int)"},
		{"DECLARE @x decimal(10,2); SELECT @x", "SELECT CAST(NULL AS decimal(10,2))"},
		{"DECLARE @x int = 5; SET @x = NULL; SELECT @x", "SELECT CAST(NULL AS int)"},
		{"DECLARE @t TABLE (a int); SELECT 1", "CREATE TABLE [#@t] (a int)\n;\nSELECT 1"},
		{"DECLARE @g uniqueidentifier = '6f9619ff-8b86-d011-b42d-00c04fc964ff'; SELECT @g", "SELECT CAST(('6f9619ff-8b86-d011-b42d-00c04fc964ff') AS uniqueidentifier)"},
		{"DECLARE @g uniqueidentifier; SELECT @g", "SELECT CAST(NULL AS uniqueidentifier)"},
		{"DECLARE @g uniqueidentifier = NULL; SET @g = '6f9619ff-8b86-d011-b42d-00c04fc964ff'; SELECT @g", "SELECT CAST(('6f9619ff-8b86-d011-b42d-00c04fc964ff') AS uniqueidentifier)"},
		{"DECLARE @r real = 0.1; SELECT @r", "SELECT CAST((0.1) AS real)"},
		{"DECLARE @r REAL; SELECT @r", "SELECT CAST(NULL AS REAL)"},
		{"DECLARE @r real = NULL; SET @r = 1234.5678; SELECT @r + 1", "SELECT CAST((1234.5678) AS real) + 1"},
		{"DECLARE @f float = 0.1; SELECT @f", "SELECT CAST((0.1) AS float)"},
		{"DECLARE @d decimal(10,2) = 2.505; SELECT @d", "SELECT CAST((2.505) AS decimal(10,2))"},
		{"DECLARE @n numeric(5,1) = 2.5; SELECT @n + 1", "SELECT CAST((2.5) AS numeric(5,1)) + 1"},
		{"DECLARE @d decimal = 2; SELECT @d", "SELECT CAST((2) AS decimal)"},
		{"DECLARE @m money = 2.50; SELECT @m", "SELECT CAST((2.50) AS money)"},
		{"DECLARE @m smallmoney = -2.50; SELECT @m", "SELECT CAST((-2.50) AS smallmoney)"},
		{"DECLARE @d decimal(10,2); SELECT @d", "SELECT CAST(NULL AS decimal(10,2))"},
		{"DECLARE @d decimal(10,2) = 1; SET @d = @d + 1.5; SELECT @d", "SELECT CAST((CAST((1) AS decimal(10,2)) + 1.5) AS decimal(10,2))"},
		{"DECLARE @i int = 12345; SELECT @i", "SELECT CAST((12345) AS int)"},
		{"DECLARE @b bigint = 5; SELECT @b", "SELECT CAST((5) AS bigint)"},
	}
	for _, c := range cases {
		got, err := Resolve(c.in)
		if err != nil || strings.TrimSpace(got) != c.want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}

func TestResolveReadsABitAndADateVariableAsItsType(t *testing.T) {
	cases := []struct{ in, want string }{
		{"DECLARE @b bit = 1; SELECT @b", "SELECT CAST((1) AS bit)"},
		{"DECLARE @d date = '2026-03-06'; SELECT @d", "SELECT CAST(('2026-03-06') AS date)"},
		{"DECLARE @t time(3) = '12:30:45.123'; SELECT @t", "SELECT CAST(('12:30:45.123') AS time(3))"},
		{"DECLARE @t datetime = '2026-03-06 12:00'; SELECT @t", "SELECT CAST(('2026-03-06 12:00') AS datetime)"},
		{"DECLARE @t datetime2(4) = '2026-03-06'; SELECT @t", "SELECT CAST(('2026-03-06') AS datetime2(4))"},
		{"DECLARE @t smalldatetime = '2026-03-06'; SELECT @t + 1", "SELECT CAST(('2026-03-06') AS smalldatetime) + 1"},
		{"DECLARE @t datetimeoffset = '2026-03-06 12:00 +02:00'; SELECT @t", "SELECT CAST(('2026-03-06 12:00 +02:00') AS datetimeoffset)"},
		{"DECLARE @t datetime = NULL; SET @t = '2026-03-06'; SELECT @t", "SELECT CAST(('2026-03-06') AS datetime)"},
		{"DECLARE @t datetime; SELECT @t", "SELECT CAST(NULL AS datetime)"},
		{"DECLARE @b bit; SELECT @b", "SELECT CAST(NULL AS bit)"},
		{"DECLARE @n smallint = 7; SELECT @n", "SELECT CAST((7) AS smallint)"},
	}
	for _, c := range cases {
		got, err := Resolve(c.in)
		if err != nil || strings.TrimSpace(got) != c.want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}

func TestSplitAfterUpdateAndMerge(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"UPDATE t SET a = 1 SET NOCOUNT ON", []string{"UPDATE t SET a = 1", "SET NOCOUNT ON"}},
		{"UPDATE t SET a = 1, b = 2 WHERE c IN (SELECT d FROM u) SET XACT_ABORT ON", []string{"UPDATE t SET a = 1, b = 2 WHERE c IN (SELECT d FROM u)", "SET XACT_ABORT ON"}},
		{"UPDATE t SET a = 1 SELECT @@ROWCOUNT", []string{"UPDATE t SET a = 1", "SELECT @@ROWCOUNT"}},
		{"UPDATE t WITH (ROWLOCK) SET a = 1 WHERE b = 2", []string{"UPDATE t WITH (ROWLOCK) SET a = 1 WHERE b = 2"}},
		{"UPDATE t SET nocount = 1", []string{"UPDATE t SET nocount = 1"}},
		{"WITH c AS (SELECT 1 AS a) UPDATE c SET a = 2 SET NOCOUNT OFF", []string{"WITH c AS (SELECT 1 AS a) UPDATE c SET a = 2", "SET NOCOUNT OFF"}},
		{"DELETE FROM t WHERE a = 1 SET ROWCOUNT 0", []string{"DELETE FROM t WHERE a = 1", "SET ROWCOUNT 0"}},
		{"SET DATEFORMAT dmy UPDATE t SET a = 1", []string{"SET DATEFORMAT dmy", "UPDATE t SET a = 1"}},
		{"MERGE t USING u ON t.a = u.a WHEN MATCHED THEN UPDATE SET b = u.b WHEN NOT MATCHED THEN INSERT (a) VALUES (u.a) SET NOCOUNT ON",
			[]string{"MERGE t USING u ON t.a = u.a WHEN MATCHED THEN UPDATE SET b = u.b WHEN NOT MATCHED THEN INSERT (a) VALUES (u.a)", "SET NOCOUNT ON"}},
		{"MERGE t USING (SELECT a FROM u) s ON t.a = s.a WHEN MATCHED THEN DELETE SET TRANSACTION ISOLATION LEVEL READ COMMITTED",
			[]string{"MERGE t USING (SELECT a FROM u) s ON t.a = s.a WHEN MATCHED THEN DELETE", "SET TRANSACTION ISOLATION LEVEL READ COMMITTED"}},
		{"INSERT INTO t (a) EXEC p", []string{"INSERT INTO t (a) EXEC p"}},
	}
	for _, c := range cases {
		got := Split(c.in)
		if strings.Join(got, "|") != strings.Join(c.want, "|") || len(got) != len(c.want) {
			t.Errorf("Split(%q)\n  = %q\n  want %q", c.in, got, c.want)
		}
	}
}

func TestAParenthesizedQueryAfterAnOperandStartsAStatement(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"SELECT 1 (SELECT 2)", []string{"SELECT 1", "(SELECT 2)"}},
		{"SELECT id FROM T WHERE id = 1 (SELECT 2)", []string{"SELECT id FROM T WHERE id = 1", "(SELECT 2)"}},
		{"(SELECT 1) SELECT 2", []string{"(SELECT 1)", "SELECT 2"}},
		{"(SELECT 1) (SELECT 2) (SELECT 3)", []string{"(SELECT 1)", "(SELECT 2)", "(SELECT 3)"}},
		{"SELECT 1 AS a 1 (SELECT 2) 3", []string{"SELECT 1 AS a 1", "(SELECT 2) 3"}},
		{"WITH c AS (SELECT 1 AS a) SELECT 1 (SELECT 2)", []string{"WITH c AS (SELECT 1 AS a) SELECT 1", "(SELECT 2)"}},
		{"SELECT a FROM t UNION (SELECT b FROM u)", []string{"SELECT a FROM t UNION (SELECT b FROM u)"}},
		{"SELECT * FROM T WHERE id IN ((SELECT 1))", []string{"SELECT * FROM T WHERE id IN ((SELECT 1))"}},
		{"INSERT INTO t (a) (SELECT b FROM u)", []string{"INSERT INTO t (a) (SELECT b FROM u)"}},
		{"SELECT 1; SELECT 2 (SELECT 3)", []string{"SELECT 1", "SELECT 2", "(SELECT 3)"}},
		{"SELECT 1 SELECT 2 (SELECT 3)", []string{"SELECT 1", "SELECT 2", "(SELECT 3)"}},
		{"SELECT 1 AS \"1 (SELECT 2)\" FROM T", []string{"SELECT 1 AS \"1 (SELECT 2)\" FROM T"}},
	}
	for _, c := range cases {
		got := Split(c.in)
		if strings.Join(got, "|") != strings.Join(c.want, "|") || len(got) != len(c.want) {
			t.Errorf("Split(%q)\n  = %q\n  want %q", c.in, got, c.want)
		}
	}
}

func TestAWithListIsNotEndedByTheParenthesizedQueryThatFollowsIt(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"WITH c AS (SELECT 1 AS a) (SELECT * FROM c)", []string{"WITH c AS (SELECT 1 AS a) (SELECT * FROM c)"}},
		{"WITH c AS (SELECT 1 AS a), d AS (SELECT 2 AS b) (SELECT * FROM c)", []string{"WITH c AS (SELECT 1 AS a), d AS (SELECT 2 AS b) (SELECT * FROM c)"}},
		{"WITH c (a) AS (SELECT 1 AS a), d (b) AS (SELECT 2 AS b) (SELECT * FROM c)", []string{"WITH c (a) AS (SELECT 1 AS a), d (b) AS (SELECT 2 AS b) (SELECT * FROM c)"}},
		{"WITH c AS (SELECT 1 AS a) (SELECT 1) UNION (SELECT 2)", []string{"WITH c AS (SELECT 1 AS a) (SELECT 1) UNION (SELECT 2)"}},
		{"WITH c AS (SELECT 1 AS a) (SELECT 1) (SELECT 2)", []string{"WITH c AS (SELECT 1 AS a) (SELECT 1)", "(SELECT 2)"}},
	}
	for _, c := range cases {
		got := Split(c.in)
		if strings.Join(got, "|") != strings.Join(c.want, "|") || len(got) != len(c.want) {
			t.Errorf("Split(%q)\n  = %q\n  want %q", c.in, got, c.want)
		}
	}
}

func TestResolveWritesAnExpressionOrNegativeValueInParentheses(t *testing.T) {
	cases := []struct{ in, want string }{
		{"DECLARE @v int = 1 + 2; SELECT @v * 2", "SELECT CAST((1 + 2) AS int) * 2"},
		{"DECLARE @v int = 1 + 2; SELECT 10 - @v", "SELECT 10 - CAST((1 + 2) AS int)"},
		{"DECLARE @v int = -5; SELECT 1-@v", "SELECT 1-CAST((-5) AS int)"},
		{"DECLARE @n int = (SELECT MAX(id) FROM T); SELECT @n + 1", "SELECT CAST(((SELECT MAX(id) FROM T)) AS int) + 1"},
		{"DECLARE @v int = 7; SELECT @v AS a, @v + 1 AS b", "SELECT CAST((7) AS int) AS a, CAST((7) AS int) + 1 AS b"},
		{"DECLARE @n int = 3; SELECT TOP (@n) id FROM T", "SELECT TOP (CAST((3) AS int)) id FROM T"},
		{"DECLARE @n int = 2 SELECT @n * 3", "SELECT CAST((2) AS int) * 3"},
	}
	for _, c := range cases {
		got, err := Resolve(c.in)
		if err != nil || strings.TrimSpace(got) != c.want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}

func TestResolveReadsTheVariablesOfAnInitializerAndASet(t *testing.T) {
	cases := []struct{ in, want string }{
		{"DECLARE @v int = 5; DECLARE @w int = @v * 2; SELECT @w", "SELECT CAST((CAST((5) AS int) * 2) AS int)"},
		{"DECLARE @a int = 1; SET @a = @a + 5; SELECT @a", "SELECT CAST((CAST((1) AS int) + 5) AS int)"},
		{"DECLARE @a int = 1; DECLARE @b int; SET @b = @a + 1; SELECT @b", "SELECT CAST((CAST((1) AS int) + 1) AS int)"},
		{"DECLARE @a real = 0.1; DECLARE @b real = @a * 2; SELECT CAST(@b AS float)", "SELECT CAST(CAST((CAST((0.1) AS real) * 2) AS real) AS float)"},
		{"DECLARE @a real = 0.1; SET @a = @a * 2; SELECT CAST(@a AS float)", "SELECT CAST(CAST((CAST((0.1) AS real) * 2) AS real) AS float)"},
		{"DECLARE @s varchar(5) = 'ab'; DECLARE @t varchar(10) = @s + 'cd'; SELECT @t", "SELECT CAST(('ab' + 'cd') AS varchar(10))"},
		{"DECLARE @s varchar(5) = 'ab'; SET @s = @s + 'cdefgh'; SELECT @s", "SELECT CAST(('ab' + 'cdefgh') AS varchar(5))"},
		{"DECLARE @x int = 2; DECLARE @y int = @x * @x * @x; SELECT @y", "SELECT CAST((CAST((2) AS int) * CAST((2) AS int) * CAST((2) AS int)) AS int)"},
	}
	for _, c := range cases {
		got, err := Resolve(c.in)
		if err != nil || strings.TrimSpace(got) != c.want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}

func TestResolveRefusesASetOfAVariableNoDeclareMade(t *testing.T) {
	_, err := Resolve("SET @z = 1")
	var n interface{ SQLNumber() int }
	if err == nil || !errors.As(err, &n) || n.SQLNumber() != 137 || err.Error() != `Must declare the scalar variable "@z".` {
		t.Errorf("Resolve(SET @z = 1) error = %v, want Msg 137", err)
	}
}
