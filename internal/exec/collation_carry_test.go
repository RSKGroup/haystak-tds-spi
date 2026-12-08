// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func carriedRows(t *testing.T, cols []catalog.Column, labels []string, q *tds.Query) (string, error) {
	t.Helper()
	data := [][]any{{int64(1), "b"}, {int64(2), "A"}, {int64(3), "a"}, {int64(4), "B"}}
	if cols[0].Name == "v" {
		for i, r := range data {
			data[i] = []any{r[1], r[0]}
		}
	}
	rs, err := ApplyWith(cols, data, q, &Env{SrcLabels: labels})
	if err != nil {
		return "", err
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		v, err := rs.Values()
		if err != nil {
			t.Fatal(err)
		}
		cells := make([]string, len(v))
		for i, c := range v {
			cells[i] = fmt.Sprint(c)
		}
		out = append(out, strings.Join(cells, "|"))
	}
	return strings.Join(out, " "), rs.Err()
}

// A column of the rows a statement reads that carries a COLLATE is ordered, grouped, made distinct and compared by it wherever the statement reads the column, by any name it may be read as, and the labels may stop short of the last columns (1559).
func TestAColumnOfTheSourceCarriesItsCollate(t *testing.T) {
	text := types.Type{Kind: types.String, Name: "varchar", MaxLen: 10}
	idv := []catalog.Column{{Name: "Id", Type: types.Type{Kind: types.Int64}}, {Name: "v", Type: text}}
	vid := []catalog.Column{idv[1], idv[0]}
	byV := []tds.OrderItem{{Column: "v"}, {Column: "Id"}}
	sel := []tds.SelectItem{{Column: "Id"}}
	eq := func(v any) *tds.Expr { return &tds.Expr{Pred: &tds.Predicate{Column: "v", Op: tds.OpEq, Value: v}} }
	count := []tds.SelectItem{{Column: "v"}, {Agg: tds.AggCount, Arg: "*"}}
	for _, c := range []struct {
		name   string
		cols   []catalog.Column
		labels []string
		q      *tds.Query
		want   string
	}{
		{"order, none", idv, nil, &tds.Query{Select: sel, OrderBy: byV}, "2 3 1 4"},
		{"order, BIN", idv, []string{"", labBIN}, &tds.Query{Select: sel, OrderBy: byV}, "2 4 3 1"},
		{"order, CS", idv, []string{"", labCS}, &tds.Query{Select: sel, OrderBy: byV}, "3 2 1 4"},
		{"order, CI", idv, []string{"", labCI}, &tds.Query{Select: sel, OrderBy: byV}, "2 3 1 4"},
		{"order, labels stop short", vid, []string{labBIN}, &tds.Query{Select: sel, OrderBy: byV}, "2 4 3 1"},
		{"order, qualified", idv, []string{"", labBIN}, &tds.Query{Select: sel, FromAlias: "t", OrderBy: []tds.OrderItem{{Column: "t.v"}, {Column: "Id"}}}, "2 4 3 1"},
		{"order, descending", idv, []string{"", labBIN}, &tds.Query{Select: sel, OrderBy: []tds.OrderItem{{Column: "v", Desc: true}, {Column: "Id"}}}, "1 3 4 2"},
		{"order, written label wins", idv, []string{"", labBIN}, &tds.Query{Select: sel, OrderBy: []tds.OrderItem{{Column: "v", Collate: labCS}, {Column: "Id"}}}, "3 2 1 4"},
		{"order, an expression", idv, []string{"", labBIN}, &tds.Query{Select: sel, OrderBy: []tds.OrderItem{{Expr: &tds.ValueExpr{Kind: tds.ValFunc, Func: "LEFT", Args: []*tds.ValueExpr{colOf("v"), wholeLit(1)}}}, {Column: "Id"}}}, "2 4 3 1"},
		{"where, none", idv, nil, &tds.Query{Select: sel, Where: eq("a")}, "2 3"},
		{"where, CS", idv, []string{"", labCS}, &tds.Query{Select: sel, Where: eq("a")}, "3"},
		{"where, CI", idv, []string{"", labCI}, &tds.Query{Select: sel, Where: eq("a")}, "2 3"},
		{"where, the column on the right", idv, []string{"", labCS}, &tds.Query{Select: sel, Where: &tds.Expr{Pred: &tds.Predicate{Column: "Id", LeftExpr: wholeLit(3), Op: tds.OpEq, Value: tds.ColRef{Name: "Id"}}}}, "3"},
		{"where, a column of the source on the right", idv, []string{"", labCS}, &tds.Query{Select: sel, Where: &tds.Expr{Pred: &tds.Predicate{LeftExpr: &tds.ValueExpr{Kind: tds.ValLit, Lit: "a"}, Op: tds.OpEq, Value: tds.ColRef{Name: "v"}}}}, "3"},
		{"where, negated and combined", idv, []string{"", labCS}, &tds.Query{Select: sel, Where: &tds.Expr{Or: []*tds.Expr{{Not: eq("a")}, eq("A")}}}, "1 2 4"},
		{"where, in a CASE", idv, []string{"", labCS}, &tds.Query{Select: sel, Where: &tds.Expr{Pred: &tds.Predicate{LeftExpr: &tds.ValueExpr{Kind: tds.ValCase, Whens: []tds.CaseWhen{{Cond: eq("a"), Result: wholeLit(1)}}, Else: wholeLit(0)}, Op: tds.OpEq, Value: int64(1)}}}, "3"},
		{"group, none", idv, nil, &tds.Query{Select: count, GroupBy: []string{"v"}, OrderBy: []tds.OrderItem{{Column: "v"}}}, "A|2 b|2"},
		{"group, BIN", idv, []string{"", labBIN}, &tds.Query{Select: count, GroupBy: []string{"v"}, OrderBy: []tds.OrderItem{{Column: "v"}}}, "A|1 B|1 a|1 b|1"},
		{"group, CI", idv, []string{"", labCI}, &tds.Query{Select: count, GroupBy: []string{"v"}, OrderBy: []tds.OrderItem{{Column: "v"}}}, "A|2 b|2"},
		{"distinct, none", idv, nil, &tds.Query{Distinct: true, Select: []tds.SelectItem{{Column: "v"}}, OrderBy: []tds.OrderItem{{Column: "v"}}}, "A b"},
		{"distinct, BIN", idv, []string{"", labBIN}, &tds.Query{Distinct: true, Select: []tds.SelectItem{{Column: "v"}}, OrderBy: []tds.OrderItem{{Column: "v"}}}, "A B a b"},
		{"distinct *, BIN", idv, []string{"", labBIN}, &tds.Query{Distinct: true, OrderBy: byV}, "2|A 4|B 3|a 1|b"},
		{"count distinct, BIN", idv, []string{"", labBIN}, &tds.Query{Select: []tds.SelectItem{{Agg: tds.AggCount, Arg: "v", AggDist: true}}}, "4"},
		{"count distinct, none", idv, nil, &tds.Query{Select: []tds.SelectItem{{Agg: tds.AggCount, Arg: "v", AggDist: true}}}, "2"},
		{"max, BIN", idv, []string{"", labBIN}, &tds.Query{Select: []tds.SelectItem{{Agg: tds.AggMax, Arg: "v"}}}, "b"},
		{"min, BIN", idv, []string{"", labBIN}, &tds.Query{Select: []tds.SelectItem{{Agg: tds.AggMin, Arg: "v"}}}, "A"},
		{"partition, BIN", idv, []string{"", labBIN}, &tds.Query{Select: []tds.SelectItem{{Column: "Id"}, {Window: &tds.WindowSpec{Func: "COUNT", PartitionBy: []string{"v"}}}}, OrderBy: []tds.OrderItem{{Column: "Id"}}}, "1|1 2|1 3|1 4|1"},
		{"partition, none", idv, nil, &tds.Query{Select: []tds.SelectItem{{Column: "Id"}, {Window: &tds.WindowSpec{Func: "COUNT", PartitionBy: []string{"v"}}}}, OrderBy: []tds.OrderItem{{Column: "Id"}}}, "1|2 2|2 3|2 4|2"},
		{"rank peers, CS", idv, []string{"", labCS}, &tds.Query{Select: []tds.SelectItem{{Column: "Id"}, {Window: &tds.WindowSpec{Func: "RANK", OrderBy: []tds.OrderItem{{Column: "v"}}}}}, OrderBy: []tds.OrderItem{{Column: "Id"}}}, "1|3 2|2 3|1 4|4"},
		{"rank peers, none", idv, nil, &tds.Query{Select: []tds.SelectItem{{Column: "Id"}, {Window: &tds.WindowSpec{Func: "RANK", OrderBy: []tds.OrderItem{{Column: "v"}}}}}, OrderBy: []tds.OrderItem{{Column: "Id"}}}, "1|3 2|1 3|1 4|3"},
	} {
		got, err := carriedRows(t, c.cols, c.labels, c.q)
		if err != nil || got != c.want {
			t.Errorf("%s: got %q (%v), want %q", c.name, got, err, c.want)
		}
	}
}

// A comparison of a column that carries a COLLATE with an operand written with another is Msg 468, the later label named first; the COLLATE written on the column itself wins over the one it carries, and a column of the same COLLATE or of none conflicts with nothing (1559).
func TestAColumnThatCarriesACollateConflictsWithAnotherWritten(t *testing.T) {
	text := types.Type{Kind: types.String, Name: "varchar", MaxLen: 10}
	cols := []catalog.Column{{Name: "Id", Type: types.Type{Kind: types.Int64}}, {Name: "v", Type: text}}
	lit := func(label string) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: "a", Collate: label} }
	where := func(op tds.Op, left *tds.ValueExpr, right any, collate string) *tds.Query {
		return &tds.Query{Select: []tds.SelectItem{{Column: "Id"}}, Where: &tds.Expr{Pred: &tds.Predicate{Column: "v", LeftExpr: left, Op: op, Value: right, Collate: collate}}}
	}
	for _, c := range []struct {
		name   string
		labels []string
		q      *tds.Query
		want   string
	}{
		{"equal", []string{"", labCS}, where(tds.OpEq, nil, lit(labBIN), ""), conflictText(labBIN, labCS, "equal to")},
		{"not equal", []string{"", labCS}, where(tds.OpNe, nil, lit(labBIN), ""), conflictText(labBIN, labCS, "not equal to")},
		{"less", []string{"", labCS}, where(tds.OpLt, nil, lit(labBIN), ""), conflictText(labBIN, labCS, "less than")},
		{"greater or equal", []string{"", labCS}, where(tds.OpGe, nil, lit(labBIN), ""), conflictText(labBIN, labCS, "greater than or equal to")},
		{"the left is the written one", []string{"", labCS}, where(tds.OpEq, lit(labBIN), tds.ColRef{Name: "v"}, ""), conflictText(labCS, labBIN, "equal to")},
		{"like, a pattern written with a label", []string{"", labCS}, where(tds.OpLike, nil, "a%", labBIN), conflictText(labBIN, labCS, "like")},
		{"like, the label on the left", []string{"", labCS}, where(tds.OpLike, colWith("v", labBIN), "a%", labBIN), ""},
		{"a scalar subquery of another label", []string{"", labCS}, where(tds.OpEq, nil, &tds.ValueExpr{Kind: tds.ValSubquery, Sub: &tds.Query{Select: []tds.SelectItem{{Expr: colWith("v", labBIN)}}}}, ""), conflictText(labBIN, labCS, "equal to")},
		{"two columns", []string{"", labCS}, where(tds.OpEq, nil, tds.ColRef{Name: "v"}, ""), ""},
		{"the same label", []string{"", labCS}, where(tds.OpEq, nil, lit("latin1_general_cs_as"), ""), ""},
		{"the label on the column wins", []string{"", labCS}, where(tds.OpEq, colWith("v", labBIN), lit(""), ""), ""},
		{"none written", []string{"", labCS}, where(tds.OpEq, nil, "a", ""), ""},
		{"none carried", nil, where(tds.OpEq, nil, lit(labBIN), ""), ""},
		{"a name SQL Server does not list", []string{"", labCS}, where(tds.OpEq, nil, lit("nosuchcoll"), ""), ""},
		{"an operation that is not named", []string{"", labCS}, where(tds.OpIn, nil, []any{"a"}, labBIN), ""},
	} {
		_, err := carriedRows(t, cols, c.labels, c.q)
		if got := errText(err); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	// the first conflict stands where a later comparison has none
	q := &tds.Query{Select: []tds.SelectItem{{Column: "Id"}}, Where: &tds.Expr{And: []*tds.Expr{
		{Pred: &tds.Predicate{Column: "v", Op: tds.OpEq, Value: lit(labBIN)}},
		{Pred: &tds.Predicate{Column: "v", Op: tds.OpEq, Value: "b"}},
	}}}
	if _, err := carriedRows(t, cols, []string{"", labCS}, q); errText(err) != conflictText(labBIN, labCS, "equal to") {
		t.Errorf("a conflict followed by a comparison with none: %v", err)
	}
}

func colWith(name, label string) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValCol, Col: name, Collate: label}
}

// Two sources joined carry their own labels by column place, and a join condition between them reads both (1559).
func TestAJoinReadsTheCollateOfEachSideItsConditionNames(t *testing.T) {
	text := types.Type{Kind: types.String, Name: "varchar", MaxLen: 10}
	l := []catalog.Column{{Name: "a.v", Type: text}}
	r := []catalog.Column{{Name: "b.v", Type: text}}
	rows := [][]any{{"a"}, {"A"}}
	on := &tds.Expr{Pred: &tds.Predicate{Column: "a.v", Op: tds.OpEq, Value: tds.ColRef{Name: "b.v"}}}
	count := func(labels []string) (int, error) {
		_, out, err := Join(l, rows, tds.JoinInner, r, rows, on, &Env{SrcLabels: labels})
		return len(out), err
	}
	for _, c := range []struct {
		name   string
		labels []string
		rows   int
		err    string
	}{
		{"none", nil, 4, ""},
		{"CS both", []string{labCS, labCS}, 2, ""},
		{"BIN both", []string{labBIN, labBIN}, 2, ""},
		{"CS and none", []string{labCS}, 2, ""},
		{"CS and BIN", []string{labCS, labBIN}, 0, conflictText(labBIN, labCS, "equal to")},
	} {
		n, err := count(c.labels)
		if errText(err) != c.err || n != c.rows {
			t.Errorf("%s: %d rows, %v; want %d, %q", c.name, n, err, c.rows, c.err)
		}
	}
}
