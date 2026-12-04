// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import "testing"

func TestParamTypesAreReadFromTheDeclarationList(t *testing.T) {
	got := paramTypes("@p decimal(10,2), @Q float OUTPUT, @r varchar(10) = 'x', @s int")
	for name, want := range map[string]string{"@p": "decimal(10,2)", "@q": "float", "@r": "varchar(10)", "@s": "int"} {
		if got[name] != want {
			t.Errorf("%s: %q, want %q", name, got[name], want)
		}
	}
	if len(paramTypes("")) != 0 {
		t.Errorf("an empty list declared a parameter")
	}
}

func TestAParamIsCastToItsDeclaredNumberType(t *testing.T) {
	for _, c := range []struct {
		v        any
		declared string
		want     string
	}{
		{"5.25", "decimal(10,2)", "CAST('5.25' AS decimal(10,2))"},
		{int64(2), "float", "CAST(2 AS float)"},
		{"0.1", "real", "CAST('0.1' AS real)"},
		{"5", "varchar(10)", "'5'"},
		{int64(5), "int", "5"},
		{nil, "float", "NULL"},
		{"5.25", "", "'5.25'"},
	} {
		if got := paramLiteral(c.v, c.declared); got != c.want {
			t.Errorf("%v as %q: %s, want %s", c.v, c.declared, got, c.want)
		}
	}
}
