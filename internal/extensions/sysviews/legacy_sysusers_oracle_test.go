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
)

// legacy_sysusers_oracle.json holds SQL Server 2022's sys.sysusers in a new database with a user and a role added.
func TestSysusersAnswersAsSQLServerDoes(t *testing.T) {
	b, err := os.ReadFile("testdata/legacy_sysusers_oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var want []map[string]any
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	cols, rows := sysusersRows(tds.Principal{Username: "u407", Roles: []string{"r407"}})
	if len(cols) != 20 {
		t.Fatalf("sysusers has %d columns, SQL Server 2022 has 20", len(cols))
	}
	got := rowsByKey(cols, rows, "name")
	for _, w := range want {
		name := w["name"].(string)
		g, ok := got[name]
		if !ok {
			t.Errorf("no row for %s", name)
			continue
		}
		fixed := w["uid"].(float64) < 5
		for _, c := range cols {
			wv := w[c.Name]
			if !fixed && (c.Name == "sid" || c.Name == "createdate" || c.Name == "updatedate") {
				continue
			}
			gv := g[c.Name]
			if name == "dbo" && c.Name == "updatedate" { // dbo is changed when the database is made
				if gv != dbCreateDate {
					t.Errorf("dbo.updatedate: want the database's creation %v got %v", dbCreateDate, gv)
				}
				continue
			}
			if s, ok := wv.(string); ok && (c.Name == "createdate" || c.Name == "updatedate") {
				tm, ok := gv.(time.Time)
				if !ok || tm.Format("2006-01-02T15:04:05.000") != s {
					t.Errorf("%s.%s: want %v got %v", name, c.Name, wv, gv)
				}
				continue
			}
			if s, ok := wv.(string); ok && c.Name == "sid" {
				raw, _ := base64.StdEncoding.DecodeString(s)
				if fmt.Sprintf("%x", gv) != fmt.Sprintf("%x", raw) {
					t.Errorf("%s.sid: want %x got %x", name, raw, gv)
				}
				continue
			}
			if !sameValue(wv, gv) {
				t.Errorf("%s.%s: want %v got %v", name, c.Name, wv, gv)
			}
		}
	}
	if len(got) != len(want) {
		t.Errorf("sysusers lists %d principals, want %d", len(got), len(want))
	}
}
