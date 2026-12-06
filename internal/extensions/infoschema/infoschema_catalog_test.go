// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package infoschema

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func catalogFixture() (catalog.Schema, []*tds.Routine) {
	schema := sampleSchema()
	schema.Tables[0].Catalog = "alpha"
	rts := []*tds.Routine{
		{Name: "vUsers", Kind: tds.RoutineView, Body: "SELECT id, name FROM users"},
		{Name: "pUser", Kind: tds.RoutineProc, Params: []tds.RoutineParam{{Name: "@id", Type: "int"}}, Body: "SELECT id FROM users WHERE id = @id"},
		{Name: "fUser", Kind: tds.RoutineFunc, Params: []tds.RoutineParam{{Name: "@id", Type: "int"}}, Body: "RETURN 1"},
	}
	return schema, rts
}

func catalogColumns(t *testing.T, view, db string) map[string][]string {
	t.Helper()
	schema, rts := catalogFixture()
	q := &tds.Query{Schema: "INFORMATION_SCHEMA", Table: view}
	rs, handled, err := ResolveInCatalog(schema, rts, q, nil, db, nil)
	if err != nil || !handled {
		t.Fatalf("%s: handled %v err %v", view, handled, err)
	}
	defer rs.Close()
	cols := rs.Columns()
	got := map[string][]string{}
	for rs.Next() {
		v, err := rs.Values()
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range cols {
			if s, ok := v[i].(string); ok {
				got[c.Name] = append(got[c.Name], s)
			}
		}
	}
	return got
}

func TestEveryViewOfTheDatabaseReadsTheNameOfTheSessionsDatabase(t *testing.T) {
	for _, c := range []struct {
		view string
		cols []string
		rows int
	}{
		{"VIEWS", []string{"TABLE_CATALOG"}, 1},
		{"VIEW_TABLE_USAGE", []string{"VIEW_CATALOG", "TABLE_CATALOG"}, 1},
		{"VIEW_COLUMN_USAGE", []string{"VIEW_CATALOG", "TABLE_CATALOG"}, 2},
		{"ROUTINES", []string{"SPECIFIC_CATALOG", "ROUTINE_CATALOG"}, 2},
		{"PARAMETERS", []string{"SPECIFIC_CATALOG"}, 2},
		{"SCHEMATA", []string{"CATALOG_NAME"}, 3},
		{"TABLES", []string{"TABLE_CATALOG"}, 2},
	} {
		got := catalogColumns(t, c.view, "alpha")
		for _, col := range c.cols {
			if len(got[col]) != c.rows {
				t.Errorf("%s.%s has %d rows, want %d", c.view, col, len(got[col]), c.rows)
			}
			for _, v := range got[col] {
				if v != "alpha" {
					t.Errorf("%s.%s reads %q, want the session's database alpha", c.view, col, v)
				}
			}
		}
	}
}

func TestTheDefaultCatalogIsHaystakWhereTheBackendHasNoDatabaseName(t *testing.T) {
	for _, c := range []struct{ view, col string }{
		{"VIEWS", "TABLE_CATALOG"}, {"ROUTINES", "ROUTINE_CATALOG"}, {"SCHEMATA", "CATALOG_NAME"}, {"VIEW_TABLE_USAGE", "VIEW_CATALOG"}, {"PARAMETERS", "SPECIFIC_CATALOG"},
	} {
		for _, v := range catalogColumns(t, c.view, "")[c.col] {
			if v != "haystak" {
				t.Errorf("%s.%s reads %q with no database name, want haystak", c.view, c.col, v)
			}
		}
	}
	if got := catalogColumns(t, "TABLES", "")["TABLE_CATALOG"]; len(got) != 2 || got[0] != "alpha" || got[1] != "haystak" {
		t.Errorf("TABLES catalogs %v, want the table's own then haystak for the view", got)
	}
}

func TestTheTablesAViewUsesKeepTheirOwnCatalog(t *testing.T) {
	schema, rts := catalogFixture()
	schema.Tables = append(schema.Tables, catalog.Table{Name: "other", Catalog: "beta", Columns: []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int64}}}})
	rts[0].Body = "SELECT u.id FROM users u JOIN other o ON o.id = u.id"
	q := &tds.Query{Schema: "INFORMATION_SCHEMA", Table: "VIEW_TABLE_USAGE"}
	rs, _, err := ResolveInCatalog(schema, rts, q, nil, "alpha", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	got := map[string]string{}
	for rs.Next() {
		v, _ := rs.Values()
		got[v[5].(string)] = v[0].(string) + "/" + v[3].(string)
	}
	if got["users"] != "alpha/alpha" || got["other"] != "alpha/beta" {
		t.Errorf("view and table catalogs %v, want users alpha/alpha and other alpha/beta", got)
	}
	rts[0].Body = "SELECT o.id FROM other o"
	q = &tds.Query{Schema: "INFORMATION_SCHEMA", Table: "VIEW_COLUMN_USAGE"}
	cs, _, err := ResolveInCatalog(schema, rts, q, nil, "alpha", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	n := 0
	for cs.Next() {
		v, _ := cs.Values()
		n++
		if v[0] != "alpha" || v[3] != "beta" || v[5] != "other" {
			t.Errorf("VIEW_COLUMN_USAGE row %v, want the view in alpha over the table other of beta", v)
		}
	}
	if n != 1 {
		t.Errorf("VIEW_COLUMN_USAGE has %d rows, want 1", n)
	}
}
