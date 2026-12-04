// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const (
	guidA = "F9BF2F19-A21A-47F8-9999-2F0DEECB6AFE"
	guidB = "0E984725-C51C-4BF4-9960-E1C80E27ABA0"
	guidC = "6F9619FF-8B86-D011-B42D-00C04FC964FF"
	guidZ = "00000000-0000-0000-0000-000000000000"
)

func guidCols() []catalog.Column {
	return []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int64}}, {Name: "g", Type: types.Type{Kind: types.UUID}}, {Name: "vc", Type: types.Type{Kind: types.String}}}
}

func guidData() [][]any {
	return [][]any{{int64(1), guidA, "x"}, {int64(2), guidB, "y"}, {int64(3), nil, nil}, {int64(4), guidC, "z"}, {int64(5), guidZ, ""}}
}

func runGUID(q *tds.Query) ([]string, error) {
	rs, err := Apply(guidCols(), guidData(), q)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		v, err := rs.Values()
		if err != nil {
			return nil, err
		}
		out = append(out, strings.TrimSpace(strings.Join(strings.Fields(strings.ReplaceAll(strings.Trim(strings.Join(toStrs(v), " "), " "), "<nil>", "NULL")), ",")))
	}
	return out, nil
}

func toStrs(v []any) []string {
	var s []string
	for _, x := range v {
		s = append(s, toStr(x))
	}
	return s
}

func guidPred(op tds.Op, v any) *tds.Query {
	return &tds.Query{Select: sel("id"), Where: pred("g", op, v), OrderBy: []tds.OrderItem{{Column: "id"}}}
}

// 1214: a comparison with a uniqueidentifier converts the text beside it as SQL Server does, in braces or not and with what follows the 36 characters ignored, and a text that is none is error 8169; the answers are SQL Server's.
func TestAGUIDLiteralIsReadAsSQLServerReadsIt(t *testing.T) {
	for _, c := range []struct{ lit, want string }{
		{guidA, "1"}, {strings.ToLower(guidA), "1"}, {"{" + guidA + "}", "1"}, {"{" + strings.ToLower(guidA) + "}x", "1"}, {guidA + "XX", "1"}, {guidA + " ", "1"}, {"{" + guidA + "} ", "1"},
		{guidZ, "5"}, {"00000000-0000-0000-0000-000000000000junk", "5"},
	} {
		got, err := runGUID(guidPred(tds.OpEq, c.lit))
		if err != nil || strings.Join(got, ";") != c.want {
			t.Errorf("g = %q: %v, %v; want %s", c.lit, got, err, c.want)
		}
	}
	for _, bad := range []string{"xyz", "", " " + guidA, strings.ReplaceAll(guidA, "-", ""), "{" + guidA, guidA[:35], "F9BF2F19-A21A-47F8-99992-F0DEECB6AFE", "F9BF2F19-A21A-47F8-9999-2F0DEECB6AFG", "{" + guidA + "x"} {
		if _, err := runGUID(guidPred(tds.OpEq, bad)); err == nil || err.Error() != "Conversion failed when converting from a character string to uniqueidentifier." {
			t.Errorf("g = %q: %v; want error 8169's text", bad, err)
		}
	}
	if _, err := runGUID(guidPred(tds.OpEq, int64(12))); err == nil || err.Error() != "Operand type clash: uniqueidentifier is incompatible with tinyint" {
		t.Errorf("g = 12: %v; want error 206's text", err)
	}
	if got, err := runGUID(guidPred(tds.OpNe, "{"+guidA+"}")); err != nil || strings.Join(got, ";") != "2;4;5" {
		t.Errorf("g <> braces: %v, %v; want 2;4;5 (the NULL row is unknown)", got, err)
	}
}

func TestAGUIDListIsConvertedWholeAndOneThatIsNoGUIDStopsTheStatement(t *testing.T) {
	if got, err := runGUID(guidPred(tds.OpIn, []any{"{" + guidA + "}", strings.ToLower(guidB)})); err != nil || strings.Join(got, ";") != "1;2" {
		t.Errorf("IN of two GUIDs: %v, %v; want 1;2", got, err)
	}
	if _, err := runGUID(guidPred(tds.OpIn, []any{guidA, "xyz"})); err == nil || !strings.Contains(err.Error(), "uniqueidentifier") {
		t.Errorf("IN with a text that is no GUID after a match: %v; want error 8169's text", err)
	}
}

// SQL Server orders a uniqueidentifier by its bytes as they lie in memory: the last group first, then the fourth, the third and second with their bytes swapped, the first with its bytes reversed.
func TestAGUIDOrdersAsSQLServerOrdersIt(t *testing.T) {
	got, err := runGUID(&tds.Query{Select: sel("id"), Where: pred("id", tds.OpNe, int64(3)), OrderBy: []tds.OrderItem{{Column: "g"}}})
	if err != nil || strings.Join(got, ";") != "5;4;1;2" {
		t.Errorf("ORDER BY g: %v, %v; want 5;4;1;2", got, err)
	}
	got, err = runGUID(&tds.Query{Select: sel("id"), Where: pred("id", tds.OpNe, int64(3)), OrderBy: []tds.OrderItem{{Column: "g", Desc: true}}})
	if err != nil || strings.Join(got, ";") != "2;1;4;5" {
		t.Errorf("ORDER BY g DESC: %v, %v; want 2;1;4;5", got, err)
	}
	if got, err := runGUID(guidPred(tds.OpGt, guidC)); err != nil || strings.Join(got, ";") != "1;2" {
		t.Errorf("g > %s: %v, %v; want 1;2", guidC, got, err)
	}
	if got, err := runGUID(guidPred(tds.OpLe, guidC)); err != nil || strings.Join(got, ";") != "4;5" {
		t.Errorf("g <= %s: %v, %v; want 4;5", guidC, got, err)
	}
	for _, c := range []struct{ lo, hi string }{
		{"00000001-0000-0000-0000-000000000000", "01000000-0000-0000-0000-000000000000"},
		{"00000000-0000-0001-0000-000000000000", "00000000-0000-0100-0000-000000000000"},
		{"00000000-0001-0000-0000-000000000000", "00000000-0100-0000-0000-000000000000"},
	} {
		if guidOrderKey(c.lo) < guidOrderKey(c.hi) {
			t.Errorf("%s orders before %s; SQL Server orders the second before the first (bytes swapped within a group)", c.lo, c.hi)
		}
	}
	for _, c := range []struct{ lo, hi string }{
		{"00000000-0000-0000-0001-000000000000", "00000000-0000-0000-0100-000000000000"},
		{"00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000100"},
		{"00000000-0000-0000-0100-000000000000", "00000000-0000-0000-0000-000000000001"},
		{"00000000-0000-0100-0000-000000000000", "00000000-0000-0000-0001-000000000000"},
	} {
		if guidOrderKey(c.lo) >= guidOrderKey(c.hi) {
			t.Errorf("%s does not order before %s", c.lo, c.hi)
		}
	}
}

func TestMinAndMaxOfAGUIDFollowItsOrder(t *testing.T) {
	q := &tds.Query{Select: []tds.SelectItem{{Agg: tds.AggMin, Arg: "g"}, {Agg: tds.AggMax, Arg: "g"}}}
	rs, err := Apply(guidCols(), guidData(), q)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	if !rs.Next() {
		t.Fatal("no row")
	}
	v, _ := rs.Values()
	if v[0] != guidZ || v[1] != guidB {
		t.Errorf("MIN %v MAX %v; want %s and %s", v[0], v[1], guidZ, guidB)
	}
}

// A comparison of two uniqueidentifier columns reads both as GUIDs, so a spelling that differs in case or braces is equal.
func TestTwoGUIDColumnsCompareAsGUIDs(t *testing.T) {
	cols := []catalog.Column{{Name: "a", Type: types.Type{Kind: types.UUID}}, {Name: "b", Type: types.Type{Kind: types.UUID}}}
	data := [][]any{{guidA, strings.ToLower(guidA)}, {guidA, guidB}}
	rs, err := Apply(cols, data, &tds.Query{Select: sel("a"), Where: &tds.Expr{Pred: &tds.Predicate{Column: "a", Op: tds.OpEq, Value: tds.ColRef{Name: "b"}}}})
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	n := 0
	for rs.Next() {
		n++
	}
	if n != 1 {
		t.Errorf("%d rows equal; want 1", n)
	}
}

// A text column beside a text is compared as it was.
func TestATextColumnIsComparedAsText(t *testing.T) {
	got, err := runGUID(&tds.Query{Select: sel("id"), Where: pred("vc", tds.OpEq, "xyz"), OrderBy: []tds.OrderItem{{Column: "id"}}})
	if err != nil || len(got) != 0 {
		t.Errorf("vc = 'xyz': %v, %v; want no row and no error", got, err)
	}
}

// NULL sorts before every value, in ORDER BY and after a GROUP BY, and a uniqueidentifier group sorts by its bytes there too.
func TestNullSortsFirstAndAGroupedGUIDSortsByItsBytes(t *testing.T) {
	got, err := runGUID(&tds.Query{Select: sel("id"), OrderBy: []tds.OrderItem{{Column: "vc"}}})
	if err != nil || strings.Join(got, ";") != "3;5;1;2;4" {
		t.Errorf("ORDER BY vc: %v, %v; want 3;5;1;2;4", got, err)
	}
	got, err = runGUID(&tds.Query{Select: sel("id"), OrderBy: []tds.OrderItem{{Column: "vc", Desc: true}}})
	if err != nil || strings.Join(got, ";") != "4;2;1;5;3" {
		t.Errorf("ORDER BY vc DESC: %v, %v; want 4;2;1;5;3", got, err)
	}
	q := &tds.Query{Select: []tds.SelectItem{{Column: "g"}, {Agg: tds.AggCount, Arg: "*", Alias: "n"}}, GroupBy: []string{"g"}, OrderBy: []tds.OrderItem{{Column: "g"}}}
	rs, err := Apply(guidCols(), guidData(), q)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var order []string
	for rs.Next() {
		v, _ := rs.Values()
		order = append(order, toStr(v[0]))
	}
	want := []string{"", guidZ, guidC, guidA, guidB}
	if strings.Join(order, ";") != strings.Join(want, ";") {
		t.Errorf("GROUP BY g ORDER BY g: %v; want %v", order, want)
	}
}

// The numbers SQL Server gives the failures reach the wire.
func TestTheGUIDErrorsNameSQLServersNumbers(t *testing.T) {
	number := func(err error) int {
		var n interface{ SQLNumber() int }
		if errors.As(err, &n) {
			return n.SQLNumber()
		}
		return 0
	}
	_, bad := runGUID(guidPred(tds.OpEq, "xyz"))
	_, clash := runGUID(guidPred(tds.OpEq, int64(12)))
	if number(bad) != 8169 || number(clash) != 206 {
		t.Errorf("numbers %d and %d, want 8169 and 206", number(bad), number(clash))
	}
}

// A conversion to uniqueidentifier reads the text as SQL Server does, the characters after the 36 ignored; a text that is none is NULL here, and error 8169 from CAST (castGUID) where TRY_CAST answers NULL.
func TestACastToUniqueidentifierReadsTheText(t *testing.T) {
	for _, c := range []struct {
		in   any
		want any
	}{
		{"{" + strings.ToLower(guidA) + "}XX", guidA}, {guidA + "ZZZZZZZZZZZZ", guidA}, {strings.ToLower(guidB), guidB},
		{"F9BF2F19-A21A-47F8-9999-2F0DEECB6AFG", nil}, {"F9BF2F19_A21A-47F8-9999-2F0DEECB6AFE", nil}, {"{" + guidA + " }", nil}, {"", nil}, {nil, nil}, {int64(5), nil},
	} {
		if got := convertValue(c.in, "UNIQUEIDENTIFIER", 0, -1); got != c.want {
			t.Errorf("cast of %#v: %#v, want %#v", c.in, got, c.want)
		}
	}
}

// A GUID stored in lower case, or a cast of a text to uniqueidentifier, is read as a GUID too, on either side of the comparison.
func TestAGUIDColumnHoldingLowerCaseAndACastCompareAsGUIDs(t *testing.T) {
	cols := []catalog.Column{{Name: "t", Type: types.Type{Kind: types.String}}, {Name: "g", Type: types.Type{Kind: types.UUID}}}
	data := [][]any{{"{" + strings.ToLower(guidA) + "}", strings.ToLower(guidA)}, {"xyz", guidB}}
	run := func(q *tds.Query) (int, error) {
		rs, err := Apply(cols, data, q)
		if err != nil {
			return 0, err
		}
		defer rs.Close()
		n := 0
		for rs.Next() {
			n++
		}
		return n, nil
	}
	cast := &tds.ValueExpr{Kind: tds.ValCast, Cast: "UNIQUEIDENTIFIER", Try: true, Left: &tds.ValueExpr{Kind: tds.ValCol, Col: "t"}}
	if n, err := run(&tds.Query{Select: sel("g"), Where: pred("g", tds.OpEq, guidA)}); err != nil || n != 1 {
		t.Errorf("a lower-case stored GUID against the upper-case text: %d rows, %v; want 1", n, err)
	}
	if n, err := run(&tds.Query{Select: sel("g"), Where: &tds.Expr{Pred: &tds.Predicate{LeftExpr: cast, Op: tds.OpEq, Value: tds.ColRef{Name: "g"}}}}); err != nil || n != 1 {
		t.Errorf("try_cast(t as uniqueidentifier) = g: %d rows, %v; want 1 (the second row's text is no GUID: NULL, unknown)", n, err)
	}
	if n, err := run(&tds.Query{Select: sel("g"), Where: &tds.Expr{Pred: &tds.Predicate{Column: "g", Op: tds.OpEq, Value: cast}}}); err != nil || n != 1 {
		t.Errorf("g = try_cast(t as uniqueidentifier): %d rows, %v; want 1", n, err)
	}
	if n, err := run(&tds.Query{Select: sel("g"), Where: &tds.Expr{Pred: &tds.Predicate{LeftExpr: cast, Op: tds.OpEq, Value: "{" + guidA + "}"}}}); err != nil || n != 1 {
		t.Errorf("try_cast(t as uniqueidentifier) = '{...}': %d rows, %v; want 1", n, err)
	}
	strict := &tds.ValueExpr{Kind: tds.ValCast, Cast: "UNIQUEIDENTIFIER", Left: &tds.ValueExpr{Kind: tds.ValCol, Col: "t"}}
	if _, err := run(&tds.Query{Select: sel("g"), Where: &tds.Expr{Pred: &tds.Predicate{LeftExpr: strict, Op: tds.OpEq, Value: tds.ColRef{Name: "g"}}}}); err == nil || err.Error() != errGUID.Error() {
		t.Errorf("cast(t as uniqueidentifier) over a text that is no GUID: %v; want error 8169", err)
	}
	for _, c := range []struct {
		n    int64
		want string
	}{{12, "tinyint"}, {255, "tinyint"}, {256, "smallint"}, {-1, "smallint"}, {40000, "int"}, {5000000000, "numeric"}} {
		_, err := runGUID(guidPred(tds.OpEq, c.n))
		if err == nil || !strings.HasSuffix(err.Error(), "incompatible with "+c.want) {
			t.Errorf("g = %d: %v; want a clash with %s", c.n, err, c.want)
		}
	}
}
