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

func TestAPositionIsTheColumnAtThatPlaceOfTheProjection(t *testing.T) {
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
		{Ordinal: 2, Column: "a"},
		{Ordinal: 1, Expr: lit},
		{Column: "a"},
	}
	got, err := resolveOrdinals(order, cols, idx, sel)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"__expr2", "b", "b", "", "a"}
	for i, o := range got {
		if o.Column != want[i] {
			t.Errorf("term %d: column %q, want %q", i, o.Column, want[i])
		}
	}
}

func TestAPositionPastTheProjectionIsMsg108(t *testing.T) {
	cols := []catalog.Column{{Name: "a"}, {Name: "b"}}
	idx := indexCols(cols)
	for _, o := range []tds.OrderItem{{Ordinal: 3}, {Ordinal: 9, Desc: true}, {}} {
		_, err := resolveOrdinals([]tds.OrderItem{o}, cols, idx, nil)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 108 {
			t.Errorf("term %+v: error %v, want Msg 108", o, err)
		}
	}
	_, err := resolveOrdinals([]tds.OrderItem{{Ordinal: 3}}, cols, idx, nil)
	if want := "The ORDER BY position number 3 is out of range of the number of items in the select list."; err == nil || err.Error() != want {
		t.Errorf("message %v, want %q", err, want)
	}
}

func TestAStarsPositionIsTheColumnAtThatPosition(t *testing.T) {
	cols := []catalog.Column{{Name: "a"}, {Name: "b"}}
	got, err := resolveOrdinals([]tds.OrderItem{{Ordinal: 2}, {Ordinal: 1}}, cols, indexCols(cols), nil)
	if err != nil || got[0].Column != "b" || got[1].Column != "a" {
		t.Errorf("columns %q and %q (%v), want b and a", got[0].Column, got[1].Column, err)
	}
}

func TestAPositionOverAColumnNamedTwiceIsTheColumnAtThatPosition(t *testing.T) {
	cols := []catalog.Column{{Name: "a"}, {Name: "a"}}
	idx := indexCols(cols)
	got, err := resolveOrdinals([]tds.OrderItem{{Ordinal: 1}, {Ordinal: 2}}, cols, idx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, o := range got {
		if at, ok := resolveCol(idx, o.Column); !ok || at != i {
			t.Errorf("position %d: column %q is %d (%v), want %d", i+1, o.Column, at, ok, i)
		}
	}
}

func TestAPositionOverASelectListThatDoesNotResolveIsLeftToStop(t *testing.T) {
	cols := []catalog.Column{{Name: "a"}}
	got, err := resolveOrdinals([]tds.OrderItem{{Ordinal: 1}}, cols, indexCols(cols), []tds.SelectItem{{Column: "nope"}})
	if err != nil || got[0].Column != "" {
		t.Errorf("column %q (%v), want none", got[0].Column, err)
	}
}
