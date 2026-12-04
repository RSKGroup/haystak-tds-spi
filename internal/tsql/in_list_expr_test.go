// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// An IN list with an expression member is an OR of equalities (a literal member stays a plain value); a list of literals stays one IN predicate a backend can push.
func TestAnInListWithAnExpressionIsAnOrOfEqualities(t *testing.T) {
	q, err := Parse("SELECT x FROM t WHERE x IN (7, 1 + 2, ABS(-3))")
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Where.Or) != 3 {
		t.Fatalf("where = %+v, want an OR of three", q.Where)
	}
	for i, e := range q.Where.Or {
		if e.Pred == nil || e.Pred.Op != tds.OpEq || e.Pred.Column != "x" {
			t.Fatalf("member %d = %+v, want x =", i, e)
		}
	}
	if v, ok := q.Where.Or[0].Pred.Value.(int64); !ok || v != 7 {
		t.Errorf("literal member = %T %v, want 7", q.Where.Or[0].Pred.Value, q.Where.Or[0].Pred.Value)
	}
	for i := 1; i < 3; i++ {
		if _, ok := q.Where.Or[i].Pred.Value.(*tds.ValueExpr); !ok {
			t.Errorf("member %d value = %T, want an expression", i, q.Where.Or[i].Pred.Value)
		}
	}
}

func TestAnInListOfOneExpressionIsOneEquality(t *testing.T) {
	q, err := Parse("SELECT x FROM t WHERE x IN (+3)")
	if err != nil {
		t.Fatal(err)
	}
	if q.Where.Pred == nil || q.Where.Pred.Op != tds.OpEq {
		t.Fatalf("where = %+v, want one equality", q.Where)
	}
}

func TestAnInListOfLiteralsStaysOneInPredicate(t *testing.T) {
	q, err := Parse("SELECT x FROM t WHERE x IN (1, 2, 3)")
	if err != nil {
		t.Fatal(err)
	}
	if q.Where.Pred == nil || q.Where.Pred.Op != tds.OpIn {
		t.Fatalf("where = %+v, want one IN predicate", q.Where)
	}
}
