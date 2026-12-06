// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A table variable holds the rows written to it for the batch, as SQL Server holds them, and a value is read as the column it goes to declares (1495). Each answer is SQL Server 2022's for the rows of outerBareSetup.
var tableVariableCases = []struct{ sql, want string }{
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); SELECT a FROM @t", "1"},
	{"DECLARE @t TABLE (a int, b varchar(10)); INSERT INTO @t VALUES (1, 'x'), (2, 'y'); SELECT a, b FROM @t ORDER BY a", "1|x ; 2|y"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t (a) SELECT n FROM D; SELECT COUNT(*) FROM @t", "5"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); INSERT INTO @t VALUES (2); SELECT SUM(a) FROM @t", "3"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); SELECT t.a FROM @t t", "1"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); SELECT D.Id FROM D JOIN @t t ON t.a = D.Id", "1"},
	{"DECLARE @t TABLE (a int); SELECT a FROM @t", ""},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); SELECT * FROM @t", "1"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); SELECT Id FROM D WHERE Id IN (SELECT a FROM @t)", "1"},
	{"DECLARE @t TABLE (a int); SELECT a FROM @t; DECLARE @u TABLE (b int); INSERT INTO @u VALUES (7); SELECT b FROM @u", "7"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); SELECT a FROM @T", "1"},
	{"DECLARE @t TABLE (a int PRIMARY KEY, b int NOT NULL); INSERT INTO @t (a, b) VALUES (1, 3); SELECT a, b FROM @t", "1|3"},
	{"DECLARE @t AS TABLE (a int); INSERT INTO @t VALUES (1); SELECT a FROM @t", "1"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); INSERT INTO @t VALUES (1); SELECT a, COUNT(*) FROM @t GROUP BY a", "1|2"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); SELECT a FROM @t UNION ALL SELECT 2", "1 ; 2"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); SELECT (SELECT MAX(a) FROM @t) AS m", "1"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM @t x WHERE x.a = D.Id)", "1"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1), (2); SELECT TOP 1 a FROM @t ORDER BY a DESC", "2"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); DECLARE @n int = 5; SELECT a + @n FROM @t", "6"},
	{"DECLARE @n int = 5; DECLARE @t TABLE (a int); INSERT INTO @t VALUES (@n); SELECT a FROM @t", "5"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); INSERT INTO @t EXEC sp_executesql N'SELECT 2'; SELECT a FROM @t ORDER BY a", "1 ; 2"},
	{"DECLARE @t TABLE (a int); IF 1 = 1 BEGIN INSERT INTO @t VALUES (1); END SELECT a FROM @t", "1"},
	{"DECLARE @t TABLE (a int); DECLARE @u TABLE (a int); IF 1 = 1 BEGIN INSERT INTO @t VALUES (1); INSERT INTO @u VALUES (2); END SELECT (SELECT SUM(a) FROM @t), (SELECT SUM(a) FROM @u)", "1|2"},
	{"DECLARE @t TABLE (a int); DECLARE @i int = 0; WHILE @i < 3 BEGIN INSERT INTO @t VALUES (@i); SET @i = @i + 1; END; SELECT COUNT(*), SUM(a) FROM @t", "3|3"},
	{"DECLARE @t TABLE (a int); BEGIN TRY INSERT INTO @t VALUES (1); SELECT a FROM @t END TRY BEGIN CATCH SELECT 0 END CATCH", "1"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); SELECT a FROM @t WHERE a = '1'", "1"},
	{"DECLARE @t TABLE (a decimal(9,2), d date, s nvarchar(5)); INSERT INTO @t VALUES (1.5, '2026-01-02', N'ab'); SELECT a, d, s FROM @t", "1.50|2026-01-02|ab"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES ('x')", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"DECLARE @t TABLE (a int); SELECT nosuch FROM @t", "207 Invalid column name 'nosuch'."},
	{"DECLARE @t TABLE (a int, d datetime, b bit, m money, f float); INSERT INTO @t VALUES ('7', '2026-01-02 10:30', 1, 2.5, 1); SELECT a, CONVERT(varchar(30), d, 121), CAST(b AS int), m, f FROM @t", "7|2026-01-02 10:30:00.000|1|2.5000|1"},
	{"DECLARE @t TABLE (a int, s varchar(30)); INSERT INTO @t VALUES (1, 'a,b'), (2, 'c)d'), (3, ''); SELECT a, s FROM @t ORDER BY a", "1|a,b ; 2|c)d ; 3|"},
	{"DECLARE @t TABLE (a int, b varchar(5)); INSERT INTO @t (b, a) VALUES ('q', 4); SELECT a, b FROM @t", "4|q"},
	{"DECLARE @t TABLE (a int, b varchar(5)); INSERT INTO @t (a) VALUES (4); SELECT a, b FROM @t", "4|NULL"},
	{"DECLARE @t TABLE (a int, b varchar(5)); INSERT INTO @t VALUES (NULL, NULL); SELECT a, b FROM @t", "NULL|NULL"},
	{"DECLARE @t TABLE (a int, b varchar(5)); INSERT INTO @t VALUES (1 + 2, UPPER('x')); SELECT a, b FROM @t", "3|X"},
	{"DECLARE @t TABLE (a int, b varchar(5)); INSERT INTO @t VALUES ((SELECT MAX(n) FROM D), 'k'); SELECT a, b FROM @t", "20|k"},
	{"DECLARE @t TABLE (a int, b varchar(5)); INSERT INTO @t SELECT Id, s FROM D; SELECT COUNT(*), MAX(b) FROM @t", "5|d"},
	{"DECLARE @t TABLE (a varchar(10)); INSERT INTO @t SELECT Id FROM D; SELECT a FROM @t ORDER BY a", "1 ; 2 ; 3 ; 4 ; 5"},
	{"DECLARE @t TABLE (a decimal(9,2)); INSERT INTO @t SELECT Id FROM D; SELECT SUM(a) FROM @t", "15.00"},
	{"DECLARE @t TABLE (d date); INSERT INTO @t SELECT '2026-03-04'; SELECT d, DATEADD(day, 1, d) FROM @t", "2026-03-04|2026-03-05"},
	{"DECLARE @t TABLE (d date); INSERT INTO @t VALUES ('2026-03-04'); SELECT d, DATEADD(day, 1, d), DATEPART(month, d) FROM @t", "2026-03-04|2026-03-05|3"},
	{"DECLARE @t TABLE (a int, b varchar(5)); INSERT INTO @t SELECT TOP 2 Id, s FROM D ORDER BY Id DESC; SELECT a, b FROM @t ORDER BY a", "4|d ; 5|a"},
	{"DECLARE @t TABLE (a int, b varchar(5)); INSERT INTO @t SELECT Id, s FROM D ORDER BY Id DESC; SELECT COUNT(*) FROM @t", "5"},
	{"DECLARE @t TABLE (a int, b varchar(5)); INSERT INTO @t (a) SELECT Id FROM D WHERE Id < 3; SELECT a, b FROM @t ORDER BY a", "1|NULL ; 2|NULL"},
	{"DECLARE @t TABLE (a int, b varchar(5)); INSERT INTO @t SELECT Id, s FROM D UNION ALL SELECT 9, 'z'; SELECT COUNT(*) FROM @t", "6"},
	{"DECLARE @t TABLE (a int); DECLARE @u TABLE (a int); INSERT INTO @t VALUES (1); INSERT INTO @u VALUES (1), (2); SELECT u.a FROM @u u LEFT JOIN @t t ON t.a = u.a WHERE t.a IS NULL", "2"},
	{"DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); INSERT INTO @t SELECT a + 1 FROM @t; SELECT a FROM @t ORDER BY a", "1 ; 2"},
	{"DECLARE @t TABLE ([my col] int, [b] nvarchar(max)); INSERT INTO @t VALUES (1, N'x'); SELECT [my col], b FROM @t", "1|x"},
	{"DECLARE @t TABLE (a int, PRIMARY KEY (a)); INSERT INTO @t VALUES (1); SELECT a FROM @t", "1"},
	{"DECLARE @t TABLE (d date, PRIMARY KEY (d)); INSERT INTO @t VALUES ('2026-03-04'); SELECT DATEADD(day, 1, d) FROM @t", "2026-03-05"},
	{"DECLARE @t TABLE (a int, PRIMARY KEY (a)); INSERT INTO @t VALUES ('x')", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"DECLARE @t TABLE (a int IDENTITY(1,1), b int); INSERT INTO @t (b) VALUES (7); INSERT INTO @t (b) VALUES (8); SELECT a, b FROM @t ORDER BY a", "1|7 ; 2|8"},
	{"DECLARE @t TABLE (a int IDENTITY (3, 2), b int); INSERT INTO @t (b) VALUES (1), (2); SELECT a, b FROM @t ORDER BY a", "3|1 ; 5|2"},
	{"DECLARE @t TABLE (a int IDENTITY(10, 5), b varchar(3)); INSERT INTO @t (b) VALUES ('x'), ('y'), ('z'); SELECT a, b FROM @t ORDER BY a", "10|x ; 15|y ; 20|z"},
	{"DECLARE @t TABLE (a int IDENTITY, b int); INSERT INTO @t (b) SELECT n FROM D WHERE n IS NOT NULL; SELECT a, b FROM @t ORDER BY a", "1|10 ; 2|20 ; 3|20 ; 4|5"},
	{"DECLARE @t TABLE (a int DEFAULT 5, b int); INSERT INTO @t (b) VALUES (1); SELECT a, b FROM @t", "5|1"},
	{"DECLARE @t TABLE (a int NOT NULL DEFAULT (2 * 3), b varchar(5) DEFAULT 'q r'); INSERT INTO @t (a) VALUES (1); INSERT INTO @t (b) VALUES ('z'); INSERT INTO @t DEFAULT VALUES; SELECT a, b FROM @t ORDER BY a, b", "1|q r ; 6|q r ; 6|z"},
	{"DECLARE @t TABLE (a int DEFAULT 5, b int DEFAULT 7); INSERT INTO @t VALUES (DEFAULT, 1), (2, DEFAULT); SELECT a, b FROM @t ORDER BY a", "2|7 ; 5|1"},
	{"DECLARE @t TABLE (a int, b int); INSERT INTO @t VALUES (1, DEFAULT); SELECT a, b FROM @t", "1|NULL"},
	{"DECLARE @t TABLE (a decimal(9,2) DEFAULT 1, d date DEFAULT '2026-02-03'); INSERT INTO @t DEFAULT VALUES; SELECT a, d, DATEADD(day, 1, d) FROM @t", "1.00|2026-02-03|2026-02-04"},
	{"DECLARE @t TABLE (id int IDENTITY(1,1) PRIMARY KEY, n int DEFAULT 0); INSERT INTO @t (n) VALUES (4); INSERT INTO @t DEFAULT VALUES; SELECT id, n FROM @t ORDER BY id", "1|4 ; 2|0"},
	{"CREATE TABLE #t (a int IDENTITY(1,1), b int DEFAULT 9); INSERT INTO #t (b) VALUES (1); INSERT INTO #t DEFAULT VALUES; SELECT a, b FROM #t ORDER BY a", "1|1 ; 2|9"},
	{"DECLARE @t TABLE (a int, b AS (a + 1)); INSERT INTO @t (a) VALUES (1); SELECT a FROM @t", "1"},
	{"DECLARE @t TABLE (a int, b AS (a + 1)); INSERT INTO @t (a) SELECT Id FROM D; SELECT COUNT(*) FROM @t", "5"},
	{"DECLARE @t TABLE (a sql_variant); INSERT INTO @t VALUES (1); SELECT a FROM @t", "1"},
	{"DECLARE @t TABLE (a sql_variant, b int); INSERT INTO @t (b, a) VALUES (2, 1); SELECT a, b FROM @t", "1|2"},
	{"DECLARE @t TABLE (a int NOT NULL, b char(3) NULL, c decimal(5,1) DEFAULT 0); INSERT INTO @t (a, b, c) VALUES (1, 'ab', 2.55); SELECT a, b, c FROM @t", "1|ab |2.6"},
}

func TestATableVariableHoldsTheRowsWrittenToItForTheBatch(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range tableVariableCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestATableVariableIsGoneWithItsBatch(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	if got := answerText(t, b, "DECLARE @t TABLE (a int); INSERT INTO @t VALUES (1); SELECT a FROM @t"); got != "1" {
		t.Fatalf("the batch read %s", got)
	}
	if got := answerText(t, b, "DECLARE @t TABLE (a int); SELECT COUNT(*) FROM @t"); got != "0" {
		t.Errorf("a table variable declared again holds the rows of the batch before: %s", got)
	}
}

// The same rows of a temporary table, which a table variable is held as: a value goes in as its column declares.
var temporaryTableCases = []struct{ sql, want string }{
	{"CREATE TABLE #t (a decimal(9,2), d date, s nvarchar(5)); INSERT INTO #t VALUES (1.5, '2026-01-02', N'ab'); SELECT a, d, s FROM #t", "1.50|2026-01-02|ab"},
	{"CREATE TABLE #t (a int, d datetime, b bit, m money, f float); INSERT INTO #t VALUES ('7', '2026-01-02 10:30', 1, 2.5, 1); SELECT a, CONVERT(varchar(30), d, 121), CAST(b AS int), m, f FROM #t", "7|2026-01-02 10:30:00.000|1|2.5000|1"},
	{"CREATE TABLE #t (d date); INSERT INTO #t VALUES ('2026-03-04'); SELECT d, DATEADD(day, 1, d), DATEPART(month, d) FROM #t", "2026-03-04|2026-03-05|3"},
	{"CREATE TABLE #t (d date); INSERT INTO #t SELECT '2026-03-04'; SELECT d, DATEADD(day, 1, d) FROM #t", "2026-03-04|2026-03-05"},
	{"CREATE TABLE #t (a int, b varchar(5)); INSERT INTO #t (b, a) VALUES ('q', 4); SELECT a, b FROM #t", "4|q"},
	{"CREATE TABLE #t (d date, PRIMARY KEY (d)); INSERT INTO #t VALUES ('2026-03-04'); SELECT DATEADD(day, 1, d) FROM #t", "2026-03-05"},
	{"CREATE TABLE #t (a int); INSERT INTO #t VALUES ('x')", "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{"CREATE TABLE #t (a int); INSERT INTO #t VALUES (1); SELECT D.Id FROM D JOIN #t t ON t.a = D.Id", "1"},
	{"CREATE TABLE #t (a int); INSERT INTO #t (a) SELECT n FROM D; SELECT COUNT(*) FROM #t", "5"},
	{"CREATE TABLE #t (a int, b varchar(30)); INSERT INTO #t VALUES (1, 'x;y'), (2, 'z'); SELECT a, b FROM #t ORDER BY a", "1|x;y ; 2|z"},
}

func TestATemporaryTableReadsAValueAsItsColumnDeclares(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range temporaryTableCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestATemporaryTableColumnIsDescribedAndHeldAsItsDeclaration(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range []struct {
		decl, value string
		want        types.Type
		holds       func(any) bool
	}{
		{"date", "'2026-01-02'", types.Type{Kind: types.Time, Name: "date"}, func(v any) bool { _, ok := v.(time.Time); return ok }},
		{"datetime2(3)", "'2026-01-02 10:30:00.123'", types.Type{Kind: types.Time, Name: "datetime2", Scale: 3, ScaleDeclared: true}, func(v any) bool { _, ok := v.(time.Time); return ok }},
		{"datetime2(0)", "'2026-01-02 10:30:00'", types.Type{Kind: types.Time, Name: "datetime2", ScaleDeclared: true}, func(v any) bool { _, ok := v.(time.Time); return ok }},
		{"decimal(9,2)", "'1.5'", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 9, Scale: 2}, func(v any) bool { _, ok := v.(sqlvalue.Decimal); return ok }},
		{"varchar(5)", "12", types.Type{Kind: types.String, Name: "varchar", MaxLen: 5}, func(v any) bool { s, ok := v.(string); return ok && s == "12" }},
		{"smallint", "'7'", types.Type{Kind: types.Int16, Name: "smallint"}, func(v any) bool { n, ok := v.(int64); return ok && n == 7 }},
		{"bit", "'1'", types.Type{Kind: types.Bool, Name: "bit"}, func(v any) bool { n, ok := v.(bool); return ok && n }},
	} {
		for _, source := range []string{"VALUES (" + c.value + ")", "SELECT " + c.value} {
			sql := "DECLARE @t TABLE (c " + c.decl + "); INSERT INTO @t " + source + "; SELECT c FROM @t"
			rs, err := engine.Query(context.Background(), b, sql)
			if err != nil {
				t.Errorf("%s: %v", sql, err)
				continue
			}
			cols := rs.Columns()
			if len(cols) != 1 || cols[0].Type.Kind != c.want.Kind || !strings.EqualFold(cols[0].Type.Name, c.want.Name) || cols[0].Type.MaxLen != c.want.MaxLen || cols[0].Type.Precision != c.want.Precision || cols[0].Type.Scale != c.want.Scale || cols[0].Type.ScaleDeclared != c.want.ScaleDeclared {
				t.Errorf("%s: described as %+v, want %+v", sql, cols, c.want)
			}
			if rs.Next() {
				if v, _ := rs.Values(); len(v) != 1 || !c.holds(v[0]) {
					t.Errorf("%s: holds %#v", sql, v)
				}
			} else {
				t.Errorf("%s: no row", sql)
			}
			_ = rs.Close()
		}
	}
}

func TestATableVariableColumnTakesNullUnlessItSaysNot(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	rs, err := engine.Query(context.Background(), b, "DECLARE @t TABLE (a int NOT NULL, b int, c int PRIMARY KEY, d int NULL, e int IDENTITY(1,1)); SELECT a, b, c, d, e FROM @t")
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var got []bool
	for _, c := range rs.Columns() {
		got = append(got, c.Type.Nullable)
	}
	if want := []bool{false, true, false, true, false}; !reflect.DeepEqual(got, want) {
		t.Errorf("nullable %v, want %v", got, want)
	}
}

func TestADefaultKeywordForAnIdentityColumnIsRefused(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	rs, err := engine.Query(context.Background(), b, "DECLARE @t TABLE (a int IDENTITY(1,1), b int); INSERT INTO @t VALUES (DEFAULT, 1); SELECT a, b FROM @t")
	if err == nil {
		_ = rs.Close()
		t.Error("an insert that names the identity column by DEFAULT in table order was answered; SQL Server stops with Msg 8101")
	}
}
