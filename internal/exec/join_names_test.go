// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestTheOnOfAJoinIsBoundBeforeTheRestOfTheStatement(t *testing.T) {
	cols := []catalog.Column{
		{Name: "a.id", Type: types.Type{Kind: types.Int32}},
		{Name: "b.id", Type: types.Type{Kind: types.Int32}},
	}
	col := func(n string) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValCol, Col: n} }
	q := &tds.Query{
		Table: "T", FromAlias: "a",
		Joins:  []tds.Join{{Table: "T", Alias: "b", On: &tds.Expr{Pred: &tds.Predicate{Column: "a.nosuch2", Op: tds.OpEq, Value: col("b.id")}}}},
		Select: []tds.SelectItem{{Column: "nosuch1"}},
	}
	_, err := ApplyWith(cols, nil, q, nil)
	if err == nil {
		t.Fatal("no error for the unknown names")
	}
	var got []string
	for _, e := range SplitErrors(err) {
		got = append(got, e.Error())
	}
	want := "Invalid column name 'nosuch2'.|Invalid column name 'nosuch1'."
	if strings.Join(got, "|") != want {
		t.Errorf("errors = %q, want %q", strings.Join(got, "|"), want)
	}
}
