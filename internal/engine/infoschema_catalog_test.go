// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// A view, a routine and a schema of INFORMATION_SCHEMA read the name of the database the session is in, as the tables do, so a client that builds [catalog].[schema].[name] from them finds the object.
func TestInformationSchemaViewsReadTheSessionsDatabase(t *testing.T) {
	b := twoDatabases{newDiscoveryBackend(t)}
	for _, ddl := range []string{"CREATE VIEW vu AS SELECT id, name FROM users", "CREATE PROCEDURE pu @a int AS SELECT @a"} {
		if _, _, err := engine.Exec(context.Background(), b, ddl); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ db, sql, want string }{
		{"beta", `SELECT TABLE_CATALOG, TABLE_NAME, TABLE_TYPE FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_NAME IN ('users', 'vu') ORDER BY TABLE_TYPE`, "beta|users|BASE TABLE ; beta|vu|VIEW"},
		{"beta", `SELECT TABLE_CATALOG, TABLE_NAME FROM INFORMATION_SCHEMA.VIEWS WHERE TABLE_NAME = 'vu'`, "beta|vu"},
		{"BETA", `SELECT TABLE_CATALOG, TABLE_NAME FROM INFORMATION_SCHEMA.VIEWS WHERE TABLE_NAME = 'vu'`, "beta|vu"},
		{"beta", `SELECT VIEW_CATALOG, TABLE_CATALOG, TABLE_NAME FROM INFORMATION_SCHEMA.VIEW_TABLE_USAGE WHERE VIEW_NAME = 'vu'`, "beta|beta|users"},
		{"beta", `SELECT VIEW_CATALOG, TABLE_CATALOG, COLUMN_NAME FROM INFORMATION_SCHEMA.VIEW_COLUMN_USAGE WHERE VIEW_NAME = 'vu' ORDER BY COLUMN_NAME`, "beta|beta|id ; beta|beta|name"},
		{"beta", `SELECT ROUTINE_CATALOG, SPECIFIC_CATALOG, ROUTINE_NAME FROM INFORMATION_SCHEMA.ROUTINES WHERE ROUTINE_NAME = 'pu'`, "beta|beta|pu"},
		{"beta", `SELECT SPECIFIC_CATALOG, PARAMETER_NAME FROM INFORMATION_SCHEMA.PARAMETERS WHERE SPECIFIC_NAME = 'pu'`, "beta|@a"},
		{"beta", `SELECT DISTINCT CATALOG_NAME FROM INFORMATION_SCHEMA.SCHEMATA`, "beta"},
		{"alpha", `SELECT DISTINCT CATALOG_NAME FROM INFORMATION_SCHEMA.SCHEMATA`, "alpha"},
		{"alpha", `SELECT TABLE_CATALOG, TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_NAME = 'users'`, "alpha|users"},
	} {
		rows, err := queryRowsCtx(engine.WithDatabase(context.Background(), c.db), b, c.sql)
		if err != nil {
			t.Fatalf("in %s: %s: %v", c.db, c.sql, err)
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("in %s: %s\n got %q\nwant %q", c.db, c.sql, got, c.want)
		}
	}
}

// A backend that keeps one database and names none keeps reading the default catalog for a view, as for its tables.
func TestInformationSchemaViewsOfASingleDatabaseBackendKeepTheDefaultCatalog(t *testing.T) {
	b := newDiscoveryBackend(t)
	ctx := engine.WithDatabase(context.Background(), "somedb")
	rows, err := queryRowsCtx(ctx, b, `SELECT TABLE_CATALOG, TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_NAME IN ('tp', 'vv') ORDER BY TABLE_NAME`)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rowText(rows), "haystak|tp ; haystak|vv"; got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

// INFORMATION_SCHEMA.COLUMNS lists the columns of a view as it lists those of a table, with the types of the columns the view selects.
func TestInformationSchemaColumnsHoldsTheColumnsOfAView(t *testing.T) {
	b := twoDatabases{newDiscoveryBackend(t)}
	for _, ddl := range []string{"CREATE VIEW vu AS SELECT id, name FROM users", "CREATE VIEW vstar AS SELECT * FROM orders", "CREATE VIEW vnest AS SELECT name FROM vu"} {
		if _, _, err := engine.Exec(context.Background(), b, ddl); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.PutRoutine(context.Background(), &tds.Routine{Name: "vbad", Kind: tds.RoutineView, Body: "SELECT nope FROM nowhere"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ db, sql, want string }{
		{"beta", `SELECT TABLE_CATALOG, TABLE_NAME, COLUMN_NAME, ORDINAL_POSITION FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_NAME = 'vu' ORDER BY ORDINAL_POSITION`, "beta|vu|id|1 ; beta|vu|name|2"},
		{"beta", `SELECT COLUMN_NAME FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_NAME = 'vstar' ORDER BY ORDINAL_POSITION`, "id ; user_id ; amount"},
		{"beta", `SELECT COLUMN_NAME FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_NAME = 'vnest'`, "name"},
		{"beta", `SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_NAME = 'vbad'`, "0"},
		{"beta", `SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS v JOIN INFORMATION_SCHEMA.COLUMNS t ON t.COLUMN_NAME = v.COLUMN_NAME WHERE v.TABLE_NAME = 'vstar' AND t.TABLE_NAME = 'orders' AND v.DATA_TYPE = t.DATA_TYPE AND v.IS_NULLABLE = t.IS_NULLABLE AND v.ORDINAL_POSITION = t.ORDINAL_POSITION`, "3"},
		{"beta", `SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_NAME = 'orders'`, "3"},
		{"alpha", `SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_NAME = 'vu'`, "0"},
		{"alpha", `SELECT COLUMN_NAME FROM beta.INFORMATION_SCHEMA.COLUMNS WHERE TABLE_NAME = 'vu' ORDER BY ORDINAL_POSITION`, "id ; name"},
	} {
		rows, err := queryRowsCtx(engine.WithDatabase(context.Background(), c.db), b, c.sql)
		if err != nil {
			t.Fatalf("in %s: %s: %v", c.db, c.sql, err)
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("in %s: %s\n got %q\nwant %q", c.db, c.sql, got, c.want)
		}
	}
}
