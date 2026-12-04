// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// A whole number written as an int, with a sign or in parentheses, is the position an ORDER BY term names; any other expression stays an expression, and an OVER list keeps reading a bare number only.
func TestAnOrderByWholeNumberIsAPosition(t *testing.T) {
	for _, c := range []struct {
		sql  string
		want int
	}{
		{"SELECT a FROM t ORDER BY 1", 1},
		{"SELECT a FROM t ORDER BY -1", -1},
		{"SELECT a FROM t ORDER BY +2", 2},
		{"SELECT a FROM t ORDER BY (3)", 3},
		{"SELECT a FROM t ORDER BY (-1)", -1},
		{"SELECT a FROM t ORDER BY - 1 DESC", -1},
		{"SELECT a FROM t ORDER BY 0", 0},
		{"SELECT a FROM t ORDER BY -0", 0},
		{"SELECT a FROM t UNION ALL SELECT b FROM u ORDER BY -1", -1},
	} {
		q, err := Parse(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		last := q
		for last.Union != nil {
			last = last.Union
		}
		if len(last.OrderBy) != 1 || last.OrderBy[0].Ordinal != c.want || last.OrderBy[0].Expr != nil {
			t.Errorf("%s: order = %+v, want position %d", c.sql, last.OrderBy, c.want)
		}
	}
}

func TestAnOrderByConstantExpressionStaysAnExpression(t *testing.T) {
	for _, sql := range []string{
		"SELECT a FROM t ORDER BY 1 + 1",
		"SELECT a FROM t ORDER BY 2 - 1",
		"SELECT a FROM t ORDER BY 1.5",
		"SELECT a FROM t ORDER BY 'a'",
		"SELECT a FROM t ORDER BY (1 + 1)",
		"SELECT a FROM t ORDER BY 1 + a",
		"SELECT a FROM t ORDER BY -a",
		"SELECT a FROM t ORDER BY ABS(-1)",
	} {
		q, err := Parse(sql)
		if err != nil {
			t.Errorf("%s: %v", sql, err)
			continue
		}
		if len(q.OrderBy) != 1 || q.OrderBy[0].Expr == nil || q.OrderBy[0].Ordinal != 0 {
			t.Errorf("%s: order = %+v, want an expression", sql, q.OrderBy)
		}
	}
}

func TestAnOrderByNameStaysAColumnAndAWindowListReadsANumberAsAnExpression(t *testing.T) {
	q, err := Parse("SELECT a FROM t ORDER BY a DESC, t.b")
	if err != nil {
		t.Fatal(err)
	}
	if len(q.OrderBy) != 2 || q.OrderBy[0].Column != "a" || !q.OrderBy[0].Desc || q.OrderBy[1].Column != "t.b" {
		t.Errorf("order = %+v, want a DESC, t.b", q.OrderBy)
	}
	q, err = Parse("SELECT ROW_NUMBER() OVER (ORDER BY 2) AS n FROM t")
	if err != nil {
		t.Fatal(err)
	}
	var w *tds.WindowSpec
	for _, it := range q.Select {
		if it.Window != nil {
			w = it.Window
		}
	}
	if w == nil || len(w.OrderBy) != 1 || w.OrderBy[0].Ordinal != 0 || w.OrderBy[0].Expr == nil {
		t.Errorf("window order = %+v, want an expression", w)
	}
}

func TestAnOrderByPositionWithACollateIsMsg447(t *testing.T) {
	_, err := Parse("SELECT a FROM t ORDER BY 1 COLLATE Latin1_General_CS_AS")
	var num interface{ SQLNumber() int }
	if err == nil || !errors.As(err, &num) || num.SQLNumber() != 447 {
		t.Errorf("error = %v, want Msg 447", err)
	}
}
