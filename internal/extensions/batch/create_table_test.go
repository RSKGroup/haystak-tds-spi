// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"slices"
	"testing"
)

// A CREATE TABLE ends at the parenthesis that closes its column list and the table options after it, so the next statement of a batch with no ';' is a statement of its own (1535); the CREATE of a view, procedure, function or trigger runs to the end of its batch.
func TestACreateTableEndsWhereItsColumnListAndOptionsEnd(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"CREATE TABLE #t (a int) INSERT #t VALUES (1)", []string{"CREATE TABLE #t (a int)", "INSERT #t VALUES (1)"}},
		{"CREATE TABLE #t (a int)\nINSERT #t VALUES (1)\nSELECT a FROM #t", []string{"CREATE TABLE #t (a int)", "INSERT #t VALUES (1)", "SELECT a FROM #t"}},
		{"CREATE TABLE #t (a decimal(10,2), b numeric(5,1)) INSERT #t VALUES (1.5, 2)", []string{"CREATE TABLE #t (a decimal(10,2), b numeric(5,1))", "INSERT #t VALUES (1.5, 2)"}},
		{"CREATE TABLE #t (a int CHECK (a > 0), b int) INSERT #t VALUES (1, 2)", []string{"CREATE TABLE #t (a int CHECK (a > 0), b int)", "INSERT #t VALUES (1, 2)"}},
		{"CREATE TABLE #t (a int, b AS (a * (2 + 1))) SELECT 1", []string{"CREATE TABLE #t (a int, b AS (a * (2 + 1)))", "SELECT 1"}},
		{"CREATE TABLE #t (a int, CONSTRAINT ck CHECK (a > (0 + 0))) SELECT 1", []string{"CREATE TABLE #t (a int, CONSTRAINT ck CHECK (a > (0 + 0)))", "SELECT 1"}},
		{"CREATE TABLE #t (a varchar(5) DEFAULT ')') SELECT 1", []string{"CREATE TABLE #t (a varchar(5) DEFAULT ')')", "SELECT 1"}},
		{"CREATE TABLE #t ([a)b] int) SELECT 1", []string{"CREATE TABLE #t ([a)b] int)", "SELECT 1"}},
		{"CREATE TABLE #t (a int /* ) */) SELECT 1", []string{"CREATE TABLE #t (a int /* ) */)", "SELECT 1"}},
		{"CREATE TABLE #t (a int -- )\n) SELECT 1", []string{"CREATE TABLE #t (a int -- )\n)", "SELECT 1"}},
		{"CREATE TABLE /* c */ #t /* d */ (a int) /* e */ SELECT 1", []string{"CREATE TABLE /* c */ #t /* d */ (a int)", "SELECT 1"}},
		{"CREATE TABLE dbo.t (a int) ALTER TABLE dbo.t ADD b int", []string{"CREATE TABLE dbo.t (a int)", "ALTER TABLE dbo.t ADD b int"}},
		{"CREATE TABLE [dbo].[t] (a int) ALTER TABLE [dbo].[t] ADD b int", []string{"CREATE TABLE [dbo].[t] (a int)", "ALTER TABLE [dbo].[t] ADD b int"}},
		{"CREATE TABLE #t (a int) CREATE TABLE #u (b int) INSERT #u VALUES (2)", []string{"CREATE TABLE #t (a int)", "CREATE TABLE #u (b int)", "INSERT #u VALUES (2)"}},
		{"CREATE TABLE #t (a int) CREATE INDEX ix ON #t (a) INSERT #t VALUES (1)", []string{"CREATE TABLE #t (a int)", "CREATE INDEX ix ON #t (a)", "INSERT #t VALUES (1)"}},
		{"CREATE UNIQUE CLUSTERED INDEX ix ON #t (a) INCLUDE (b) WITH (FILLFACTOR = 90) SELECT 1", []string{"CREATE UNIQUE CLUSTERED INDEX ix ON #t (a) INCLUDE (b) WITH (FILLFACTOR = 90)", "SELECT 1"}},
		{"CREATE NONCLUSTERED INDEX ix ON dbo.t (a) WHERE a > 0 DROP TABLE #u", []string{"CREATE NONCLUSTERED INDEX ix ON dbo.t (a) WHERE a > 0", "DROP TABLE #u"}},
		{"CREATE INDEX ix ON #t (a)", []string{"CREATE INDEX ix ON #t (a)"}},
		{"CREATE TABLE #t (a int) DROP TABLE #t SELECT 8 AS x", []string{"CREATE TABLE #t (a int)", "DROP TABLE #t", "SELECT 8 AS x"}},
		{"CREATE TABLE #t (a int) ON [PRIMARY] INSERT #t VALUES (1)", []string{"CREATE TABLE #t (a int) ON [PRIMARY]", "INSERT #t VALUES (1)"}},
		{"CREATE TABLE #t (a int) ON \"default\" INSERT #t VALUES (1)", []string{"CREATE TABLE #t (a int) ON \"default\"", "INSERT #t VALUES (1)"}},
		{"CREATE TABLE #t (a int) ON ps (a) INSERT #t VALUES (1)", []string{"CREATE TABLE #t (a int) ON ps (a)", "INSERT #t VALUES (1)"}},
		{"CREATE TABLE #t (a varchar(max)) ON [PRIMARY] TEXTIMAGE_ON [PRIMARY] INSERT #t VALUES ('v')", []string{"CREATE TABLE #t (a varchar(max)) ON [PRIMARY] TEXTIMAGE_ON [PRIMARY]", "INSERT #t VALUES ('v')"}},
		{"CREATE TABLE #t (a int) WITH (DATA_COMPRESSION = NONE) INSERT #t VALUES (1)", []string{"CREATE TABLE #t (a int) WITH (DATA_COMPRESSION = NONE)", "INSERT #t VALUES (1)"}},
		{"CREATE TABLE #t (a int) ON [PRIMARY] WITH (DATA_COMPRESSION = NONE) SELECT 1", []string{"CREATE TABLE #t (a int) ON [PRIMARY] WITH (DATA_COMPRESSION = NONE)", "SELECT 1"}},
		{"CREATE TABLE #t (a int) AS NODE INSERT #t VALUES (1)", []string{"CREATE TABLE #t (a int) AS NODE", "INSERT #t VALUES (1)"}},
		{"CREATE TABLE #t (a int) ON [PRIMARY] DECLARE @n int = 2", []string{"CREATE TABLE #t (a int) ON [PRIMARY]", "DECLARE @n int = 2"}},
		{"CREATE TABLE #t (a int) WITH c AS (SELECT 1 AS z) SELECT z FROM c", []string{"CREATE TABLE #t (a int)", "WITH c AS (SELECT 1 AS z) SELECT z FROM c"}},
		{"CREATE TABLE #t (a int); INSERT #t VALUES (1); SELECT a FROM #t", []string{"CREATE TABLE #t (a int)", "INSERT #t VALUES (1)", "SELECT a FROM #t"}},
		{"CREATE TABLE #t (a int)", []string{"CREATE TABLE #t (a int)"}},
		{"CREATE TABLE #t (a int", []string{"CREATE TABLE #t (a int"}},
		{"CREATE", []string{"CREATE"}},
		{"CREATE TABLE #t (\"a)b\" int) SELECT 1", []string{"CREATE TABLE #t (\"a)b\" int)", "SELECT 1"}},
		{"CREATE TABLE #t (a int) AS x SELECT 1", []string{"CREATE TABLE #t (a int)", "AS x SELECT 1"}},
		{"CREATE TABLE #t (a int) WITH (DATA_COMPRESSION = NONE", []string{"CREATE TABLE #t (a int) WITH (DATA_COMPRESSION = NONE"}},
		{"CREATE TABLE #t (a int) FILESTREAM_ON fg INSERT #t VALUES (1)", []string{"CREATE TABLE #t (a int) FILESTREAM_ON fg", "INSERT #t VALUES (1)"}},
		{"CREATE TABLE #t (a int) AS EDGE INSERT #t VALUES (1)", []string{"CREATE TABLE #t (a int) AS EDGE", "INSERT #t VALUES (1)"}},
		{"CREATE COLUMNSTORE INDEX ix ON t (a) SELECT 1", []string{"CREATE COLUMNSTORE INDEX ix ON t (a)", "SELECT 1"}},
		{"CREATE PRIMARY XML INDEX ix ON t (a) SELECT 1", []string{"CREATE PRIMARY XML INDEX ix ON t (a)", "SELECT 1"}},
		{"CREATE SCHEMA s SELECT 1", []string{"CREATE SCHEMA s SELECT 1"}},
		{"CREATE TABLE #t", []string{"CREATE TABLE #t"}},
		{"CREATE TABLE ft AS FILETABLE SELECT 1", []string{"CREATE TABLE ft AS FILETABLE", "SELECT 1"}},
		{"CREATE TABLE ft AS FILETABLE WITH (FILETABLE_DIRECTORY = 'd') SELECT 1", []string{"CREATE TABLE ft AS FILETABLE WITH (FILETABLE_DIRECTORY = 'd')", "SELECT 1"}},
		{"CREATE TABLE ft AS SELECT 1", []string{"CREATE TABLE ft AS SELECT 1"}},
		{"CREATE INDEX ix ON t (throw) SELECT 1", []string{"CREATE INDEX ix ON t (throw)", "SELECT 1"}},
		{"CREATE VIEW v AS SELECT 1 AS a SELECT 2", []string{"CREATE VIEW v AS SELECT 1 AS a SELECT 2"}},
		{"CREATE PROCEDURE p AS SELECT 1 SELECT 2", []string{"CREATE PROCEDURE p AS SELECT 1 SELECT 2"}},
		{"CREATE FUNCTION f() RETURNS int AS BEGIN RETURN 1 END SELECT 2", []string{"CREATE FUNCTION f() RETURNS int AS BEGIN RETURN 1 END SELECT 2"}},
		{"CREATE TRIGGER tr ON t AFTER INSERT AS SELECT 1 SELECT 2", []string{"CREATE TRIGGER tr ON t AFTER INSERT AS SELECT 1 SELECT 2"}},
		{"ALTER VIEW v AS SELECT 1 AS a SELECT 2", []string{"ALTER VIEW v AS SELECT 1 AS a SELECT 2"}},
	} {
		if got := Split(c.in); !slices.Equal(got, c.want) {
			t.Errorf("Split(%q)\n  = %q\n  want %q", c.in, got, c.want)
		}
	}
}
