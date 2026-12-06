// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"reflect"
	"testing"
)

func TestATableVariableIsATemporaryTableOfTheBatch(t *testing.T) {
	got, err := Resolve("DECLARE @T AS TABLE (a int, b varchar(3)); INSERT INTO @t VALUES (1, 'x'); SELECT a FROM @t t WHERE '@t' = '@t'")
	want := "CREATE TABLE [#@t] (a int, b varchar(3))\n;\nINSERT INTO [#@t] VALUES (1, 'x')\n;\nSELECT a FROM [#@t] t WHERE '@t' = '@t'"
	if err != nil || got != want {
		t.Errorf("Resolve = %q, %v; want %q", got, err, want)
	}
}

func TestTableColumnsReadsTheTypeOfATableVariable(t *testing.T) {
	for _, c := range []struct {
		typ, cols string
		ok        bool
	}{
		{"TABLE (a int)", "(a int)", true},
		{"table(a int, b varchar(3))", "(a int, b varchar(3))", true},
		{"AS TABLE (a int)", "(a int)", true},
		{"as\tTABLE\n(a int)", "(a int)", true},
		{"int", "", false},
		{"TABLES (a int)", "", false},
		{"TABLE", "", false},
		{"ASTABLE (a int)", "", false},
	} {
		cols, ok := TableColumns(c.typ)
		if cols != c.cols || ok != c.ok {
			t.Errorf("TableColumns(%q) = %q, %v; want %q, %v", c.typ, cols, ok, c.cols, c.ok)
		}
	}
}

func TestSplitValuesCutsEachValueOfEachRow(t *testing.T) {
	for _, c := range []struct {
		list string
		want [][]string
		ok   bool
	}{
		{"(1, 'a,b')", [][]string{{"1", "'a,b'"}}, true},
		{"(1, 'c)d'), (2, 'e''f')", [][]string{{"1", "'c)d'"}, {"2", "'e''f'"}}, true},
		{"(f(1, 2), (SELECT 3))", [][]string{{"f(1, 2)", "(SELECT 3)"}}, true},
		{"([a,b], 1);", [][]string{{"[a,b]", "1"}}, true},
		{"(1) -- (2)\n, (3)", [][]string{{"1"}, {"3"}}, true},
		{"(1) (2)", nil, false},
		{"(1) x (2)", nil, false},
		{"(1), f(2)", nil, false},
		{"1, 2", nil, false},
		{"(1, 2", nil, false},
		{"", nil, false},
	} {
		got, ok := SplitValues(c.list)
		if ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("SplitValues(%q) = %q, %v; want %q, %v", c.list, got, ok, c.want, c.ok)
		}
	}
}
