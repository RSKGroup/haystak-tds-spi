// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// An Env that is nil, or has noted no column, answers that no COLLATE orders a column, and a note on it is no error.
func TestAnEnvThatNotedNoColumnAnswersThatNoCollateOrdersOne(t *testing.T) {
	var none *Env
	none.markKind("__expr1", collDict)
	if none.kindOfCol("__expr1") != collNone {
		t.Errorf("a nil Env answers a collation")
	}
	bare := &Env{}
	bare.markKind("__expr1", collDict)
	if bare.kindOfCol("__expr1") != collNone {
		t.Errorf("an Env with no map answers a collation")
	}
	noted := &Env{kinds: map[string]collKind{}}
	noted.markKind("a", collCode)
	noted.markKind("b", collNone)
	if noted.kindOfCol("a") != collCode || noted.kindOfCol("b") != collNone || noted.kindOfCol("c") != collNone {
		t.Errorf("an Env answers what it noted: a %v, b %v, c %v", noted.kindOfCol("a"), noted.kindOfCol("b"), noted.kindOfCol("c"))
	}
}

// Where a SELECT of a set operation holds two *, an item between them stands where the SELECT does not tell, so no column is taken for the one a COLLATE orders; before the first and after the last it is told.
func TestACollateBetweenTwoStarsOfASetOperationIsNotPlaced(t *testing.T) {
	collated := tds.SelectItem{Expr: &tds.ValueExpr{Kind: tds.ValLit, Lit: "x", Collate: "Latin1_General_CS_AS"}}
	star := tds.SelectItem{Column: "*"}
	cols := func(n int) []catalog.Column { return make([]catalog.Column, n) }
	for _, c := range []struct {
		name string
		sel  []tds.SelectItem
		cols int
		want []bool
	}{
		{"between", []tds.SelectItem{star, collated, star}, 5, nil},
		{"before", []tds.SelectItem{collated, star, star}, 5, []bool{true, false, false, false, false}},
		{"after", []tds.SelectItem{star, star, collated}, 5, []bool{false, false, false, false, true}},
		{"none", []tds.SelectItem{collated, {Column: "g"}}, 2, []bool{true, false}},
	} {
		got := UnionExact([][]catalog.Column{cols(c.cols)}, [][]tds.SelectItem{c.sel})
		if len(got) != len(c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: %v, want %v", c.name, got, c.want)
				break
			}
		}
	}
}
