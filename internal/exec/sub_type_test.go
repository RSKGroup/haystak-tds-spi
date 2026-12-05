// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func subSelectQuery() *tds.Query {
	sub := &tds.ValueExpr{Kind: tds.ValSubquery, Sub: &tds.Query{Table: "t"}}
	return &tds.Query{Select: []tds.SelectItem{{Column: "id"}, {Expr: &tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: sub, Right: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(1)}}, Alias: "v"}}}
}

func TestACorrelatedSubSelectIsTypedOnceAndOnlyWhereAHookReadsItsType(t *testing.T) {
	cols := []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int32}}}
	q := subSelectQuery()
	q.Select = append(q.Select, tds.SelectItem{Expr: &tds.ValueExpr{Kind: tds.ValSubquery}, Alias: "bare"})
	calls := 0
	env := &Env{Sub: oneRow, SubType: func(_ []catalog.Column, _ map[string]int, sub *tds.Query) (types.Type, bool) {
		if sub == nil {
			t.Errorf("the hook was given no sub-query")
		}
		calls++
		return types.Type{Kind: types.Decimal, Precision: 9, Scale: 2}, true
	}}
	for i := 0; i < 3; i++ {
		rs, err := ApplyWith(cols, [][]any{{int64(1)}}, q, env)
		if err != nil {
			t.Fatal(err)
		}
		rs.Close()
	}
	if calls != 1 {
		t.Errorf("the type was read %d times, want once", calls)
	}
	sub := q.Select[1].Expr.Left
	if sub.SubType == nil || !sub.SubType.Nullable || sub.SubType.Kind != types.Decimal {
		t.Errorf("the sub-select has type %+v, want a nullable decimal", sub.SubType)
	}
	q = subSelectQuery()
	rs, err := ApplyWith(cols, [][]any{{int64(1)}}, q, &Env{Sub: oneRow})
	if err != nil {
		t.Fatal(err)
	}
	rs.Close()
	if q.Select[1].Expr.Left.SubType != nil {
		t.Errorf("a sub-select got a type with no hook to read it")
	}
}

func oneRow([]any, map[string]int, []catalog.Column, *tds.Query) ([][]any, error) {
	return [][]any{{int64(5)}}, nil
}

func TestASubSelectWithNothingToRunItIsAnErrorAndNotNoRows(t *testing.T) {
	cols := []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int32}}}
	sub := &tds.Query{Table: "t"}
	exists := &tds.Expr{Pred: &tds.Predicate{Op: tds.OpExists, Sub: sub}}
	in := &tds.Expr{Pred: &tds.Predicate{Column: "id", Op: tds.OpIn, Sub: sub}}
	some := &tds.Expr{Pred: &tds.Predicate{Column: "id", Op: tds.OpAny, Sub: sub}}
	for _, q := range []*tds.Query{subSelectQuery(), {Where: exists}, {Where: in}, {Where: some}} {
		for _, e := range []*Env{nil, {}} {
			if rs, err := ApplyWith(cols, [][]any{{int64(1)}}, q, e); !errors.Is(err, errNoSubRunner) {
				if rs != nil {
					rs.Close()
				}
				t.Errorf("%+v with env %v: error %v, want errNoSubRunner", q.Where, e, err)
			}
		}
	}
}
