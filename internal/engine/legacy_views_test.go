// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func legacyRows(t *testing.T, s *engine.Session, sql string) [][]any {
	t.Helper()
	sets, err := runBatch(s, sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	if len(sets) != 1 {
		t.Fatalf("%s: %d result sets", sql, len(sets))
	}
	return sets[0]
}

// A bare or dbo-qualified legacy compatibility view reads as the sys view of its name (1510); the answers are SQL Server 2022's.
func TestLegacyViewsReadByTheirBareNames(t *testing.T) {
	for _, name := range []string{"sysobjects", "syscolumns", "sysindexes", "sysusers", "systypes"} {
		want := legacyRows(t, engine.NewSession(inmem.New(), "master"), "SELECT * FROM sys."+name)
		if len(want) == 0 {
			t.Fatalf("sys.%s answers no rows over inmem", name)
		}
		for _, form := range []string{name, "dbo." + name, "[dbo].[" + name + "]", strings.ToUpper(name), "dbo." + strings.ToUpper(name), "master.dbo." + name, "master..[" + name + "]"} {
			got := legacyRows(t, engine.NewSession(inmem.New(), "master"), "SELECT * FROM "+form)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("SELECT * FROM %s = %v; want the rows of sys.%s %v", form, got, name, want)
			}
		}
	}
}

func TestLegacyViewIdioms(t *testing.T) {
	for _, c := range []struct {
		sql  string
		want any
	}{
		{"IF EXISTS (SELECT * FROM sysobjects WHERE name = 'users' AND xtype = 'U') SELECT 1 ELSE SELECT 2", int64(1)},
		{"IF EXISTS (SELECT * FROM sysobjects WHERE name = 'nosuch' AND xtype = 'U') SELECT 1 ELSE SELECT 2", int64(2)},
		{"IF EXISTS (SELECT * FROM dbo.sysobjects WHERE id = OBJECT_ID(N'[dbo].[users]') AND OBJECTPROPERTY(id, N'IsUserTable') = 1) SELECT 1 ELSE SELECT 2", int64(1)},
		{"IF EXISTS (SELECT * FROM sysobjects WHERE name = 'users' AND type = 'U') SELECT 1 ELSE SELECT 2", int64(1)},
		{"IF NOT EXISTS (SELECT * FROM sysobjects WHERE name = 'nosuch' AND xtype = 'U') SELECT 1 ELSE SELECT 2", int64(1)},
		{"SELECT COUNT(*) FROM syscolumns WHERE id = OBJECT_ID('dbo.users')", int64(2)},
		{"SELECT COUNT(*) FROM syscolumns WHERE id = OBJECT_ID('dbo.nosuch')", int64(0)},
		{"SELECT COUNT(*) FROM systypes", int64(34)},
		{"SELECT COUNT(*) FROM sysindexes WHERE id = OBJECT_ID('dbo.users')", int64(1)},
		{"SELECT COUNT(*) FROM sysusers WHERE name = 'dbo'", int64(1)},
		{"SELECT COUNT(*) FROM syscolumns WHERE id = (SELECT id FROM sysobjects WHERE name = 'users' AND xtype = 'U')", int64(2)},
		{"SELECT COUNT(*) FROM sysobjects o JOIN syscolumns c ON c.id = o.id WHERE o.name = 'users'", int64(2)},
		{"SELECT COUNT(*) FROM dbo.sysobjects o INNER JOIN dbo.syscolumns c ON c.id = o.id INNER JOIN systypes t ON t.xusertype = c.xusertype WHERE o.name = 'users'", int64(2)},
		{"SELECT COUNT(*) FROM sysobjects o WHERE EXISTS (SELECT 1 FROM syscolumns c WHERE c.id = o.id AND c.name = 'name') AND o.xtype = 'U'", int64(5)},
		{"WITH t AS (SELECT name FROM sysobjects WHERE xtype = 'U') SELECT COUNT(*) FROM t", int64(11)},
		{"SELECT COUNT(*) FROM (SELECT name FROM dbo.sysobjects WHERE xtype = 'U') d", int64(11)},
		{"SELECT name FROM sysobjects WHERE xtype = 'U' AND name = 'users' UNION ALL SELECT name FROM syscolumns WHERE name = 'amount'", "users"},
	} {
		s := engine.NewSession(inmem.New(), "master")
		sets, err := runBatch(s, c.sql)
		if err != nil || len(sets) != 1 || len(sets[0]) == 0 {
			t.Errorf("%s = %v, %v", c.sql, sets, err)
			continue
		}
		if got := sets[0][0][0]; got != c.want {
			t.Errorf("%s = %v; want %v", c.sql, got, c.want)
		}
	}
}

// The columns old scripts read besides the ones the view had: type and crdate of sysobjects, xusertype, xprec, xscale and colorder of syscolumns (read from SQL Server 2022 over the same table).
func TestLegacyViewColumns(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	if got := legacyRows(t, s, "SELECT name, xtype, type FROM sysobjects WHERE name IN ('users', 'items') ORDER BY name"); fmt.Sprint(got) != "[[items U  U ] [users U  U ]]" {
		t.Errorf("sysobjects type = %v", got)
	}
	if got := legacyRows(t, s, "SELECT CASE WHEN crdate IS NULL THEN 'null' ELSE 'date' END, CASE WHEN refdate IS NULL THEN 'null' ELSE 'date' END FROM sysobjects WHERE name = 'users'"); fmt.Sprint(got) != "[[date date]]" {
		t.Errorf("sysobjects crdate = %v", got)
	}
	if got := legacyRows(t, s, "SELECT xtype, type FROM sysobjects WHERE parent_obj = OBJECT_ID('dbo.orders') AND xtype IN ('PK', 'F') ORDER BY xtype"); fmt.Sprint(got) != "[[F  F ] [PK K ]]" {
		t.Errorf("sysobjects constraint types = %v", got)
	}
	if got := legacyRows(t, s, "SELECT name, xtype, xusertype, length, xprec, xscale, colid, colorder FROM syscolumns WHERE id = OBJECT_ID('dbo.items') ORDER BY colid"); fmt.Sprint(got) != "[[id 127 127 8 19 0 1 1] [price 106 106 9 10 2 2 2] [ref 36 36 16 0 0 3 3] [made 42 42 8 27 7 4 4] [data 165 165 16 0 0 5 5]]" {
		t.Errorf("syscolumns = %v", got)
	}
}

// A table the database holds under the name of a legacy view is read, not the view; so is a WITH name; a schema other than dbo is no view's.
func TestLegacyViewNameOfAUserTable(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	for _, sql := range []string{"CREATE TABLE sysindexes (a int)", "INSERT INTO sysindexes (a) VALUES (7)"} {
		if _, err := runBatch(s, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if got := legacyRows(t, s, "SELECT a FROM sysindexes"); fmt.Sprint(got) != "[[7]]" {
		t.Errorf("a table named sysindexes reads %v; want its own row", got)
	}
	if got := legacyRows(t, s, "SELECT a FROM dbo.sysindexes"); fmt.Sprint(got) != "[[7]]" {
		t.Errorf("a table named dbo.sysindexes reads %v; want its own row", got)
	}
	if got := legacyRows(t, s, "SELECT COUNT(*) FROM sys.sysindexes WHERE id = OBJECT_ID('dbo.users')"); fmt.Sprint(got) != "[[1]]" {
		t.Errorf("sys.sysindexes beside a table of that name reads %v", got)
	}
	if got := legacyRows(t, s, "WITH sysobjects AS (SELECT 5 AS n) SELECT n FROM sysobjects"); fmt.Sprint(got) != "[[5]]" {
		t.Errorf("a WITH name sysobjects reads %v", got)
	}
	for _, sql := range []string{"SELECT * FROM foo.sysobjects", "SELECT * FROM guest.syscolumns"} {
		_, err := runBatch(s, sql)
		n, ok := err.(numbered)
		if err == nil || !ok || n.SQLNumber() != 208 {
			t.Errorf("%s answers %v; SQL Server answers Msg 208", sql, err)
		}
	}
}

// A view and a procedure that read a legacy name answer when they are read, not when they are made.
func TestLegacyViewReadFromAViewAndAProcedure(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	for _, sql := range []string{
		"CREATE VIEW dbo.vUserTables AS SELECT name FROM sysobjects WHERE xtype = 'U'",
		"CREATE PROCEDURE dbo.pColCount @t sysname AS SELECT COUNT(*) FROM syscolumns WHERE id = OBJECT_ID(@t)",
	} {
		if _, err := runBatch(s, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if got := legacyRows(t, s, "SELECT COUNT(*) FROM dbo.vUserTables WHERE name = 'users'"); fmt.Sprint(got) != "[[1]]" {
		t.Errorf("a view over sysobjects reads %v", got)
	}
	if got := legacyRows(t, s, "SELECT name, xtype, type, CASE WHEN crdate IS NULL THEN 'null' ELSE 'date' END FROM sysobjects WHERE name IN ('vUserTables', 'pColCount') ORDER BY name"); fmt.Sprint(got) != "[[pColCount P  P  date] [vUserTables V  V  date]]" {
		t.Errorf("sysobjects of a view and a procedure = %v", got)
	}
	if got := legacyRows(t, s, "EXEC dbo.pColCount 'dbo.users'"); fmt.Sprint(got) != "[[2]]" {
		t.Errorf("a procedure over syscolumns reads %v", got)
	}
}

type legacyDB struct{ *inmem.Backend }

func (b *legacyDB) Databases(context.Context) ([]string, error) {
	return []string{"master", "other"}, nil
}

func (b *legacyDB) DescribeDatabase(ctx context.Context, db string) (catalog.Schema, error) {
	if strings.EqualFold(db, "other") {
		return catalog.Schema{Tables: []catalog.Table{{Name: "sysusers", Columns: []catalog.Column{{Name: "a", Type: types.Type{Kind: types.Int64}}}}}}, nil
	}
	return b.Describe(ctx)
}

// The table is looked for in the database the name is written with.
func TestLegacyViewNameOfAUserTableInAnotherDatabase(t *testing.T) {
	s := engine.NewSession(&legacyDB{inmem.New()}, "master")
	for _, sql := range []string{"SELECT name FROM sysusers", "SELECT name FROM master.dbo.sysusers", "SELECT name FROM [MASTER]..sysusers"} {
		if got := legacyRows(t, s, sql); len(got) == 0 {
			t.Errorf("%s answers nothing; the view of master has rows", sql)
		}
	}
	if _, err := runBatch(s, "SELECT name FROM other.dbo.sysusers"); err == nil {
		t.Error("other.dbo.sysusers read the view of the database it is not in: its table has no name column")
	}
}

type legacyTyped struct{ *inmem.Backend }

func (b *legacyTyped) Describe(ctx context.Context) (catalog.Schema, error) {
	schema, err := b.Backend.Describe(ctx)
	schema.Tables = append(schema.Tables, catalog.Table{
		Name: "tLegacy",
		Columns: []catalog.Column{
			{Name: "a", Type: types.Type{Kind: types.String, Name: "sysname", MaxLen: 128}},
			{Name: "b", Type: types.Type{Kind: types.Int32, Nullable: true}},
		},
		Indexes: []catalog.Index{{Name: "UQ_tLegacy_b", Columns: []string{"b"}, Unique: true}},
	})
	return schema, err
}

func TestLegacyViewsOfASysnameColumnAndAUniqueConstraint(t *testing.T) {
	s := engine.NewSession(&legacyTyped{inmem.New()}, "master")
	if got := legacyRows(t, s, "SELECT name, xtype, xusertype, length, xprec, xscale, isnullable FROM syscolumns WHERE id = OBJECT_ID('dbo.tLegacy') ORDER BY colid"); fmt.Sprint(got) != "[[a 231 256 256 0 0 0] [b 56 56 4 10 0 1]]" {
		t.Errorf("syscolumns of a sysname column = %v", got)
	}
	if got := legacyRows(t, s, "SELECT name, xtype, type FROM sysobjects WHERE parent_obj = OBJECT_ID('dbo.tLegacy')"); fmt.Sprint(got) != "[[UQ_tLegacy_b UQ K ]]" {
		t.Errorf("sysobjects of a unique constraint = %v", got)
	}
}
