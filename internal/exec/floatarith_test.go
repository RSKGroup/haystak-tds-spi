// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"math"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func floatCols() []catalog.Column {
	return []catalog.Column{
		{Name: "f", Type: types.Type{Kind: types.Float64}},
		{Name: "d", Type: types.Type{Kind: types.Float64, Name: "float"}},
		{Name: "r", Type: types.Type{Kind: types.Float64, Name: "real"}},
		{Name: "m", Type: types.Type{Kind: types.Float64, Name: "money"}},
		{Name: "i", Type: types.Type{Kind: types.Int32}},
	}
}

func floatEnv() *Env {
	cols := floatCols()
	env := &Env{}
	env.srcTypes(cols, indexCols(cols))
	env.colType = func(name string) (types.Type, bool) {
		for _, c := range cols {
			if c.Name == name {
				return c.Type, true
			}
		}
		return types.Type{}, false
	}
	return env
}

func col(name string) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValCol, Col: name} }

func bin(op string, l, r *tds.ValueExpr) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValBinary, Op: op, Left: l, Right: r}
}

func TestAFloatColumnIsNamedByItsDeclaredType(t *testing.T) {
	env := floatEnv()
	for col, want := range map[string]string{"f": "float", "d": "float", "r": "real", "m": "", "i": ""} {
		if got := floatOperandName(&tds.ValueExpr{Kind: tds.ValCol, Col: col}, env); got != want {
			t.Errorf("column %s is %q, want %q", col, got, want)
		}
	}
	if got := floatOperandName(&tds.ValueExpr{Kind: tds.ValCol, Col: "f"}, &Env{}); got != "" {
		t.Errorf("a column of an env that cannot type it is %q, want none", got)
	}
}

func TestAModuloOfARealColumnAndAnIntNamesTheRealAndAMoneyColumnIsNoClash(t *testing.T) {
	env := floatEnv()
	env.plans = &typePlans{}
	cases := []struct {
		ve   *tds.ValueExpr
		want string
	}{
		{bin("%", col("r"), col("i")), "The data types real and int are incompatible in the modulo operator."},
		{bin("%", col("i"), col("r")), "The data types int and real are incompatible in the modulo operator."},
		{bin("%", col("r"), col("f")), "Operand data type real is invalid for modulo operator."},
		{bin("%", col("m"), col("i")), ""},
		{bin("%", col("i"), col("i")), ""},
	}
	for _, c := range cases {
		err := moduloClash(c.ve, env)
		if c.want == "" && err != nil || c.want != "" && (err == nil || err.Error() != c.want) {
			t.Errorf("%s %% %s: %v, want %q", c.ve.Left.Col, c.ve.Right.Col, err, c.want)
		}
	}
}

func TestAModuloOfAFloatIsLeftAloneWhereTheEngineHasNoTypes(t *testing.T) {
	if err := moduloClash(bin("%", col("f"), col("i")), &Env{}); err != nil {
		t.Errorf("an env with no types: %v, want none", err)
	}
	if err := moduloClash(bin("%", col("f"), col("i")), nil); err != nil {
		t.Errorf("no env: %v, want none", err)
	}
	lit := bin("%", &tds.ValueExpr{Kind: tds.ValLit, Lit: float64(1000)}, &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(7)})
	if err := moduloClash(lit, &Env{}); err != nil {
		t.Errorf("a float literal in an env with no types: %v, want none", err)
	}
	env := &Env{plans: &typePlans{}}
	if err := moduloClash(lit, env); err == nil {
		t.Errorf("a float literal in an env with types: no error")
	}
}

func TestAFloatOperationWithANonFiniteOperandIsLeftAlone(t *testing.T) {
	ve := bin("+", col("f"), col("f"))
	for _, c := range []struct{ l, r float64 }{{math.Inf(1), 1}, {1, math.Inf(-1)}, {math.NaN(), 1}, {math.Inf(1), math.Inf(1)}} {
		out, ok, err := floatArithmetic(ve, c.l, c.r, floatEnv())
		if !ok || err != nil {
			t.Errorf("%v + %v: ok %v, error %v", c.l, c.r, ok, err)
		}
		if f, isF := out.(float64); !isF || (!math.IsInf(f, 0) && !math.IsNaN(f)) {
			t.Errorf("%v + %v = %v, want it left as it was", c.l, c.r, out)
		}
	}
}

func TestAFloatFunctionWithANonFiniteArgumentIsLeftAlone(t *testing.T) {
	for _, name := range []string{"EXP", "SQUARE", "POWER", "LOG", "SQRT"} {
		if err := floatFuncError(name, []any{math.Inf(1), 2.0}, math.Inf(1)); err != nil {
			t.Errorf("%s of an infinity: %v, want none", name, err)
		}
		if err := floatFuncError(name, []any{math.NaN(), 2.0}, math.NaN()); err != nil {
			t.Errorf("%s of a NaN: %v, want none", name, err)
		}
	}
	if err := floatFuncError("EXP", []any{1.0}, 2.5); err != nil {
		t.Errorf("a finite result: %v", err)
	}
	if err := floatFuncError("ABS", []any{1.0}, math.Inf(1)); err != nil {
		t.Errorf("a function with no float rule: %v", err)
	}
}

func TestAFloatSumOfANonFiniteCellIsLeftAlone(t *testing.T) {
	idx := map[string]int{"x": 0}
	rows := [][]any{{math.Inf(1)}, {1.0}}
	out, err := computeAgg(tds.AggSum, "x", "", idx, rows, false, false, false, collNone, 0)
	if err != nil {
		t.Fatalf("sum with an infinity: %v", err)
	}
	if f, ok := out.(float64); !ok || !math.IsInf(f, 1) {
		t.Errorf("sum with an infinity = %v, want +Inf", out)
	}
	_, err = computeAgg(tds.AggSum, "x", "", idx, [][]any{{math.MaxFloat64}, {math.MaxFloat64}}, false, false, false, collNone, 0)
	var num interface{ SQLNumber() int }
	if err == nil || !errors.As(err, &num) || num.SQLNumber() != 8115 {
		t.Errorf("sum past a double: %v, want Msg 8115", err)
	}
}
