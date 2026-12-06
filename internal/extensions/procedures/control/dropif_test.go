// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import (
	"context"
	"reflect"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func TestHasControlFlowIgnoresTheIfOfADrop(t *testing.T) {
	no := []string{
		"DROP TABLE IF EXISTS dbo.t", "DROP PROCEDURE IF EXISTS dbo.p", "drop view if exists v", "DROP TABLE IF EXISTS #t; SELECT 1",
		"DROP TABLE IF EXISTS t1, t2", "DROP DATABASE IF EXISTS d", "DROP INDEX IF EXISTS ix ON t", "ALTER TABLE t DROP COLUMN IF EXISTS c",
		"ALTER TABLE t DROP CONSTRAINT IF EXISTS c", "DROP\nTABLE\nIF\nEXISTS\nt", "DROP TABLE IF EXISTS [dbo].[t]",
	}
	yes := []string{
		"IF 1 = 1 SELECT 1", "DROP TABLE t IF EXISTS (SELECT 1) SELECT 2", "DROP TABLE t; IF EXISTS (SELECT 1) SELECT 2",
		"DROP TABLE IF EXISTS t; IF 1 = 1 SELECT 2", "DROP TABLE IF EXISTS t IF 1 = 1 SELECT 2", "IF EXISTS (SELECT 1) DROP TABLE IF EXISTS t",
		"DROP TABLE IF NOT EXISTS t", "DROP TABLE IF",
	}
	for _, s := range no {
		if HasControlFlow(s) {
			t.Errorf("HasControlFlow(%q) = true, want false", s)
		}
	}
	for _, s := range yes {
		if !HasControlFlow(s) {
			t.Errorf("HasControlFlow(%q) = false, want true", s)
		}
	}
}

type recordingRunner struct{}

func (recordingRunner) Exec(context.Context, string) (tds.Rows, error)      { return nil, nil }
func (recordingRunner) ExecAll(context.Context, string) ([]tds.Rows, error) { return nil, nil }
func (recordingRunner) RunQuery(context.Context, *tds.Query) (tds.Rows, error) {
	return nil, nil
}
func (recordingRunner) CurrentDB(context.Context) string { return "master" }

func raws(s Stmt) []string {
	switch n := s.(type) {
	case *Block:
		var out []string
		for _, inner := range n.Stmts {
			out = append(out, raws(inner)...)
		}
		return out
	case *If:
		return append(raws(n.Then), raws(n.Else)...)
	case *Try:
		return append(raws(n.Body), raws(n.Catch)...)
	case *Raw:
		return []string{n.SQL}
	}
	return nil
}

func TestDropIfExistsIsOneRawStatement(t *testing.T) {
	cases := []struct {
		sql  string
		want []string
	}{
		{"IF 1 = 1 DROP TABLE IF EXISTS dbo.t", []string{"DROP TABLE IF EXISTS dbo.t"}},
		{"IF 1 = 1 DROP PROCEDURE IF EXISTS [dbo].[p]", []string{"DROP PROCEDURE IF EXISTS [dbo].[p]"}},
		{"IF 1 = 1 DROP VIEW IF EXISTS dbo.[v]", []string{"DROP VIEW IF EXISTS dbo.[v]"}},
		{"IF 1 = 1 DROP TABLE IF EXISTS tempdb..#t", []string{"DROP TABLE IF EXISTS tempdb..#t"}},
		{"IF 1 = 1 DROP TABLE IF EXISTS [db]..[t]", []string{"DROP TABLE IF EXISTS [db]..[t]"}},
		{"IF 1 = 1 DROP TABLE IF EXISTS [dbo] . [t]", []string{"DROP TABLE IF EXISTS [dbo] . [t]"}},
		{"DROP TABLE IF EXISTS a; DROP VIEW IF EXISTS b; SELECT 1", []string{"DROP TABLE IF EXISTS a", "DROP VIEW IF EXISTS b", "SELECT 1"}},
		{"DROP TABLE IF EXISTS a DROP TABLE IF EXISTS b", []string{"DROP TABLE IF EXISTS a", "DROP TABLE IF EXISTS b"}},
		{"BEGIN DROP TABLE IF EXISTS #a; DROP TABLE IF EXISTS #b END", []string{"DROP TABLE IF EXISTS #a", "DROP TABLE IF EXISTS #b"}},
		{"BEGIN TRY DROP TABLE IF EXISTS #a END TRY BEGIN CATCH SELECT 1 END CATCH", []string{"DROP TABLE IF EXISTS #a", "SELECT 1"}},
		{"DROP TABLE IF EXISTS a IF 1 = 1 SELECT 2", []string{"DROP TABLE IF EXISTS a", "SELECT 2"}},
	}
	for _, c := range cases {
		blk, err := parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := raws(blk); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s reads %q, want %q", c.sql, got, c.want)
		}
	}
}

func TestAStatementMissingAtTheEndIsAnErrorNotAPanic(t *testing.T) {
	for _, sql := range []string{"IF 1 = 1", "IF 1 = 1 SELECT 1 ELSE", "WHILE 1 = 1", "IF EXISTS (SELECT 1)"} {
		if _, err := RunAll(context.Background(), sql, recordingRunner{}); err == nil {
			t.Errorf("%q ran with no error", sql)
		}
	}
}
