// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func castOf(target string, left *tds.ValueExpr) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValCast, Cast: target, Left: left}
}

func castEnv() *Env {
	return envOver([]catalog.Column{
		{Name: "t", Type: types.Type{Kind: types.String}},
		{Name: "n", Type: types.Type{Kind: types.String, Name: "nvarchar"}},
		{Name: "s", Type: types.Type{Kind: types.Int16}},
		{Name: "i", Type: types.Type{Kind: types.Int32}},
		{Name: "g", Type: types.Type{Kind: types.Int64}},
	})
}

func castRun(ve *tds.ValueExpr, row []any) (any, error) {
	idx := map[string]int{"t": 0, "n": 1, "s": 2, "i": 3, "g": 4}
	return evalValue(idx, row, ve, castEnv())
}

func TestACastToIntReadsItsValueAsSQLServerDoes(t *testing.T) {
	dec := func(s string) any { d, _ := sqlvalue.DecimalOf(s, 20, 2); return d }
	cases := []struct {
		name    string
		left    *tds.ValueExpr
		row     []any
		want    any
		errNum  int
		errText string
	}{
		{"a text", colOf("t"), []any{" 12 "}, int64(12), 0, ""},
		{"an empty text", colOf("t"), []any{""}, int64(0), 0, ""},
		{"a text that is no number", colOf("t"), []any{"abc"}, nil, 245, "Conversion failed when converting the varchar value 'abc' to data type int."},
		{"an nvarchar that is no number", colOf("n"), []any{nil, "abc"}, nil, 245, "Conversion failed when converting the nvarchar value 'abc' to data type int."},
		{"a text past an int", colOf("t"), []any{"99999999999"}, nil, 248, "The conversion of the varchar value '99999999999' overflowed an int column."},
		{"a bigint that fits", colOf("g"), []any{nil, nil, nil, nil, int64(5)}, int64(5), 0, ""},
		{"a bigint past an int", colOf("g"), []any{nil, nil, nil, nil, int64(3000000000)}, nil, 8115, "Arithmetic overflow error converting expression to data type int."},
		{"an int-typed value", colOf("i"), []any{nil, nil, nil, int64(7)}, int64(7), 0, ""},
		{"a bit", &tds.ValueExpr{Kind: tds.ValLit, Lit: true}, nil, int64(1), 0, ""},
		{"a decimal is cut toward zero", &tds.ValueExpr{Kind: tds.ValLit, Lit: dec("-300.70")}, nil, int64(-300), 0, ""},
		{"a decimal past an int", &tds.ValueExpr{Kind: tds.ValLit, Lit: dec("3000000000.50")}, nil, nil, 8115, "Arithmetic overflow error converting expression to data type int."},
		{"a float is cut toward zero", &tds.ValueExpr{Kind: tds.ValLit, Lit: -2.5}, nil, int64(-2), 0, ""},
		{"a float just under the maximum", &tds.ValueExpr{Kind: tds.ValLit, Lit: 2147483647.9}, nil, int64(2147483647), 0, ""},
		{"a float past an int", &tds.ValueExpr{Kind: tds.ValLit, Lit: 2147483648.1}, nil, nil, 232, "Arithmetic overflow error for type int, value = 2147483648.100000."},
		{"a decimal under an int", &tds.ValueExpr{Kind: tds.ValLit, Lit: dec("-3000000000.50")}, nil, nil, 8115, "Arithmetic overflow error converting expression to data type int."},
		{"a float under an int", &tds.ValueExpr{Kind: tds.ValLit, Lit: -2147483649.5}, nil, nil, 232, "Arithmetic overflow error for type int, value = -2147483649.500000."},
		{"the int minimum as a float", &tds.ValueExpr{Kind: tds.ValLit, Lit: -2147483648.5}, nil, int64(-2147483648), 0, ""},
	}
	for _, c := range cases {
		got, err := castRun(castOf("INT", c.left), c.row)
		if c.errNum != 0 {
			if sqlNumber(err) != c.errNum || err.Error() != c.errText {
				t.Errorf("%s: got %#v, %v; want Msg %d %s", c.name, got, err, c.errNum, c.errText)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %#v, %v; want %#v", c.name, got, err, c.want)
		}
	}
}

func TestATryCastToIntIsNullWhereACastRaises(t *testing.T) {
	for name, left := range map[string]*tds.ValueExpr{
		"a text that is no number": textLit("abc"),
		"a text past an int":       textLit("99999999999"),
		"a bigint past an int":     wholeLit(3000000000),
		"a float past an int":      {Kind: tds.ValLit, Lit: 1e10},
	} {
		ve := castOf("INT", left)
		if _, err := castRun(ve, nil); err == nil {
			t.Errorf("%s: a CAST did not raise", name)
		}
		ve.Try = true
		if got, err := castRun(ve, nil); err != nil || got != nil {
			t.Errorf("%s: a TRY_CAST is %#v, %v; want NULL", name, got, err)
		}
	}
}
