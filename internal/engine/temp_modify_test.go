// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// UPDATE and DELETE of a temporary table or a table variable change its rows, the SET and the WHERE read as expressions (1514). Each answer is SQL Server 2022's for the same batch over the rows of outerBareSetup.
var tempModifyCases = []struct{ sql, want string }{
	{"CREATE TABLE #t (a int, b varchar(5)); INSERT #t VALUES (1,'x'),(2,'y'),(3,'z'); UPDATE #t SET a = a + 10 WHERE a > 1; SELECT a, b FROM #t ORDER BY a", "1|x ; 12|y ; 13|z"},
	{"CREATE TABLE #t (a int, b varchar(5)); INSERT #t VALUES (1,'x'),(2,'y'),(3,'z'); UPDATE #t SET a = 0; SELECT a, b FROM #t ORDER BY b", "0|x ; 0|y ; 0|z"},
	{"CREATE TABLE #t (a int, b varchar(5)); INSERT #t VALUES (1,'x'),(2,'y'),(3,'z'); UPDATE #t SET b = 'q', a = a * 2 WHERE b <> 'y'; SELECT a, b FROM #t ORDER BY a", "2|q ; 2|y ; 6|q"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,2); UPDATE #t SET a = b, b = a; SELECT a, b FROM #t", "2|1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET a += 5; SELECT a FROM #t", "6"},
	{"CREATE TABLE #t (a int, s varchar(10)); INSERT #t VALUES (1,'a'); UPDATE #t SET s += 'b', a -= 3; SELECT a, s FROM #t", "-2|ab"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,5),(2,6),(3,7); UPDATE #t SET a = 9 WHERE b BETWEEN 6 AND 7 AND a IN (2, 3); SELECT a FROM #t ORDER BY b", "1 ; 9 ; 9"},
	{"CREATE TABLE #t (a int, b varchar(5)); INSERT #t VALUES (1,'ab'),(2,'cd'),(3,NULL); UPDATE #t SET a = 0 WHERE b LIKE 'a%' OR b IS NULL; SELECT a FROM #t ORDER BY b", "0 ; 0 ; 2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET a = (SELECT MAX(n) FROM D); SELECT a FROM #t", "20 ; 20 ; 20"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(5); UPDATE #t SET a = 0 WHERE a IN (SELECT Id FROM R); SELECT a FROM #t ORDER BY a", "0 ; 0 ; 0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(9); UPDATE #t SET a = 0 WHERE EXISTS (SELECT 1 FROM D WHERE D.Id = a); SELECT a FROM #t ORDER BY a", "0 ; 0 ; 9"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); DECLARE @v int = 7; UPDATE #t SET a = @v WHERE a = 2; SELECT a FROM #t ORDER BY a", "1 ; 7"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,1),(2,2); UPDATE t SET b = d.n FROM #t t JOIN D d ON d.Id = t.a; SELECT a, b FROM #t ORDER BY a", "1|10 ; 2|20"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,1),(2,2),(9,9); UPDATE #t SET b = d.n FROM #t JOIN D d ON d.Id = #t.a; SELECT a, b FROM #t ORDER BY a", "1|10 ; 2|20 ; 9|9"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,1),(2,2),(9,9); UPDATE t SET b = -1 FROM #t AS t WHERE t.a > 1; SELECT a, b FROM #t ORDER BY a", "1|1 ; 2|-1 ; 9|-1"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,0),(2,0),(9,0); UPDATE t SET b = d.n FROM #t t LEFT JOIN D d ON d.Id = t.a; SELECT a, b FROM #t ORDER BY a", "1|10 ; 2|20 ; 9|NULL"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,0),(2,0); UPDATE t SET b = 1 FROM #t t JOIN #t u ON u.a = t.a - 1; SELECT a, b FROM #t ORDER BY a", "1|0 ; 2|1"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,0); CREATE TABLE #u (k int, v int); INSERT #u VALUES (1,42); UPDATE t SET b = u.v FROM #t t JOIN #u u ON u.k = t.a; SELECT b FROM #t", "42"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE TOP (2) #t SET a = 0; SELECT a FROM #t ORDER BY a", "0 ; 0 ; 3"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE TOP (1) #t SET a = 0 WHERE a > 1; SELECT a FROM #t ORDER BY a", "0 ; 1 ; 3"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t WITH (TABLOCK) SET a = 0 WHERE a = 1; SELECT a FROM #t ORDER BY a", "0 ; 2 ; 3"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE [#t] SET [a] = 4 WHERE [a] = 3; SELECT a FROM #t ORDER BY a", "1 ; 2 ; 4"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET #t.a = 8; SELECT a FROM #t", "8"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,2); UPDATE #t SET b = DEFAULT; SELECT a, b FROM #t", "1|NULL"},
	{"CREATE TABLE #t (a int, b int DEFAULT 5); INSERT #t VALUES (1,2); UPDATE #t SET b = DEFAULT; SELECT a, b FROM #t", "1|5"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(NULL); UPDATE #t SET a = NULL; SELECT COUNT(a), COUNT(*) FROM #t", "0|2"},
	{"CREATE TABLE #t (a decimal(9,2)); INSERT #t VALUES (1.5); UPDATE #t SET a = a * 3; SELECT a FROM #t", "4.50"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET a = '7'; SELECT a FROM #t", "7"},
	{"CREATE TABLE #t (a varchar(10)); INSERT #t VALUES ('x'); UPDATE #t SET a = 12; SELECT a FROM #t", "12"},
	{"CREATE TABLE #t (a int, b varchar(5)); INSERT #t VALUES (1,'x'); UPDATE #t SET a = CASE WHEN b = 'x' THEN 5 ELSE 6 END; SELECT a FROM #t", "5"},
	{"CREATE TABLE #t (a int, b varchar(5)); INSERT #t VALUES (1,'x'); UPDATE #t SET b = UPPER(b) + CAST(a AS varchar(3)); SELECT b FROM #t", "X1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET a = 0 WHERE 1 = 0; SELECT SUM(a) FROM #t", "6"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET a = a + 1; UPDATE #t SET a = a + 1; SELECT SUM(a) FROM #t", "12"},
	{"CREATE TABLE #t (a int identity(1,1), b int); INSERT #t (b) VALUES (1); UPDATE #t SET a = 5", "8102 Cannot update identity column 'a'."},
	{"CREATE TABLE #t (a int identity(1,1), b int); INSERT #t (b) VALUES (1); UPDATE #t SET b = 5; SELECT a, b FROM #t", "1|5"},
	{"CREATE TABLE #t (a int); UPDATE #t SET nosuch = 1", "207 Invalid column name 'nosuch'."},
	{"CREATE TABLE #t (a int); UPDATE #t SET a = 1 WHERE nosuch = 1", "207 Invalid column name 'nosuch'."},
	{"UPDATE #nosuch SET a = 1", "208 Invalid object name '#nosuch'."},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET a = 'x'", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"CREATE TABLE #t (a tinyint); INSERT #t VALUES (1); UPDATE #t SET a = 300", "220 Arithmetic overflow error for data type tinyint, value = 300."},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET a = 1/0", "8134 Divide by zero error encountered."},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,2),(2,3); UPDATE #t SET b = a WHERE b > 2 SELECT a, b FROM #t ORDER BY a", "1|2 ; 2|2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE FROM #t WHERE a > 1; SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE #t WHERE a = 2; SELECT a FROM #t ORDER BY a", "1 ; 3"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE FROM #t; SELECT COUNT(*) FROM #t", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE #t; SELECT COUNT(*) FROM #t", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE TOP (2) FROM #t; SELECT COUNT(*) FROM #t", "1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE TOP (1) FROM #t WHERE a > 1; SELECT a FROM #t ORDER BY a", "1 ; 3"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE FROM #t WITH (TABLOCK) WHERE a = 3; SELECT a FROM #t ORDER BY a", "1 ; 2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3),(4); DELETE FROM #t WHERE a IN (SELECT Id FROM R); SELECT a FROM #t ORDER BY a", "3 ; 4"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE t FROM #t t JOIN D d ON d.Id = t.a WHERE d.Id > 1; SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE FROM #t FROM #t t JOIN D d ON d.Id = t.a WHERE d.n = 20; SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE t FROM #t AS t WHERE NOT EXISTS (SELECT 1 FROM R WHERE R.Id = t.a); SELECT a FROM #t", "1 ; 2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(2),(3); DELETE FROM #t WHERE a = 2; SELECT COUNT(*) FROM #t", "2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); DELETE FROM #t WHERE a = 1; INSERT #t VALUES (7); SELECT a FROM #t ORDER BY a", "2 ; 7"},
	{"CREATE TABLE #t (a int identity(1,1), b int); INSERT #t (b) VALUES (1),(2),(3); DELETE FROM #t WHERE a = 3; INSERT #t (b) VALUES (9); SELECT a, b FROM #t ORDER BY a", "1|1 ; 2|2 ; 4|9"},
	{"DELETE FROM #nosuch", "208 Invalid object name '#nosuch'."},
	{"CREATE TABLE #t (a int); DELETE FROM #t WHERE nosuch = 1", "207 Invalid column name 'nosuch'."},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1); DELETE FROM #t WHERE 1/0 = 1", "8134 Divide by zero error encountered."},
	{"DECLARE @t TABLE (a int); INSERT @t VALUES (1),(2); UPDATE @t SET a = a * 10; SELECT a FROM @t ORDER BY a", "10 ; 20"},
	{"DECLARE @t TABLE (a int); INSERT @t VALUES (1),(2); UPDATE @t SET a = 0 WHERE a = 2; SELECT a FROM @t ORDER BY a", "0 ; 1"},
	{"DECLARE @t TABLE (a int, b int); INSERT @t VALUES (1,0); UPDATE x SET b = 9 FROM @t x WHERE x.a = 1; SELECT b FROM @t", "9"},
	{"DECLARE @t TABLE (a int); INSERT @t VALUES (1); UPDATE t SET a = 2 FROM @t AS t; SELECT a FROM @t", "2"},
	{"DECLARE @t TABLE (a int, b int); INSERT @t VALUES (1,0),(2,0); UPDATE t SET b = d.n FROM @t t JOIN D d ON d.Id = t.a; SELECT a, b FROM @t ORDER BY a", "1|10 ; 2|20"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3),(4); UPDATE TOP (50) PERCENT #t SET a = 0; SELECT a FROM #t ORDER BY a", "0 ; 0 ; 3 ; 4"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3),(4); DELETE TOP (25) PERCENT FROM #t; SELECT COUNT(*) FROM #t", "3"},
	{"CREATE TABLE dbo.t407a (a int); INSERT dbo.t407a VALUES (1),(2); UPDATE dbo.t407a SET a = 5 WHERE a = 1; SELECT a FROM dbo.t407a ORDER BY a; DROP TABLE dbo.t407a", "2 ; 5"},
	{"CREATE TABLE dbo.t407a (a int); INSERT dbo.t407a VALUES (1),(2); DELETE FROM dbo.t407a WHERE a = 2; SELECT a FROM dbo.t407a ORDER BY a; DROP TABLE dbo.t407a", "1"},
	{"CREATE TABLE dbo.t407a (a int); INSERT dbo.t407a VALUES (1),(2); CREATE TABLE #t (a int); INSERT #t VALUES (1); UPDATE #t SET a = 7; SELECT a FROM dbo.t407a ORDER BY a; SELECT a FROM #t; DROP TABLE dbo.t407a", "1 ; 2 ; 7"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,2),(3,4); UPDATE #t SET a = b WHERE a = 1 OPTION (RECOMPILE); SELECT a, b FROM #t ORDER BY b", "2|2 ; 3|4"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET a = a + 1 -- bump", "(no rows)"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); /* c */ UPDATE /* d */ #t /* e */ SET /* f */ a = /* g */ 5 /* h */ WHERE /* i */ a = 2; SELECT a FROM #t ORDER BY a", "1 ; 5"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET a = a + 1 WHERE a = (SELECT MIN(a) FROM #t); SELECT a FROM #t ORDER BY a", "2 ; 2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE FROM #t WHERE a = (SELECT MAX(a) FROM #t); SELECT a FROM #t ORDER BY a", "1 ; 2"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,10),(2,20); CREATE TABLE #u (a int, b int); INSERT #u VALUES (2,99); UPDATE x SET x.b = y.b FROM #t x INNER JOIN #u y ON x.a = y.a; SELECT a, b FROM #t ORDER BY a", "1|10 ; 2|99"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,2); UPDATE #t SET a = (SELECT SUM(n) FROM D WHERE D.Id < 3), b = (SELECT COUNT(*) FROM D); SELECT a, b FROM #t", "30|5"},
	{"DECLARE @t TABLE (a int); INSERT @t VALUES (1),(2); DELETE FROM @t WHERE a = 1; SELECT COUNT(*) FROM @t", "1"},
	{"DECLARE @t TABLE (a int); INSERT @t VALUES (1),(2); DELETE @t; SELECT COUNT(*) FROM @t", "0"},
	{"DECLARE @t TABLE (a int); INSERT @t VALUES (1),(2),(3); DELETE x FROM @t x JOIN D d ON d.Id = x.a WHERE d.Id > 1; SELECT a FROM @t", "1"},
	{"DECLARE @t TABLE (a int identity(1,1), b int); INSERT @t (b) VALUES (1); UPDATE @t SET a = 5", "8102 Cannot update identity column 'a'."},
	{"DECLARE @t TABLE (a int); INSERT @t VALUES (1); UPDATE @t SET a = 2 WHERE a = 1; DELETE FROM @t WHERE a = 2; SELECT COUNT(*) FROM @t", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); DECLARE @t TABLE (a int); INSERT @t VALUES (1); UPDATE #t SET a = 0 WHERE a IN (SELECT a FROM @t); SELECT a FROM #t ORDER BY a", "0 ; 2"},
	{"DECLARE @n int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); WHILE @n < 2 BEGIN UPDATE #t SET a = a + 1; SET @n = @n + 1 END; SELECT SUM(a) FROM #t", "12"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); IF 1 = 1 BEGIN DELETE FROM #t WHERE a = 1 END; SELECT COUNT(*) FROM #t", "1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); BEGIN TRY UPDATE #t SET a = 1/0 END TRY BEGIN CATCH SELECT 99 END CATCH; SELECT SUM(a) FROM #t", "99 ; 3"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,0); UPDATE #t SET b = a WHERE a = 1; SELECT @@ROWCOUNT", "1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE FROM #t WHERE a > 1; SELECT @@ROWCOUNT", "2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET a = 5 WHERE a = 99; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int; UPDATE #t SET a = 0 WHERE a > 1; SET @n = @@ROWCOUNT; SELECT @n", "2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET a = 0; IF @@ROWCOUNT = 2 SELECT 'two' ELSE SELECT 'other'", "two"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); SET NOCOUNT ON; UPDATE #t SET a = 0; SELECT @@ROWCOUNT", "2"},
	{"CREATE TABLE #t (a int, b int); INSERT #t VALUES (1,0),(2,0); UPDATE t SET b = d.n FROM #t t JOIN D d ON d.n = 20 OR d.Id = t.a; SELECT @@ROWCOUNT", "2"},
}

func TestAnUpdateAndADeleteOfATemporaryTableChangeItsRows(t *testing.T) {
	for _, c := range tempModifyCases {
		b := storedFixture(t, outerBareSetup...)
		if got := modifyAnswer(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// modifyAnswer is the rows of every result in order, or the error with its number, or "(no rows)" for a batch that ends in a statement that sends no result set.
func modifyAnswer(t *testing.T, b tds.Backend, sql string) string {
	t.Helper()
	sess := engine.NewSession(b, "")
	sess.StreamRows()
	return batchAnswer(t, sess, sql)
}

func batchAnswer(t *testing.T, sess *engine.Session, sql string) string {
	t.Helper()
	res, _, err := sess.ExecBatch(context.Background(), sql)
	if err != nil {
		return sqlErrorText(err)
	}
	var out [][]any
	var inBatch error // the error of a statement the batch went on after
	for _, r := range res {
		if r.Err != nil && inBatch == nil {
			inBatch = r.Err
		}
		if r.Rows == nil {
			continue
		}
		for r.Rows.Next() {
			v, verr := r.Rows.Values()
			if verr != nil {
				return rowText(out) + " !! " + sqlErrorText(verr)
			}
			out = append(out, v)
		}
		if e := r.Rows.Err(); e != nil {
			return rowText(out) + " !! " + sqlErrorText(e)
		}
		_ = r.Rows.Close()
	}
	if inBatch != nil && len(out) == 0 {
		return sqlErrorText(inBatch)
	}
	if inBatch != nil {
		return rowText(out) + " !! " + sqlErrorText(inBatch)
	}
	if len(out) == 0 && (len(res) == 0 || res[len(res)-1].Rows == nil) {
		return "(no rows)"
	}
	return rowText(out)
}

// @@ROWCOUNT is the rows the last statement affected or sent; an IF or a SET leaves it 0 once they have read it. Each answer is SQL Server 2022's.
var rowCountCases = []struct{ sql, want string }{
	{"SELECT Id FROM D; SELECT @@ROWCOUNT", "1 ; 2 ; 3 ; 4 ; 5 ; 5"},
	{"SELECT @@ROWCOUNT; SELECT @@ROWCOUNT", "0 ; 1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); SELECT @@ROWCOUNT", "3"},
	{"CREATE TABLE #t (a int); SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET a = 0; IF 1 = 1 SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET a = 0; IF @@ROWCOUNT = 2 SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET a = 0; DELETE FROM #t WHERE a = 5; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); UPDATE #t SET a = 0; SELECT @@ROWCOUNT; SELECT @@ROWCOUNT", "2 ; 1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2); INSERT #t SELECT Id FROM D; SELECT @@ROWCOUNT", "5"},
	{"SELECT Id INTO #u FROM D; SELECT @@ROWCOUNT", "5"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int; DELETE FROM #t WHERE a > 1; SET @n = @@ROWCOUNT; SELECT @n", "2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int; DELETE FROM #t WHERE a > 1; SELECT 'x'; SET @n = @@ROWCOUNT; SELECT @n", "x ; 1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int; DELETE FROM #t WHERE a > 1; SET @n = @@ROWCOUNT; SELECT 'x'; SELECT @n", "x ; 2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int = 0; DELETE FROM #t WHERE a > 1; SET @n = @@ROWCOUNT; SELECT COUNT(*) FROM #t; SELECT @n", "1 ; 2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DELETE FROM #t WHERE a > 1; DECLARE @n int = @@ROWCOUNT; SELECT 'x'; SELECT @n", "x ; 2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int; UPDATE #t SET a = 9 WHERE a > 1; SET @n = @@ROWCOUNT; IF @n = 2 SELECT 'two' ELSE SELECT 'other'", "two"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int; UPDATE #t SET a = 9 WHERE a > 1; SET @n = @@ROWCOUNT; SET @n = @@ROWCOUNT; SELECT @n", "1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int, @m int; UPDATE #t SET a = 9 WHERE a > 1; SET @n = @@ROWCOUNT; SET @m = @@ROWCOUNT; SELECT @n, @m", "2|1"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int, @m int; UPDATE #t SET a = 9 WHERE a > 1; SET NOCOUNT ON; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int, @m int; UPDATE #t SET a = 9 WHERE a > 1; SET ANSI_WARNINGS ON; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int, @m int; UPDATE #t SET a = 9 WHERE a > 1; SET ROWCOUNT 0; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int, @m int; UPDATE #t SET a = 9 WHERE a > 1; SET FMTONLY OFF; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int, @m int; UPDATE #t SET a = 9 WHERE a > 1; USE master; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int, @m int; UPDATE #t SET a = 9 WHERE a > 1; SET ARITHABORT OFF; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int, @m int; UPDATE #t SET a = 9 WHERE a > 1; SET @n = 1; SET NOCOUNT ON; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int, @m int; UPDATE #t SET a = 9 WHERE a > 1; WHILE 1 = 0 SELECT 1; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int, @m int; UPDATE #t SET a = 9 WHERE a > 1; PRINT 'x'; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int, @m int; UPDATE #t SET a = 9 WHERE a > 1; DECLARE @q int; SELECT @@ROWCOUNT", "2"},
	{"DECLARE @i int = 0; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); WHILE @i < 1 BEGIN UPDATE #t SET a = a + 1 WHERE a < 3; SET @i = @i + 1 END; SELECT @@ROWCOUNT", "0"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); DECLARE @n int; IF 1 = 1 BEGIN DELETE FROM #t WHERE a > 1; SET @n = @@ROWCOUNT END; SELECT @n", "2"},
}

func TestRowCountIsTheRowsOfTheLastStatement(t *testing.T) {
	for _, c := range rowCountCases {
		b := storedFixture(t, outerBareSetup...)
		if got := modifyAnswer(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestRowCountOutsideASessionIsZero(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	rs, _, err := engine.Exec(context.Background(), b, "SELECT @@ROWCOUNT")
	if err != nil {
		t.Fatal(err)
	}
	if !rs.Next() {
		t.Fatal("no row")
	}
	v, err := rs.Values()
	if err != nil || len(v) != 1 || v[0] != int64(0) {
		t.Fatalf("got %v %v, want 0", v, err)
	}
	_ = rs.Close()
}

// @@ROWCOUNT outlives the batch: a batch that opens with it reads what the batch before ended with.
func TestRowCountOutlivesTheBatch(t *testing.T) {
	sess := engine.NewSession(storedFixture(t, outerBareSetup...), "")
	sess.StreamRows()
	for _, c := range []struct{ sql, want string }{
		{"SELECT Id FROM D", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT @@ROWCOUNT", "5"},
		{"SELECT @@ROWCOUNT", "1"},
		{"CREATE TABLE #q (a int); INSERT #q VALUES (1),(2),(3)", "(no rows)"},
		{"SELECT @@ROWCOUNT", "3"},
	} {
		if got := batchAnswer(t, sess, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// SET NOCOUNT ON sends no count for a statement that writes, and SET NOCOUNT OFF sends it again; @@ROWCOUNT is the same either way. Each list is what SQL Server 2022 sends for the batch.
func TestNoCountSuppressesTheCountOfAWrite(t *testing.T) {
	for _, c := range []struct {
		sql  string
		want []int64
	}{
		{"SET NOCOUNT ON; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); UPDATE #t SET a = 0 WHERE a > 1; DELETE FROM #t WHERE a = 0", nil},
		{"SET NOCOUNT ON; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2),(3); SET NOCOUNT OFF; UPDATE #t SET a = 0 WHERE a > 1; DELETE FROM #t WHERE a = 0", []int64{2, 2}},
		{"SET NOCOUNT OFF; CREATE TABLE #t (a int); INSERT #t VALUES (1),(2)", []int64{2}},
		{"set nocount on ; create table #t (a int); insert #t values (1); update #t set a = 2", nil},
		{"SET NOCOUNT ON; SET NOCOUNT, XACT_ABORT OFF; CREATE TABLE #t (a int); INSERT #t VALUES (1)", []int64{1}},
	} {
		sess := engine.NewSession(storedFixture(t, outerBareSetup...), "")
		res, _, err := sess.ExecBatch(context.Background(), c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		var got []int64
		for _, r := range res {
			if r.Rows == nil && r.Affected > 0 {
				got = append(got, r.Affected)
			}
		}
		if len(got) != len(c.want) {
			t.Errorf("%s\n got %v\nwant %v", c.sql, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s\n got %v\nwant %v", c.sql, got, c.want)
				break
			}
		}
	}
}
