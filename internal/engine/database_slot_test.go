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

// perDatabase is a store that holds a different table D in each database it lists, and one more in the session's own database (master), so a read says which database it came from.
type perDatabase struct {
	*inmem.Backend
	dbs   map[string]*inmem.Backend
	names []string
	asked *int // how many times the list of databases was asked for
}

func newPerDatabase(t *testing.T) perDatabase {
	t.Helper()
	mk := func(rows ...string) *inmem.Backend {
		b := inmem.New()
		for _, sql := range append([]string{"CREATE TABLE D (Id INT, tag VARCHAR(10))"}, rows...) {
			if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
				t.Fatalf("%s: %v", sql, err)
			}
		}
		return b
	}
	p := perDatabase{Backend: mk("INSERT INTO D (Id, tag) VALUES (900, 'home')"), dbs: map[string]*inmem.Backend{}, names: []string{"master", "sales", "Ops", "dbo", "sys"}}
	p.dbs["sales"] = mk("INSERT INTO D (Id, tag) VALUES (1, 'sales')", "INSERT INTO D (Id, tag) VALUES (2, 'sales')", "INSERT INTO D (Id, tag) VALUES (3, 'sales')")
	p.dbs["Ops"] = mk("INSERT INTO D (Id, tag) VALUES (100, 'ops')", "INSERT INTO D (Id, tag) VALUES (101, 'ops')", "CREATE TABLE OnlyOps (Id INT)", "INSERT INTO OnlyOps (Id) VALUES (5)")
	p.dbs["dbo"] = mk("INSERT INTO D (Id, tag) VALUES (700, 'dbo')")
	p.dbs["sys"] = mk("INSERT INTO D (Id, tag) VALUES (800, 'sys')")
	return p
}

func (p perDatabase) Databases(context.Context) ([]string, error) {
	if p.asked != nil {
		*p.asked++
	}
	return p.names, nil
}

func (p perDatabase) DescribeDatabase(ctx context.Context, db string) (catalog.Schema, error) {
	if b, ok := p.dbs[db]; ok { // the backend is case-sensitive: the name must be as it lists it
		return b.Describe(ctx)
	}
	return p.Backend.Describe(ctx)
}

func (p perDatabase) Scan(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	if b, ok := p.dbs[q.Database]; ok {
		return b.Scan(ctx, q)
	}
	return p.Backend.Scan(ctx, q)
}

// inDatabase is the answer of a statement run in a session that is in db, as rows joined as the oracle prints them, or the error with its number and text.
func inDatabase(t *testing.T, b tds.Backend, db, sql string) string {
	t.Helper()
	res, _, err := engine.NewSession(b, db).ExecBatch(context.Background(), sql)
	if err != nil {
		text := sqlErrorText(err)
		var more interface{ Following() []error }
		if errors.As(err, &more) {
			for _, f := range more.Following() {
				text += " ; " + sqlErrorText(f)
			}
		}
		return text
	}
	last := res[len(res)-1]
	var out [][]any
	for last.Rows.Next() {
		v, verr := last.Rows.Values()
		if verr != nil {
			return sqlErrorText(verr)
		}
		out = append(out, v)
	}
	last.Rows.Close()
	return rowText(out)
}

// A two-part name whose first part is no schema of the session's database but a database the backend lists reads that database's table, in every place a table can stand, whatever database the session is in (1527; SQL Server answers Msg 208 for the form, and the gateway reads it on purpose, as the README of the gateway promises).
func TestATwoPartNameReadsTheDatabaseItNames(t *testing.T) {
	p := newPerDatabase(t)
	anywhere := []struct{ sql, want string }{
		{"SELECT COUNT(*) FROM [sales].D", "3"},
		{"SELECT COUNT(*) FROM sales.D", "3"},
		{"SELECT COUNT(*) FROM [ops].D", "2"},
		{"SELECT COUNT(*) FROM [OPS].[D]", "2"},
		{"SELECT COUNT(*) FROM [sales].dbo.D", "3"},
		{"SELECT Id FROM [ops].D ORDER BY Id", "100 ; 101"},
		{"SELECT tag FROM [sales].D WHERE Id = 2", "sales"},
		{"SELECT COUNT(*) FROM [ops].D a JOIN [ops].D b ON a.Id = b.Id", "2"},
		{"SELECT COUNT(*) FROM [ops].D a JOIN [sales].dbo.D b ON b.Id = a.Id - 99", "2"},
		{"SELECT COUNT(*) FROM [sales].D a JOIN [sales].D b ON a.Id < b.Id", "3"},
		{"SELECT COUNT(*) FROM (SELECT Id FROM [ops].D) q", "2"},
		{"WITH c AS (SELECT Id FROM [sales].D) SELECT COUNT(*) FROM c", "3"},
		{"SELECT Id FROM [ops].D UNION ALL SELECT Id FROM [sales].D ORDER BY Id", "1 ; 2 ; 3 ; 100 ; 101"},
		{"SELECT (SELECT COUNT(*) FROM [ops].D)", "2"},
		{"SELECT COUNT(*) FROM [sales].D a, [ops].D b", "6"},
		{"SELECT COUNT(*) FROM [ops].OnlyOps", "1"},
		{"SELECT COUNT(*) FROM [sales].sysobjects WHERE name = 'D'", "1"},
		{"SELECT COUNT(*) FROM [sales].D WHERE Id IN (SELECT Id - 98 FROM [ops].D)", "2"},
		{"SELECT COUNT(*) FROM [sales].D a JOIN (SELECT Id FROM [ops].D) q ON q.Id = a.Id + 99", "2"},
		{"SELECT tag FROM [sales].D GROUP BY tag HAVING COUNT(*) = (SELECT COUNT(*) FROM [sales].D)", "sales"},
		{"SELECT 1 + (SELECT COUNT(*) FROM [ops].D)", "3"},
		{"SELECT (SELECT COUNT(*) FROM [sales].D) * 2", "6"},
		{"SELECT COALESCE((SELECT COUNT(*) FROM [ops].D), 0)", "2"},
		{"SELECT COUNT(*) FROM [sales].D WHERE (SELECT COUNT(*) FROM [ops].D) = Id - 1", "1"},
		{"SELECT COUNT(*) FROM [sales].D WHERE Id = (SELECT COUNT(*) FROM [sales].D)", "1"},
		{"SELECT COUNT(*) FROM [sales].D WHERE EXISTS (SELECT 1 FROM [ops].OnlyOps)", "3"},
		{"SELECT COUNT(*) FROM [sales].D WHERE NOT Id IN (SELECT Id - 98 FROM [ops].D)", "1"},
		{"SELECT COUNT(*) FROM [sales].D WHERE Id = 1 OR Id IN (SELECT Id - 98 FROM [ops].D)", "3"},
		{"SELECT COUNT(*) FROM [sales].D WHERE Id > 0 AND Id IN (SELECT Id - 98 FROM [ops].D)", "2"},
	}
	for _, db := range []string{"master", "ops", "sales"} {
		for _, c := range anywhere {
			if got := inDatabase(t, p, db, c.sql); got != c.want {
				t.Errorf("in %s: %s\n got %s\nwant %s", db, c.sql, got, c.want)
			}
		}
	}
	mixed := []struct{ sql, want string }{
		{"SELECT COUNT(*) FROM D", "1"},
		{"SELECT COUNT(*) FROM D a JOIN [sales].D b ON b.Id < 3", "2"},
		{"SELECT COUNT(*) FROM [sales].D a JOIN D b ON a.Id < 3", "2"},
		{"SELECT COUNT(*) FROM D WHERE Id IN (SELECT Id + 899 FROM [sales].D)", "1"},
	}
	for _, c := range mixed {
		if got := inDatabase(t, p, "master", c.sql); got != c.want {
			t.Errorf("in master: %s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// A schema of the session's database wins over a database of the same name, a name that is neither a schema nor a database is Msg 208, and the three-part name and the table with no database are read as before (1527).
func TestTheSchemaSlotKeepsItsMeaning(t *testing.T) {
	p := newPerDatabase(t)
	cases := []struct{ sql, want string }{
		{"SELECT COUNT(*) FROM dbo.D", "1"},
		{"SELECT COUNT(*) FROM [dbo].[D]", "1"},
		{"SELECT COUNT(*) FROM dbo.D a JOIN dbo.D b ON a.Id = b.Id", "1"},
		{"SELECT COUNT(*) FROM nosuch.D", "208 Invalid object name 'nosuch.D'."},
		{"SELECT COUNT(*) FROM [ops].OnlyOps a JOIN nosuch.D b ON a.Id = b.Id", "208 Invalid object name 'nosuch.D'."},
		{"SELECT COUNT(*) FROM nosuch.D a JOIN [ops].OnlyOps b ON a.Id = b.Id", "208 Invalid object name 'nosuch.D'."},
		{"SELECT COUNT(*) FROM nosuch.D WHERE Id IN (SELECT Id FROM [ops].OnlyOps)", "208 Invalid object name 'nosuch.D'."},
		{"SELECT (SELECT COUNT(*) FROM [ops].OnlyOps), (SELECT COUNT(*) FROM nosuch.D)", "208 Invalid object name 'nosuch.D'."},
		{"WITH c AS (SELECT Id FROM [ops].OnlyOps) SELECT * FROM c JOIN nosuch.D d ON c.Id = d.Id", "208 Invalid object name 'nosuch.D'."},
		{"SELECT COUNT(*) FROM nosuch.D a, nosuch2.D c, [ops].OnlyOps b", "208 Invalid object name 'nosuch.D'. ; 208 Invalid object name 'nosuch2.D'."},
		{"SELECT COUNT(*) FROM [ops].OnlyOps a JOIN nosuch.D b ON a.Id = b.Id JOIN nosuch2.D c ON a.Id = c.Id", "208 Invalid object name 'nosuch.D'. ; 208 Invalid object name 'nosuch2.D'."},
		{"SELECT COUNT(*) FROM [ops].D a JOIN nosuch.D b ON a.Id = b.Id", "208 Invalid object name 'nosuch.D'."},
		{"SELECT COUNT(*) FROM sales.nosuch.D", "208 Invalid object name 'sales.nosuch.D'."},
		{"SELECT COUNT(*) FROM master.D", "1"},
		{"SELECT COUNT(*) FROM sys.tables WHERE name = 'D'", "1"},
		{"SELECT nosuchcol FROM [ops].OnlyOps", "207 Invalid column name 'nosuchcol'."},
		{"SELECT nosuch1, nosuch2 FROM [ops].OnlyOps", "207 Invalid column name 'nosuch1'. ; 207 Invalid column name 'nosuch2'."},
		{"SELECT nosuch1, nosuch2 FROM [ops].D", "207 Invalid column name 'nosuch1'. ; 207 Invalid column name 'nosuch2'."},
		{"SELECT a.nosuch1, b.nosuch2 FROM [ops].D a JOIN [sales].D b ON a.Id = b.Id", "207 Invalid column name 'nosuch1'. ; 207 Invalid column name 'nosuch2'."},
		{"SELECT nosuchcol FROM [ops].D a JOIN [sales].D b ON a.Id = b.Id", "207 Invalid column name 'nosuchcol'."},
		{"SELECT COUNT(*) FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_NAME = 'D'", "1"},
	}
	for _, c := range cases {
		if got := inDatabase(t, p, "master", c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
	plain := inmem.New()
	if _, _, err := engine.Exec(context.Background(), plain, "CREATE TABLE D (Id INT)"); err != nil {
		t.Fatal(err)
	}
	for sql, want := range map[string]string{
		"SELECT COUNT(*) FROM sales.D":  "208 Invalid object name 'sales.D'.",
		"SELECT COUNT(*) FROM master.D": "0",
		"SELECT COUNT(*) FROM D":        "0",
	} {
		if got := inDatabase(t, plain, "master", sql); got != want {
			t.Errorf("a backend with no databases: %s\n got %s\nwant %s", sql, got, want)
		}
	}
}

// The list of databases is asked for once for a statement that has a two-part name to resolve, and not at all for one that has none, and a temporary table behind a database name stays the temporary table (1527).
func TestTheDatabaseListIsAskedOnlyForANameThatNeedsIt(t *testing.T) {
	p := newPerDatabase(t)
	p.asked = new(int)
	for _, c := range []struct {
		sql   string
		asked int
	}{
		{"SELECT COUNT(*) FROM D", 0},
		{"SELECT COUNT(*) FROM dbo.D", 0},
		{"SELECT COUNT(*) FROM [sales].dbo.D", 0},
		{"SELECT COUNT(*) FROM [sales].D", 1},
		{"SELECT COUNT(*) FROM [sales].D a JOIN [ops].D b ON a.Id < b.Id", 1},
		{"SELECT COUNT(*) FROM nosuch.D", 2}, // the name is looked up once more where Msg 208 is decided
	} {
		*p.asked = 0
		inDatabase(t, p, "master", c.sql)
		if *p.asked != c.asked {
			t.Errorf("%s asked for the databases %d times, want %d", c.sql, *p.asked, c.asked)
		}
	}
	for _, sql := range []string{
		"CREATE TABLE #t (a INT); INSERT INTO #t VALUES (1); SELECT * FROM [ops].#t",
		"CREATE TABLE #t (a INT); INSERT INTO #t VALUES (1); SELECT x.a FROM #t x JOIN [ops].#t y ON x.a = y.a",
	} {
		if got := inDatabase(t, p, "master", sql); got != "1" {
			t.Errorf("%s reads %s, want 1 (a temporary table behind a database name is the temporary table)", sql, got)
		}
	}
}
