// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestABareNameFindsItsColumnInAnOuterRow(t *testing.T) {
	cases := []struct {
		idx  map[string]int
		col  string
		want int
		ok   bool
	}{
		{map[string]int{"id": 0, "X": 1}, "x", 1, true},
		{map[string]int{"a.id": 0, "a.x": 1, "b.w": 2}, "w", 2, true},
		{map[string]int{"a.id": 0, "a.X": 1}, "x", 1, true},
		{map[string]int{"a.x": 0, "b.x": 1}, "x", 0, false},
		{map[string]int{"a.x": 0, "x": 0}, "x", 0, true},
		{map[string]int{"a.ax": 0, "b.x": 1}, "x", 1, true},
		{map[string]int{"ax": 0}, "x", 0, false},
		{map[string]int{"a.x": 0}, "y", 0, false},
	}
	for _, c := range cases {
		got, ok := bareIndex(c.idx, c.col)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("%v %q: %d %v, want %d %v", c.idx, c.col, got, ok, c.want, c.ok)
		}
	}
}

func TestABareNameTakesTheTypeOfItsOuterColumn(t *testing.T) {
	cols := []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int32}}, {Name: "X", Type: types.Type{Kind: types.Decimal, Precision: 9, Scale: 2}}}
	flat := rowTyper(cols, map[string]int{"id": 0, "X": 1}, false)
	joined := rowTyper(cols, map[string]int{"a.id": 0, "a.X": 1}, true)
	for name, f := range map[string]func(string) (types.Type, bool){"flat": flat, "joined": joined} {
		if got, ok := f("x"); !ok || got.Kind != types.Decimal || got.Scale != 2 {
			t.Errorf("%s: %+v %v", name, got, ok)
		}
		if _, ok := f("nosuch"); ok {
			t.Errorf("%s: a name no column has was typed", name)
		}
	}
}
