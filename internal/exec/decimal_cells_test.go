// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestDecimalCellsHoldsAFloatAWholeNumberAndATextAtTheColumnsScale(t *testing.T) {
	cols := []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int64}}, {Name: "p", Type: types.Type{Kind: types.Decimal, Precision: 10, Scale: 2}}, {Name: "q", Type: types.Type{Kind: types.Decimal}}}
	data := [][]any{{int64(1), 19.99, 2.5}, {int64(2), int64(3), "4.5"}, {int64(3), "1.005", nil}, {int64(4), nil, 1.0}, {int64(5), 12345678901.5, 0.1}}
	orig := make([][]any, len(data))
	for i, r := range data {
		orig[i] = append([]any(nil), r...)
	}
	DecimalCells(cols, data)
	want := []any{"19.99", "3.00", "1.01", nil, 12345678901.5}
	for i, w := range want {
		switch got := data[i][1].(type) {
		case sqlvalue.Decimal:
			if w == nil || got.String() != w {
				t.Errorf("row %d price is %s, want %v", i, got, w)
			}
		default:
			if got != w {
				t.Errorf("row %d price is %#v, want %#v", i, got, w)
			}
		}
	}
	for i := range data {
		if data[i][2] != orig[i][2] {
			t.Errorf("row %d: the cell of a decimal column that declares no digits changed to %#v", i, data[i][2])
		}
	}
	if &data[0][0] == &orig[0][0] || orig[0][1] != 19.99 {
		t.Errorf("the row that was converted must be a copy: the original holds %#v", orig[0][1])
	}
}

func TestUnionDecimalsGivesTheArmsOneTypeAndCopiesNothingElse(t *testing.T) {
	dec := func(p, s int) []catalog.Column {
		return []catalog.Column{{Name: "x", Type: types.Type{Kind: types.Decimal, Precision: p, Scale: s}}}
	}
	whole := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.Int32}}}
	one := func(s string) any { d, _ := sqlvalue.DecimalOf(s, 4, 2); return d }
	lit := func(n int64) []tds.SelectItem {
		return []tds.SelectItem{{Expr: &tds.ValueExpr{Kind: tds.ValLit, Lit: n}}}
	}
	rows := [][][]any{{{one("2.50")}}, {{int64(1)}}, {{nil}}}
	cols := UnionDecimals([][]catalog.Column{dec(4, 2), whole, dec(3, 1)}, [][]tds.SelectItem{nil, lit(1), nil}, rows)
	if got := cols[0].Type; got.Kind != types.Decimal || got.Precision != 4 || got.Scale != 2 {
		t.Errorf("the type is %v(%d,%d), want decimal(4,2)", got.Kind, got.Precision, got.Scale)
	}
	sharedRow := []any{int64(2)}
	UnionDecimals([][]catalog.Column{dec(4, 2), whole}, [][]tds.SelectItem{nil, lit(2)}, [][][]any{{{one("2.50")}}, {sharedRow}})
	if sharedRow[0] != int64(2) {
		t.Errorf("a row of an arm was written: it holds %#v, want the whole number it had", sharedRow[0])
	}
	if d, ok := rows[1][0][0].(sqlvalue.Decimal); !ok || d.String() != "1.00" {
		t.Errorf("the whole number is %#v, want 1.00", rows[1][0][0])
	}
	if rows[2][0][0] != nil {
		t.Errorf("a NULL became %#v", rows[2][0][0])
	}
	for kind, want := range map[types.Kind]int{types.Int8: 5, types.Int16: 7, types.Int32: 12, types.Int64: 21} {
		arm := []catalog.Column{{Name: "x", Type: types.Type{Kind: kind}}}
		got := UnionDecimals([][]catalog.Column{dec(4, 2), arm}, [][]tds.SelectItem{nil, nil}, [][][]any{{{one("2.50")}}, {{int64(7)}}})
		if got[0].Type.Precision != want || got[0].Type.Scale != 2 {
			t.Errorf("a decimal(4,2) and a whole number of kind %v give decimal(%d,%d), want decimal(%d,2)", kind, got[0].Type.Precision, got[0].Type.Scale, want)
		}
	}
	text := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.String}}}
	cols = UnionDecimals([][]catalog.Column{dec(4, 2), text}, [][]tds.SelectItem{nil, nil}, [][][]any{{{one("2.50")}}, {{"a"}}})
	if cols[0].Type.Kind != types.Decimal || cols[0].Type.Precision != 4 {
		t.Errorf("a column with a text arm changed its type to %v", cols[0].Type)
	}
}

func TestSumDecimalsRunsConcurrently(t *testing.T) {
	d := func(s string) any { v, _ := sqlvalue.DecimalOf(s, 10, 2); return v }
	rows := [][]any{{d("19.99")}, {d("5.01")}, {nil}, {d("0.50")}}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				out, ok, err := sumDecimals(tds.AggSum, rows, 0)
				if x, isDec := out.(sqlvalue.Decimal); !ok || err != nil || !isDec || x.String() != "25.50" {
					t.Errorf("sumDecimals under concurrent calls = %v, %v, %v", out, ok, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestTimeScaleOfEachTimeType(t *testing.T) {
	for _, c := range []struct {
		typ  types.Type
		want int
	}{
		{types.Type{Kind: types.Time, Name: "datetime"}, 3},
		{types.Type{Kind: types.Time, Name: "date", Scale: 5}, 0},
		{types.Type{Kind: types.Time, Name: "smalldatetime", Scale: 5}, 0},
		{types.Type{Kind: types.Time, Name: "time", Scale: 2}, 2},
		{types.Type{Kind: types.Time, Name: "datetime2", Scale: 0}, 0},
		{types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 5}, 5},
		{types.Type{Kind: types.Time, Scale: 4}, 4},
		{types.Type{Kind: types.Time}, 7},
	} {
		if got := timeScale(c.typ); got != c.want {
			t.Errorf("timeScale(%+v) = %d, want %d", c.typ, got, c.want)
		}
	}
}
