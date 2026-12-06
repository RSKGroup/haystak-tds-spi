// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package infoschema

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func columnRowsOf(t *testing.T, view, db string, vc ViewColumns, where string) [][]any {
	t.Helper()
	schema, rts := catalogFixture()
	q := &tds.Query{Schema: "INFORMATION_SCHEMA", Table: view}
	if where != "" {
		q.Where = &tds.Expr{Pred: &tds.Predicate{Column: "TABLE_NAME", Op: tds.OpEq, Value: where}}
	}
	rs, handled, err := ResolveInCatalog(schema, rts, q, nil, db, vc)
	if err != nil || !handled {
		t.Fatalf("%s: handled %v err %v", view, handled, err)
	}
	defer rs.Close()
	var out [][]any
	for rs.Next() {
		v, err := rs.Values()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

func TestColumnsListsTheColumnsOfAView(t *testing.T) {
	asked := []string{}
	vc := func(name string) []catalog.Column {
		asked = append(asked, name)
		return []catalog.Column{
			{Name: "id", Type: types.Type{Kind: types.Int64}},
			{Name: "label", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 30, Nullable: true}, Default: "('x')"},
		}
	}
	rows := columnRowsOf(t, "COLUMNS", "alpha", vc, "vUsers")
	if len(rows) != 2 {
		t.Fatalf("%d rows for the view, want 2: %v", len(rows), rows)
	}
	want := [][]any{
		{"alpha", "dbo", "vUsers", "id", int64(1), nil, "NO", "bigint", nil},
		{"alpha", "dbo", "vUsers", "label", int64(2), nil, "YES", "varchar", int64(30)},
	}
	for i, w := range want {
		for j, v := range w {
			if rows[i][j] != v {
				t.Errorf("row %d column %d = %v, want %v (row %v)", i, j, rows[i][j], v, rows[i])
			}
		}
	}
	if len(asked) != 1 || asked[0] != "vUsers" {
		t.Errorf("the resolver was asked for %v, want vUsers once (not the procedure or the function)", asked)
	}
	if rows := columnRowsOf(t, "COLUMNS", "alpha", vc, "users"); len(rows) != 2 {
		t.Errorf("the table keeps its %d rows, want 2", len(rows))
	}
}

func TestColumnsOfAViewTheResolverCannotReadAreNone(t *testing.T) {
	if rows := columnRowsOf(t, "COLUMNS", "", func(string) []catalog.Column { return nil }, "vUsers"); len(rows) != 0 {
		t.Errorf("a view that reads nothing lists %v", rows)
	}
	if rows := columnRowsOf(t, "COLUMNS", "", nil, "vUsers"); len(rows) != 0 {
		t.Errorf("no resolver lists %v", rows)
	}
	vc := func(string) []catalog.Column {
		return []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int64}}}
	}
	if rows := columnRowsOf(t, "COLUMNS", "", vc, "vUsers"); len(rows) != 1 || rows[0][0] != "haystak" {
		t.Errorf("with no database name the view's catalog is haystak: %v", rows)
	}
}

func TestOnlyColumnsAsksForTheColumnsOfAView(t *testing.T) {
	asked := 0
	vc := func(string) []catalog.Column { asked++; return nil }
	for _, v := range []string{"TABLES", "VIEWS", "VIEW_COLUMN_USAGE", "ROUTINES", "TABLE_CONSTRAINTS", "SCHEMATA"} {
		columnRowsOf(t, v, "", vc, "")
	}
	if asked != 0 {
		t.Errorf("view columns were read %d times by views that do not list them", asked)
	}
}

func TestColumnsKeepsTheDefaultOfATableColumn(t *testing.T) {
	schema, rts := catalogFixture()
	schema.Tables[0].Columns[1].Default = "('anon')"
	q := &tds.Query{Schema: "INFORMATION_SCHEMA", Table: "COLUMNS", Where: &tds.Expr{Pred: &tds.Predicate{Column: "TABLE_NAME", Op: tds.OpEq, Value: "users"}}}
	rs, _, err := ResolveInCatalog(schema, rts, q, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var def []any
	for rs.Next() {
		v, _ := rs.Values()
		def = append(def, v[5])
	}
	if len(def) != 2 || def[0] != nil || def[1] != "('anon')" {
		t.Errorf("COLUMN_DEFAULT of users = %v, want [<nil> ('anon')]", def)
	}
}
