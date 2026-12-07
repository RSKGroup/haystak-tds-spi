// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"strings"
	"testing"
)

func TestACreateTableReadsItsComputedColumns(t *testing.T) {
	for _, c := range []struct {
		sql  string
		cols string
	}{
		{"CREATE TABLE #t (a int, b AS (a + 1))", "a b"},
		{"CREATE TABLE #t (a int, b AS a + 1, c varchar(5))", "a b c"},
		{"CREATE TABLE #t (s varchar(5), t AS (UPPER(s)), c int)", "s t c"},
		{"CREATE TABLE #t (a int, b AS (CAST(a AS varchar(10)) + '!') PERSISTED NOT NULL, c int)", "a b c"},
		{"CREATE TABLE #t (a int, [b c] AS CASE WHEN a IN (1, 2) THEN 'x' ELSE 'y' END, d int)", "a b c d"},
		{"CREATE TABLE #t (a int, b AS (ISNULL(a, 0) * 2) CONSTRAINT c1 UNIQUE, c int)", "a b c"},
		{"CREATE TABLE #t (b AS (a + 1), a int)", "b a"},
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
