// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func windowOf(t *testing.T, sql string) *tds.WindowSpec {
	t.Helper()
	q, err := Parse(sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	for _, it := range q.Select {
		if it.Window != nil {
			return it.Window
		}
	}
	t.Fatalf("%s: no window", sql)
	return nil
}

// A PARTITION BY of columns, of constants and of parenthesized columns leaves PartitionExprs nil, as it was before expressions were read.
func TestAPartitionByOfColumnsLeavesNoExpressions(t *testing.T) {
	for _, c := range []struct {
		sql  string
		want []string
	}{
		{"SELECT SUM(x) OVER (PARTITION BY g) FROM t", []string{"g"}},
		{"SELECT SUM(x) OVER (PARTITION BY g, x) FROM t", []string{"g", "x"}},
		{"SELECT SUM(x) OVER (PARTITION BY t.g, x ORDER BY id) FROM t", []string{"t.g", "x"}},
		{"SELECT SUM(x) OVER (PARTITION BY (g)) FROM t", []string{"g"}},
		{"SELECT SUM(x) OVER (PARTITION BY g, 1) FROM t", []string{"g"}},
		{"SELECT SUM(x) OVER (PARTITION BY 1 + 1) FROM t", nil},
		{"SELECT SUM(x) OVER (PARTITION BY NULL, g ORDER BY id ROWS UNBOUNDED PRECEDING) FROM t", []string{"g"}},
	} {
		w := windowOf(t, c.sql)
		if strings.Join(w.PartitionBy, ",") != strings.Join(c.want, ",") || w.PartitionExprs != nil {
			t.Errorf("%s: PartitionBy %q PartitionExprs %v, want %q and nil", c.sql, w.PartitionBy, w.PartitionExprs, c.want)
		}
	}
}

// A PARTITION BY expression is held beside a name that starts with the NUL character, so no column or alias is called that, and a column of the same list stays a name with no expression at its index.
func TestAPartitionByExpressionIsHeldUnderAnUnnameableName(t *testing.T) {
	w := windowOf(t, "SELECT SUM(x) OVER (PARTITION BY g, id + 1, (x % 2), t.h) FROM t")
	if len(w.PartitionBy) != 4 || len(w.PartitionExprs) != 4 {
		t.Fatalf("PartitionBy %q, %d expressions, want four of each", w.PartitionBy, len(w.PartitionExprs))
	}
	for i, e := range w.PartitionExprs {
		hidden := strings.HasPrefix(w.PartitionBy[i], "\x00")
		switch {
		case e == nil && hidden, e != nil && !hidden:
			t.Errorf("term %d: name %q beside expression %v", i, w.PartitionBy[i], e)
		case e == nil && w.PartitionBy[i] != []string{"g", "", "", "t.h"}[i]:
			t.Errorf("term %d: name %q", i, w.PartitionBy[i])
		}
	}
	if w.PartitionBy[1] == w.PartitionBy[2] {
		t.Errorf("two expressions share the name %q", w.PartitionBy[1])
	}
}

// A quoted name with a NUL character in it is Msg 1055.
func TestAQuotedNameWithANulCharacterIsMsg1055(t *testing.T) {
	for _, sql := range []string{"SELECT 1 AS [a\x00b]", "SELECT 1 AS \"a\x00b\"", "SELECT [a\x00b] FROM t", "SELECT 1 FROM [a\x00b]"} {
		_, err := Parse(sql)
		se, ok := err.(*sqlError)
		if !ok || se.number != 1055 || se.msg != "'a.b' is an invalid name because it contains a NULL character or an invalid unicode character." {
			t.Errorf("%q: %v", sql, err)
		}
	}
}
