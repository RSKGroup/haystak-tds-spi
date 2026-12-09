// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// paramBackend adds to the demo's routines (uspAddOrder, uspGetUser, ufnPriceWithTax) the procedures and functions the answers of SQL Server 2022 below were read for.
func paramBackend(t *testing.T) *inmem.Backend {
	t.Helper()
	b := inmem.New()
	p := func(name, typ string, out bool, def string) tds.RoutineParam {
		return tds.RoutineParam{Name: name, Type: typ, Output: out, Default: def}
	}
	routines := []*tds.Routine{
		{Schema: "dbo", Name: "uspMix", Kind: tds.RoutineProc, Body: "SELECT 1", Params: []tds.RoutineParam{
			p("@a", "varchar(20)", false, ""), p("@b", "nvarchar(max)", false, "= N'x'"), p("@c", "decimal(10,2)", true, ""), p("@d", "datetime", false, ""),
			p("@e", "bit", false, ""), p("@f", "bigint", false, ""), p("@g", "uniqueidentifier", false, ""), p("@h", "varbinary(16)", false, ""),
			p("@i", "money", false, ""), p("@j", "float", false, ""),
		}},
		{Schema: "dbo", Name: "uspMix2", Kind: tds.RoutineProc, Body: "SELECT 1", Params: []tds.RoutineParam{
			p("@k", "char(5)", false, ""), p("@l", "binary(4)", false, ""), p("@m", "nchar(3)", false, ""), p("@n", "smallint", false, ""),
			p("@o", "tinyint", false, ""), p("@p", "real", false, ""), p("@q", "date", false, ""), p("@r", "datetime2(3)", false, ""),
			p("@s", "smalldatetime", false, ""), p("@t", "numeric(5,1)", false, ""), p("@u", "varchar(max)", false, ""), p("@v", "varbinary(max)", false, ""),
			p("@w", "smallmoney", false, ""), p("@x", "time(4)", false, ""), p("@y", "datetimeoffset(2)", false, ""), p("@z", "nvarchar(50)", true, "= N'q'"),
		}},
		{Schema: "dbo", Name: "uspNone", Kind: tds.RoutineProc, Body: "SELECT 1"},
		{Schema: "dbo", Name: "ufnTwo", Kind: tds.RoutineFunc, Body: "RETURNS varchar(40)\nAS\nBEGIN\n  RETURN @s + CAST(@a AS varchar(5))\nEND",
			Params: []tds.RoutineParam{p("@a", "int", false, ""), p("@s", "varchar(30)", false, "")}},
		{Schema: "dbo", Name: "ufnNoArg", Kind: tds.RoutineFunc, Body: "RETURNS int\nAS\nBEGIN\n  RETURN 1\nEND"},
	}
	for _, r := range routines {
		if err := b.PutRoutine(context.Background(), r); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

// syscolumns lists the parameters of a procedure and of a function, and the return value of a function, as SQL Server does (1576); every answer was read from SQL Server 2022 over the same procedures and functions.
func TestSyscolumnsListsTheParametersOfRoutines(t *testing.T) {
	raw, err := os.ReadFile("testdata/syscolumns_params_oracle.txt")
	if err != nil {
		t.Fatal(err)
	}
	b := paramBackend(t)
	n := 0
	for _, block := range strings.Split(string(raw), "<<<\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		head, want, _ := strings.Cut(strings.TrimPrefix(block, ">>> "), "\n")
		n++
		if got := nullabilityText(b, head); got != strings.TrimRight(want, "\n") {
			t.Errorf("%s\n got:\n%s\nwant:\n%s", head, got, want)
		}
	}
	if n < 13 {
		t.Fatalf("read %d statements of the SQL Server answers, want at least 13", n)
	}
}
