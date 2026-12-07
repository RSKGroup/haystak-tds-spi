// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const (
	intoMissingName = "1038 An object or column name is missing or empty. For SELECT INTO statements, verify each column has a name. For other statements, look for empty alias names. Aliases defined as \"\" or [] are not allowed. Change the alias to a valid name."
	intoDupID       = "2705 Column names in each table must be unique. Column name 'Id' in table '#u' is specified more than once."
)

// SELECT ... INTO #t makes the temporary table from the columns of the SELECT and the rows it answers (1516). Each answer is SQL Server 2022's for the same batch over the rows of outerBareSetup.
var selectIntoCases = []struct{ sql, want string }{
	{"SELECT n INTO #u FROM D; SELECT COUNT(*) FROM #u", "5"},
	{"SELECT Id, n, s INTO #u FROM D; SELECT Id, n, s FROM #u ORDER BY Id", "1|10|a ; 2|20|b ; 3|20|c ; 4|NULL|d ; 5|5|a"},
	{"SELECT * INTO #u FROM D; SELECT * FROM #u ORDER BY Id", "1|10|a ; 2|20|b ; 3|20|c ; 4|NULL|d ; 5|5|a"},
	{"SELECT D.*, R.n AS rn INTO #u FROM D JOIN R ON R.Id = D.Id; SELECT * FROM #u ORDER BY Id", "1|10|a|10 ; 2|20|b|20 ; 5|5|a|5"},
	{"SELECT Id + 1 AS e INTO #u FROM D; SELECT e FROM #u ORDER BY e", "2 ; 3 ; 4 ; 5 ; 6"},
	{"SELECT x = Id INTO #u FROM D; SELECT x FROM #u", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT 1 AS a, 'x' AS b INTO #u; SELECT a, b FROM #u", "1|x"},
	{"SELECT Id INTO #u FROM D WHERE 1 = 0; SELECT COUNT(*) FROM #u", "0"},
	{"SELECT Id, n INTO #u FROM D WHERE Id = 99; SELECT Id, n FROM #u", ""},
	{"SELECT Id INTO #u FROM D; INSERT INTO #u VALUES (9); SELECT COUNT(*) FROM #u", "6"},
	{"SELECT Id INTO #u FROM D INSERT INTO #u SELECT Id FROM R SELECT COUNT(*) FROM #u", "8"},
	{"SELECT Id INTO #u FROM D; INSERT INTO #u SELECT Id FROM R; SELECT COUNT(*) FROM #u", "8"},
	{"SELECT Id INTO #u FROM D SELECT COUNT(*) FROM #u", "5"},
	{"SELECT TOP 2 Id INTO #u FROM D ORDER BY Id DESC; SELECT Id FROM #u ORDER BY Id", "4 ; 5"},
	{"SELECT TOP (2) Id INTO #u FROM D; SELECT COUNT(*) FROM #u", "2"},
	{"SELECT DISTINCT s INTO #u FROM D; SELECT COUNT(*) FROM #u", "4"},
	{"SELECT s, COUNT(*) AS c INTO #u FROM D GROUP BY s; SELECT s, c FROM #u ORDER BY s", "a|2 ; b|1 ; c|1 ; d|1"},
	{"SELECT Id INTO #u FROM D UNION ALL SELECT Id FROM R; SELECT COUNT(*) FROM #u", "8"},
	{"SELECT Id INTO #u FROM D UNION SELECT Id FROM R; SELECT COUNT(*) FROM #u", "5"},
	{"SELECT Id INTO #u FROM D INTERSECT SELECT Id FROM R; SELECT COUNT(*) FROM #u", "3"},
	{"SELECT Id INTO #u FROM D EXCEPT SELECT Id FROM R; SELECT COUNT(*) FROM #u", "2"},
	{"SELECT Id INTO #u FROM (SELECT Id FROM D UNION SELECT Id FROM R) q; SELECT COUNT(*) FROM #u", "5"},
	{"SELECT Id INTO #u FROM D WHERE Id IN (SELECT Id FROM R); SELECT COUNT(*) FROM #u", "3"},
	{"WITH c AS (SELECT Id FROM D) SELECT Id INTO #u FROM c; SELECT COUNT(*) FROM #u", "5"},
	{"SELECT s AS nm INTO #u FROM D; SELECT nm FROM #u ORDER BY nm", "a ; a ; b ; c ; d"},
	{"SELECT Id AS [my col] INTO #u FROM D; SELECT [my col] FROM #u ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT CAST(Id AS varchar(10)) AS c INTO #u FROM D; SELECT c FROM #u ORDER BY c", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT CAST(Id AS decimal(9,2)) AS c INTO #u FROM D; SELECT SUM(c) FROM #u", "15.00"},
	{"SELECT n INTO #u FROM D; SELECT COUNT(n), COUNT(*) FROM #u", "4|5"},
	{"SELECT n AS a INTO #u FROM D WHERE n IS NULL; SELECT COUNT(*) FROM #u", "1"},
	{"SELECT Id INTO #u FROM D; SELECT t.Id FROM #u t JOIN D ON D.Id = t.Id ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT Id INTO [#u] FROM D; SELECT COUNT(*) FROM [#u]", "5"},
	{"SELECT Id INTO ##g FROM D; SELECT COUNT(*) FROM ##g", "5"},
	{"SELECT s INTO #u FROM D; SELECT s, LEN(s) FROM #u WHERE s = 'a'", "a|1 ; a|1"},
	{"SELECT n INTO #u FROM D WHERE n > 5; SELECT SUM(n) FROM #u", "50"},
	{"SELECT COUNT(*) AS c INTO #u FROM D; SELECT c FROM #u", "5"},
	{"SELECT NULL AS a INTO #u; SELECT a FROM #u", "NULL"},
	{"SELECT @@ROWCOUNT AS r INTO #u; SELECT r FROM #u", "0"},
	{"SELECT @@SERVERNAME AS s INTO #u; SELECT COUNT(*) FROM #u", "1"},
	{"SELECT DB_NAME() AS d INTO #u; SELECT COUNT(*) FROM #u", "1"},
	{"SELECT @@VERSION INTO #u", intoMissingName},
	{"SELECT @@SPID AS sp INTO #u; SELECT COUNT(*) FROM #u", "1"},
	{"SELECT SERVERPROPERTY('ProductVersion') AS v INTO #u; SELECT COUNT(*) FROM #u", "1"},
	{"SELECT NULL AS a INTO #u; INSERT INTO #u VALUES (5); SELECT SUM(a) FROM #u", "5"},
	{"SELECT Id INTO #u FROM D ORDER BY Id DESC; SELECT COUNT(*) FROM #u", "5"},
	{"SELECT Id INTO #u FROM D; SELECT * INTO #v FROM #u; SELECT COUNT(*) FROM #v", "5"},
	{"SELECT a.Id AS i1, b.Id AS i2 INTO #u FROM D a JOIN R b ON a.Id = b.Id; SELECT i1, i2 FROM #u ORDER BY i1", "1|1 ; 2|2 ; 5|5"},
	{"SELECT 'abc' AS a, 1.5 AS b, 2 AS c, GETDATE() AS d INTO #u; SELECT a, b, c FROM #u", "abc|1.5|2"},
	{"SELECT s INTO #u FROM D; INSERT INTO #u VALUES ('zzz'); SELECT s FROM #u ORDER BY s", "a ; a ; b ; c ; d ; zzz"},
	{"SELECT Id INTO #u FROM D; INSERT INTO #u VALUES ('7'); SELECT SUM(Id) FROM #u", "22"},
	{"SELECT CAST(1 AS bigint) AS a INTO #u; INSERT INTO #u VALUES (5000000000); SELECT SUM(a) FROM #u", "5000000001"},
	{"SELECT Id INTO #u FROM D; DECLARE @t TABLE (a int); INSERT INTO @t SELECT Id FROM #u; SELECT COUNT(*) FROM @t", "5"},
	{"DECLARE @x int = 1; IF @x = 1 BEGIN SELECT Id INTO #u FROM D END; SELECT COUNT(*) FROM #u", "5"},
	{"BEGIN TRY SELECT Id INTO #u FROM D END TRY BEGIN CATCH SELECT 0 END CATCH; SELECT COUNT(*) FROM #u", "5"},
	{"DECLARE @i int = 0; WHILE @i < 2 BEGIN SELECT Id INTO #u FROM D; DROP TABLE #u; SET @i = @i + 1 END; SELECT 1", "1"},
	{"SET FMTONLY ON; SELECT Id INTO #u FROM D; SET FMTONLY OFF; SELECT COUNT(*) FROM #u", "208 Invalid object name '#u'."},
	{"SELECT Id, Id INTO #u FROM D", intoDupID},
	{"SELECT Id AS a, n AS a INTO #u FROM D", "2705 Column names in each table must be unique. Column name 'a' in table '#u' is specified more than once."},
	{"SELECT Id AS a, n AS A INTO #u FROM D", "2705 Column names in each table must be unique. Column name 'A' in table '#u' is specified more than once."},
	{"SELECT a.Id, b.Id INTO #u FROM D a JOIN R b ON a.Id = b.Id", intoDupID},
	{"SELECT Id, Id INTO [#u] FROM D", intoDupID},
	{"SELECT Id + 1 INTO #u FROM D", intoMissingName},
	{"SELECT 1 INTO #u", intoMissingName},
	{"SELECT COUNT(*) INTO #u FROM D", intoMissingName},
	{"SELECT Id, Id, Id + 1 INTO #u FROM D", intoMissingName},
	{"SELECT Id + 1, Id, Id INTO #u FROM D", intoMissingName},
	{"SELECT a INTO @t FROM D", "102 Incorrect syntax near '@t'."},
	{"DECLARE @t TABLE (a int); SELECT Id INTO @t FROM D", "102 Incorrect syntax near '@t'."},
	{"SELECT Id INTO #u FROM D; SELECT Id INTO #u FROM R", "2714 There is already an object named '#u' in the database."},
	{"SELECT 1 AS a INTO #u; SELECT 2 AS b INTO #U", "2714 There is already an object named '#U' in the database."},
	{"SELECT 1 AS a INTO #u; SELECT Id + 1 INTO #u FROM D", "2714 There is already an object named '#u' in the database."},
	{"SELECT nosuch INTO #u FROM D", "207 Invalid column name 'nosuch'."},
	{"SELECT Id INTO #u FROM nosuch", "208 Invalid object name 'nosuch'."},
}

func TestASelectIntoMakesTheTemporaryTableOfItsColumnsAndRows(t *testing.T) {
	for _, c := range selectIntoCases {
		b := storedFixture(t, outerBareSetup...)
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// The columns of a table made by SELECT INTO are read back as the SELECT described them: SQL Server keeps the type of each column, and a NULL constant is an int.
func TestASelectIntoTableKeepsTheTypesOfTheColumnsItWasMadeFrom(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	described := func(sql string) []catalog.Column {
		rs, err := engine.Query(context.Background(), b, sql)
		if err != nil {
			t.Errorf("%s: %v", sql, err)
			return nil
		}
		defer rs.Close()
		return rs.Columns()
	}
	for _, c := range []struct {
		source string
		kind   types.Kind
	}{
		{"CAST(Id AS decimal(9,2))", types.Decimal},
		{"CAST(Id AS varchar(10))", types.String},
		{"CAST(Id AS bigint)", types.Int64},
		{"CAST(Id AS smallint)", types.Int16},
		{"CAST(Id AS bit)", types.Bool},
		{"CAST('2026-01-02' AS date)", types.Time},
		{"CAST('2026-01-02 10:30:00.123' AS datetime2(3))", types.Time},
		{"CAST(Id AS float)", types.Float64},
		{"CAST(Id AS money)", types.Decimal},
		{"NULL", types.Int32},
	} {
		from := described("SELECT " + c.source + " AS c FROM D")
		into := described("SELECT " + c.source + " AS c INTO #u FROM D; SELECT c FROM #u")
		if len(from) != 1 || len(into) != 1 {
			t.Errorf("%s: %d and %d columns", c.source, len(from), len(into))
			continue
		}
		f, g := from[0].Type, into[0].Type
		if c.source == "NULL" {
			f = types.Type{Kind: types.Int32, Name: "int"}
		}
		if g.Kind != c.kind || g.Kind != f.Kind || !strings.EqualFold(g.Name, f.Name) || g.MaxLen != f.MaxLen || g.Precision != f.Precision || g.Scale != f.Scale || g.ScaleDeclared != f.ScaleDeclared || g.Nullable == f.NonNull {
			t.Errorf("%s: the table has %+v, the SELECT described %+v", c.source, g, f)
		}
	}
}

// A SELECT INTO of a table that is not a temporary table is refused as it was, and makes nothing in the session's store.
func TestASelectIntoARealTableIsStillRefused(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	if got := answerText(t, b, "SELECT Id INTO dbo.t407x FROM D"); !strings.HasPrefix(got, "156 ") {
		t.Errorf("got %s, want error 156", got)
	}
}
