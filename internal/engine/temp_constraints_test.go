// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"regexp"
	"strings"
	"testing"
)

var (
	keyNameHex    = regexp.MustCompile(`((?:UQ|PK)__[^'"]*?)[0-9A-F]{16}'`)
	checkNameHex  = regexp.MustCompile(`(CK__[^'"]*?)[0-9A-F]{8}"`)
	keyNameTable  = regexp.MustCompile(`((?:UQ|PK)__)#[0-9A-F]{7,8}__`)
	checkNameVar  = regexp.MustCompile(`(CK__)#[0-9A-F]{8,9}__`)
	constraintTab = regexp.MustCompile(`_+[0-9A-F]{12}'`)
)

func constraintAnswer(t *testing.T, sql string) string {
	got := modifyAnswer(t, storedFixture(t, outerBareSetup...), sql)
	got = keyNameHex.ReplaceAllString(got, "${1}<h>'")
	got = checkNameHex.ReplaceAllString(got, "${1}<h>\"")
	got = keyNameTable.ReplaceAllString(got, "${1}#<v>__")
	got = checkNameVar.ReplaceAllString(got, "${1}#<v>__")
	return constraintTab.ReplaceAllString(got, "<id>'")
}

func TestATemporaryTableKeepsTheConstraintsItDeclares(t *testing.T) {
	for _, c := range constraintCases {
		if got := constraintAnswer(t, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestTheConstraintNamesAreShapedAsSQLServerShapesThem(t *testing.T) {
	for _, c := range []struct{ sql, name string }{
		{"CREATE TABLE #t (a int, UNIQUE (a)); INSERT #t VALUES (1); INSERT #t VALUES (1)", "UQ__#t________"},
		{"CREATE TABLE #orders (id int PRIMARY KEY); INSERT #orders VALUES (1); INSERT #orders VALUES (1)", "PK__#orders___"},
		{"CREATE TABLE #a_very_long_temp_table_name_to_cut_off (id int PRIMARY KEY); INSERT #a_very_long_temp_table_name_to_cut_off VALUES (1); INSERT #a_very_long_temp_table_name_to_cut_off VALUES (1)", "PK__#a_very___"},
		{"CREATE TABLE ##g (a int PRIMARY KEY); INSERT ##g VALUES (1); INSERT ##g VALUES (1)", "PK__##g__"},
		{"CREATE TABLE #t (a int CHECK (a > 0)); INSERT #t VALUES (0)", "CK__#t_____________a__"},
		{"CREATE TABLE #t (a int, b int, CHECK (a < b)); INSERT #t VALUES (2, 1)", "CK__#t________________"},
		{"CREATE TABLE #orders (id int, quantity int CHECK (quantity > 0)); INSERT #orders VALUES (1, 0)", "CK__#orders____quant__"},
		{"CREATE TABLE ##globalname (id int, CHECK (id > 0)); INSERT ##globalname VALUES (0)", "CK__##globalname__id__"},
	} {
		got := modifyAnswer(t, storedFixture(t, outerBareSetup...), c.sql)
		i := strings.Index(got, c.name)
		if i < 0 {
			t.Errorf("%s\n got %s\nwant a name starting %s", c.sql, got, c.name)
			continue
		}
		rest := got[i+len(c.name):]
		end := strings.IndexAny(rest, `'"`)
		want := 16
		if strings.HasPrefix(c.name, "CK") {
			want = 8
		}
		if end != want || strings.Trim(rest[:end], "0123456789ABCDEF") != "" {
			t.Errorf("%s\n got %s\nwant %d hex digits after %s", c.sql, got, want, c.name)
		}
	}
}

func TestTwoConstraintsOfOneTableAreNamedApart(t *testing.T) {
	a := modifyAnswer(t, storedFixture(t, outerBareSetup...), "CREATE TABLE #t (a int UNIQUE, b int UNIQUE); INSERT #t VALUES (1, 2); INSERT #t VALUES (1, 3)")
	b := modifyAnswer(t, storedFixture(t, outerBareSetup...), "CREATE TABLE #t (a int UNIQUE, b int UNIQUE); INSERT #t VALUES (1, 2); INSERT #t VALUES (3, 2)")
	name := func(s string) string {
		i := strings.Index(s, "'")
		if i < 0 {
			return s
		}
		return s[i : i+strings.Index(s[i+1:], "'")+2]
	}
	if name(a) == name(b) {
		t.Errorf("the two keys of one table carry the name %s", name(a))
	}
}
