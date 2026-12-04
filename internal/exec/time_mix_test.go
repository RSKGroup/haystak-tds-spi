// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func timeMixEnv() *Env {
	return envOver([]catalog.Column{
		{Name: "t", Type: types.Type{Kind: types.String}},
		{Name: "n", Type: types.Type{Kind: types.Int32}},
		{Name: "dd", Type: types.Type{Kind: types.Time, Name: "date"}},
		{Name: "t3", Type: types.Type{Kind: types.Time, Name: "time", Scale: 3}},
		{Name: "x3", Type: types.Type{Kind: types.Time, Name: "datetime2", Scale: 3}},
		{Name: "x5", Type: types.Type{Kind: types.Time, Name: "datetime2", Scale: 5}},
		{Name: "tx", Type: types.Type{Kind: types.Time, Name: "timestamp"}},
	})
}

func plusOf(l, r *tds.ValueExpr) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: l, Right: r}
}

func TestATextTheEngineIsSureOfIsAStringFunctionOrASumOfTexts(t *testing.T) {
	env := timeMixEnv()
	typer := func(x *tds.ValueExpr) types.Type { return env.typeOf(x) }
	cases := []struct {
		name string
		ve   *tds.ValueExpr
		want bool
	}{
		{"a text column", colOf("t"), true},
		{"UPPER of a text", funcOf("UPPER", colOf("t")), true},
		{"a function the engine only guesses", funcOf("NOSUCHFUNC", colOf("t")), false},
		{"a function of another type", funcOf("LEN", colOf("t")), false},
		{"a sum of two texts", plusOf(colOf("t"), textLit("x")), true},
		{"a sum of a text and a function of texts", plusOf(colOf("t"), funcOf("LTRIM", colOf("t"))), true},
		{"a sum of a text and a date", plusOf(colOf("t"), colOf("dd")), false},
		{"a sum of a date and a text", plusOf(colOf("dd"), colOf("t")), false},
		{"a sum of a text and an int", plusOf(colOf("t"), colOf("n")), false},
		{"a difference of two texts", &tds.ValueExpr{Kind: tds.ValBinary, Op: "-", Left: colOf("t"), Right: textLit("x")}, false},
		{"a unary plus of a text", &tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Unary: true, Left: wholeLit(0), Right: colOf("t")}, false},
		{"a sum whose right side is a guess", plusOf(colOf("t"), funcOf("NOSUCHFUNC", colOf("t"))), false},
		{"an int column", colOf("n"), false},
	}
	for _, c := range cases {
		if got := isText(c.ve, typer); got != c.want {
			t.Errorf("%s: isText = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestATimeResultNeedsBranchesThatDifferOrAText(t *testing.T) {
	env := timeMixEnv()
	cases := []struct {
		name string
		ve   *tds.ValueExpr
		ok   bool
		kind string
		sc   int
	}{
		{"two columns of one type", funcOf("COALESCE", colOf("x3"), colOf("x3")), false, "", 0},
		{"two scales of a datetime2", funcOf("COALESCE", colOf("x3"), colOf("x5")), true, "datetime2", 5},
		{"a time and a datetime2", funcOf("COALESCE", colOf("t3"), colOf("x5")), true, "datetime2", 5},
		{"an ISNULL of one type", funcOf("ISNULL", colOf("x3"), colOf("x3")), false, "", 0},
		{"an ISNULL of two scales", funcOf("ISNULL", colOf("x3"), colOf("x5")), true, "datetime2", 3},
		{"an ISNULL of a first type SQL Server has no name for beside a text", funcOf("ISNULL", colOf("tx"), colOf("t")), false, "", 0},
		{"an ISNULL of a first type SQL Server has no name for beside a date", funcOf("ISNULL", colOf("x3"), colOf("tx")), false, "", 0},
		{"a branch of a type SQL Server has no name for", funcOf("COALESCE", colOf("x3"), colOf("tx")), false, "", 0},
	}
	for _, c := range cases {
		typ, ok := timeResult(c.ve, env.typeOf)
		if ok != c.ok || ok && (timeTypeName(typ) != c.kind || typ.Scale != c.sc) {
			t.Errorf("%s: got %q scale %d ok %v, want %q scale %d ok %v", c.name, timeTypeName(typ), typ.Scale, ok, c.kind, c.sc, c.ok)
		}
	}
}

func TestAChosenTimeWithNoBranchIsAnsweredAsItIs(t *testing.T) {
	env := timeMixEnv()
	v := time.Date(2026, 3, 6, 10, 0, 0, 0, time.UTC)
	got, err := env.chosen(nil, nil, funcOf("COALESCE", colOf("x3"), colOf("x5")), v, nil)
	if err != nil || got != v {
		t.Errorf("got %v, %v; want %v", got, err, v)
	}
}

func TestATextConstantBesideADateIsRefusedBeforeAnyRow(t *testing.T) {
	env := timeMixEnv()
	e241 := "Conversion failed when converting date and/or time from character string."
	typed := &types.Type{Kind: types.String}
	cases := []struct {
		name string
		p    *tds.Predicate
		want string
	}{
		{"a column and a literal", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: textLit("abc")}, e241},
		{"a column and a plain text", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: "abc"}, e241},
		{"a literal and a column", &tds.Predicate{LeftExpr: textLit("abc"), Op: tds.OpEq, Value: colOf("dd")}, e241},
		{"a literal and a column reference", &tds.Predicate{LeftExpr: textLit("abc"), Op: tds.OpLt, Value: tds.ColRef{Name: "dd"}}, e241},
		{"a literal with a type of its own", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: &tds.ValueExpr{Kind: tds.ValLit, Lit: "abc", LitType: typed}}, ""},
		{"a date text", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: textLit("2026-03-06 10:00")}, ""},
		{"a number", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: wholeLit(5)}, ""},
		{"a text column", &tds.Predicate{Column: "t", Op: tds.OpEq, Value: textLit("abc")}, ""},
		{"a LIKE", &tds.Predicate{Column: "dd", Op: tds.OpLike, Value: textLit("abc")}, ""},
		{"an IN with a bad text", &tds.Predicate{Column: "dd", Op: tds.OpIn, Value: []any{"2026-03-06", "abc"}}, e241},
		{"an IN of a constant", &tds.Predicate{LeftExpr: &tds.ValueExpr{Kind: tds.ValCast, Cast: "DATE", Left: textLit("2026-03-06")}, Op: tds.OpIn, Value: []any{"abc"}}, ""},
	}
	for _, c := range cases {
		err := timeTextClash(c.p, env)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestATextBesideADateOfAnUnknownTypeIsLeftAlone(t *testing.T) {
	env := timeMixEnv()
	v := time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC)
	p := &tds.Predicate{Column: "t", Op: tds.OpEq, Value: colOf("n")}
	l, r, err := timeTextOperands(env, p, "2026-03-06", v)
	if err != nil || l != "2026-03-06" || r != v {
		t.Errorf("a time beside a text of a typed int: got %v, %v, %v", l, r, err)
	}
	p = &tds.Predicate{LeftExpr: colOf("n"), Op: tds.OpEq, Value: textLit("2026-03-06")}
	l, r, err = timeTextOperands(env, p, v, "2026-03-06")
	if err != nil || l != v || r != "2026-03-06" {
		t.Errorf("a time of a typed int beside a text: got %v, %v, %v", l, r, err)
	}
}

func TestADatetimeAtItsOwnTickShowsTheTickAtAFinerScale(t *testing.T) {
	cases := []struct {
		ms   int
		want string
	}{{123, "123333300"}, {127, "126666700"}, {0, "0"}, {3, "3333300"}, {7, "6666700"}, {997, "996666700"}}
	for _, c := range cases {
		got := datetimeOwnValue(time.Date(2026, 3, 6, 10, 0, 0, c.ms*1e6, time.UTC)).Nanosecond()
		if itoa(got) != c.want {
			t.Errorf("%d ms: got %d ns, want %s", c.ms, got, c.want)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}
