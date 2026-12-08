// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import "testing"

// A predicate and an ORDER BY term carry the one COLLATE name written in them, as the SQL spells it, and none where they were written with none or with two (1534).
func TestAPredicateCarriesTheCollateWrittenInIt(t *testing.T) {
	const cs, bin, ci = "Latin1_General_CS_AS", "Latin1_General_BIN", "SQL_Latin1_General_CP1_CI_AS"
	for _, c := range []struct {
		sql  string
		want string
	}{
		{"SELECT a FROM t WHERE g = 'x'", ""},
		{"SELECT a FROM t WHERE g COLLATE Latin1_General_CS_AS = 'x'", cs},
		{"SELECT a FROM t WHERE g = 'x' COLLATE Latin1_General_BIN", bin},
		{"SELECT a FROM t WHERE g < 'x' COLLATE latin1_general_bin", "latin1_general_bin"},
		{"SELECT a FROM t WHERE g LIKE 'x%' COLLATE Latin1_General_CS_AS", cs},
		{"SELECT a FROM t WHERE g COLLATE Latin1_General_CS_AS IN ('x', 'y')", cs},
		{"SELECT a FROM t WHERE g IN ('x' COLLATE Latin1_General_BIN, 'y')", bin},
		{"SELECT a FROM t WHERE g COLLATE Latin1_General_CS_AS IN (SELECT b FROM u)", cs},
		{"SELECT a FROM t WHERE g COLLATE Latin1_General_CS_AS IN ((SELECT b FROM u))", cs},
		{"SELECT a FROM t WHERE g COLLATE Latin1_General_CS_AS = ANY (SELECT b FROM u)", cs},
		{"SELECT a FROM t WHERE g COLLATE SQL_Latin1_General_CP1_CI_AS = 'x'", ci},
		{"SELECT a FROM t WHERE g COLLATE Latin1_General_CS_AS = 'x' COLLATE Latin1_General_CS_AS", cs},
		{"SELECT a FROM t WHERE g COLLATE Latin1_General_CS_AS = 'x' COLLATE LATIN1_GENERAL_CS_AS", cs},
		{"SELECT a FROM t WHERE g COLLATE DATABASE_DEFAULT = 'x' COLLATE SQL_Latin1_General_CP1_CI_AS", ""},
		{"SELECT a FROM t WHERE g = (SELECT MAX(b COLLATE Latin1_General_CS_AS) FROM u)", ""},
	} {
		q, err := Parse(c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		if q.Where == nil || q.Where.Pred == nil || q.Where.Pred.Collate != c.want {
			t.Errorf("%s: Collate = %+v, want %q", c.sql, q.Where, c.want)
		}
	}
}

// Two comparisons of one statement carry each its own COLLATE, in an AND, behind a NOT and across a BETWEEN (1534).
func TestEachPredicateOfAStatementCarriesItsOwnCollate(t *testing.T) {
	q, err := Parse("SELECT a FROM t WHERE g COLLATE Latin1_General_BIN < 'x' AND g COLLATE Latin1_General_CS_AS > 'a' AND h = 'y'")
	if err != nil {
		t.Fatal(err)
	}
	and := q.Where.And
	if len(and) != 3 || and[0].Pred.Collate != "Latin1_General_BIN" || and[1].Pred.Collate != "Latin1_General_CS_AS" || and[2].Pred.Collate != "" {
		t.Errorf("AND carries %+v %+v %+v", and[0].Pred, and[1].Pred, and[2].Pred)
	}
	q, err = Parse("SELECT a FROM t WHERE g NOT BETWEEN 'a' AND 'b' COLLATE Latin1_General_BIN")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range q.Where.Not.And {
		if p.Pred.Collate != "Latin1_General_BIN" {
			t.Errorf("a bound of BETWEEN carries %q", p.Pred.Collate)
		}
	}
	q, err = Parse("SELECT a FROM t WHERE NOT g COLLATE Latin1_General_CS_AS = 'x'")
	if err != nil {
		t.Fatal(err)
	}
	if q.Where.Not == nil || q.Where.Not.Pred == nil || q.Where.Not.Pred.Collate != "Latin1_General_CS_AS" {
		t.Errorf("NOT carries %+v", q.Where.Not)
	}
}

func TestAnOrderTermCarriesTheCollateWrittenOnItsColumn(t *testing.T) {
	q, err := Parse("SELECT g, h FROM t ORDER BY g COLLATE Latin1_General_CS_AS DESC, h, UPPER(g COLLATE Latin1_General_BIN)")
	if err != nil {
		t.Fatal(err)
	}
	if len(q.OrderBy) != 3 {
		t.Fatalf("OrderBy = %+v", q.OrderBy)
	}
	if o := q.OrderBy[0]; o.Column != "g" || o.Collate != "Latin1_General_CS_AS" || !o.Desc {
		t.Errorf("first term = %+v", o)
	}
	if o := q.OrderBy[1]; o.Column != "h" || o.Collate != "" {
		t.Errorf("second term = %+v", o)
	}
	if o := q.OrderBy[2]; o.Column != "" || o.Collate != "" || o.Expr == nil {
		t.Errorf("third term = %+v", o)
	}
}
