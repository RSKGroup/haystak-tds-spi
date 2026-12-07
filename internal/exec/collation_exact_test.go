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
	const cs = "Latin1_General_CS_AS"
	collated := tds.SelectItem{Expr: &tds.ValueExpr{Kind: tds.ValLit, Lit: "x", Collate: cs}}
	star := tds.SelectItem{Column: "*"}
	cols := func(n int) []catalog.Column { return make([]catalog.Column, n) }
	for _, c := range []struct {
		name string
		sel  []tds.SelectItem
		cols int
		want []string
	}{
		{"between", []tds.SelectItem{star, collated, star}, 5, nil},
		{"before", []tds.SelectItem{collated, star, star}, 5, []string{cs, "", "", "", ""}},
		{"after", []tds.SelectItem{star, star, collated}, 5, []string{"", "", "", "", cs}},
		{"none", []tds.SelectItem{collated, {Column: "g"}}, 2, []string{cs, ""}},
	} {
		got := UnionLabels([][]catalog.Column{cols(c.cols)}, [][]tds.SelectItem{c.sel})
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

// The first collation a column of a set operation is labelled with is the one that stands, and a case-blind label is none.
func TestTheFirstCaseSensitiveLabelOfASetOperationColumnStands(t *testing.T) {
	label := func(name string) []tds.SelectItem {
		return []tds.SelectItem{{Expr: &tds.ValueExpr{Kind: tds.ValLit, Lit: "x", Collate: name}}}
	}
	arms := [][]tds.SelectItem{label("Latin1_General_CI_AS"), label("Latin1_General_BIN"), label("Latin1_General_CS_AS")}
	cols := [][]catalog.Column{make([]catalog.Column, 1), make([]catalog.Column, 1), make([]catalog.Column, 1)}
	if got := UnionLabels(cols, arms); len(got) != 1 || got[0] != "Latin1_General_BIN" {
		t.Errorf("UnionLabels = %v, want the BIN label", got)
	}
	if got := LabelsExact([]string{"", "Latin1_General_BIN"}); len(got) != 2 || got[0] || !got[1] {
		t.Errorf("LabelsExact = %v", got)
	}
	if got := LabelsExact([]string{"", ""}); got != nil {
		t.Errorf("LabelsExact of no label = %v, want nil", got)
	}
}
