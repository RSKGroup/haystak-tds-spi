// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"reflect"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// A window whose PARTITION BY names columns only partitions the same rows whether PartitionExprs is nil, empty or holds a nil for each column.
func TestAWindowPartitionedByColumnsIsTheSameWhateverEmptyPartitionExprsHolds(t *testing.T) {
	idx := map[string]int{"g": 0, "x": 1}
	rows := [][]any{{"a", int64(1)}, {"b", int64(2)}, {"a", int64(3)}, {nil, int64(4)}, {"B", int64(5)}, {nil, int64(6)}}
	spec := func(exprs []*tds.ValueExpr) *tds.WindowSpec {
		return &tds.WindowSpec{Func: "ROW_NUMBER", PartitionBy: []string{"g"}, PartitionExprs: exprs, OrderBy: []tds.OrderItem{{Column: "x", Desc: true}}}
	}
	want, err := computeWindow(spec(nil), idx, rows, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, []any{int64(2), int64(2), int64(1), int64(2), int64(1), int64(1)}) {
		t.Fatalf("the columns alone gave %v", want)
	}
	for _, exprs := range [][]*tds.ValueExpr{{}, {nil}} {
		got, err := computeWindow(spec(exprs), idx, rows, nil)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("PartitionExprs %v gave %v, %v; want %v", exprs, got, err, want)
		}
	}
}

// A PARTITION BY term that has an expression is read by that expression, never by the name held beside it, and a column term of the same list still is.
func TestAWindowPartitionedByAnExpressionIsReadByTheExpression(t *testing.T) {
	idx := map[string]int{"g": 0, "x": 1}
	rows := [][]any{{"a", int64(1)}, {"a", int64(2)}, {"a", int64(3)}, {"b", int64(4)}, {"b", int64(6)}, {nil, int64(5)}}
	odd := &tds.ValueExpr{Kind: tds.ValBinary, Op: "%", Left: &tds.ValueExpr{Kind: tds.ValCol, Col: "x"}, Right: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(2)}}
	w := &tds.WindowSpec{Func: "ROW_NUMBER", OrderBy: []tds.OrderItem{{Column: "x"}}, PartitionBy: []string{"g", "\x00partition1"}, PartitionExprs: []*tds.ValueExpr{nil, odd}}
	got, err := computeWindow(w, idx, rows, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []any{int64(1), int64(1), int64(2), int64(1), int64(2), int64(1)}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	w.PartitionExprs = nil
	if _, err := computeWindow(w, idx, rows, nil); err == nil {
		t.Errorf("a name no column has was read as a column")
	}
}
