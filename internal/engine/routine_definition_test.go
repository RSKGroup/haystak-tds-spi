// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func create(b tds.Backend, sql string) error {
	_, _, err := engine.Exec(context.Background(), b, sql)
	return err
}

type definitionCase struct{ name, create, want string }

func readDefinitions(t *testing.T, b tds.Backend, name string, view bool) (modules, object, schema, help string) {
	t.Helper()
	one := func(sql string) string {
		t.Helper()
		rows, err := queryRows(b, sql)
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s: %d rows, err %v", sql, len(rows), err)
		}
		return fmt.Sprint(rows[0][0])
	}
	modules = one("SELECT definition FROM sys.sql_modules WHERE object_id = OBJECT_ID('dbo." + name + "')")
	object = one("SELECT OBJECT_DEFINITION(OBJECT_ID('dbo." + name + "'))")
	if view {
		schema = one("SELECT VIEW_DEFINITION FROM INFORMATION_SCHEMA.VIEWS WHERE TABLE_NAME = '" + name + "'")
	} else {
		schema = one("SELECT ROUTINE_DEFINITION FROM INFORMATION_SCHEMA.ROUTINES WHERE ROUTINE_NAME = '" + name + "'")
	}
	rows, err := queryRows(b, "EXEC sp_helptext 'dbo."+name+"'")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		help += fmt.Sprint(r[0])
	}
	return
}

func TestARoutineAnswersTheTextItWasWrittenWith(t *testing.T) {
	cases := []struct {
		kind  string
		steps []definitionCase
	}{
		{"proc", []definitionCase{
			{"pdef1", "-- lead comment\n/* block */\ncReAtE   pRoCeDuRe  dbo.pdef1   @a int = 1 -- trailing header comment\nAS\n  /* inside */\n  SELECT   @a   AS  v ;  -- end comment\n", ""},
			{"pdef1", "alter procedure dbo.pdef1 as select 4 as v", "CREATE procedure dbo.pdef1 as select 4 as v"},
			{"pdef1", "/* c */ aLtEr  /* d */ proc dbo.pdef1 as select 5 as v", "/* c */ CREATE  /* d */ proc dbo.pdef1 as select 5 as v"},
			{"pdef1", "create or alter proc dbo.pdef1 as select 6 as v", "create   proc dbo.pdef1 as select 6 as v"},
			{"pdef2", "\r\n\r\n-- c\r\n\r\nCREATE PROCEDURE dbo.pdef2 AS\r\nSELECT 1 -- t\r\n-- u\r\n", ""},
			{"pdef3", "CREATE PROCEDURE dbo.pdef3 @a int AS SELECT @a AS v", ""},
		}},
		{"view", []definitionCase{
			{"vq1", "-- lead\n/* b */\ncReAtE   vIeW  dbo.vq1 aS SELECT   1  AS a ;  -- end\n", ""},
			{"vq1", "alter view dbo.vq1 as select 2 as a", "CREATE view dbo.vq1 as select 2 as a"},
			{"vq1", "/* c */ aLtEr  /* d */ view dbo.vq1 as select 3 as a;", "/* c */ CREATE  /* d */ view dbo.vq1 as select 3 as a;"},
			{"vq1", "create or alter view dbo.vq1 as select 4 as a", "create   view dbo.vq1 as select 4 as a"},
			{"vq1", "create  or\n alter\tview dbo.vq1 as select 5 as a", "create  \n \tview dbo.vq1 as select 5 as a"},
			{"vq1", "CREATE OR /*x*/ ALTER VIEW dbo.vq1 AS SELECT 6 AS a", "CREATE  /*x*/  VIEW dbo.vq1 AS SELECT 6 AS a"},
			{"vq2", "  \r\n  \tCREATE VIEW dbo.vq2 AS SELECT 7 AS a\r\n\r\n  \t ", ""},
			{"vq3", "\r\n-- c\r\nCREATE VIEW dbo.vq3 AS SELECT 1 AS a ;\r\n-- u\r\n", ""},
		}},
	}
	b := inmem.New()
	for _, k := range cases {
		for _, c := range k.steps {
			want := c.want
			if want == "" {
				want = c.create
			}
			if err := create(b, c.create); err != nil {
				t.Fatalf("%q: %v", c.create, err)
			}
			modules, object, schema, help := readDefinitions(t, b, c.name, k.kind == "view")
			for reader, got := range map[string]string{"sys.sql_modules": modules, "OBJECT_DEFINITION": object, "INFORMATION_SCHEMA": schema, "sp_helptext": help} {
				if got != want {
					t.Errorf("%s of %q: %q, want %q", reader, c.create, got, want)
				}
			}
		}
	}
}

func TestARoutineThatIsNotTheWholeBatchKeepsItsOwnText(t *testing.T) {
	b := inmem.New()
	for _, sql := range []string{
		"SELECT 1 AS a; ALTER VIEW dbo.vnf AS SELECT 2 AS a",
		"CREATE VIEW dbo.vm1 AS SELECT 1 AS a; CREATE VIEW dbo.vm2 AS SELECT 2 AS a",
		"EXEC('/* inner */ CREATE VIEW dbo.vdyn AS SELECT 3 AS a ')",
	} {
		if err := create(b, sql); err != nil {
			t.Fatalf("%q: %v", sql, err)
		}
	}
	for name, want := range map[string]string{
		"vnf": "CREATE VIEW dbo.vnf AS SELECT 2 AS a", "vm1": "CREATE VIEW dbo.vm1 AS SELECT 1 AS a",
		"vm2": "CREATE VIEW dbo.vm2 AS SELECT 2 AS a", "vdyn": "/* inner */ CREATE VIEW dbo.vdyn AS SELECT 3 AS a ",
	} {
		if _, object, _, _ := readDefinitions(t, b, name, true); object != want {
			t.Errorf("%s: %q, want %q", name, object, want)
		}
	}
}

func TestAnObjectWithNoWrittenTextAnswersItsRebuiltText(t *testing.T) {
	b := inmem.New()
	modules, object, schema, help := readDefinitions(t, b, "vOrderTotals", true)
	for reader, got := range map[string]string{"sys.sql_modules": modules, "OBJECT_DEFINITION": object, "INFORMATION_SCHEMA": schema, "sp_helptext": help} {
		if !strings.HasPrefix(got, "CREATE VIEW [vOrderTotals]\nAS\n") {
			t.Errorf("%s: %q", reader, got)
		}
	}
}

func TestInformationSchemaCutsAWrittenTextAt4000(t *testing.T) {
	b := inmem.New()
	for _, n := range []int{3999, 4000, 4001, 5042} {
		proc := "CREATE PROCEDURE dbo.pb AS SELECT 1 --" + strings.Repeat("y", n-len("CREATE PROCEDURE dbo.pb AS SELECT 1 --"))
		view := "CREATE VIEW dbo.vb AS SELECT 1 AS a --" + strings.Repeat("y", n-len("CREATE VIEW dbo.vb AS SELECT 1 AS a --"))
		for _, sql := range []string{proc, view} {
			if err := create(b, sql); err != nil {
				t.Fatal(err)
			}
		}
		wantSchema := min(n, 4000)
		for _, c := range []struct {
			name string
			view bool
		}{{"pb", false}, {"vb", true}} {
			modules, object, schema, _ := readDefinitions(t, b, c.name, c.view)
			if len(modules) != n || len(object) != n || len(schema) != wantSchema {
				t.Errorf("%d characters, %s: sql_modules %d, OBJECT_DEFINITION %d, INFORMATION_SCHEMA %d (want %d)", n, c.name, len(modules), len(object), len(schema), wantSchema)
			}
		}
	}
}

func TestAHeadMayBeSpreadOverLinesAndComments(t *testing.T) {
	b := inmem.New()
	for _, c := range []struct {
		name, create string
		view         bool
	}{
		{"px1", "CREATE PROCEDURE\r\ndbo.px1 AS SELECT 1", false},
		{"px2", "CREATE\r\n\tPROC /* c */ dbo.px2 AS SELECT 1", false},
		{"px3", "CREATE PROCEDURE[dbo].[px3] AS SELECT 1", false},
		{"px4", "ALTER /* d */ PROC dbo.px4 AS SELECT 1", false},
		{"vx1", "CREATE VIEW[dbo].[vx1] AS SELECT 1 AS a", true},
		{"vx2", "create\tview\r\n dbo.vx2 as select 1 as a", true},
		{"vx3", "CREATE OR\r\n ALTER VIEW dbo.vx3 AS SELECT 1 AS a", true},
	} {
		if err := create(b, c.create); err != nil {
			t.Errorf("%q: %v", c.create, err)
			continue
		}
		want := strings.Replace(strings.Replace(c.create, "ALTER /* d */ PROC", "CREATE /* d */ PROC", 1), "OR\r\n ALTER VIEW", "\r\n  VIEW", 1)
		if _, object, _, _ := readDefinitions(t, b, c.name, c.view); object != want {
			t.Errorf("%q: %q, want %q", c.create, object, want)
		}
	}
}
