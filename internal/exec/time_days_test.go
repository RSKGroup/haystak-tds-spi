// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func timeDaysEnv() *Env {
	cols := []catalog.Column{
		{Name: "n", Type: types.Type{Kind: types.Int32}},
		{Name: "dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "sm", Type: types.Type{Kind: types.Time, Name: "smalldatetime"}},
		{Name: "dd", Type: types.Type{Kind: types.Time, Name: "date"}},
		{Name: "st", Type: types.Type{Kind: types.Time}},
	}
	return typingEnv(cols, indexCols(cols))
}

const overflowDatetime = "Arithmetic overflow error converting expression to data type datetime."

func TestAConstantNumberPastADatetimeIsRefusedWhereTheEngineKnowsItIsConstant(t *testing.T) {
	env := timeDaysEnv()
	big := wholeLit(3000000)
	variable := &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(3000000), Bound: true}
	cast := &tds.ValueExpr{Kind: tds.ValCast, Cast: "INT", Left: big}
	sum := &tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: wholeLit(1), Right: big}
	cases := []struct {
		name string
		p    *tds.Predicate
		want string
	}{
		{"a literal", &tds.Predicate{Column: "dt", Op: tds.OpEq, Value: big}, overflowDatetime},
		{"a number a predicate holds as it is", &tds.Predicate{Column: "dt", Op: tds.OpLt, Value: int64(3000000)}, overflowDatetime},
		{"a float held as it is", &tds.Predicate{Column: "dt", Op: tds.OpLt, Value: 3000000.5}, overflowDatetime},
		{"a literal on the left", &tds.Predicate{LeftExpr: big, Op: tds.OpEq, Value: colOf("dt")}, overflowDatetime},
		{"a cast of a literal", &tds.Predicate{Column: "dt", Op: tds.OpEq, Value: cast}, overflowDatetime},
		{"a sum of literals", &tds.Predicate{Column: "dt", Op: tds.OpEq, Value: sum}, overflowDatetime},
		{"an IN list", &tds.Predicate{Column: "dt", Op: tds.OpIn, Value: []any{1.5, int64(3000000)}}, overflowDatetime},
		{"a smalldatetime", &tds.Predicate{Column: "sm", Op: tds.OpEq, Value: wholeLit(65536)}, "Arithmetic overflow error converting expression to data type smalldatetime."},
		{"a smalldatetime in range", &tds.Predicate{Column: "sm", Op: tds.OpEq, Value: wholeLit(65535)}, ""},
		{"a variable", &tds.Predicate{Column: "dt", Op: tds.OpEq, Value: variable}, ""},
		{"a column", &tds.Predicate{Column: "dt", Op: tds.OpEq, Value: colOf("n")}, ""},
		{"a number in range", &tds.Predicate{Column: "dt", Op: tds.OpEq, Value: wholeLit(2958463)}, ""},
		{"a date", &tds.Predicate{Column: "dd", Op: tds.OpEq, Value: big}, ""},
		{"a date of a store, which has no name", &tds.Predicate{Column: "st", Op: tds.OpEq, Value: big}, overflowDatetime},
		{"a number beside a number", &tds.Predicate{Column: "n", Op: tds.OpEq, Value: big}, ""},
		{"a NULL", &tds.Predicate{Column: "dt", Op: tds.OpEq, Value: nil}, ""},
		{"a text", &tds.Predicate{Column: "dt", Op: tds.OpEq, Value: "abc"}, ""},
		{"a LIKE", &tds.Predicate{Column: "dt", Op: tds.OpLike, Value: big}, ""},
	}
	for _, c := range cases {
		err := timeDaysClash(c.p, env)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestANumberBesideADatetimeIsReadAsTheDaysItCounts(t *testing.T) {
	env := timeDaysEnv()
	noon := time.Date(1900, 1, 2, 12, 0, 0, 0, time.UTC)
	dec, _ := sqlvalue.ParseDecimal("1.5")
	cases := []struct {
		name   string
		l, r   *tds.ValueExpr
		lv, rv any
		wantL  any
		wantR  any
	}{
		{"a float on the right", colOf("dt"), colOf("n"), noon, 1.5, noon, noon},
		{"a float on the left", colOf("n"), colOf("dt"), 1.5, noon, noon, noon},
		{"a decimal", colOf("dt"), colOf("n"), noon, dec, noon, noon},
		{"a whole number", colOf("dt"), colOf("n"), noon, int64(1), noon, time.Date(1900, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"a bit", colOf("dt"), colOf("n"), noon, true, noon, time.Date(1900, 1, 2, 0, 0, 0, 0, time.UTC)},
		{"a smalldatetime rounds to the minute", colOf("sm"), colOf("n"), noon, 1.5001, noon, noon},
		{"a number a predicate holds as it is", colOf("dt"), nil, noon, 1.5, noon, noon},
		{"a date", colOf("dd"), colOf("n"), noon, 1.5, noon, 1.5},
		{"a NULL", colOf("dt"), colOf("n"), noon, nil, noon, nil},
		{"a text", colOf("dt"), colOf("n"), noon, "abc", noon, "abc"},
		{"two numbers", colOf("n"), colOf("n"), int64(1), 1.5, int64(1), 1.5},
	}
	for _, c := range cases {
		l, r, err := timeNumberValues(env, c.l, c.r, c.lv, c.rv)
		if err != nil || l != c.wantL || r != c.wantR {
			t.Errorf("%s: got %v, %v, %v; want %v, %v", c.name, l, r, err, c.wantL, c.wantR)
		}
	}
	if _, _, err := timeNumberValues(env, colOf("dt"), colOf("n"), noon, int64(3000000)); err == nil || err.Error() != overflowDatetime {
		t.Errorf("a number past the type: %v", err)
	}
	if _, _, err := timeNumberValues(env, colOf("n"), nil, 1.5, noon); err != nil {
		t.Errorf("a date held as it is on the right: %v", err)
	}
}

func TestAnInListOfNumbersBesideADatetimeIsErrorOnlyWhereNoMemberEqualsIt(t *testing.T) {
	env := timeDaysEnv()
	noon := time.Date(1900, 1, 2, 12, 0, 0, 0, time.UTC)
	p := &tds.Predicate{Column: "dt", Op: tds.OpIn}
	for _, c := range []struct {
		name string
		list []any
		err  bool
		kept int
	}{
		{"a match before the member past the type", []any{1.5, int64(3000000)}, false, 1},
		{"a match after the member past the type", []any{int64(3000000), 1.5}, false, 2},
		{"no match", []any{int64(3000000), 1.7}, true, 0},
		{"no number", []any{"a", nil}, false, 2},
	} {
		got, err := timeNumberList(env, p, noon, c.list)
		if (err != nil) != c.err || err == nil && len(got) != c.kept {
			t.Errorf("%s: got %v, %v; want error %v and %d members", c.name, got, err, c.err, c.kept)
		}
	}
	if got, _ := timeNumberList(env, p, noon, []any{"a", nil}); got[0] != "a" || got[1] != nil {
		t.Errorf("a text and a NULL are read as they are: %v", got)
	}
	if got, err := timeNumberList(env, p, nil, []any{int64(3000000)}); err != nil || len(got) != 1 {
		t.Errorf("a NULL beside the list: %v, %v", got, err)
	}
	if got, err := timeNumberList(env, &tds.Predicate{Column: "n", Op: tds.OpIn}, noon, []any{int64(3000000)}); err != nil || got[0] != int64(3000000) {
		t.Errorf("a list beside a number: %v, %v", got, err)
	}
}

func TestNULLIFOfADatetimeAndANumberReadsTheNumberAsDays(t *testing.T) {
	env := timeDaysEnv()
	noon := time.Date(1900, 1, 2, 12, 0, 0, 0, time.UTC)
	ve := funcOf("NULLIF", colOf("dt"), colOf("n"))
	if out, ok, err := timeNullif(ve, []any{noon, 1.5}, env); !ok || err != nil || out != nil {
		t.Errorf("equal: %v %v %v", out, ok, err)
	}
	if out, ok, err := timeNullif(ve, []any{noon, 1.6}, env); !ok || err != nil || out != noon {
		t.Errorf("unequal: %v %v %v", out, ok, err)
	}
	if out, ok, err := timeNullif(funcOf("NULLIF", colOf("n"), colOf("dt")), []any{1.6, noon}, env); !ok || err != nil || out != 1.6 {
		t.Errorf("a number first and unequal: %v %v %v", out, ok, err)
	}
	if out, ok, err := timeNullif(funcOf("NULLIF", colOf("n"), colOf("dt")), []any{1.5, noon}, env); !ok || err != nil || out != nil {
		t.Errorf("a number first and equal: %v %v %v", out, ok, err)
	}
	if _, ok, err := timeNullif(ve, []any{noon, int64(3000000)}, env); !ok || err == nil {
		t.Errorf("past the type: %v %v", ok, err)
	}
	for _, args := range [][]any{{noon, noon}, {1.5, int64(1)}, {noon, nil}, {noon, "a"}} {
		if _, ok, _ := timeNullif(ve, args, env); ok {
			t.Errorf("%v is not a datetime beside a number", args)
		}
	}
	if _, ok, _ := timeNullif(funcOf("ISNULL", colOf("dt"), colOf("n")), []any{noon, 1.5}, env); ok {
		t.Error("ISNULL is not NULLIF")
	}
}

func TestTheOnOfAJoinIsReadWithTheEnvOfTheStatement(t *testing.T) {
	cols := []catalog.Column{{Name: "a.id", Type: types.Type{Kind: types.Int32}}}
	on := &tds.Expr{Pred: &tds.Predicate{LeftExpr: funcOf("DB_NAME"), Op: tds.OpEq, Value: &tds.ValueExpr{Kind: tds.ValLit, Lit: "db1"}}}
	_, rows, err := Join(cols, [][]any{{int64(1)}}, tds.JoinInner, cols, [][]any{{int64(2)}}, on, &Env{CurrentDB: "db1"})
	if err != nil || len(rows) != 1 {
		t.Errorf("rows %v, error %v; want the one pair the ON of the session's own database keeps", rows, err)
	}
}
