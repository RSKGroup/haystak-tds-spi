// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
)

// A parameter of sp_executesql is replaced by its value as a variable of a batch is, and in an ORDER BY list the value is written between the markers the lexer reads.
func TestAnExecuteSQLParameterIsExpandedLikeAVariable(t *testing.T) {
	o, c := batch.VarOpen, batch.VarClose
	named := []rpcParam{{name: "@p1", val: int64(1)}, {name: "@p10", val: "x'y"}}
	unnamed := []rpcParam{{val: int64(7)}, {val: nil}}
	for _, k := range []struct {
		name, stmt, decls string
		values            []rpcParam
		want              string
	}{
		{"a value in an ORDER BY list", "SELECT id FROM W ORDER BY @p1 + 1", "@p1 int", named[:1], "SELECT id FROM W ORDER BY " + o + "1" + c + " + 1"},
		{"a value in a WHERE", "SELECT id FROM W WHERE id = @p1", "@p1 int", named[:1], "SELECT id FROM W WHERE id = 1"},
		{"a name that starts another", "SELECT @p1, @p10", "@p1 int, @p10 varchar(5)", named, "SELECT 1, 'x''y'"},
		{"the case of a name", "SELECT @P1", "@p1 int", named[:1], "SELECT 1"},
		{"a name in a string", "SELECT '@p1', @p1", "@p1 int", named[:1], "SELECT '@p1', 1"},
		{"names from the declaration", "SELECT @a, @b", "@a int, @b int", unnamed, "SELECT 7, NULL"},
		{"a name the call does not give", "SELECT @zz", "@p1 int", named[:1], "SELECT @zz"},
		{"a name written without its at sign", "SELECT @p1", "@p1 int", []rpcParam{{name: "p1", val: int64(3)}}, "SELECT 3"},
	} {
		if got := expandParams(k.stmt, k.decls, k.values); got != k.want {
			t.Errorf("%s\n  got  %q\n  want %q", k.name, got, k.want)
		}
	}
}

// sp_executesql with the statement alone, as the JDBC driver sends a prepared statement that has no parameter, is that statement.
func TestAnExecuteSQLCallOfTheStatementAloneIsTheStatement(t *testing.T) {
	frame := func(params ...[]byte) []byte {
		b := []byte{4, 0, 0, 0, 0xFF, 0xFF, 0x0A, 0x00, 0x00, 0x00}
		for _, p := range params {
			b = append(b, p...)
		}
		return b
	}
	for _, k := range []struct {
		name  string
		frame []byte
		want  string
	}{
		{"the statement alone", frame(bNVarParam("", "SELECT 1")), "SELECT 1"},
		{"the statement and an empty list", frame(bNVarParam("", "SELECT 1"), bNVarParam("", "")), "SELECT 1"},
		{"the statement and its list, with no value", frame(bNVarParam("", "SELECT 1"), bNVarParam("", "@p1 int")), "SELECT 1"},
		{"a name the list gives and no value", frame(bNVarParam("", "SELECT @p1"), bNVarParam("", "@p1 int")), "SELECT @p1"},
	} {
		got, ok := DecodeRPC(k.frame)
		if !ok || got != k.want {
			t.Errorf("%s: got %q, %v; want %q", k.name, got, ok, k.want)
		}
	}
}
