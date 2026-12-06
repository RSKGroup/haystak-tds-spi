// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// A table written behind a name that is no schema (a typo in the schema) is Msg 208, as it is in SQL Server, wherever a source can stand: a FROM, a join, a derived table, a WITH body, a set operation and a sub-select (1481). Each answer is SQL Server 2022's for the rows of D.
var unknownSchemaSetup = []string{
	"CREATE TABLE D (Id INT, n INT, s VARCHAR(20))",
	"INSERT INTO D (Id, n, s) VALUES (1, 10, 'a')",
	"INSERT INTO D (Id, n, s) VALUES (2, 20, 'b')",
	"INSERT INTO D (Id, n, s) VALUES (3, 20, 'c')",
	"INSERT INTO D (Id, n, s) VALUES (4, NULL, 'd')",
	"INSERT INTO D (Id, n, s) VALUES (5, 5, 'a')",
}

var unknownSchemaCases = []struct{ sql, want string }{
	{`SELECT * FROM nosuch.D`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT * FROM [nosuch].[D]`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT x.Id FROM nosuch.D x`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT COUNT(*) FROM nosuch.D`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT Id FROM D WHERE Id IN (SELECT Id FROM nosuch.D)`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM nosuch.D x WHERE x.Id = D.Id)`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT (SELECT MAX(Id) FROM nosuch.D) FROM D`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT * FROM D a JOIN nosuch.D b ON a.Id = b.Id`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT * FROM nosuch.D a JOIN D b ON a.Id = b.Id`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT * FROM D a LEFT JOIN nosuch.D b ON a.Id = b.Id`, "208 Invalid object name 'nosuch.D'."},
	{`WITH c AS (SELECT Id FROM nosuch.D) SELECT * FROM c`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT * FROM (SELECT Id FROM nosuch.D) q`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT Id FROM D UNION SELECT Id FROM nosuch.D`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT Id FROM nosuch.D UNION ALL SELECT Id FROM D`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT Id FROM nosuch.D WHERE Id > 2 ORDER BY Id`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT TOP 1 * FROM nosuch.D`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT Id FROM D WHERE Id > (SELECT AVG(Id) FROM nosuch.D)`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT * FROM nosuch.D, D`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT * FROM D WHERE Id = 1 AND n IN (SELECT n FROM nosuch.D)`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT * FROM nosuch.nosuch`, "208 Invalid object name 'nosuch.nosuch'."},
	{`SELECT * FROM D WHERE NOT EXISTS (SELECT 1 FROM nosuch.D)`, "208 Invalid object name 'nosuch.D'."},
	{`SELECT * FROM master.nosuch.D`, "208 Invalid object name 'master.nosuch.D'."},
	{`SELECT * FROM dbo.D ORDER BY Id`, "1|10|a ; 2|20|b ; 3|20|c ; 4|NULL|d ; 5|5|a"},
	{`SELECT * FROM [dbo].[D] WHERE Id = 2`, "2|20|b"},
	{`SELECT a.Id FROM dbo.D a JOIN dbo.D b ON a.Id = b.Id WHERE a.Id < 3 ORDER BY a.Id`, "1 ; 2"},
	{`SELECT Id FROM D WHERE Id IN (SELECT Id FROM dbo.D WHERE Id > 3) ORDER BY Id`, "4 ; 5"},
	{`WITH c AS (SELECT Id FROM dbo.D) SELECT * FROM c WHERE Id = 1`, "1"},
	{`SELECT Id FROM D UNION SELECT Id FROM dbo.D ORDER BY Id`, "1 ; 2 ; 3 ; 4 ; 5"},
	{`SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_NAME = 'D'`, "1"},
	{`SELECT COUNT(*) FROM sys.tables WHERE name = 'D'`, "1"},
	{`CREATE TABLE #t (a INT); INSERT INTO #t VALUES (1); SELECT * FROM nosuch.#t`, "1"},
	{`CREATE TABLE #t (a INT); INSERT INTO #t VALUES (1); SELECT x.a FROM #t x JOIN nosuch.#t y ON x.a = y.a`, "1"},
	{`SELECT TOP 1 Id FROM D a JOIN sys.tables t ON t.name = 'D' ORDER BY Id`, "1"},
}

func TestATableBehindAnUnknownSchemaIsInvalid(t *testing.T) {
	b := storedFixture(t, unknownSchemaSetup...)
	for _, c := range unknownSchemaCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

type listedDatabases struct {
	*inmem.Backend
	names []string
}

func (l listedDatabases) Databases(context.Context) ([]string, error) { return l.names, nil }

func (l listedDatabases) DescribeDatabase(ctx context.Context, _ string) (catalog.Schema, error) {
	return l.Describe(ctx)
}

// The name of a database in the schema slot (a two-part [database].table, which the README of the gateway writes) is not a typo: the session's database, a system database and a database the backend lists are read as they were, and any other name is Msg 208.
func TestATableBehindADatabaseNameIsStillRead(t *testing.T) {
	b := listedDatabases{inmem.New(), []string{"sales", "Zeta"}}
	for _, sql := range unknownSchemaSetup {
		if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	cases := []struct{ sql, want string }{
		{"SELECT COUNT(*) FROM sales.D", "5"},
		{"SELECT COUNT(*) FROM [zeta].D", "5"},
		{"SELECT COUNT(*) FROM [Sales].[D]", "5"},
		{"SELECT COUNT(*) FROM master.D", "5"},
		{"SELECT COUNT(*) FROM tempdb.D", "5"},
		{"SELECT COUNT(*) FROM sales.dbo.D", "5"},
		{"SELECT COUNT(*) FROM D a JOIN sales.D b ON a.Id = b.Id", "5"},
		{"SELECT COUNT(*) FROM nosales.D", "208 Invalid object name 'nosales.D'."},
		{"SELECT COUNT(*) FROM D a JOIN nosales.D b ON a.Id = b.Id", "208 Invalid object name 'nosales.D'."},
	}
	for _, c := range cases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
	plain := storedFixture(t, unknownSchemaSetup...)
	for sql, want := range map[string]string{
		"SELECT COUNT(*) FROM master.D": "5",
		"SELECT COUNT(*) FROM sales.D":  "208 Invalid object name 'sales.D'.",
	} {
		if got := answerText(t, plain, sql); got != want {
			t.Errorf("%s\n got %s\nwant %s", sql, got, want)
		}
	}
}

type brokenDatabases struct{ *inmem.Backend }

func (brokenDatabases) Databases(context.Context) ([]string, error) {
	return nil, errors.New("no list")
}

func (b brokenDatabases) DescribeDatabase(ctx context.Context, _ string) (catalog.Schema, error) {
	return b.Describe(ctx)
}

func answerIn(t *testing.T, b tds.Backend, db, sql string) string {
	t.Helper()
	res, _, err := engine.NewSession(b, db).ExecBatch(context.Background(), sql)
	if err != nil {
		return sqlErrorText(err)
	}
	var rows [][]any
	last := res[len(res)-1]
	defer last.Rows.Close()
	for last.Rows.Next() {
		v, verr := last.Rows.Values()
		if verr != nil {
			return sqlErrorText(verr)
		}
		rows = append(rows, v)
	}
	if e := last.Rows.Err(); e != nil {
		return sqlErrorText(e)
	}
	return rowText(rows)
}

// The database of the session is read from the schema slot whatever its name, a system database stays one, and a backend that cannot list its databases leaves a name it does not know to be read as before.
func TestADatabaseNameInTheSchemaSlotIsReadByItsSource(t *testing.T) {
	b := listedDatabases{inmem.New(), []string{"sales"}}
	for _, sql := range unknownSchemaSetup {
		if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for sql, want := range map[string]string{
		"SELECT COUNT(*) FROM warehouse.D":                           "5",
		"SELECT COUNT(*) FROM [Warehouse].D":                         "5",
		"SELECT COUNT(*) FROM master.D":                              "5",
		"SELECT COUNT(*) FROM msdb.D":                                "5",
		"SELECT COUNT(*) FROM sales.D":                               "5",
		"SELECT COUNT(*) FROM elsewhere.D":                           "208 Invalid object name 'elsewhere.D'.",
		"SELECT COUNT(*) FROM D x JOIN elsewhere.D y ON x.Id = y.Id": "208 Invalid object name 'elsewhere.D'.",
	} {
		if got := answerIn(t, b, "warehouse", sql); got != want {
			t.Errorf("%s\n got %s\nwant %s", sql, got, want)
		}
	}
	if _, _, err := engine.Exec(engine.WithDatabase(context.Background(), "warehouse"), b, "CREATE VIEW vw AS SELECT Id FROM warehouse.D"); err != nil {
		t.Fatal(err)
	}
	if got, want := answerIn(t, b, "warehouse", "SELECT COUNT(*) FROM vw"), "5"; got != want {
		t.Errorf("a view that names its own database: got %s, want %s", got, want)
	}
	broken := brokenDatabases{inmem.New()}
	for _, sql := range unknownSchemaSetup {
		if _, _, err := engine.Exec(context.Background(), broken, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if got, want := answerIn(t, broken, "warehouse", "SELECT COUNT(*) FROM elsewhere.D"), "5"; got != want {
		t.Errorf("a backend that cannot list its databases: got %s, want %s", got, want)
	}
}
