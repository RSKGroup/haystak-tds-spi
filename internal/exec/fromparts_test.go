// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func fpInt(n int64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: n} }

func fpTime(scale *tds.ValueExpr) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValFunc, Func: "TIMEFROMPARTS", Args: []*tds.ValueExpr{fpInt(10), fpInt(5), fpInt(3), fpInt(0), scale}}
}

// The scale of a FROMPARTS function is an integer constant: a value a variable or a parameter binds is not one (10760), and a constant outside 0 to 7 is error 1002 with the line SQL Server gives it.
func TestAFromPartsScaleThatIsBoundIsError10760(t *testing.T) {
	env := &Env{}
	bound := &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(3), Bound: true}
	for _, c := range []struct {
		name   string
		scale  *tds.ValueExpr
		number int
	}{
		{"a literal", fpInt(3), 0},
		{"a bound value", bound, 10760},
		{"a sum that reads a bound value", &tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: fpInt(1), Right: bound}, 10760},
		{"a text", &tds.ValueExpr{Kind: tds.ValLit, Lit: "3"}, 10760},
		{"a column", &tds.ValueExpr{Kind: tds.ValCol, Col: "n"}, 10760},
		{"7", fpInt(7), 0},
		{"8", fpInt(8), 1002},
		{"-1", fpInt(-1), 1002},
	} {
		err := fromPartsClash(fpTime(c.scale), env)
		var n interface{ SQLNumber() int }
		got := 0
		if errors.As(err, &n) {
			got = n.SQLNumber()
		}
		if got != c.number {
			t.Errorf("%s: error %v, want %d", c.name, err, c.number)
		}
	}
}

// The scale of the type a FROMPARTS function builds is the constant it names, and 7 where it names none the engine can read.
func TestAFromPartsTypeTakesTheScaleItNames(t *testing.T) {
	for _, c := range []struct {
		name  string
		scale *tds.ValueExpr
		want  int
	}{
		{"a literal", fpInt(3), 3},
		{"zero", fpInt(0), 0},
		{"past 7", fpInt(9), 7},
		{"below 0", fpInt(-2), 7},
		{"a column", &tds.ValueExpr{Kind: tds.ValCol, Col: "n"}, 7},
	} {
		_, scale, ok := fromPartsType(fpTime(c.scale), nil)
		if !ok || scale != c.want {
			t.Errorf("%s: scale %d (%v), want %d", c.name, scale, ok, c.want)
		}
	}
}
