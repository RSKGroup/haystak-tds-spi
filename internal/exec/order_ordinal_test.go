// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestOnlyAPositionTheParserCouldNotNameIsReadFromTheProjection(t *testing.T) {
	cols := []catalog.Column{
		{Name: "a", Type: types.Type{Kind: types.Int32}},
		{Name: "b", Type: types.Type{Kind: types.Int32}},
		{Name: "__expr2", Type: types.Type{Kind: types.Int32}},
	}
	idx := indexCols(cols)
	sel := []tds.SelectItem{{Column: "__expr2"}, {Column: "b"}}
	lit := &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(1)}
	order := []tds.OrderItem{
		{Ordinal: 1},
		{Ordinal: 2},
		{Ordinal: 3},
		{Ordinal: 0},
		{Ordinal: 2, Column: "a"},
		{Ordinal: 1, Expr: lit},
	}
	got := resolveOrdinals(order, cols, idx, sel)
	want := []string{"__expr2", "b", "", "", "a", ""}
	for i, o := range got {
		if o.Column != want[i] {
			t.Errorf("term %d: column %q, want %q", i, o.Column, want[i])
		}
	}
}

func TestAStarsPositionIsTheColumnAtThatPosition(t *testing.T) {
	cols := []catalog.Column{{Name: "a"}, {Name: "b"}}
	got := resolveOrdinals([]tds.OrderItem{{Ordinal: 2}, {Ordinal: 1}}, cols, indexCols(cols), nil)
	if got[0].Column != "b" || got[1].Column != "a" {
		t.Errorf("columns %q and %q, want b and a", got[0].Column, got[1].Column)
	}
}

func TestAPositionOverAColumnNamedTwiceIsLeftToStop(t *testing.T) {
	cols := []catalog.Column{{Name: "a"}, {Name: "a"}}
	got := resolveOrdinals([]tds.OrderItem{{Ordinal: 1}, {Ordinal: 2}}, cols, indexCols(cols), nil)
	if got[0].Column != "" || got[1].Column != "a" {
		t.Errorf("columns %q and %q, want none and a: the name reads the last of the two", got[0].Column, got[1].Column)
	}
}

func TestAPositionOverASelectListThatDoesNotResolveIsLeftToStop(t *testing.T) {
	cols := []catalog.Column{{Name: "a"}}
	got := resolveOrdinals([]tds.OrderItem{{Ordinal: 1}}, cols, indexCols(cols), []tds.SelectItem{{Column: "nope"}})
	if got[0].Column != "" {
		t.Errorf("column %q, want none", got[0].Column)
	}
}
