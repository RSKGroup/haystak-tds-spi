// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"reflect"
	"testing"
)

func TestRoutineHead(t *testing.T) {
	yes := []string{
		"CREATE PROCEDURE p AS SELECT 1", "create proc p as select 1", "ALTER PROCEDURE dbo.p AS SELECT 1",
		"CREATE OR ALTER PROC p AS SELECT 1", "-- c\n/* d */ CREATE\n\tPROCEDURE p AS SELECT 1", "CREATE PROCEDURE[dbo].[p] AS SELECT 1",
	}
	no := []string{
		"CREATE VIEW v AS SELECT 1", "CREATE TABLE t (a int)", "ALTER TABLE t ADD b int", "SELECT 1; CREATE PROCEDURE p AS SELECT 1",
		"CREATE OR REPLACE PROCEDURE p AS SELECT 1", "CREATE OR ALTER VIEW v AS SELECT 1", "CREATE OR ALTER FUNCTION f() RETURNS int AS BEGIN RETURN 1 END", "CREATE OR ALTER", "CREATE", "CREATE PROCEDURES p AS SELECT 1", "DROP PROCEDURE p", "EXEC p", "",
	}
	for _, s := range yes {
		if !RoutineHead(s) {
			t.Errorf("RoutineHead(%q) = false, want true", s)
		}
	}
	for _, s := range no {
		if RoutineHead(s) {
			t.Errorf("RoutineHead(%q) = true, want false", s)
		}
	}
}

// A procedure runs to the end of its batch: no ';' inside it cuts it.
func TestSplitKeepsAProcedureWhole(t *testing.T) {
	cases := []struct {
		sql  string
		want []string
	}{
		{"CREATE PROCEDURE p AS SET NOCOUNT ON; SELECT 3 AS c", []string{"CREATE PROCEDURE p AS SET NOCOUNT ON; SELECT 3 AS c"}},
		{"CREATE PROCEDURE p AS BEGIN SELECT 1 AS a; SELECT 2 AS b END", []string{"CREATE PROCEDURE p AS BEGIN SELECT 1 AS a; SELECT 2 AS b END"}},
		{"SELECT 1; CREATE PROCEDURE p AS SELECT 1; SELECT 2", []string{"SELECT 1", "CREATE PROCEDURE p AS SELECT 1; SELECT 2"}},
		{"SELECT 1; SELECT 2; ALTER PROC p AS SELECT 3; SELECT 4;", []string{"SELECT 1", "SELECT 2", "ALTER PROC p AS SELECT 3; SELECT 4;"}},
		{"CREATE VIEW v AS SELECT 1; SELECT 2", []string{"CREATE VIEW v AS SELECT 1", "SELECT 2"}},
	}
	for _, c := range cases {
		if got := Split(c.sql); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Split(%q) = %q, want %q", c.sql, got, c.want)
		}
	}
}

// The variables of the batch are not substituted into a procedure's text, and its DECLAREs are not run.
func TestResolveLeavesAProcedureAlone(t *testing.T) {
	sql := "DECLARE @a int = 1; CREATE PROCEDURE p @k int AS DECLARE @v int = @k + @a; SELECT @v AS v"
	got, err := Resolve(sql)
	if err != nil {
		t.Fatal(err)
	}
	if want := "CREATE PROCEDURE p @k int AS DECLARE @v int = @k + @a; SELECT @v AS v"; got != want {
		t.Errorf("Resolve = %q, want %q", got, want)
	}
}
