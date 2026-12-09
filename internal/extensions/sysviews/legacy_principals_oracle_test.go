// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sysviews

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// legacy_principals_oracle.json holds SQL Server 2022's sys.sysusers and sys.database_principals of a new database with a user (id 5) and a role (id 6, with the user as member) added.
type principalsOracle struct {
	Sysusers []map[string]any `json:"sysusers"`
	Database []map[string]any `json:"database_principals"`
	Members  []map[string]any `json:"database_role_members"`
}

func loadPrincipalsOracle(t *testing.T) principalsOracle {
	t.Helper()
	b, err := os.ReadFile("testdata/legacy_principals_oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var o principalsOracle
	if err := json.Unmarshal(b, &o); err != nil {
		t.Fatal(err)
	}
	return o
}

// checkPrincipals compares each oracle row with the view's row of the same name, column by column. The ids of the fixed principals, their sids and their dates are SQL Server's;
// the caller and its role (ids 5 and 6) are made here, so their sid and dates are not compared, nor is the authentication of the caller, which is a login's.
func checkPrincipals(t *testing.T, view string, want []map[string]any, cols []catalog.Column, rows [][]any, idCol string) {
	t.Helper()
	got := rowsByKey(cols, rows, "name")
	for _, w := range want {
		name := w["name"].(string)
		g, ok := got[name]
		if !ok {
			t.Errorf("%s: no row for %s", view, name)
			continue
		}
		made := w[idCol].(float64) >= 5 && w[idCol].(float64) < 16384
		for _, c := range cols {
			wv, gv := w[c.Name], g[c.Name]
			if made && (c.Name == "sid" || c.Name == "createdate" || c.Name == "updatedate" || c.Name == "create_date" || c.Name == "modify_date" || c.Name == "authentication_type" || c.Name == "authentication_type_desc") {
				continue
			}
			if name == "dbo" && (c.Name == "updatedate" || c.Name == "modify_date") { // dbo is changed when the database is made
				if gv != dbCreateDate {
					t.Errorf("%s dbo.%s: want the database's creation %v got %v", view, c.Name, dbCreateDate, gv)
				}
				continue
			}
			if s, ok := wv.(string); ok {
				switch c.Name {
				case "createdate", "updatedate", "create_date", "modify_date":
					tm, ok := gv.(time.Time)
					if !ok || tm.Format("2006-01-02T15:04:05.000") != s {
						t.Errorf("%s %s.%s: want %v got %v", view, name, c.Name, wv, gv)
					}
					continue
				case "sid":
					raw, _ := base64.StdEncoding.DecodeString(s)
					if fmt.Sprintf("%x", gv) != fmt.Sprintf("%x", raw) {
						t.Errorf("%s %s.sid: want %x got %x", view, name, raw, gv)
					}
					continue
				}
			}
			if !sameValue(wv, gv) {
				t.Errorf("%s %s.%s: want %v got %v", view, name, c.Name, wv, gv)
			}
		}
	}
	if len(got) != len(want) {
		t.Errorf("%s lists %d principals, want %d", view, len(got), len(want))
	}
}

func TestSysusersAnswersAsSQLServerDoes(t *testing.T) {
	o := loadPrincipalsOracle(t)
	cols, rows := sysusersRows(tds.Principal{Username: "u407", Roles: []string{"r407"}})
	if len(cols) != 20 {
		t.Fatalf("sysusers has %d columns, SQL Server 2022 has 20", len(cols))
	}
	checkPrincipals(t, "sysusers", o.Sysusers, cols, rows, "uid")
}

func TestDatabasePrincipalsAnswerAsSQLServerDoes(t *testing.T) {
	o := loadPrincipalsOracle(t)
	p := tds.Principal{Username: "u407", Roles: []string{"r407"}}
	cols, rows := databasePrincipalsRows(p)
	cols, rows = shapeView(viewShapes["database_principals"], cols, rows)
	if len(cols) != 16 {
		t.Fatalf("sys.database_principals has %d columns, SQL Server 2022 has 16", len(cols))
	}
	checkPrincipals(t, "database_principals", o.Database, cols, rows, "principal_id")
	// the caller holds a login, which SQL Server names INSTANCE
	for _, r := range rows {
		if r[0] == "u407" && (r[10] != int64(1) || r[11] != "INSTANCE") {
			t.Errorf("the caller's authentication = %v %v, want 1 INSTANCE", r[10], r[11])
		}
	}
	// the sids made here have SQL Server's lengths: 16 bytes for a SQL login, 28 for a database role (S-1-9-4)
	for _, r := range rows {
		sid, _ := r[8].([]byte)
		if r[0] == "u407" && len(sid) != 16 || r[0] == "r407" && (len(sid) != 28 || fmt.Sprintf("%x", sid[:12]) != "010500000000000904000000") {
			t.Errorf("sid of %v = %x", r[0], sid)
		}
	}
	mcols, mrows := databaseRoleMembersRows(p)
	if len(mcols) != 2 || fmt.Sprint(mrows) != "[[6 5] [16384 1]]" {
		t.Errorf("database_role_members of the caller = %v, want its one role (6) with itself (5), then db_owner with dbo, in the order SQL Server lists them", mrows)
	}
}

// A fixed role the caller holds is listed once, as itself, and its membership names the fixed id.
func TestAFixedRoleOfTheCallerIsListedOnce(t *testing.T) {
	p := tds.Principal{Username: "alice", Roles: []string{"db_datareader", "DB_DATAREADER", "sales", "sales"}}
	_, rows := databasePrincipalsRows(p)
	counts := map[string]int{}
	for _, r := range rows {
		counts[fmt.Sprint(r[0])]++
	}
	if counts["db_datareader"] != 1 || counts["sales"] != 1 || counts["alice"] != 1 || len(rows) != 14+2 {
		t.Errorf("principals of alice = %v (%d rows), want one each of db_datareader, sales and alice over the 14", counts, len(rows))
	}
	_, mrows := databaseRoleMembersRows(p)
	if fmt.Sprint(mrows) != "[[6 5] [16384 1] [16390 5]]" {
		t.Errorf("memberships of alice = %v, want sales 6, db_owner with dbo, then db_datareader 16390 (the order SQL Server lists them)", mrows)
	}
}
