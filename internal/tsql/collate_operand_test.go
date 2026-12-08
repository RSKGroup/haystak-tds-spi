// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func collatedNames(q *tds.Query) string {
	var out []string
	for _, ve := range q.Collated {
		out = append(out, ve.Collate)
	}
	return strings.Join(out, ",")
}

func TestASelectKeepsTheOperandsACollateFollowsInTheOrderItReadThem(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT g COLLATE A FROM t", "A"},
		{"SELECT g COLLATE A, h COLLATE B FROM t", "A,B"},
		{"SELECT UPPER(g COLLATE A) FROM t", "A"},
		{"SELECT CASE WHEN g COLLATE A = 'a' THEN 1 END FROM t", "A"},
		{"SELECT COUNT(*) COLLATE A FROM t", "A"},
		{"SELECT g FROM t WHERE g COLLATE A = 'a' AND h = 'b' COLLATE B", "A,B"},
		{"SELECT g FROM t WHERE g IN ('a' COLLATE A, 'b')", "A"},
		{"SELECT g FROM t WHERE g IN ('a', 1 COLLATE A)", "A"},
		{"SELECT g FROM t WHERE g BETWEEN 'a' COLLATE A AND 'b' COLLATE B", "A,B"},
		{"SELECT g FROM t WHERE g LIKE 'a%' COLLATE A", "A"},
		{"SELECT g FROM t ORDER BY g COLLATE A, h COLLATE B", "A,B"},
		{"SELECT g FROM t GROUP BY g COLLATE A, h COLLATE B", "A,B"},
		{"SELECT g FROM t GROUP BY UPPER(g) COLLATE A", "A"},
		{"SELECT g FROM t GROUP BY ROLLUP(g COLLATE A, h COLLATE B)", "A,B"},
		{"SELECT g FROM t GROUP BY GROUPING SETS ((g COLLATE A), h COLLATE B)", "A,B"},
		{"SELECT g FROM t a JOIN u b ON a.g COLLATE A = b.g", "A"},
		{"SELECT g FROM t GROUP BY g HAVING g COLLATE A = 'a'", "A"},
		{"SELECT RANK() OVER (ORDER BY g COLLATE A) FROM t", "A"},
		{"SELECT (g COLLATE A) COLLATE B FROM t", "A,B"},
		{"SELECT 'a' COLLATE A + 'b' COLLATE B", "A,B"},
		{"SELECT g FROM t WHERE g = 'a'", ""},
		{"SELECT g FROM t WHERE g IN ('a' COLLATE A + 'b')", "A"},
		{"SELECT g FROM t WHERE g IN ('a' COLLATE A, 'b' COLLATE B)", "A,B"},
	}
	for _, c := range cases {
		q, err := Parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := collatedNames(q); got != c.want {
			t.Errorf("%s\n got  %q\n want %q", c.sql, got, c.want)
		}
	}
}

func TestACollateBindsToTheOperandItFollowsNotTheSumBeforeIt(t *testing.T) {
	q, err := Parse("SELECT x + 1 COLLATE A FROM t")
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Collated) != 1 || q.Collated[0].Kind != tds.ValLit || q.Collated[0].Lit != int64(1) {
		t.Errorf("Collated = %+v, want the literal 1", q.Collated)
	}
	if q.Select[0].Expr.Collate != "" {
		t.Errorf("the sum itself carries %q", q.Select[0].Expr.Collate)
	}
}

func TestASubSelectKeepsItsOwnCollatedOperands(t *testing.T) {
	q, err := Parse("SELECT x COLLATE A FROM t WHERE y = (SELECT g COLLATE B FROM u) AND z IN (SELECT h COLLATE C FROM v)")
	if err != nil {
		t.Fatal(err)
	}
	if got := collatedNames(q); got != "A" {
		t.Errorf("outer Collated = %q, want A", got)
	}
	and := q.Where.And
	if sub := and[0].Pred.Value.(*tds.ValueExpr).Sub; collatedNames(sub) != "B" {
		t.Errorf("scalar sub-select Collated = %q, want B", collatedNames(sub))
	}
	if collatedNames(and[1].Pred.Sub) != "C" {
		t.Errorf("IN sub-select Collated = %q, want C", collatedNames(and[1].Pred.Sub))
	}
	q, err = Parse("SELECT g COLLATE A FROM t UNION ALL SELECT g COLLATE B FROM u")
	if err != nil {
		t.Fatal(err)
	}
	if collatedNames(q) != "A" || collatedNames(q.Union) != "B" {
		t.Errorf("union arms Collated = %q and %q, want A and B", collatedNames(q), collatedNames(q.Union))
	}
}

func TestACaseSensitiveCollateOutsideAPredicateDoesNotReachThePredicateAfterIt(t *testing.T) {
	cases := []struct {
		sql  string
		want bool
	}{
		{"SELECT g COLLATE Latin1_General_CS_AS FROM t WHERE h = 'a'", false},
		{"SELECT g FROM t WHERE h = (SELECT g COLLATE Latin1_General_CS_AS FROM u WHERE 1 = 1) AND h = 'a'", false},
		{"SELECT g FROM t WHERE h IN (SELECT g COLLATE Latin1_General_CS_AS FROM u)", false},
		{"SELECT g FROM t WHERE h = UPPER(g COLLATE Latin1_General_CS_AS)", true},
		{"SELECT g FROM t WHERE h = UPPER(g COLLATE Latin1_General_CS_AS) + 'b' COLLATE Latin1_General_CI_AS", true},
		{"SELECT g FROM t WHERE h COLLATE Latin1_General_CS_AS = 'a'", true},
		{"SELECT g FROM t WHERE h COLLATE Latin1_General_CS_AS = CASE WHEN i = 1 THEN 'a' END", true},
		{"SELECT g FROM t WHERE h COLLATE Latin1_General_CS_AS = 'a' COLLATE latin1_general_cs_as", true},
		{"SELECT g FROM t WHERE h COLLATE DATABASE_DEFAULT = 'a' COLLATE SQL_Latin1_General_CP1_CI_AS", false},
	}
	for _, c := range cases {
		q, err := Parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		pred := q.Where.Pred
		if pred == nil {
			pred = q.Where.And[len(q.Where.And)-1].Pred
		}
		if pred.CaseSensitive != c.want {
			t.Errorf("%s: CaseSensitive = %v, want %v", c.sql, pred.CaseSensitive, c.want)
		}
	}
}

func TestACaseSensitiveCollateOnOneOrderTermOrGroupTermDoesNotReachTheNext(t *testing.T) {
	q, err := Parse("SELECT g FROM t ORDER BY g COLLATE Latin1_General_CS_AS, h, UPPER(i) COLLATE Latin1_General_CS_AS, j")
	if err != nil {
		t.Fatal(err)
	}
	var got []bool
	for _, o := range q.OrderBy {
		got = append(got, o.CaseSensitive)
	}
	if len(got) != 4 || !got[0] || got[1] || !got[2] || got[3] {
		t.Errorf("OrderBy CaseSensitive = %v, want [true false true false]", got)
	}
	for _, sql := range []string{
		"SELECT g COLLATE Latin1_General_CS_AS FROM t ORDER BY h",
		"SELECT g COLLATE Latin1_General_CS_AS FROM t ORDER BY h, i",
	} {
		if q, err = Parse(sql); err != nil {
			t.Fatal(err)
		}
		if q.OrderBy[0].CaseSensitive {
			t.Errorf("%s: the ORDER BY term takes the COLLATE of the select list", sql)
		}
	}
	for _, sql := range []string{
		"SELECT g COLLATE Latin1_General_CS_AS FROM t GROUP BY h",
		"SELECT g COLLATE Latin1_General_CS_AS FROM t GROUP BY UPPER(h)",
		"SELECT g COLLATE Latin1_General_CS_AS FROM t GROUP BY ROLLUP(h)",
		"SELECT g COLLATE Latin1_General_CS_AS FROM t GROUP BY GROUPING SETS (h, i)",
		"SELECT g COLLATE Latin1_General_CS_AS FROM t GROUP BY GROUPING SETS ((h, i))",
	} {
		if q, err = Parse(sql); err != nil {
			t.Fatal(err)
		}
		if len(q.GroupByCaseSensitive) != 0 {
			t.Errorf("%s: the GROUP BY term takes the COLLATE of the select list: %v", sql, q.GroupByCaseSensitive)
		}
	}
	q, err = Parse("SELECT g FROM t GROUP BY g COLLATE Latin1_General_CS_AS, h, UPPER(i) COLLATE Latin1_General_CS_AS, j")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(q.GroupByCaseSensitive, ","); got != "g,__grp0" {
		t.Errorf("GroupByCaseSensitive = %q, want g,__grp0", got)
	}
	for _, sql := range []string{"SELECT g FROM t GROUP BY ROLLUP(k COLLATE Latin1_General_CS_AS, l)", "SELECT g FROM t GROUP BY GROUPING SETS ((k COLLATE Latin1_General_CS_AS, l), m)"} {
		if q, err = Parse(sql); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(q.GroupByCaseSensitive, ","); got != "k" {
			t.Errorf("%s: GroupByCaseSensitive = %q, want k", sql, got)
		}
	}
}

func TestACollateWithNoNameOrAQuotedOneOrASecondOneIsASyntaxError(t *testing.T) {
	cases := []struct{ sql, near string }{
		{"SELECT g COLLATE FROM t", "FROM"},
		{"SELECT g COLLATE", "COLLATE"},
		{"SELECT g COLLATE [Latin1_General_CS_AS] FROM t", "Latin1_General_CS_AS"},
		{"SELECT g COLLATE 'Latin1_General_CS_AS' FROM t", "Latin1_General_CS_AS"},
		{"SELECT g COLLATE A COLLATE B FROM t", "COLLATE"},
	}
	for _, c := range cases {
		_, err := Parse(c.sql)
		if err == nil || !strings.Contains(err.Error(), c.near) {
			t.Errorf("%s: error %v, want a syntax error near %s", c.sql, err, c.near)
		}
	}
}
