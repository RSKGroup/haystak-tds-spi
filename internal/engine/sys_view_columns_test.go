// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// The columns of a stored view are rows of sys.columns, and the constraints of a table are rows of sys.objects beneath it, as SQL Server 2022 holds them.
func TestSysColumnsHoldsTheColumnsOfAView(t *testing.T) {
	b := newDiscoveryBackend(t)
	for _, ddl := range []string{"CREATE VIEW vu AS SELECT id, name FROM users", "CREATE VIEW vstar AS SELECT * FROM orders", "CREATE VIEW vnest AS SELECT name FROM vu"} {
		if _, _, err := engine.Exec(context.Background(), b, ddl); err != nil {
			t.Fatalf("%s: %v", ddl, err)
		}
	}
	if err := b.PutRoutine(context.Background(), &tds.Routine{Name: "vbad", Kind: tds.RoutineView, Body: "SELECT nope FROM nowhere"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []discoveryCase{
		{`SELECT c.name, c.column_id FROM sys.columns c WHERE c.object_id = OBJECT_ID('vu') ORDER BY c.column_id`, "id|1 ; name|2", ""},
		{`SELECT c.name, c.column_id FROM sys.all_columns c WHERE c.object_id = OBJECT_ID(N'dbo.vu') ORDER BY c.column_id`, "id|1 ; name|2", ""},
		{`SELECT v.name, c.name FROM sys.views v JOIN sys.columns c ON c.object_id = v.object_id WHERE v.name = 'vu' ORDER BY c.column_id`, "vu|id ; vu|name", ""},
		{`SELECT c.name, c.column_id FROM sys.columns c WHERE c.object_id = OBJECT_ID('vstar') ORDER BY c.column_id`, "id|1 ; user_id|2 ; amount|3", ""},
		{`SELECT c.name, c.column_id FROM sys.columns c WHERE c.object_id = OBJECT_ID('vnest')`, "name|1", ""},
		{`SELECT COUNT(*) FROM sys.columns c WHERE c.object_id = OBJECT_ID('vbad')`, "0", ""},
		{`SELECT COUNT(*) FROM sys.columns c WHERE c.object_id = OBJECT_ID('orders')`, "3", ""},
		{`SELECT COUNT(*) FROM sys.columns v JOIN sys.columns t ON t.name = v.name WHERE v.object_id = OBJECT_ID('vstar') AND t.object_id = OBJECT_ID('orders') AND t.system_type_id = v.system_type_id AND t.max_length = v.max_length AND t.is_nullable = v.is_nullable`, "3", ""},
		{`SELECT c.name, c.colid FROM sys.syscolumns c WHERE c.id = OBJECT_ID('vu')`, "id|1 ; name|2", ""},
		{`SELECT COUNT(*) FROM sys.columns c WHERE c.object_id = OBJECT_ID('tc')`, "5", ""},
	} {
		runDiscoveryCasesOn(t, b, c)
	}
}

func runDiscoveryCasesOn(t *testing.T, b tds.Backend, c discoveryCase) {
	t.Helper()
	rows, err := queryRows(b, c.sql)
	got := ""
	if err != nil {
		got = sqlErrorText(err)
	}
	if g := bitsAsNumbers(rowText(rows)); g != c.rows || got != c.err {
		t.Errorf("%s\n got rows %q error %q\nwant rows %q error %q", c.sql, g, got, c.rows, c.err)
	}
}

func TestSysObjectsHoldsTheConstraintsOfATable(t *testing.T) {
	runDiscoveryCases(t, []discoveryCase{
		{`SELECT name, type, type_desc FROM sys.objects WHERE parent_object_id = OBJECT_ID('tr') ORDER BY name`,
			"CK_tr_id|C |CHECK_CONSTRAINT ; DF_tr_nm|D |DEFAULT_CONSTRAINT ; FK_tr_tp|F |FOREIGN_KEY_CONSTRAINT ; PK_tr|PK|PRIMARY_KEY_CONSTRAINT", ""},
		{`SELECT name, type FROM sys.objects WHERE parent_object_id = OBJECT_ID('dbo.tp') ORDER BY name`, "PK_tp|PK ; UQ_tp_nm|UQ", ""},
		{`SELECT name, type FROM sys.all_objects WHERE parent_object_id = OBJECT_ID('tc') AND type = 'F'`, "FK_tc_tp|F ", ""},
		{`SELECT COUNT(*) FROM sys.objects WHERE parent_object_id <> 0 AND object_id <> OBJECT_ID(name)`, "0", ""},
		{`SELECT (SELECT COUNT(*) FROM sys.objects WHERE type IN ('PK', 'UQ')) - (SELECT COUNT(*) FROM sys.key_constraints)`, "0", ""},
		{`SELECT (SELECT COUNT(*) FROM sys.objects WHERE type = 'F') - (SELECT COUNT(*) FROM sys.foreign_keys)`, "0", ""},
		{`SELECT (SELECT COUNT(*) FROM sys.objects WHERE type = 'C') - (SELECT COUNT(*) FROM sys.check_constraints)`, "0", ""},
		{`SELECT (SELECT COUNT(*) FROM sys.objects WHERE type = 'D') - (SELECT COUNT(*) FROM sys.default_constraints)`, "0", ""},
		{`SELECT name, type FROM sys.objects WHERE name IN ('tp', 'vv', 'pp') ORDER BY name`, "pp|P  ; tp|U  ; vv|V ", ""},
		{`SELECT name, xtype, parent_obj - OBJECT_ID('tc') FROM sys.sysobjects WHERE name = 'FK_tc_tp'`, "FK_tc_tp|F |0", ""},
	})
}

type twoDatabases struct{ discoveryBackend }

func (b twoDatabases) Databases(context.Context) ([]string, error) {
	return []string{"alpha", "beta"}, nil
}

func (b twoDatabases) DescribeDatabase(ctx context.Context, _ string) (catalog.Schema, error) {
	return b.Describe(ctx)
}

func (b twoDatabases) GetRoutine(ctx context.Context, db, name string) (*tds.Routine, bool, error) {
	if name == "vu" && !strings.EqualFold(db, "beta") {
		return nil, false, nil
	}
	return b.discoveryBackend.GetRoutine(ctx, db, name)
}

func (b twoDatabases) ListRoutines(ctx context.Context, db string) ([]*tds.Routine, error) {
	all, err := b.discoveryBackend.ListRoutines(ctx, db)
	var out []*tds.Routine
	for _, r := range all {
		if r.Name != "vu" || strings.EqualFold(db, "beta") {
			out = append(out, r)
		}
	}
	return out, err
}

func TestSysColumnsOfAViewAnotherDatabaseHolds(t *testing.T) {
	b := twoDatabases{newDiscoveryBackend(t)}
	if _, _, err := engine.Exec(context.Background(), b, "CREATE VIEW vu AS SELECT id, name FROM users"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ db, sql, want string }{
		{"alpha", `SELECT c.name FROM beta.sys.columns c JOIN beta.sys.views v ON v.object_id = c.object_id WHERE v.name = 'vu' ORDER BY c.column_id`, "id ; name"},
		{"beta", `SELECT c.name FROM sys.columns c JOIN sys.views v ON v.object_id = c.object_id WHERE v.name = 'vu' ORDER BY c.column_id`, "id ; name"},
		{"alpha", `SELECT c.name FROM sys.columns c JOIN sys.views v ON v.object_id = c.object_id WHERE v.name = 'vu' ORDER BY c.column_id`, ""},
	} {
		rows, err := queryRowsCtx(engine.WithDatabase(context.Background(), c.db), b, c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("in %s: %s\n got %q want %q", c.db, c.sql, got, c.want)
		}
	}
}
