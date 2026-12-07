// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"strings"
	"testing"
)

// A constraint or an index of the table in a column list is not a column of it (1519).
func TestACreateTableReadsItsConstraintsAsNoColumns(t *testing.T) {
	for _, c := range []struct {
		sql  string
		cols string
	}{
		{"CREATE TABLE #t (a int, b int, UNIQUE (a, b))", "a b"},
		{"CREATE TABLE #t (a int, b int, CONSTRAINT uq1 UNIQUE (a, b))", "a b"},
		{"CREATE TABLE #t (a int, PRIMARY KEY (a))", "a"},
		{"CREATE TABLE #t (a int, b int, CONSTRAINT pk1 PRIMARY KEY CLUSTERED (a ASC, b DESC))", "a b"},
		{"CREATE TABLE #t (a int, CHECK (a > 0))", "a"},
		{"CREATE TABLE #t (a int, CONSTRAINT ck1 CHECK (a > 0), b int)", "a b"},
		{"CREATE TABLE #t (a int, b int, CHECK (a < b), UNIQUE (a), c int)", "a b c"},
		{"CREATE TABLE #t (a int, FOREIGN KEY (a) REFERENCES d (id))", "a"},
		{"CREATE TABLE #t (a int, INDEX ix1 (a))", "a"},
		{"CREATE TABLE #t (a int, INDEX ix1 UNIQUE NONCLUSTERED (a))", "a"},
		{"CREATE TABLE #t (a int, UNIQUE(a), CHECK(a > 0))", "a"},
		{"CREATE TABLE #t (a int, PRIMARY KEY (a) WITH (FILLFACTOR = 80)) ON [PRIMARY]", "a"},
		{"CREATE TABLE #t ([check] int, [index] int, [unique] int)", "check index unique"},
		{"CREATE TABLE #t (a int PRIMARY KEY, b int UNIQUE, c int CHECK (c > 0))", "a b c"},
	} {
		st, ok, err := ParseWrite(c.sql)
		if !ok || err != nil || st.CreateTable == nil {
			t.Errorf("%s: ok=%v err=%v", c.sql, ok, err)
			continue
		}
		var names []string
		for _, col := range st.CreateTable.Columns {
			names = append(names, col.Name)
		}
		if got := strings.Join(names, " "); got != c.cols {
			t.Errorf("%s: columns %q, want %q", c.sql, got, c.cols)
		}
	}
}
