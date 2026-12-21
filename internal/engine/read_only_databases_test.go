// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// modes is a backend with a read-write database and a read-only one, as the gateway's is.
type modes struct {
	listed
	readOnly []string
	err      error
}

func (b modes) ReadOnlyDatabases(context.Context) ([]string, error) { return b.readOnly, b.err }

func newModes() modes {
	return modes{listed: listed{inmem.New(), []string{"b420ro", "b420rw"}}, readOnly: []string{"b420ro"}}
}

func modeRows(t *testing.T, b tds.Backend, db, sql string) string {
	t.Helper()
	rs, err := engine.Query(engine.WithDatabase(context.Background(), db), b, sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return rowText(collect(t, rs))
}

// Each answer is SQL Server 2022's for the same statement over a database made read-only and one left read-write.
var databaseModeCases = []struct{ sql, want string }{
	{"SELECT name, is_read_only FROM sys.databases WHERE name LIKE 'b420%' ORDER BY name", "b420ro|true ; b420rw|false"},
	{"SELECT name, is_read_only FROM sys.databases WHERE name IN ('master','tempdb','model','msdb') ORDER BY name", "master|false ; model|false ; msdb|false ; tempdb|false"},
	{"SELECT DATABASEPROPERTYEX('b420rw','Updateability'), DATABASEPROPERTYEX('b420ro','Updateability'), DATABASEPROPERTYEX('nosuch','Updateability')", "READ_WRITE|READ_ONLY|NULL"},
	{"SELECT DATABASEPROPERTYEX('B420RO','UPDATEABILITY'), DATABASEPROPERTYEX('master','Updateability')", "READ_ONLY|READ_WRITE"},
	{"SELECT DATABASEPROPERTYEX('b420ro','Status'), DATABASEPROPERTYEX('nosuch','Status'), DATABASEPROPERTYEX('b420ro','IsReadOnly')", "ONLINE|NULL|NULL"},
	{"SELECT DATABASEPROPERTYEX(NULL,'Updateability'), DATABASEPROPERTYEX('b420ro',NULL)", "NULL|NULL"},
	{"SELECT name FROM sys.databases WHERE DATABASEPROPERTYEX(name,'Updateability') = 'READ_ONLY'", "b420ro"},
}

func TestADatabaseKeptReadOnlyReadsAsReadOnlyWhereSQLServerReportsIt(t *testing.T) {
	b := newModes()
	for _, c := range databaseModeCases {
		if got := modeRows(t, b, "b420rw", c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}

func TestADatabaseNameIsReadWithoutRegardToCase(t *testing.T) {
	b := modes{listed: listed{inmem.New(), []string{"Ledger", "Shop"}}, readOnly: []string{"Ledger"}}
	for sql, want := range map[string]string{
		"SELECT DATABASEPROPERTYEX('LEDGER','Updateability'), DATABASEPROPERTYEX('shop','Updateability')": "READ_ONLY|READ_WRITE",
		"SELECT name, is_read_only FROM sys.databases WHERE name IN ('Ledger','Shop') ORDER BY name":      "Ledger|true ; Shop|false",
	} {
		if got := modeRows(t, b, "Shop", sql); got != want {
			t.Errorf("%s\n got  %s\n want %s", sql, got, want)
		}
	}
}

func TestTheCurrentDatabaseReadsItsOwnMode(t *testing.T) {
	b := newModes()
	for db, want := range map[string]string{"b420ro": "READ_ONLY", "b420rw": "READ_WRITE"} {
		if got := modeRows(t, b, db, "SELECT DATABASEPROPERTYEX(DB_NAME(),'Updateability')"); got != want {
			t.Errorf("in %s: %s, want %s", db, got, want)
		}
	}
}

func TestSpHelpdbStatesEachDatabasesUpdateability(t *testing.T) {
	b := newModes()
	got := map[string]string{}
	rs, err := engine.Query(context.Background(), b, "EXEC sp_helpdb")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range collect(t, rs) {
		got[cell(r[0])] = cell(r[5])
	}
	for name, want := range map[string]string{
		"b420ro": "Status=ONLINE, Updateability=READ_ONLY",
		"b420rw": "Status=ONLINE, Updateability=READ_WRITE",
		"master": "Status=ONLINE, Updateability=READ_WRITE",
	} {
		if got[name] != want {
			t.Errorf("sp_helpdb %s: status %q, want %q", name, got[name], want)
		}
	}
}

// A backend that does not say which of its databases are read-only reports every one read-write, as before.
func TestABackendThatSaysNothingKeepsEveryDatabaseReadWrite(t *testing.T) {
	b := listed{inmem.New(), []string{"b420ro", "b420rw"}}
	for sql, want := range map[string]string{
		"SELECT name, is_read_only FROM sys.databases WHERE name LIKE 'b420%' ORDER BY name":                "b420ro|false ; b420rw|false",
		"SELECT DATABASEPROPERTYEX('b420ro','Updateability'), DATABASEPROPERTYEX('nosuch','Updateability')": "READ_WRITE|READ_WRITE",
	} {
		if got := modeRows(t, b, "b420rw", sql); got != want {
			t.Errorf("%s\n got  %s\n want %s", sql, got, want)
		}
	}
}

// A backend that cannot say refuses the catalog rather than report a mode it does not know, and answers NULL where one database's mode is asked.
func TestABackendThatCannotSayWhichAreReadOnlyDoesNotGuess(t *testing.T) {
	b := newModes()
	b.err = errors.New("the store is not reachable")
	if _, err := engine.Query(context.Background(), b, "SELECT name, is_read_only FROM sys.databases"); err == nil || !strings.Contains(err.Error(), "not reachable") {
		t.Errorf("sys.databases: %v, want the backend's error", err)
	}
	if got := modeRows(t, b, "b420rw", "SELECT DATABASEPROPERTYEX('b420ro','Updateability')"); got != "NULL" {
		t.Errorf("DATABASEPROPERTYEX: %s, want NULL", got)
	}
}
