// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sysviews

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// The type a function declares after RETURNS is read as written, and a function that returns a table, or has no RETURNS, has no return value.
func TestReturnTypeOfAFunctionBody(t *testing.T) {
	cases := []struct {
		body, want string
		ok         bool
	}{
		{"RETURNS int\nAS\nBEGIN RETURN 1 END", "int", true},
		{"returns decimal(10,2)\nAS\nBEGIN RETURN 1 END", "decimal(10,2)", true},
		{"  RETURNS   varchar (30)  AS BEGIN RETURN 'x' END", "varchar (30)", true},
		{"RETURNS\tnvarchar(max)\nAS", "nvarchar(max)", true},
		{"RETURNS TABLE\nAS RETURN SELECT 1 AS a", "", false},
		{"RETURNS @t TABLE (a int)\nAS BEGIN RETURN END", "", false},
		{"RETURNS tablet\nAS", "tablet", true},
		{"RETURNS TABLE", "", false},
		{"RETURNS VARCHAR(30)\nAS", "VARCHAR(30)", true},
		{"RETURNS sql_variant\nAS", "sql_variant", true},
		{"RETURNS varchar\t(30)\nAS", "varchar\t(30)", true},
		{"RETURNS int   AS BEGIN RETURN 1 END", "int", true},
		{"RETURNS (10)\nAS", "", false},
		{"ABCDEFG int\nAS", "", false},
		{"RETURNS", "", false},
		{"RETURNSint\nAS", "", false},
		{"SELECT 1", "", false},
		{"RETURNS decimal(10,2", "", false},
		{"RETURNS (", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := returnType(c.body)
		if got != c.want || ok != c.ok {
			t.Errorf("returnType(%q) = %q, %v, want %q, %v", c.body, got, ok, c.want, c.ok)
		}
	}
}

// Only a procedure and a function have parameter rows; a function's return value comes first, with colid 0.
func TestOnlyProceduresAndFunctionsHaveParameterRows(t *testing.T) {
	params := []tds.RoutineParam{{Name: "@a", Type: "int"}}
	for _, k := range []tds.RoutineKind{tds.RoutineView, tds.RoutineTrigger} {
		if rows := routineParamRows(&tds.Routine{Name: "r", Kind: k, Params: params, Body: "RETURNS int"}); len(rows) != 0 {
			t.Errorf("kind %v: %d rows, want none", k, len(rows))
		}
	}
	fn := routineParamRows(&tds.Routine{Name: "f", Kind: tds.RoutineFunc, Params: params, Body: "RETURNS int\nAS"})
	if len(fn) != 2 || fn[0][0] != "" || fn[0][8] != int64(0) || fn[1][0] != "@a" || fn[1][8] != int64(1) {
		t.Errorf("function rows %v, want the return value (colid 0) then @a (colid 1)", fn)
	}
	tvf := routineParamRows(&tds.Routine{Name: "g", Kind: tds.RoutineFunc, Params: params, Body: "RETURNS TABLE\nAS RETURN SELECT 1"})
	if len(tvf) != 1 || tvf[0][0] != "@a" {
		t.Errorf("table function rows %v, want @a only", tvf)
	}
}
