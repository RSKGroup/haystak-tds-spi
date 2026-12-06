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

// The rows a statement sends before the row that fails come in the order of the collation its ORDER BY names.
func TestRowsStreamedBeforeAnErrorAreOrderedByTheCollation(t *testing.T) {
	cols := []catalog.Column{{Name: "name", Type: types.Type{Kind: types.String, Name: "varchar"}}, {Name: "id", Type: types.Type{Kind: types.Int32}}}
	data := [][]any{{"Smith", int64(1)}, {"smith", int64(2)}, {"Jones", int64(3)}, {"jones", int64(4)}}
	boom := errors.New("a sub-select failed")
	env := &Env{Stream: true, Sub: func(row []any, _ map[string]int, _ []catalog.Column, _ *tds.Query) ([][]any, error) {
		if row[1] == int64(1) {
			return nil, boom
		}
		return [][]any{{int64(7)}}, nil
	}}
	q := &tds.Query{
		Select:   []tds.SelectItem{{Column: "name"}, {Expr: &tds.ValueExpr{Kind: tds.ValSubquery, Sub: &tds.Query{Table: "x"}}}},
		OrderBy:  []tds.OrderItem{{Column: "name", CaseSensitive: true}},
		Collated: []*tds.ValueExpr{{Kind: tds.ValCol, Col: "name", Collate: "Latin1_General_CS_AS"}},
	}
	rs, err := ApplyWith(cols, data, q, env)
	if err != nil {
		t.Fatalf("the rows before the failing row are the answer, got error %v", err)
	}
	var got []string
	for rs.Next() {
		v, _ := rs.Values()
		got = append(got, v[0].(string))
	}
	if want := []string{"jones", "Jones", "smith"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("rows before the error %v, want %v", got, want)
	}
	if !errors.Is(Pending(rs), boom) {
		t.Errorf("the error that follows the rows is %v, want the one that was raised", Pending(rs))
	}
}
