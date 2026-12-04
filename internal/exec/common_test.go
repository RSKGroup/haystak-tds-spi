// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func caseOf(results ...*tds.ValueExpr) *tds.ValueExpr {
	ve := &tds.ValueExpr{Kind: tds.ValCase}
	for _, r := range results[:len(results)-1] {
		ve.Whens = append(ve.Whens, tds.CaseWhen{Cond: &tds.Expr{}, Result: r})
	}
	ve.Else = results[len(results)-1]
	return ve
}

func colOf(name string) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValCol, Col: name} }

func wholeLit(n int64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: n} }

func envOver(cols []catalog.Column) *Env {
	e := &Env{}
	e.srcTypes(cols, indexCols(cols))
	return e
}

func TestAColumnThatDeclaresNoDigitsIsNotTypedAsADecimal(t *testing.T) {
	cols := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.Decimal}}, {Name: "y", Type: types.Type{Kind: types.Decimal, Precision: 10, Scale: 2}}}
	env := envOver(cols)
	if typ, _, ok := env.resultType(caseOf(colOf("x"), wholeLit(0))); ok {
		t.Errorf("a decimal with no digits beside 0 is typed %+v, want untyped", typ)
	}
	if typ, _, ok := env.resultType(caseOf(colOf("y"), wholeLit(0))); !ok || typ.Kind != types.Decimal || typ.Precision != 10 || typ.Scale != 2 {
		t.Errorf("a decimal(10,2) beside 0 is typed %+v %v, want decimal(10,2)", typ, ok)
	}
}

func TestABitBesideADecimalIsNotTypedAndBesideWholeNumbersIsTheWidest(t *testing.T) {
	cols := []catalog.Column{
		{Name: "b", Type: types.Type{Kind: types.Bool}},
		{Name: "d", Type: types.Type{Kind: types.Decimal, Precision: 1, Scale: 1}},
		{Name: "s", Type: types.Type{Kind: types.Int16}},
		{Name: "i", Type: types.Type{Kind: types.Int32}},
		{Name: "g", Type: types.Type{Kind: types.Int64}},
		{Name: "f", Type: types.Type{Kind: types.Float64}},
	}
	env := envOver(cols)
	cases := []struct {
		name string
		ve   *tds.ValueExpr
		kind types.Kind
		ok   bool
	}{
		{"bit beside a decimal", caseOf(colOf("b"), colOf("d")), 0, false},
		{"bit beside a float", caseOf(colOf("b"), colOf("f")), 0, false},
		{"bit beside a bit", caseOf(colOf("b"), colOf("b")), types.Bool, true},
		{"bit beside a smallint", caseOf(colOf("b"), colOf("s")), types.Int16, true},
		{"smallint beside an int", caseOf(colOf("s"), colOf("i")), types.Int32, true},
		{"int beside a bigint", caseOf(colOf("i"), colOf("g")), types.Int64, true},
		{"bigint beside an int", caseOf(colOf("g"), colOf("i")), types.Int64, true},
		{"a float beside a decimal", caseOf(colOf("f"), colOf("d")), types.Float64, true},
		{"a decimal beside a float", caseOf(colOf("d"), colOf("f")), types.Float64, true},
		{"a text beside an int", caseOf(&tds.ValueExpr{Kind: tds.ValLit, Lit: "a"}, colOf("i")), types.Int32, true},
		{"a text beside a text", caseOf(&tds.ValueExpr{Kind: tds.ValLit, Lit: "a"}, &tds.ValueExpr{Kind: tds.ValLit, Lit: "b"}), 0, false},
		{"a text beside a NULL", caseOf(&tds.ValueExpr{Kind: tds.ValLit, Lit: "a"}, &tds.ValueExpr{Kind: tds.ValLit}), 0, false},
		{"only NULLs", caseOf(&tds.ValueExpr{Kind: tds.ValLit}, &tds.ValueExpr{Kind: tds.ValLit}), 0, false},
	}
	for _, c := range cases {
		typ, _, ok := env.resultType(c.ve)
		if ok != c.ok || (ok && typ.Kind != c.kind) {
			t.Errorf("%s: typed %+v %v, want kind %v %v", c.name, typ, ok, c.kind, c.ok)
		}
	}
}

func TestACaseOverNoTypesLeavesTheValueAsItWas(t *testing.T) {
	var env *Env
	if v, err := env.chosen(nil, nil, caseOf(wholeLit(1), wholeLit(2)), int64(1), nil); err != nil || v != int64(1) {
		t.Errorf("a nil env converted: %v %v", v, err)
	}
	if v, err := (&Env{}).chosen(nil, nil, caseOf(wholeLit(1), wholeLit(2)), "x", nil); err != nil || v != "x" {
		t.Errorf("an env with no columns converted: %v %v", v, err)
	}
}

// A bit that is chosen beside whole numbers is read as the whole number it is.
func TestABitChosenBesideAnIntIsAWholeNumber(t *testing.T) {
	cols := []catalog.Column{{Name: "b", Type: types.Type{Kind: types.Bool}}, {Name: "i", Type: types.Type{Kind: types.Int32}}}
	env := envOver(cols)
	ve := caseOf(colOf("b"), colOf("i"))
	for in, want := range map[any]int64{true: 1, false: 0} {
		got, err := env.chosen(nil, nil, ve, in, nil)
		if n, ok := got.(int64); err != nil || !ok || n != want {
			t.Errorf("%v chosen is %#v (%v), want int64(%d)", in, got, err, want)
		}
	}
}

func TestResultTypeIsSafeForManyRows(t *testing.T) {
	cols := []catalog.Column{{Name: "p", Type: types.Type{Kind: types.Decimal, Precision: 10, Scale: 2}}}
	env := envOver(cols)
	ve := caseOf(colOf("p"), wholeLit(0))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if typ, _, ok := env.resultType(ve); !ok || typ.Scale != 2 {
					t.Errorf("typed %+v %v", typ, ok)
					return
				}
			}
		}()
	}
	wg.Wait()
}
