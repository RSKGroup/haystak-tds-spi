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
	named := []RPCParam{{Name: "@p1", Value: int64(1)}, {Name: "@p10", Value: "x'y"}}
	unnamed := []RPCParam{{Value: int64(7)}, {Value: nil}}
	for _, k := range []struct {
		name, stmt, decls string
		values            []RPCParam
		want              string
	}{
		{"a value in an ORDER BY list", "SELECT id FROM W ORDER BY @p1 + 1", "@p1 int", named[:1], "SELECT id FROM W ORDER BY " + o + "1" + c + " + 1"},
		{"a value in a WHERE", "SELECT id FROM W WHERE id = @p1", "@p1 int", named[:1], "SELECT id FROM W WHERE id = 1"},
		{"a name that starts another", "SELECT @p1, @p10", "@p1 int, @p10 varchar(5)", named, "SELECT 1, 'x''y'"},
		{"the case of a name", "SELECT @P1", "@p1 int", named[:1], "SELECT 1"},
		{"a name in a string", "SELECT '@p1', @p1", "@p1 int", named[:1], "SELECT '@p1', 1"},
		{"names from the declaration", "SELECT @a, @b", "@a int, @b int", unnamed, "SELECT 7, NULL"},
		{"a name the call does not give", "SELECT @zz", "@p1 int", named[:1], "SELECT @zz"},
		{"a name written without its at sign", "SELECT @p1", "@p1 int", []RPCParam{{Name: "p1", Value: int64(3)}}, "SELECT 3"},
	} {
		if got := expandParams(k.stmt, k.decls, k.values); got != k.want {
			t.Errorf("%s\n  got  %q\n  want %q", k.name, got, k.want)
		}
	}
}

// sp_executesql with the statement alone, as the JDBC driver sends a prepared statement that has no parameter, is that statement.
func TestAnExecuteSQLCallOfTheStatementAloneIsTheStatement(t *testing.T) {
	for _, k := range []struct {
		name   string
		params []RPCParam
		want   string
	}{
		{"the statement alone", []RPCParam{{Value: "SELECT 1"}}, "SELECT 1"},
		{"the statement and an empty list", []RPCParam{{Value: "SELECT 1"}, {Value: ""}}, "SELECT 1"},
		{"the statement and its list, with no value", []RPCParam{{Value: "SELECT 1"}, {Value: "@p1 int"}}, "SELECT 1"},
		{"a list that types a name the statement keeps", []RPCParam{{Value: "SELECT @p1"}, {Value: "@p1 date"}}, "SELECT CAST(@p1 AS date)"},
	} {
		got, ok := RPCCall{ProcID: procIDExecuteSQL, Params: k.params}.SQL()
		if !ok || got != k.want {
			t.Errorf("%s: got %q, %v; want %q", k.name, got, ok, k.want)
		}
	}
}
