// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func batchSets(t *testing.T, s *engine.Session, sql string) [][][]any {
	t.Helper()
	res, _, err := s.ExecBatch(context.Background(), sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	var out [][][]any
	for _, r := range res {
		if r.Rows != nil {
			out = append(out, collect(t, r.Rows))
		}
	}
	return out
}

func text(sets [][][]any) string { return fmt.Sprint(sets) }

// A procedure of more than one statement is stored whole and run by EXEC (1501); SQL Server's answers.
func TestProcedureOfSeveralStatements(t *testing.T) {
	cases := []struct{ name, create, call, want string }{
		{"nocount first", "CREATE PROCEDURE dbo.pRh AS SET NOCOUNT ON; SELECT 3 AS c", "EXEC dbo.pRh", "[[[3]]]"},
		{"begin end two selects", "CREATE PROCEDURE dbo.pTwo AS BEGIN SELECT 1 AS a; SELECT 2 AS b END", "EXEC dbo.pTwo", "[[[1]] [[2]]]"},
		{"two selects no begin", "CREATE PROCEDURE dbo.pRg AS SELECT 1 AS a; SELECT 2 AS b", "EXEC dbo.pRg", "[[[1]] [[2]]]"},
		{"begin end one select", "CREATE PROCEDURE dbo.pBegin AS BEGIN SELECT id FROM users WHERE id < 3 END", "EXEC dbo.pBegin", "[[[1] [2]]]"},
		{"declare and parameter", "CREATE PROCEDURE dbo.pDecl @k int AS DECLARE @v int = @k + 1; SELECT @v AS v", "EXEC dbo.pDecl 4", "[[[5]]]"},
		{"ssms template", "CREATE PROCEDURE dbo.pTpl @p int = 0 AS BEGIN SET NOCOUNT ON; SELECT @p + 1 AS r; SELECT 7 AS s END", "EXEC dbo.pTpl 2", "[[[3]] [[7]]]"},
		{"trailing semicolon", "CREATE PROCEDURE dbo.pSemi AS SET NOCOUNT ON; SELECT 4 AS c;", "EXEC dbo.pSemi", "[[[4]]]"},
		{"leading comment", "-- the proc\nCREATE PROCEDURE dbo.pCmt AS /* body */ SET NOCOUNT ON; SELECT 5 AS c", "EXEC dbo.pCmt", "[[[5]]]"},
		{"create or alter", "CREATE OR ALTER PROCEDURE dbo.pCoa AS SET NOCOUNT ON; SELECT 6 AS c", "EXEC dbo.pCoa", "[[[6]]]"},
		{"proc keyword", "CREATE PROC dbo.pShort AS SET NOCOUNT ON; SELECT 8 AS c; SELECT 9 AS d", "EXEC dbo.pShort", "[[[8]] [[9]]]"},
		{"control flow in body", "CREATE PROCEDURE dbo.pIf @k int AS SET NOCOUNT ON; IF @k > 1 SELECT 1 AS big ELSE SELECT 0 AS big", "EXEC dbo.pIf 5", "[[[1]]]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := engine.NewSession(inmem.New(), "master")
			if got := batchSets(t, s, c.create); len(got) != 0 {
				t.Errorf("CREATE sent result sets %v; SQL Server sends none", got)
			}
			if got := text(batchSets(t, s, c.call)); got != c.want {
				t.Errorf("%s = %s, want %s", c.call, got, c.want)
			}
		})
	}
}

// ALTER PROCEDURE replaces the whole body and runs nothing.
func TestAlterProcedureOfSeveralStatements(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	batchSets(t, s, "CREATE PROCEDURE dbo.pRg AS SELECT 1 AS a; SELECT 2 AS b")
	if got := batchSets(t, s, "ALTER PROCEDURE dbo.pRg AS SET NOCOUNT ON; SELECT 9 AS z; SELECT 10 AS y"); len(got) != 0 {
		t.Errorf("ALTER sent result sets %v", got)
	}
	if got := text(batchSets(t, s, "EXEC dbo.pRg")); got != "[[[9]] [[10]]]" {
		t.Errorf("EXEC after ALTER = %s, want [[[9]] [[10]]]", got)
	}
}

// The stored text is everything after AS to the end of the batch, as written.
func TestProcedureBodyIsStoredWhole(t *testing.T) {
	b := inmem.New()
	s := engine.NewSession(b, "master")
	batchSets(t, s, "CREATE PROCEDURE dbo.pBody @k int AS BEGIN SET NOCOUNT ON; SELECT @k AS a; SELECT 2 AS b END")
	r, ok, err := b.GetRoutine(context.Background(), "master", "pBody")
	if err != nil || !ok {
		t.Fatalf("GetRoutine: %v %v", ok, err)
	}
	if want := "BEGIN SET NOCOUNT ON; SELECT @k AS a; SELECT 2 AS b END"; r.Body != want {
		t.Errorf("Body = %q, want %q", r.Body, want)
	}
	if r.Kind != tds.RoutineProc || len(r.Params) != 1 || r.Params[0].Name != "@k" {
		t.Errorf("routine = %+v", r)
	}
}

// A procedure's body is not touched by the variables of the batch before it, and a DECLARE inside it is its own.
func TestProcedureBodyKeepsItsOwnVariables(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	batchSets(t, s, "CREATE PROCEDURE dbo.pVar AS DECLARE @a int = 1; DECLARE @b int = @a + 1; SELECT @a AS a, @b AS b")
	if got := text(batchSets(t, s, "EXEC dbo.pVar")); !reflect.DeepEqual(got, "[[[1 2]]]") {
		t.Errorf("EXEC dbo.pVar = %s, want [[[1 2]]]", got)
	}
}

// A statement after the procedure in a later batch is not part of it.
func TestProcedureEndsWithItsBatch(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	batchSets(t, s, "CREATE PROCEDURE dbo.pOne AS SELECT 1 AS a")
	got := batchSets(t, s, "SELECT 2 AS b; EXEC dbo.pOne")
	if text(got) != "[[[2]] [[1]]]" {
		t.Errorf("batch = %s, want [[[2]] [[1]]]", text(got))
	}
	if strings.Contains(fmt.Sprint(got), "<nil>") {
		t.Errorf("got %v", got)
	}
}

// A procedure called from control flow sends every one of its result sets.
func TestProcedureCalledInControlFlow(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	batchSets(t, s, "CREATE PROCEDURE dbo.pTwo AS BEGIN SELECT 1 AS a; SELECT 2 AS b END")
	if got := text(batchSets(t, s, "IF 1 = 1 BEGIN EXEC dbo.pTwo END")); got != "[[[1]] [[2]]]" {
		t.Errorf("EXEC under IF = %s, want [[[1]] [[2]]]", got)
	}
}

// An argument an EXEC leaves out takes the default the header declares, as the SSMS template's `@p1 int = 0` does.
func TestProcedureOmittedArgumentTakesItsDefault(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	batchSets(t, s, "CREATE PROCEDURE dbo.pTpl @p1 int = 0, @p2 varchar(5) = 'ab', @p3 int = NULL AS BEGIN SET NOCOUNT ON; SELECT @p1 AS a, @p2 AS b, @p3 AS c END")
	for call, want := range map[string]string{
		"EXEC dbo.pTpl":                  "[[[0 ab <nil>]]]",
		"EXEC dbo.pTpl 5":                "[[[5 ab <nil>]]]",
		"EXEC dbo.pTpl @p2 = 'zz'":       "[[[0 zz <nil>]]]",
		"EXEC dbo.pTpl 7, 'q', 9":        "[[[7 q 9]]]",
		"EXEC dbo.pTpl @p3 = 4, @p1 = 1": "[[[1 ab 4]]]",
	} {
		if got := text(batchSets(t, s, call)); got != want {
			t.Errorf("%s = %s, want %s", call, got, want)
		}
	}
}

// The SSMS template: comments in the header (one with the word as in it), the parameters on their own lines, WITH EXECUTE AS.
func TestProcedureOfTheSSMSTemplate(t *testing.T) {
	create := "-- ==========\n-- Description:\tas the template has it\n-- ==========\nCREATE PROCEDURE dbo.ProcedureName \n\t-- Add the parameters for the stored procedure here as needed\n\t@p1 int = 0, \n\t@p2 int = 0 /* as */\nWITH EXECUTE AS OWNER\nAS\nBEGIN\n\t-- SET NOCOUNT ON added to prevent extra result sets from\n\t-- interfering with SELECT statements.\n\tSET NOCOUNT ON;\n\n    -- Insert statements for procedure here\n\tSELECT @p1, @p2\nEND"
	s := engine.NewSession(inmem.New(), "master")
	if got := batchSets(t, s, create); len(got) != 0 {
		t.Fatalf("CREATE sent %v", got)
	}
	for call, want := range map[string]string{
		"EXEC dbo.ProcedureName": "[[[0 0]]]", "EXEC dbo.ProcedureName 3": "[[[3 0]]]",
		"EXEC dbo.ProcedureName @p2 = 4": "[[[0 4]]]", "EXEC dbo.ProcedureName 1, 2": "[[[1 2]]]",
	} {
		if got := text(batchSets(t, s, call)); got != want {
			t.Errorf("%s = %s, want %s", call, got, want)
		}
	}
}
