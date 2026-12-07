// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sysviews_test

import (
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/sysviews"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func keyedSchema() catalog.Schema {
	i32 := types.Type{Kind: types.Int32}
	return catalog.Schema{Tables: []catalog.Table{
		{Name: "Dept", Columns: []catalog.Column{{Name: "DeptId", Type: i32}, {Name: "Code", Type: i32}}, PrimaryKey: []string{"DeptId"},
			Indexes: []catalog.Index{{Name: "UQ_Dept_Code", Columns: []string{"Code"}, Unique: true}}},
		{Name: "Emp", Columns: []catalog.Column{{Name: "EmpId", Type: i32}, {Name: "DeptId", Type: i32}, {Name: "Qty", Type: i32, Default: "((1))"}},
			PrimaryKey:  []string{"EmpId"},
			ForeignKeys: []catalog.ForeignKey{{Columns: []string{"DeptId"}, RefTable: "Dept", RefColumns: []string{"DeptId"}}},
			Checks:      []catalog.Check{{Name: "CK_Emp_Qty", Expression: "([Qty]>(0))"}}},
	}}
}

func resolveKeyed(t *testing.T, rts []*tds.Routine, vc sysviews.ViewColumns, sql string) [][]any {
	t.Helper()
	q, err := tsql.Parse(sql)
	if err != nil {
		t.Fatalf("parse %q: %v", sql, err)
	}
	rows, handled, err := sysviews.ResolveViews(keyedSchema(), rts, []string{"shop"}, tds.Principal{}, nil, 0, q, nil, vc)
	if err != nil || !handled {
		t.Fatalf("resolve %q: handled %v err %v", sql, handled, err)
	}
	var out [][]any
	for rows.Next() {
		v, err := rows.Values()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

func TestObjectsListsEachConstraintBeneathItsTable(t *testing.T) {
	rows := resolveKeyed(t, nil, nil, "SELECT name, type, type_desc, object_id, parent_object_id FROM sys.objects WHERE parent_object_id <> 0")
	want := map[string][2]string{
		"PK_Dept":      {"PK", "PRIMARY_KEY_CONSTRAINT"},
		"UQ_Dept_Code": {"UQ", "UNIQUE_CONSTRAINT"},
		"PK_Emp":       {"PK", "PRIMARY_KEY_CONSTRAINT"},
		"FK_Emp_Dept":  {"F", "FOREIGN_KEY_CONSTRAINT"},
		"CK_Emp_Qty":   {"C", "CHECK_CONSTRAINT"},
		"DF_Emp_Qty":   {"D", "DEFAULT_CONSTRAINT"},
	}
	parent := map[string]string{"PK_Dept": "Dept", "UQ_Dept_Code": "Dept", "PK_Emp": "Emp", "FK_Emp_Dept": "Emp", "CK_Emp_Qty": "Emp", "DF_Emp_Qty": "Emp"}
	if len(rows) != len(want) {
		t.Fatalf("%d constraint rows, want %d: %v", len(rows), len(want), rows)
	}
	for _, r := range rows {
		name := str(r[0])
		w, ok := want[name]
		if !ok {
			t.Errorf("unexpected constraint row %q", name)
			continue
		}
		if got := strings.TrimSpace(str(r[1])); got != w[0] || str(r[2]) != w[1] {
			t.Errorf("%s: type %q %q, want %q %q", name, got, str(r[2]), w[0], w[1])
		}
		if r[3].(int64) != functions.ObjectID(name) {
			t.Errorf("%s: object_id %v is not OBJECT_ID(%q)", name, r[3], name)
		}
		if r[4].(int64) != functions.ObjectID(parent[name]) {
			t.Errorf("%s: parent_object_id %v is not OBJECT_ID(%q)", name, r[4], parent[name])
		}
	}
}

func TestObjectsHoldsTheSameConstraintsAsTheTypedViews(t *testing.T) {
	all := set(resolveKeyed(t, nil, nil, "SELECT name FROM sys.objects WHERE parent_object_id <> 0"), 0)
	allObjects := set(resolveKeyed(t, nil, nil, "SELECT name FROM sys.all_objects WHERE parent_object_id <> 0"), 0)
	for _, view := range []string{"key_constraints", "foreign_keys", "check_constraints", "default_constraints"} {
		for name := range set(resolveKeyed(t, nil, nil, "SELECT name FROM sys."+view), 0) {
			if !all[name] || !allObjects[name] {
				t.Errorf("%s of sys.%s is missing from sys.objects or sys.all_objects", name, view)
			}
		}
	}
}

func TestObjectsTablesAndRoutinesHaveNoParentButATriggerHasItsTable(t *testing.T) {
	rts := []*tds.Routine{
		{Name: "vDept", Kind: tds.RoutineView, Body: "SELECT d.DeptId FROM Dept d JOIN Emp e ON e.DeptId = d.DeptId"},
		{Name: "trEmp", Kind: tds.RoutineTrigger, Body: "ON Emp AFTER INSERT AS SELECT 1"},
		{Name: "trNone", Kind: tds.RoutineTrigger, Body: "AFTER INSERT AS SELECT 1"},
	}
	got := map[string]int64{}
	for _, r := range resolveKeyed(t, rts, nil, "SELECT name, parent_object_id FROM sys.objects WHERE type IN ('U', 'V', 'TR')") {
		got[str(r[0])] = r[1].(int64)
	}
	for name, want := range map[string]int64{"Dept": 0, "Emp": 0, "vDept": 0, "trNone": 0, "trEmp": functions.ObjectID("Emp")} {
		if v, ok := got[name]; !ok || v != want {
			t.Errorf("%s: parent_object_id %v (listed %v), want %d", name, v, ok, want)
		}
	}
}

func TestColumnsListsTheColumnsOfAView(t *testing.T) {
	rts := []*tds.Routine{{Name: "vDept", Kind: tds.RoutineView, Body: "SELECT DeptId, Code FROM Dept"}}
	asked := []string{}
	vc := func(name string) []catalog.Column {
		asked = append(asked, name)
		return []catalog.Column{
			{Name: "DeptId", Type: types.Type{Kind: types.Int32}},
			{Name: "Label", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 30, Nullable: true}},
		}
	}
	rows := resolveKeyed(t, rts, vc, "SELECT name, column_id, system_type_id, max_length, is_nullable FROM sys.columns WHERE object_id = OBJECT_ID('vDept') ORDER BY column_id")
	if len(rows) != 2 || str(rows[0][0]) != "DeptId" || str(rows[1][0]) != "Label" || rows[1][1].(int64) != 2 || str(rows[1][4]) != "1" && str(rows[1][4]) != "true" {
		t.Fatalf("columns of vDept: %v", rows)
	}
	if len(asked) != 1 || asked[0] != "vDept" {
		t.Errorf("the view columns were asked for %v, want vDept once", asked)
	}
	if rows := resolveKeyed(t, rts, vc, "SELECT default_object_id, is_identity, is_computed FROM sys.columns WHERE object_id = OBJECT_ID('vDept')"); len(rows) != 2 || str(rows[0][0]) != "0" || str(rows[1][0]) != "0" {
		t.Errorf("default_object_id of the columns of a view: %v", rows)
	}
	if n := len(resolveKeyed(t, rts, vc, "SELECT name FROM sys.all_columns WHERE object_id = OBJECT_ID('vDept')")); n != 2 {
		t.Errorf("sys.all_columns has %d rows for vDept, want 2", n)
	}
	if n := len(resolveKeyed(t, rts, vc, "SELECT name FROM sys.columns WHERE object_id = OBJECT_ID('Dept')")); n != 2 {
		t.Errorf("sys.columns has %d rows for the table Dept, want 2", n)
	}
}

func TestColumnsOfAViewTheResolverCannotReadAreNone(t *testing.T) {
	rts := []*tds.Routine{{Name: "vBad", Kind: tds.RoutineView, Body: "SELECT nope FROM Nowhere"}}
	vc := func(string) []catalog.Column { return nil }
	if n := len(resolveKeyed(t, rts, vc, "SELECT name FROM sys.columns WHERE object_id = OBJECT_ID('vBad')")); n != 0 {
		t.Errorf("a view that reads nothing has %d columns", n)
	}
	if n := len(resolveKeyed(t, rts, nil, "SELECT name FROM sys.columns WHERE object_id = OBJECT_ID('vBad')")); n != 0 {
		t.Errorf("no resolver gives %d columns", n)
	}
}

func TestTheLegacyViewsListTheSameConstraintsAndViewColumns(t *testing.T) {
	rts := []*tds.Routine{{Name: "vDept", Kind: tds.RoutineView, Body: "SELECT DeptId FROM Dept"}}
	vc := func(string) []catalog.Column {
		return []catalog.Column{{Name: "DeptId", Type: types.Type{Kind: types.Int32}}}
	}
	rts = append(rts, &tds.Routine{Name: "trEmp", Kind: tds.RoutineTrigger, Body: "ON Emp AFTER INSERT AS SELECT 1"}, &tds.Routine{Name: "vJoin", Kind: tds.RoutineView, Body: "SELECT a FROM Dept JOIN Emp ON 1 = 1"})
	got := map[string][2]string{}
	for _, r := range resolveKeyed(t, rts, vc, "SELECT name, xtype, parent_obj FROM sys.sysobjects WHERE parent_obj <> 0") {
		got[str(r[0])] = [2]string{strings.TrimSpace(str(r[1])), str(r[2])} // xtype is char(2)
	}
	if x := got["FK_Emp_Dept"]; x[0] != "F" || x[1] != str(functions.ObjectID("Emp")) {
		t.Errorf("sysobjects FK_Emp_Dept = %v", x)
	}
	if x := got["PK_Dept"]; x[0] != "PK" || x[1] != str(functions.ObjectID("Dept")) || len(got) != 7 {
		t.Errorf("sysobjects constraints = %v", got)
	}
	if x := got["trEmp"]; x[0] != "TR" || x[1] != str(functions.ObjectID("Emp")) {
		t.Errorf("sysobjects trEmp = %v", x)
	}
	rows := resolveKeyed(t, rts, vc, "SELECT name, colid FROM sys.syscolumns WHERE id = OBJECT_ID('vDept')")
	if len(rows) != 1 || str(rows[0][0]) != "DeptId" {
		t.Errorf("syscolumns of vDept = %v", rows)
	}
	if rows := resolveKeyed(t, rts, vc, "SELECT name FROM sys.syscolumns WHERE id = OBJECT_ID('trEmp') OR id = OBJECT_ID('vJoin') AND name = 'x'"); len(rows) != 0 {
		t.Errorf("syscolumns lists the columns of a trigger: %v", rows)
	}
}

func TestOnlyColumnsAndAllColumnsAskForViewColumns(t *testing.T) {
	rts := []*tds.Routine{{Name: "vDept", Kind: tds.RoutineView, Body: "SELECT DeptId FROM Dept"}}
	asked := 0
	vc := func(string) []catalog.Column { asked++; return nil }
	for _, view := range []string{"objects", "tables", "views", "key_constraints", "indexes", "identity_columns", "sysobjects"} {
		resolveKeyed(t, rts, vc, "SELECT * FROM sys."+view)
	}
	if asked != 0 {
		t.Errorf("view columns were read %d times for views that do not list them", asked)
	}
}
