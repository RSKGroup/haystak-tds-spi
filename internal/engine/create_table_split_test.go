// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A CREATE TABLE followed by another statement with no ';' is two statements, as SQL Server reads them (1535). Each answer is SQL Server 2022's for the same batch over the rows of outerBareSetup.
var createTableSplitCases = []struct{ sql, want string }{
	{"CREATE TABLE #t (a int) INSERT #t VALUES (1) SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a decimal(10,2), b varchar(5)) INSERT #t VALUES (1.5, 'x') SELECT a, b FROM #t", "1.50|x"},
	{"CREATE TABLE #t (a int CHECK (a > 0), b int) INSERT #t VALUES (1, 2) SELECT a, b FROM #t", "1|2"},
	{"CREATE TABLE #t (a int, CONSTRAINT ck CHECK (a > (0 + 0))) INSERT #t VALUES (1) SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int NOT NULL, PRIMARY KEY (a)) INSERT #t VALUES (1) SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int) ON [PRIMARY] INSERT #t VALUES (1) SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a varchar(max)) ON [PRIMARY] TEXTIMAGE_ON [PRIMARY] INSERT #t VALUES ('v') SELECT a FROM #t", "v"},
	{"CREATE TABLE #t (a int) WITH (DATA_COMPRESSION = NONE) INSERT #t VALUES (1) SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int) CREATE TABLE #u (b int) INSERT #t VALUES (1) INSERT #u VALUES (2) SELECT a, b FROM #t, #u", "1|2"},
	{"CREATE TABLE #t (a int) SELECT 7 AS x", "7"},
	{"CREATE TABLE #t (a int) DROP TABLE #t SELECT 8 AS x", "8"},
	{"CREATE TABLE #t (a int) DECLARE @x int = 3 INSERT #t VALUES (@x) SELECT a FROM #t", "3"},
	{"CREATE TABLE #t (a int) SET NOCOUNT ON INSERT #t VALUES (4) SELECT a FROM #t", "4"},
	{"CREATE TABLE #t (a varchar(20)) INSERT #t VALUES ('a;b') SELECT a FROM #t", "a;b"},
	{"CREATE TABLE #t ([a b] int) INSERT #t VALUES (1) SELECT [a b] FROM #t", "1"},
	{"CREATE TABLE #t (a int /* ) */) INSERT #t VALUES (1) SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a varchar(5) DEFAULT ')') INSERT #t DEFAULT VALUES SELECT a FROM #t", ")"},
	{"CREATE TABLE #t (a decimal(10,2), b numeric(5,1), c nvarchar(max)) INSERT #t VALUES (1.25, 2.5, N'x') SELECT a, b, c FROM #t", "1.25|2.5|x"},
	{"CREATE TABLE #t (a int DEFAULT (1 + 1)) INSERT #t DEFAULT VALUES SELECT a FROM #t", "2"},
	{"CREATE TABLE /* c */ #t /* d */ (a int) /* e */ INSERT #t VALUES (1) SELECT a FROM #t", "1"},
	{"CREATE TABLE [#t] (a int) INSERT [#t] VALUES (1) SELECT a FROM [#t]", "1"},
	{"CREATE TABLE #t (a int) ON [PRIMARY] CREATE TABLE #u (b int) ON [PRIMARY] INSERT #u VALUES (5) SELECT b FROM #u", "5"},
	{"CREATE TABLE #t (a int) ON [PRIMARY] DECLARE @n int = 2 INSERT #t VALUES (@n) SELECT a FROM #t", "2"},
	{"CREATE TABLE dbo.t407a (a int) INSERT dbo.t407a VALUES (1) SELECT a FROM dbo.t407a", "1"},
	{"CREATE TABLE dbo.t407a (a int, b varchar(5)) INSERT dbo.t407a VALUES (1, 'q') SELECT a, b FROM dbo.t407a", "1|q"},
	{"CREATE TABLE dbo.t407a (a int) ON [PRIMARY] CREATE TABLE dbo.t407b (b int) INSERT dbo.t407a VALUES (1) INSERT dbo.t407b VALUES (2) SELECT a, b FROM dbo.t407a, dbo.t407b", "1|2"},
	{"CREATE TABLE #t (a int); INSERT #t VALUES (1); SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int) ON [PRIMARY]; INSERT #t VALUES (1); SELECT a FROM #t", "1"},
	{"CREATE TABLE #t (a int) WITH (DATA_COMPRESSION = NONE); INSERT #t VALUES (1); SELECT a FROM #t", "1"},
}

func TestACreateTableAndTheStatementAfterItAreTwoStatements(t *testing.T) {
	for _, c := range createTableSplitCases {
		b := storedFixture(t, outerBareSetup...)
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
