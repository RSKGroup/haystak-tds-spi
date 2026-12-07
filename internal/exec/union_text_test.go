// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// The text columns of a set operation are as wide as the widest arm: a text literal counts by its own length only where the select items and the columns of its arm are one to one, a bound or typed literal and any other expression by the type of the column, a bare NULL by nothing, and a width that is not bounded stays so.
func TestUnionDecimalsTypesTextsByTheirWidestArm(t *testing.T) {
	text := func(n int) []catalog.Column {
		return []catalog.Column{{Name: "x", Type: types.Type{Kind: types.String, MaxLen: n, Name: "varchar", Nullable: true}}}
	}
	null := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.Unknown, Nullable: true}}}
	litItem := func(s string) []tds.SelectItem {
		return []tds.SelectItem{{Expr: &tds.ValueExpr{Kind: tds.ValLit, Lit: s}}}
	}
	typed := types.Type{Kind: types.String, MaxLen: 9}
	for _, c := range []struct {
		name string
		cols [][]catalog.Column
		sel  [][]tds.SelectItem
		want int
	}{
		{"the first arm is the wider", [][]catalog.Column{text(9), text(3)}, [][]tds.SelectItem{nil, nil}, 9},
		{"the second arm is the wider", [][]catalog.Column{text(3), text(9)}, [][]tds.SelectItem{nil, nil}, 9},
		{"three arms, the widest in the middle", [][]catalog.Column{text(3), text(9), text(5)}, [][]tds.SelectItem{nil, nil, nil}, 9},
		{"a literal wider than the column of the other arm", [][]catalog.Column{text(3), text(255)}, [][]tds.SelectItem{nil, litItem("abcdefg")}, 7},
		{"a literal narrower than the column of the other arm", [][]catalog.Column{text(9), text(255)}, [][]tds.SelectItem{nil, litItem("ab")}, 9},
		{"a literal in the first arm", [][]catalog.Column{text(255), text(3)}, [][]tds.SelectItem{litItem("abcdefg"), nil}, 7},
		{"an empty literal is one wide", [][]catalog.Column{text(255), text(255)}, [][]tds.SelectItem{litItem(""), litItem("")}, 1},
		{"a literal is counted in characters", [][]catalog.Column{text(255), text(255)}, [][]tds.SelectItem{litItem("héllo"), litItem("a")}, 5},
		{"a NULL arm counts for nothing", [][]catalog.Column{text(3), null}, [][]tds.SelectItem{nil, nil}, 3},
		{"a NULL arm first", [][]catalog.Column{null, text(5)}, [][]tds.SelectItem{nil, nil}, 5},
		{"a width that is not bounded stays so", [][]catalog.Column{text(0), text(5)}, [][]tds.SelectItem{nil, nil}, 0},
		{"a width that is not bounded, second", [][]catalog.Column{text(5), text(-1)}, [][]tds.SelectItem{nil, nil}, -1},
		{"a literal beside a width that is not bounded", [][]catalog.Column{text(0), text(255)}, [][]tds.SelectItem{nil, litItem("ab")}, 0},
		{"a literal of a star arm is not read", [][]catalog.Column{text(3), text(255)}, [][]tds.SelectItem{nil, {{Column: "*"}, {Expr: &tds.ValueExpr{Kind: tds.ValLit, Lit: "ab"}}}}, 255},
		{"a literal with a type is the type", [][]catalog.Column{text(3), {{Name: "x", Type: typed}}}, [][]tds.SelectItem{nil, {{Expr: &tds.ValueExpr{Kind: tds.ValLit, Lit: "ab", LitType: &typed}}}}, 9},
		{"another expression is the type of its column", [][]catalog.Column{text(3), text(4)}, [][]tds.SelectItem{nil, {{Expr: &tds.ValueExpr{Kind: tds.ValCast, Cast: "VARCHAR", CastLen: 4, Left: &tds.ValueExpr{Kind: tds.ValLit, Lit: "abcdefghij"}}}}}, 4},
		{"an arm with fewer columns is left to the caller", [][]catalog.Column{text(3), {}}, [][]tds.SelectItem{nil, nil}, 3},
		{"no select items are read", [][]catalog.Column{text(3), text(255)}, nil, 255},
		{"a width that is not bounded, first of two", [][]catalog.Column{text(5), text(0)}, [][]tds.SelectItem{nil, nil}, 0},
		{"a literal beside the items of a star", [][]catalog.Column{text(3), text(255)}, [][]tds.SelectItem{nil, {{Expr: &tds.ValueExpr{Kind: tds.ValLit, Lit: "ab"}}, {Column: "*"}}}, 255},
		{"an expression that is not a literal is not read", [][]catalog.Column{text(3), text(255)}, [][]tds.SelectItem{nil, {{Expr: &tds.ValueExpr{Kind: tds.ValCast, Lit: "ab"}}}}, 255},
		{"a number literal is not a text", [][]catalog.Column{text(3), text(255)}, [][]tds.SelectItem{nil, {{Expr: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(12345)}}}}, 255},
	} {
		rows := make([][][]any, len(c.cols))
		for i := range rows {
			rows[i] = [][]any{{"v"}}
		}
		got, err := UnionDecimals(c.cols, c.sel, rows)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got[0].Type.Kind != types.String || got[0].Type.MaxLen != c.want {
			t.Errorf("%s: type %v of width %d, want a text of width %d", c.name, got[0].Type.Kind, got[0].Type.MaxLen, c.want)
		}
	}
}

func TestUnionDecimalsTakesNvarcharFromAnyTextArmAndTheNullabilityOfTheFirstAndLeavesTheRows(t *testing.T) {
	first := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.String, MaxLen: 3, Name: "varchar", Nullable: true}}}
	second := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.String, MaxLen: 9, Name: "nvarchar"}}}
	rows := [][][]any{{{"a"}}, {{"abcdefghi"}}}
	got, err := UnionDecimals([][]catalog.Column{first, second}, [][]tds.SelectItem{nil, nil}, rows)
	if err != nil {
		t.Fatal(err)
	}
	if ty := got[0].Type; ty.Name != "nvarchar" || !ty.Nullable || ty.MaxLen != 9 || got[0].Name != "x" {
		t.Errorf("column %+v, want an nvarchar (SQL Server: nvarchar(9)) with the first arm's nullability", got[0])
	}
	if rows[0][0][0] != "a" || rows[1][0][0] != "abcdefghi" {
		t.Errorf("rows changed: %v", rows)
	}
	plain := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.String, MaxLen: 3, Name: "varchar"}}}
	if got, _ = UnionDecimals([][]catalog.Column{plain, second}, [][]tds.SelectItem{nil, nil}, rows); got[0].Type.Nullable || got[0].Type.MaxLen != 9 {
		t.Errorf("column %+v, want the first arm's nullability (none) at width 9", got[0])
	}
	third := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.Unknown}}}
	if got, _ = UnionDecimals([][]catalog.Column{third, third}, [][]tds.SelectItem{nil, nil}, [][][]any{{{nil}}, {{nil}}}); got[0].Type.Kind != types.Unknown {
		t.Errorf("NULLs beside NULLs are typed %v", got[0].Type.Kind)
	}
}
