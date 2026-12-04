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
	cols, _ := UnionDecimals([][]catalog.Column{dec(4, 2), whole, dec(3, 1)}, [][]tds.SelectItem{nil, lit(1), nil}, rows)
	if got := cols[0].Type; got.Kind != types.Decimal || got.Precision != 4 || got.Scale != 2 {
		t.Errorf("the type is %v(%d,%d), want decimal(4,2)", got.Kind, got.Precision, got.Scale)
	}
	sharedRow := []any{int64(2)}
	_, _ = UnionDecimals([][]catalog.Column{dec(4, 2), whole}, [][]tds.SelectItem{nil, lit(2)}, [][][]any{{{one("2.50")}}, {sharedRow}})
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
		got, _ := UnionDecimals([][]catalog.Column{dec(4, 2), arm}, [][]tds.SelectItem{nil, nil}, [][][]any{{{one("2.50")}}, {{int64(7)}}})
		if got[0].Type.Precision != want || got[0].Type.Scale != 2 {
			t.Errorf("a decimal(4,2) and a whole number of kind %v give decimal(%d,%d), want decimal(%d,2)", kind, got[0].Type.Precision, got[0].Type.Scale, want)
		}
	}
	text := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.String}}}
	if _, err := UnionDecimals([][]catalog.Column{dec(4, 2), text}, [][]tds.SelectItem{nil, nil}, [][][]any{{{one("2.50")}}, {{"a"}}}); sqlNumber(err) != 8114 {
		t.Errorf("a text that is no number beside a decimal: %v, want error 8114", err)
	}
	textRows := [][][]any{{{one("2.50")}}, {{"3.5"}}}
	cols, err := UnionDecimals([][]catalog.Column{dec(4, 2), text}, [][]tds.SelectItem{nil, nil}, textRows)
	if d, ok := textRows[1][0][0].(sqlvalue.Decimal); err != nil || !ok || d.String() != "3.50" || cols[0].Type.Kind != types.Decimal || cols[0].Type.Precision != 4 {
		t.Errorf("a text that is a number beside a decimal: %#v %v %v, want 3.50 as decimal(4,2)", textRows[1][0][0], cols[0].Type, err)
	}
	onlyText := [][][]any{{{"a"}}, {{"b"}}}
	if cols, err = UnionDecimals([][]catalog.Column{text, text}, [][]tds.SelectItem{nil, nil}, onlyText); err != nil || cols[0].Type.Kind != types.String || onlyText[1][0][0] != "b" {
		t.Errorf("texts beside texts changed: %v %v %v", cols[0].Type, onlyText, err)
	}
}

func TestUnionDecimalsTypesTheArmsByPrecedence(t *testing.T) {
	col := func(k types.Kind, p, s int) []catalog.Column {
		return []catalog.Column{{Name: "x", Type: types.Type{Kind: k, Precision: p, Scale: s}}}
	}
	d := func(s string, p, sc int) any { v, _ := sqlvalue.DecimalOf(s, p, sc); return v }
	cases := []struct {
		name  string
		arms  [][]catalog.Column
		rows  [][][]any
		kind  types.Kind
		p, s  int
		cells []any
	}{
		{"past 38 digits the scale gives way", [][]catalog.Column{col(types.Decimal, 38, 10), col(types.Decimal, 38, 2)}, [][][]any{{{d("1.5", 38, 10)}}, {{d("2.25", 38, 2)}}}, types.Decimal, 38, 2, []any{"1.50", "2.25"}},
		{"30,20 beside 30,2", [][]catalog.Column{col(types.Decimal, 30, 20), col(types.Decimal, 30, 2)}, [][][]any{{{d("1", 30, 20)}}, {{d("2", 30, 2)}}}, types.Decimal, 38, 10, []any{"1.0000000000", "2.0000000000"}},
		{"38,4 beside 38,0", [][]catalog.Column{col(types.Decimal, 38, 4), col(types.Decimal, 38, 0)}, [][][]any{{{d("1", 38, 4)}}, {{d("2", 38, 0)}}}, types.Decimal, 38, 0, []any{"1", "2"}},
		{"a float beside a decimal", [][]catalog.Column{col(types.Decimal, 10, 2), col(types.Float64, 0, 0)}, [][][]any{{{d("1", 10, 2)}}, {{1.5}}}, types.Float64, 0, 0, []any{1.0, 1.5}},
		{"a decimal beside a float", [][]catalog.Column{col(types.Float64, 0, 0), col(types.Decimal, 10, 2)}, [][][]any{{{1.5}}, {{d("1", 10, 2)}}}, types.Float64, 0, 0, []any{1.5, 1.0}},
		{"an int beside a float", [][]catalog.Column{col(types.Int32, 0, 0), col(types.Float64, 0, 0)}, [][][]any{{{int64(1)}}, {{2.5}}}, types.Float64, 0, 0, []any{1.0, 2.5}},
		{"an int beside a bigint", [][]catalog.Column{col(types.Int32, 0, 0), col(types.Int64, 0, 0)}, [][][]any{{{int64(1)}}, {{int64(5000000000)}}}, types.Int64, 0, 0, []any{int64(1), int64(5000000000)}},
		{"a bit beside an int", [][]catalog.Column{col(types.Int32, 0, 0), col(types.Bool, 0, 0)}, [][][]any{{{int64(7)}}, {{true}}}, types.Int32, 0, 0, []any{int64(7), int64(1)}},
		{"a bit beside a decimal", [][]catalog.Column{col(types.Bool, 0, 0), col(types.Decimal, 5, 2)}, [][][]any{{{true}}, {{d("2.5", 5, 2)}}}, types.Decimal, 5, 2, []any{"1.00", "2.50"}},
		{"a bit beside a bit", [][]catalog.Column{col(types.Bool, 0, 0), col(types.Bool, 0, 0)}, [][][]any{{{true}}, {{false}}}, types.Bool, 0, 0, []any{true, false}},
		{"a text beside an int", [][]catalog.Column{col(types.String, 0, 0), col(types.Int32, 0, 0)}, [][][]any{{{"5"}}, {{int64(7)}}}, types.Int32, 0, 0, []any{int64(5), int64(7)}},
		{"a text beside a float", [][]catalog.Column{col(types.Float64, 0, 0), col(types.String, 0, 0)}, [][][]any{{{1.5}}, {{"2.5"}}}, types.Float64, 0, 0, []any{1.5, 2.5}},
		{"a text after an int", [][]catalog.Column{col(types.Int32, 0, 0), col(types.String, 0, 0)}, [][][]any{{{int64(1)}}, {{"7"}}}, types.Int32, 0, 0, []any{int64(1), int64(7)}},
		{"a text beside a bigint", [][]catalog.Column{col(types.String, 0, 0), col(types.Int64, 0, 0)}, [][][]any{{{"99999999999"}}, {{int64(1)}}}, types.Int64, 0, 0, []any{int64(99999999999), int64(1)}},
	}
	for _, c := range cases {
		cols, err := UnionDecimals(c.arms, make([][]tds.SelectItem, len(c.arms)), c.rows)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		got := cols[0].Type
		if got.Kind != c.kind || (c.kind == types.Decimal && (got.Precision != c.p || got.Scale != c.s)) {
			t.Errorf("%s: typed %v(%d,%d), want %v(%d,%d)", c.name, got.Kind, got.Precision, got.Scale, c.kind, c.p, c.s)
		}
		var cells []any
		for _, arm := range c.rows {
			cells = append(cells, arm[0][0])
		}
		for i, w := range c.cells {
			if dec, isDec := cells[i].(sqlvalue.Decimal); isDec {
				if dec.String() != w {
					t.Errorf("%s: cell %d is %s, want %v", c.name, i, dec, w)
				}
			} else if cells[i] != w {
				t.Errorf("%s: cell %d is %#v, want %#v", c.name, i, cells[i], w)
			}
		}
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
				out, ok, err := sumDecimals(tds.AggSum, rows, 0, "")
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

func TestUnionDecimalsNamesTheTextOfTheErrorItRaises(t *testing.T) {
	text := func(name string) []catalog.Column {
		return []catalog.Column{{Name: "x", Type: types.Type{Kind: types.String, Name: name}}}
	}
	whole := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.Int32}}}
	for name, want := range map[string]string{
		"":         "Conversion failed when converting the varchar value 'a' to data type int.",
		"nvarchar": "Conversion failed when converting the nvarchar value 'a' to data type int.",
	} {
		_, err := UnionDecimals([][]catalog.Column{text(name), whole}, [][]tds.SelectItem{nil, nil}, [][][]any{{{"a"}}, {{int64(1)}}})
		if sqlNumber(err) != 245 || err.Error() != want {
			t.Errorf("a %q text beside an int: %v, want Msg 245 %s", name, err, want)
		}
	}
}
