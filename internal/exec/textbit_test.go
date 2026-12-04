// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func tbText(s string) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: s} }
func tbInt(n int64) *tds.ValueExpr   { return &tds.ValueExpr{Kind: tds.ValLit, Lit: n} }
func tbNull() *tds.ValueExpr         { return &tds.ValueExpr{Kind: tds.ValLit} }
func tbCast(name string, v *tds.ValueExpr) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValCast, Cast: name, CastLen: 5, CastPrec: 5, CastScale: 2, Left: v}
}
func tbArith(op string, l, r *tds.ValueExpr) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValBinary, Op: op, Left: l, Right: r}
}

func tbEnv() *Env {
	env := &Env{}
	env.srcTypes(nil, nil)
	return env
}

func TestAPairOfBitsAndTextsIsRefusedFromTheirTypesAlone(t *testing.T) {
	bit := func() *tds.ValueExpr { return tbCast("BIT", tbInt(1)) }
	for _, c := range []struct {
		name string
		ve   *tds.ValueExpr
		want int
	}{
		{"bit plus bit", tbArith("+", bit(), bit()), 402},
		{"bit times bit", tbArith("*", bit(), bit()), 8117},
		{"bit minus text", tbArith("-", bit(), tbText("7")), 402},
		{"text over bit", tbArith("/", tbText("7"), bit()), 8117},
		{"bit plus NULL", tbArith("+", bit(), tbNull()), 402},
		{"NULL times bit", tbArith("*", tbNull(), bit()), 402},
		{"text minus text", tbArith("-", tbText("7"), tbText("7")), 402},
		{"text times text", tbArith("*", tbText("7"), tbText("7")), 8117},
		{"text minus NULL", tbArith("-", tbText("7"), tbNull()), 402},
		{"NULL over text", tbArith("/", tbNull(), tbText("7")), 402},
		{"text plus text", tbArith("+", tbText("7"), tbText("7")), 0},
		{"text plus NULL", tbArith("+", tbText("7"), tbNull()), 0},
		{"NULL minus NULL", tbArith("-", tbNull(), tbNull()), 0},
		{"bit plus int", tbArith("+", bit(), tbInt(1)), 0},
		{"text plus int", tbArith("+", tbText("7"), tbInt(1)), 0},
		{"int over NULL", tbArith("/", tbInt(1), tbNull()), 0},
	} {
		err := arithClash(c.ve, tbEnv())
		var sqlErr *sqlError
		got := 0
		if errors.As(err, &sqlErr) {
			got = sqlErr.number
		}
		if got != c.want {
			t.Errorf("%s: error %d (%v), want %d", c.name, got, err, c.want)
		}
	}
	if err := arithClash(tbArith("-", tbText("7"), tbText("7")), &Env{}); err != nil {
		t.Errorf("an evaluator that knows no types refused a pair: %v", err)
	}
}

func TestABitOrATextBesideANumberIsCastToTheNumbersType(t *testing.T) {
	for _, c := range []struct {
		name   string
		ve     *tds.ValueExpr
		side   func(*tds.ValueExpr) *tds.ValueExpr
		cast   string
		prec   int
		scale  int
		wantID bool
	}{
		{"text plus int", tbArith("+", tbText("7"), tbInt(5)), func(v *tds.ValueExpr) *tds.ValueExpr { return v.Left }, "INT", 0, 0, false},
		{"int minus text", tbArith("-", tbInt(5), tbText("7")), func(v *tds.ValueExpr) *tds.ValueExpr { return v.Right }, "INT", 0, 0, false},
		{"bit plus decimal", tbArith("+", tbCast("BIT", tbInt(1)), tbCast("DECIMAL", tbInt(5))), func(v *tds.ValueExpr) *tds.ValueExpr { return v.Left }, "DECIMAL", 5, 2, false},
		{"text plus real", tbArith("+", tbText("7"), tbCast("REAL", tbInt(5))), func(v *tds.ValueExpr) *tds.ValueExpr { return v.Left }, "REAL", 0, 0, false},
		{"text plus decimal is read where the digits are worked out", tbArith("+", tbText("7"), tbCast("DECIMAL", tbInt(5))), nil, "", 0, 0, true},
		{"text plus text", tbArith("+", tbText("7"), tbText("7")), nil, "", 0, 0, true},
		{"bit plus bit", tbArith("+", tbCast("BIT", tbInt(1)), tbCast("BIT", tbInt(1))), nil, "", 0, 0, true},
		{"int plus int", tbArith("+", tbInt(1), tbInt(2)), nil, "", 0, 0, true},
	} {
		got := arithCast(c.ve, tbEnv())
		if c.wantID {
			if got != c.ve {
				t.Errorf("%s: rewritten, want the expression itself", c.name)
			}
			continue
		}
		side := c.side(got)
		if got == c.ve || side.Kind != tds.ValCast || side.Cast != c.cast || side.CastPrec != c.prec || side.CastScale != c.scale {
			t.Errorf("%s: side %+v, want a CAST to %s(%d,%d)", c.name, side, c.cast, c.prec, c.scale)
		}
	}
	ve := tbArith("+", tbText("7"), tbInt(5))
	if got := arithCast(ve, nil); got == ve {
		t.Errorf("a constant expression was not read without an evaluator")
	}
	col := tbArith("+", &tds.ValueExpr{Kind: tds.ValCol, Col: "x"}, tbInt(5))
	if got := arithCast(col, &Env{}); got != col {
		t.Errorf("a column of unknown type was read as text")
	}
	if exprType(tbArith("+", tbText("7"), tbInt(5)), nil, nil).Kind != types.Int32 {
		t.Errorf("a text plus an int is not an int")
	}
}
