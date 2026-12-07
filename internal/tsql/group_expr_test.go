// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"errors"
	"strings"
	"testing"
)

func TestGroupByTermsThatAreExpressions(t *testing.T) {
	cases := []struct {
		sql     string
		groupBy string
		exprs   int
		cs      string
	}{
		{"SELECT a FROM t GROUP BY a", "a", 0, ""},
		{"SELECT a FROM t GROUP BY a, b", "a,b", 0, ""},
		{"SELECT a FROM t GROUP BY x.a, y.b", "x.a,y.b", 0, ""},
		{"SELECT 1 FROM t GROUP BY DATEPART(week, d)", "__grp0", 1, ""},
		{"SELECT 1 FROM t GROUP BY a, DATEPART(week, d), b % 2", "a,__grp0,__grp1", 2, ""},
		{"SELECT 1 FROM t GROUP BY n % 2", "__grp0", 1, ""},
		{"SELECT 1 FROM t GROUP BY a + 1, b", "__grp0,b", 1, ""},
		{"SELECT 1 FROM t GROUP BY a * 2", "__grp0", 1, ""},
		{"SELECT 1 FROM t GROUP BY CASE WHEN a > 1 THEN 1 ELSE 0 END", "__grp0", 1, ""},
		{"SELECT 1 FROM t GROUP BY CAST(a AS int)", "__grp0", 1, ""},
		{"SELECT 1 FROM t GROUP BY (d)", "d", 0, ""},
		{"SELECT 1 FROM t GROUP BY LOWER(a) COLLATE Latin1_General_CS_AS", "__grp0", 1, "__grp0"},
		{"SELECT 1 FROM t GROUP BY a COLLATE Latin1_General_CS_AS, YEAR(d) HAVING COUNT(*) > 1 ORDER BY a", "a,__grp0", 1, "a"},
	}
	for _, c := range cases {
		q, err := Parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := strings.Join(q.GroupBy, ","); got != c.groupBy || len(q.GroupExprs) != c.exprs || strings.Join(q.GroupByCaseSensitive, ",") != c.cs {
			t.Errorf("%s: GroupBy %s, %d expressions, case-sensitive %v; want %s, %d, %q", c.sql, got, len(q.GroupExprs), q.GroupByCaseSensitive, c.groupBy, c.exprs, c.cs)
		}
		for i, g := range q.GroupExprs {
			if g.Expr == nil || g.Name == "" || (len(q.GroupBy) > 0 && !strings.Contains(strings.Join(q.GroupBy, ","), g.Name)) {
				t.Errorf("%s: GroupExprs[%d] = %+v is not named in GroupBy", c.sql, i, g)
			}
		}
	}
}

func TestGroupByWithNoTermIsRefused(t *testing.T) {
	for _, sql := range []string{"SELECT 1 FROM t GROUP BY", "SELECT 1 FROM t GROUP BY ,", "SELECT 1 FROM t GROUP BY a,", "SELECT 1 FROM t GROUP BY )"} {
		if _, err := Parse(sql); err == nil {
			t.Errorf("%s: parsed", sql)
		}
	}
}

// A plain GROUP BY list keeps no grouping sets (a backend that aggregates is offered it), ROLLUP, CUBE, GROUPING SETS and the legacy WITH ROLLUP and WITH CUBE give the sets SQL Server crosses them into (1513).
func TestGroupByListsAndTheirGroupingSets(t *testing.T) {
	for _, c := range []struct {
		sql     string
		groupBy string
		sets    string
	}{
		{"SELECT 1 FROM t GROUP BY a, b", "a,b", ""},
		{"SELECT 1 FROM t GROUP BY a, a", "a,a", ""},
		{"SELECT 1 FROM t GROUP BY a WITH ROLLUP", "a", "a|"},
		{"SELECT 1 FROM t GROUP BY a, b WITH ROLLUP", "a,b", "a,b|a|"},
		{"SELECT 1 FROM t GROUP BY a, b WITH CUBE", "a,b", "a,b|a|b|"},
		{"SELECT 1 FROM t GROUP BY ROLLUP (a, b)", "a,b", "a,b|a|"},
		{"SELECT 1 FROM t GROUP BY CUBE (a, b)", "a,b", "a,b|a|b|"},
		{"SELECT 1 FROM t GROUP BY GROUPING SETS ((a), (b), ())", "a,b", "a|b|"},
		{"SELECT 1 FROM t GROUP BY a, ROLLUP (b)", "a,b", "a,b|a"},
		{"SELECT 1 FROM t GROUP BY ROLLUP (a), b", "a,b", "a,b|b"},
		{"SELECT 1 FROM t GROUP BY a, ROLLUP (a, b)", "a,b", "a,b|a|a"},
		{"SELECT 1 FROM t GROUP BY ROLLUP (a), ROLLUP (b)", "a,b", "a,b|a|b|"},
		{"SELECT 1 FROM t GROUP BY a, GROUPING SETS ((b), ())", "a,b", "a,b|a"},
		{"SELECT 1 FROM t GROUP BY LOWER(a) WITH ROLLUP", "__grp0", "__grp0|"},
		{"SELECT 1 FROM t GROUP BY ROLLUP (LOWER(a), b % 2)", "__grp0,__grp1", "__grp0,__grp1|__grp0|"},
	} {
		q, err := Parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		var sets []string
		for _, s := range q.GroupingSets {
			sets = append(sets, strings.Join(s, ","))
		}
		if got, gotSets := strings.Join(q.GroupBy, ","), strings.Join(sets, "|"); got != c.groupBy || gotSets != c.sets || (c.sets == "") != (q.GroupingSets == nil) {
			t.Errorf("%s: GroupBy %s, sets %q (nil %v); want %s, %q", c.sql, got, gotSets, q.GroupingSets == nil, c.groupBy, c.sets)
		}
	}
}

func TestTheLegacyWithBesideARollupListIsMsg10702(t *testing.T) {
	for _, sql := range []string{
		"SELECT 1 FROM t GROUP BY ROLLUP (a) WITH ROLLUP",
		"SELECT 1 FROM t GROUP BY a, CUBE (b) WITH CUBE",
		"SELECT 1 FROM t GROUP BY GROUPING SETS ((a)) WITH ROLLUP",
	} {
		_, err := Parse(sql)
		var n interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &n) || n.SQLNumber() != 10702 {
			t.Errorf("%s: %v, want Msg 10702", sql, err)
		}
	}
}
