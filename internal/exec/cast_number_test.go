// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"strings"
	"testing"
	"time"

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
		{Name: "y", Type: types.Type{Kind: types.Int8}},
	})
}

func castRun(ve *tds.ValueExpr, row []any) (any, error) {
	idx := map[string]int{"t": 0, "n": 1, "s": 2, "i": 3, "g": 4, "y": 5}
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

func TestACastToSmallintOrTinyintRaisesAsSQLServerDoes(t *testing.T) {
	dec := func(s string) any { d, _ := sqlvalue.DecimalOf(s, 20, 2); return d }
	flt := func(f float64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: f} }
	decLit := func(s string) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: dec(s)} }
	row := func(i int, v any) []any {
		r := make([]any, 6)
		r[i] = v
		return r
	}
	over := func(name string, n string) string {
		return "Arithmetic overflow error for data type " + name + ", value = " + n + "."
	}
	expr := func(name string) string {
		return "Arithmetic overflow error converting expression to data type " + name + "."
	}
	cases := []struct {
		name    string
		target  string
		left    *tds.ValueExpr
		row     []any
		want    any
		errNum  int
		errText string
	}{
		{"an int past a tinyint", "TINYINT", colOf("i"), row(3, int64(300)), nil, 220, over("tinyint", "300")},
		{"an int under a tinyint", "TINYINT", colOf("i"), row(3, int64(-1)), nil, 220, over("tinyint", "-1")},
		{"the tinyint maximum", "TINYINT", colOf("i"), row(3, int64(255)), int64(255), 0, ""},
		{"one past the tinyint maximum", "TINYINT", colOf("i"), row(3, int64(256)), nil, 220, over("tinyint", "256")},
		{"the tinyint minimum", "TINYINT", colOf("i"), row(3, int64(0)), int64(0), 0, ""},
		{"a smallint past a tinyint", "TINYINT", colOf("s"), row(2, int64(300)), nil, 220, over("tinyint", "300")},
		{"a tinyint to a tinyint", "TINYINT", colOf("y"), row(5, int64(200)), int64(200), 0, ""},
		{"a tinyint to a smallint", "SMALLINT", colOf("y"), row(5, int64(200)), int64(200), 0, ""},
		{"a bigint past a tinyint", "TINYINT", colOf("g"), row(4, int64(300)), nil, 8115, expr("tinyint")},
		{"a bigint past a smallint", "SMALLINT", colOf("g"), row(4, int64(70000)), nil, 8115, expr("smallint")},
		{"an int past a smallint", "SMALLINT", colOf("i"), row(3, int64(70000)), nil, 220, over("smallint", "70000")},
		{"the smallint maximum", "SMALLINT", colOf("i"), row(3, int64(32767)), int64(32767), 0, ""},
		{"one past the smallint maximum", "SMALLINT", colOf("i"), row(3, int64(32768)), nil, 220, over("smallint", "32768")},
		{"the smallint minimum", "SMALLINT", colOf("i"), row(3, int64(-32768)), int64(-32768), 0, ""},
		{"one under the smallint minimum", "SMALLINT", colOf("i"), row(3, int64(-32769)), nil, 220, over("smallint", "-32769")},
		{"a numeric literal past a smallint", "SMALLINT", wholeLit(3000000000), nil, nil, 8115, expr("smallint")},
		{"an int literal past a smallint", "SMALLINT", wholeLit(70000), nil, nil, 220, over("smallint", "70000")},
		{"a decimal past a tinyint", "TINYINT", decLit("300.70"), nil, nil, 8115, expr("tinyint")},
		{"a decimal under a tinyint", "TINYINT", decLit("-1.00"), nil, nil, 8115, expr("tinyint")},
		{"a decimal cut toward zero", "TINYINT", decLit("255.90"), nil, int64(255), 0, ""},
		{"a negative decimal under one", "TINYINT", decLit("-0.90"), nil, int64(0), 0, ""},
		{"a decimal past a smallint", "SMALLINT", decLit("32768.10"), nil, nil, 8115, expr("smallint")},
		{"a float past a tinyint", "TINYINT", flt(300.5), nil, nil, 232, "Arithmetic overflow error for type tinyint, value = 300.500000."},
		{"a float under a tinyint", "TINYINT", flt(-256.5), nil, nil, 232, "Arithmetic overflow error for type tinyint, value = -256.500000."},
		{"a float cut toward zero", "TINYINT", flt(255.9), nil, int64(255), 0, ""},
		{"a small negative float", "TINYINT", flt(-0.5), nil, int64(0), 0, ""},
		{"a float past a smallint", "SMALLINT", flt(32768.1), nil, nil, 232, "Arithmetic overflow error for type smallint, value = 32768.100000."},
		{"a float under a smallint", "SMALLINT", flt(-32769.5), nil, nil, 232, "Arithmetic overflow error for type smallint, value = -32769.500000."},
		{"the smallint minimum as a float", "SMALLINT", flt(-32768.5), nil, int64(-32768), 0, ""},
		{"a text", "TINYINT", colOf("t"), row(0, " 200 "), int64(200), 0, ""},
		{"an empty text", "SMALLINT", colOf("t"), row(0, ""), int64(0), 0, ""},
		{"a text past a tinyint", "TINYINT", colOf("t"), row(0, "300"), nil, 244, "The conversion of the varchar value '300' overflowed an INT1 column. Use a larger integer column."},
		{"a negative text for a tinyint", "TINYINT", colOf("t"), row(0, "-1"), nil, 244, "The conversion of the varchar value '-1' overflowed an INT1 column. Use a larger integer column."},
		{"a text past a smallint", "SMALLINT", colOf("t"), row(0, "40000"), nil, 244, "The conversion of the varchar value '40000' overflowed an INT2 column. Use a larger integer column."},
		{"a text that is no number for a smallint", "SMALLINT", colOf("t"), row(0, "abc"), nil, 245, "Conversion failed when converting the varchar value 'abc' to data type smallint."},
		{"an nvarchar that is no number for a tinyint", "TINYINT", colOf("n"), row(1, "abc"), nil, 245, "Conversion failed when converting the nvarchar value 'abc' to data type tinyint."},
		{"an nvarchar past a tinyint", "TINYINT", colOf("n"), row(1, "300"), nil, 244, "The conversion of the nvarchar value '300' overflowed an INT1 column. Use a larger integer column."},
		{"a bit", "TINYINT", &tds.ValueExpr{Kind: tds.ValLit, Lit: true}, nil, int64(1), 0, ""},
	}
	for _, c := range cases {
		ve := castOf(c.target, c.left)
		got, err := castRun(ve, c.row)
		if c.errNum != 0 {
			if sqlNumber(err) != c.errNum || err.Error() != c.errText {
				t.Errorf("%s: got %#v, %v; want Msg %d %s", c.name, got, err, c.errNum, c.errText)
			}
			ve.Try = true
			if got, err := castRun(ve, c.row); err != nil || got != nil {
				t.Errorf("%s: a TRY_CAST is %#v, %v; want NULL", c.name, got, err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %#v, %v; want %#v", c.name, got, err, c.want)
		}
	}
}

func TestACastToSmallintOrTinyintIsTypedAsOne(t *testing.T) {
	for target, want := range map[string]types.Kind{"INT": types.Int32, "SMALLINT": types.Int16, "TINYINT": types.Int8} {
		if got := castEnv().typeOf(castOf(target, textLit("5"))).Kind; got != want {
			t.Errorf("CAST AS %s is typed %v, want %v", target, got, want)
		}
	}
}

func TestAnIsnullOfASmallintOrTinyintRaisesWhereItsReplacementDoesNotFit(t *testing.T) {
	flt := func(f float64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: f} }
	row := func(i int, v any) []any {
		r := make([]any, 6)
		r[i] = v
		return r
	}
	cases := []struct {
		name    string
		ve      *tds.ValueExpr
		row     []any
		want    any
		errNum  int
		errText string
	}{
		{"an int literal past a tinyint", funcOf("ISNULL", colOf("y"), wholeLit(300)), nil, nil, 220, "Arithmetic overflow error for data type tinyint, value = 300."},
		{"a negative int literal for a tinyint", funcOf("ISNULL", colOf("y"), wholeLit(-1)), nil, nil, 220, "Arithmetic overflow error for data type tinyint, value = -1."},
		{"an int literal that fits a tinyint", funcOf("ISNULL", colOf("y"), wholeLit(255)), nil, int64(255), 0, ""},
		{"an int literal past a smallint", funcOf("ISNULL", colOf("s"), wholeLit(40000)), nil, nil, 220, "Arithmetic overflow error for data type smallint, value = 40000."},
		{"an int column past a smallint", funcOf("ISNULL", colOf("s"), colOf("i")), row(3, int64(40000)), nil, 220, "Arithmetic overflow error for data type smallint, value = 40000."},
		{"a bigint past a smallint", funcOf("ISNULL", colOf("s"), colOf("g")), row(4, int64(40000)), nil, 8115, "Arithmetic overflow error converting expression to data type smallint."},
		{"a bigint past a tinyint", funcOf("ISNULL", colOf("y"), colOf("g")), row(4, int64(300)), nil, 8115, "Arithmetic overflow error converting expression to data type tinyint."},
		{"a numeric literal past a smallint", funcOf("ISNULL", colOf("s"), wholeLit(3000000000)), nil, nil, 8115, "Arithmetic overflow error converting expression to data type smallint."},
		{"a float past a smallint", funcOf("ISNULL", colOf("s"), flt(40000.5)), nil, nil, 232, "Arithmetic overflow error for type smallint, value = 40000.500000."},
		{"a float past a tinyint", funcOf("ISNULL", colOf("y"), flt(-1.5)), nil, nil, 232, "Arithmetic overflow error for type tinyint, value = -1.500000."},
		{"an int literal one past a tinyint", funcOf("ISNULL", colOf("y"), wholeLit(256)), nil, nil, 220, "Arithmetic overflow error for data type tinyint, value = 256."},
		{"an int literal one past a smallint", funcOf("ISNULL", colOf("s"), wholeLit(32768)), nil, nil, 220, "Arithmetic overflow error for data type smallint, value = 32768."},
		{"an int literal at the smallint minimum", funcOf("ISNULL", colOf("s"), wholeLit(-32768)), nil, int64(-32768), 0, ""},
		{"an int literal one under the smallint minimum", funcOf("ISNULL", colOf("s"), wholeLit(-32769)), nil, nil, 220, "Arithmetic overflow error for data type smallint, value = -32769."},
		{"a float one past a tinyint", funcOf("ISNULL", colOf("y"), flt(256.5)), nil, nil, 232, "Arithmetic overflow error for type tinyint, value = 256.500000."},
		{"a float cut to the tinyint minimum", funcOf("ISNULL", colOf("y"), flt(0.5)), nil, int64(0), 0, ""},
		{"a float cut to the smallint minimum", funcOf("ISNULL", colOf("s"), flt(-32768.5)), nil, int64(-32768), 0, ""},
		{"a float cut to the smallint maximum", funcOf("ISNULL", colOf("s"), flt(32767.9)), nil, int64(32767), 0, ""},
		{"a float one past a smallint", funcOf("ISNULL", colOf("s"), flt(32768.5)), nil, nil, 232, "Arithmetic overflow error for type smallint, value = 32768.500000."},
		{"a smallint that is not NULL", funcOf("ISNULL", colOf("s"), wholeLit(40000)), row(2, int64(7)), int64(7), 0, ""},
	}
	for _, c := range cases {
		if c.row == nil {
			c.row = make([]any, 6)
		}
		got, err := castRun(c.ve, c.row)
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

func TestACastToBigintReadsItsValueAsSQLServerDoes(t *testing.T) {
	dec := func(s string, p, sc int) *tds.ValueExpr {
		d, _ := sqlvalue.DecimalOf(s, p, sc)
		return &tds.ValueExpr{Kind: tds.ValLit, Lit: d}
	}
	flt := func(f float64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: f} }
	row := func(i int, v any) []any {
		r := make([]any, 6)
		r[i] = v
		return r
	}
	const past = "Arithmetic overflow error converting expression to data type bigint."
	cases := []struct {
		name    string
		left    *tds.ValueExpr
		row     []any
		want    any
		errNum  int
		errText string
	}{
		{"a padded text", colOf("t"), row(0, " 12 "), int64(12), 0, ""},
		{"an empty text", colOf("t"), row(0, ""), int64(0), 0, ""},
		{"a text past an int", colOf("t"), row(0, "2147483648"), int64(2147483648), 0, ""},
		{"the bigint maximum text", colOf("t"), row(0, "9223372036854775807"), int64(9223372036854775807), 0, ""},
		{"the bigint minimum text", colOf("t"), row(0, "-9223372036854775808"), int64(-9223372036854775808), 0, ""},
		{"a text that is no number", colOf("t"), row(0, "abc"), nil, 8114, "Error converting data type varchar to bigint."},
		{"an nvarchar that is no number", colOf("n"), row(1, "abc"), nil, 8114, "Error converting data type nvarchar to bigint."},
		{"a text with a point", colOf("t"), row(0, "12.5"), nil, 8114, "Error converting data type varchar to bigint."},
		{"a text past a bigint", colOf("t"), row(0, "9223372036854775808"), nil, 8115, past},
		{"a text under a bigint", colOf("t"), row(0, "-9223372036854775809"), nil, 8115, past},
		{"a bigint", colOf("g"), row(4, int64(5)), int64(5), 0, ""},
		{"a bit", &tds.ValueExpr{Kind: tds.ValLit, Lit: true}, nil, int64(1), 0, ""},
		{"a decimal cut toward zero", dec("-300.70", 20, 2), nil, int64(-300), 0, ""},
		{"a decimal just under the maximum", dec("9223372036854775807.9", 25, 1), nil, int64(9223372036854775807), 0, ""},
		{"a decimal past the maximum", dec("9223372036854775808.0", 25, 1), nil, nil, 8115, past},
		{"a decimal under the minimum", dec("-9223372036854775809.0", 25, 1), nil, nil, 8115, past},
		{"a float cut toward zero", flt(-2.5), nil, int64(-2), 0, ""},
		{"a float past a bigint is 8115, not 232", flt(1e19), nil, nil, 8115, past},
		{"the float 2 to the 63", flt(9.2233720368547758e18), nil, nil, 8115, past},
		{"the float minus 2 to the 63", flt(-9.2233720368547758e18), nil, int64(-9223372036854775808), 0, ""},
		{"a float under a bigint", flt(-9.3e18), nil, nil, 8115, past},
	}
	for _, c := range cases {
		ve := castOf("BIGINT", c.left)
		got, err := castRun(ve, c.row)
		if c.errNum != 0 {
			if sqlNumber(err) != c.errNum || err.Error() != c.errText {
				t.Errorf("%s: got %#v, %v; want Msg %d %s", c.name, got, err, c.errNum, c.errText)
			}
			ve.Try = true
			if got, err := castRun(ve, c.row); err != nil || got != nil {
				t.Errorf("%s: a TRY_CAST is %#v, %v; want NULL", c.name, got, err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %#v, %v; want %#v", c.name, got, err, c.want)
		}
	}
}

func TestAnIsnullOfABigintRaises8115WhereAFloatReplacementDoesNotFit(t *testing.T) {
	flt := func(f float64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: f} }
	row := make([]any, 6)
	if _, err := castRun(funcOf("ISNULL", colOf("g"), flt(1e19)), row); sqlNumber(err) != 8115 || err.Error() != "Arithmetic overflow error converting expression to data type bigint." {
		t.Errorf("a float past a bigint: %v; want Msg 8115", err)
	}
	if got, err := castRun(funcOf("ISNULL", colOf("g"), flt(1.5)), row); err != nil || got != int64(1) {
		t.Errorf("a float that fits: %#v, %v; want 1", got, err)
	}
	if _, err := castRun(funcOf("ISNULL", colOf("g"), flt(9.2233720368547758e18)), row); sqlNumber(err) != 8115 {
		t.Errorf("the float 2 to the 63: %v; want Msg 8115", err)
	}
	if _, err := castRun(funcOf("ISNULL", colOf("g"), flt(-9.3e18)), row); sqlNumber(err) != 8115 {
		t.Errorf("a float under a bigint: %v; want Msg 8115", err)
	}
	if got, err := castRun(funcOf("ISNULL", colOf("g"), flt(-9.2233720368547758e18)), row); err != nil || got != int64(-9223372036854775808) {
		t.Errorf("the float minus 2 to the 63: %#v, %v; want the bigint minimum", got, err)
	}
}

func TestACastToBitReadsItsValueAsSQLServerDoes(t *testing.T) {
	dec := func(s string, p, sc int) *tds.ValueExpr {
		d, _ := sqlvalue.DecimalOf(s, p, sc)
		return &tds.ValueExpr{Kind: tds.ValLit, Lit: d}
	}
	flt := func(f float64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: f} }
	row := func(i int, v any) []any {
		r := make([]any, 6)
		r[i] = v
		return r
	}
	cases := []struct {
		name    string
		left    *tds.ValueExpr
		row     []any
		want    any
		errText string
	}{
		{"the text 1", colOf("t"), row(0, "1"), true, ""},
		{"the text 0", colOf("t"), row(0, "0"), false, ""},
		{"the text 2", colOf("t"), row(0, "2"), true, ""},
		{"a negative text", colOf("t"), row(0, "-1"), true, ""},
		{"a long text of digits", colOf("t"), row(0, "99999999999999999999"), true, ""},
		{"a text of zeros", colOf("t"), row(0, "000"), false, ""},
		{"the text true", colOf("t"), row(0, "true"), true, ""},
		{"the text FALSE padded", colOf("t"), row(0, " FALSE "), false, ""},
		{"an empty text", colOf("t"), row(0, ""), false, ""},
		{"a space", colOf("t"), row(0, " "), false, ""},
		{"a sign alone", colOf("t"), row(0, "-"), false, ""},
		{"a text that is no number", colOf("t"), row(0, "abc"), nil, "Conversion failed when converting the varchar value 'abc' to data type bit."},
		{"an nvarchar that is no number", colOf("n"), row(1, "abc"), nil, "Conversion failed when converting the nvarchar value 'abc' to data type bit."},
		{"a text with a point", colOf("t"), row(0, "0.5"), nil, "Conversion failed when converting the varchar value '0.5' to data type bit."},
		{"the text t", colOf("t"), row(0, "t"), nil, "Conversion failed when converting the varchar value 't' to data type bit."},
		{"a bit", &tds.ValueExpr{Kind: tds.ValLit, Lit: true}, nil, true, ""},
		{"a bit of 0", &tds.ValueExpr{Kind: tds.ValLit, Lit: false}, nil, false, ""},
		{"an int", colOf("i"), row(3, int64(5)), true, ""},
		{"an int of 0", colOf("i"), row(3, int64(0)), false, ""},
		{"a bigint", colOf("g"), row(4, int64(1<<40)), true, ""},
		{"a bigint of 0", colOf("g"), row(4, int64(0)), false, ""},
		{"a decimal under one", dec("0.0001", 10, 4), nil, true, ""},
		{"a decimal of zeros", dec("0.00", 10, 2), nil, false, ""},
		{"a negative decimal", dec("-0.50", 10, 2), nil, true, ""},
		{"a float", flt(2.5), nil, true, ""},
		{"a tiny float", flt(1e-300), nil, true, ""},
		{"a float of zero", flt(0), nil, false, ""},
		{"a negative float", flt(-2.5), nil, true, ""},
		{"an int the store reads as a Go int", colOf("i"), row(3, 7), true, ""},
		{"a Go int of 0", colOf("i"), row(3, 0), false, ""},
	}
	for _, c := range cases {
		ve := castOf("BIT", c.left)
		got, err := castRun(ve, c.row)
		if c.errText != "" {
			if sqlNumber(err) != 245 || err.Error() != c.errText {
				t.Errorf("%s: got %#v, %v; want Msg 245 %s", c.name, got, err, c.errText)
			}
			ve.Try = true
			if got, err := castRun(ve, c.row); err != nil || got != nil {
				t.Errorf("%s: a TRY_CAST is %#v, %v; want NULL", c.name, got, err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %#v, %v; want %#v", c.name, got, err, c.want)
		}
	}
}

func TestACastToFloatOrRealReadsItsValueAsSQLServerDoes(t *testing.T) {
	dec := func(s string, p, sc int) *tds.ValueExpr {
		d, _ := sqlvalue.DecimalOf(s, p, sc)
		return &tds.ValueExpr{Kind: tds.ValLit, Lit: d}
	}
	flt := func(f float64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: f} }
	row := func(i int, v any) []any {
		r := make([]any, 6)
		r[i] = v
		return r
	}
	cases := []struct {
		name    string
		target  string
		left    *tds.ValueExpr
		row     []any
		want    any
		errNum  int
		errText string
	}{
		{"a text", "FLOAT", colOf("t"), row(0, " 1.5 "), 1.5, 0, ""},
		{"an empty text", "FLOAT", colOf("t"), row(0, ""), float64(0), 0, ""},
		{"a text that is no number", "FLOAT", colOf("t"), row(0, "abc"), nil, 8114, "Error converting data type varchar to float."},
		{"an nvarchar that is no number", "FLOAT", colOf("n"), row(1, "abc"), nil, 8114, "Error converting data type nvarchar to float."},
		{"a text past a double", "FLOAT", colOf("t"), row(0, "1e400"), nil, 8115, "Arithmetic overflow error converting expression to data type float."},
		{"a bigint", "FLOAT", colOf("g"), row(4, int64(5)), float64(5), 0, ""},
		{"an int", "FLOAT", colOf("i"), row(3, int64(5)), float64(5), 0, ""},
		{"a Go int", "FLOAT", colOf("i"), row(3, 7), float64(7), 0, ""},
		{"a bit", "FLOAT", &tds.ValueExpr{Kind: tds.ValLit, Lit: true}, nil, float64(1), 0, ""},
		{"a decimal", "FLOAT", dec("1.50", 10, 2), nil, 1.5, 0, ""},
		{"a float", "FLOAT", flt(-2.5), nil, -2.5, 0, ""},
		{"a text for a real", "REAL", colOf("t"), row(0, "1.5"), 1.5, 0, ""},
		{"a text that is no number for a real", "REAL", colOf("t"), row(0, "abc"), nil, 8114, "Error converting data type varchar to real."},
		{"an nvarchar that is no number for a real", "REAL", colOf("n"), row(1, "abc"), nil, 8114, "Error converting data type nvarchar to real."},
		{"a text past a real", "REAL", colOf("t"), row(0, "3.5e38"), nil, 8115, "Arithmetic overflow error converting expression to data type real."},
		{"a float past a real", "REAL", flt(1e39), nil, nil, 232, "Arithmetic overflow error for type real, value = 999999999999999940000000000000000000000.000000."},
		{"a float just over the real maximum", "REAL", flt(3.40282357e38), nil, nil, 232, "Arithmetic overflow error for type real, value = 340282356999999980000000000000000000000.000000."},
		{"a negative float past a real", "REAL", flt(-3.40282357e38), nil, nil, 232, "Arithmetic overflow error for type real, value = -340282356999999980000000000000000000000.000000."},
		{"a float at the real maximum", "REAL", flt(3.4028235e38), nil, float64(float32(3.4028235e38)), 0, ""},
		{"a float under a real", "REAL", flt(1e-50), nil, float64(0), 0, ""},
		{"a float that is a real denormal", "REAL", flt(1e-40), nil, float64(float32(1e-40)), 0, ""},
		{"a float for a real is the float32 nearest", "REAL", flt(0.1), nil, float64(float32(0.1)), 0, ""},
		{"a float past a real is no error for a float", "FLOAT", flt(1e39), nil, 1e39, 0, ""},
		{"an infinity is no overflow of a real", "REAL", flt(math.Inf(1)), nil, math.Inf(1), 0, ""},
		{"a bigint for a real", "REAL", colOf("g"), row(4, int64(5)), float64(5), 0, ""},
		{"a decimal for a real", "REAL", dec("1.50", 10, 2), nil, 1.5, 0, ""},
	}
	for _, c := range cases {
		ve := castOf(c.target, c.left)
		got, err := castRun(ve, c.row)
		if c.errNum != 0 {
			if sqlNumber(err) != c.errNum || err.Error() != c.errText {
				t.Errorf("%s: got %#v, %v; want Msg %d %s", c.name, got, err, c.errNum, c.errText)
			}
			ve.Try = true
			if got, err := castRun(ve, c.row); err != nil || got != nil {
				t.Errorf("%s: a TRY_CAST is %#v, %v; want NULL", c.name, got, err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %#v, %v; want %#v", c.name, got, err, c.want)
		}
	}
}

func TestAnIsnullOfARealReadsATextReplacementAsAReal(t *testing.T) {
	env := envOver([]catalog.Column{{Name: "r", Type: types.Type{Kind: types.Float64, Name: "real"}}, {Name: "t", Type: types.Type{Kind: types.String}}})
	idx := map[string]int{"r": 0, "t": 1}
	_, err := evalValue(idx, []any{nil, "abc"}, funcOf("ISNULL", colOf("r"), colOf("t")), env)
	if sqlNumber(err) != 8114 || err.Error() != "Error converting data type varchar to real." {
		t.Errorf("a text beside a real: %v; want Msg 8114 naming real", err)
	}
}

func TestAFloatPastAWholeTypeIsWrittenWith17Digits(t *testing.T) {
	for _, c := range []struct {
		x    float64
		want string
	}{
		{1e10, "10000000000.000000"},
		{2147483648.1, "2147483648.100000"},
		{-2147483649.5, "-2147483649.500000"},
		{1e16, "10000000000000000.000000"},
		{1e17, "100000000000000000.000000"},
		{-1e17, "-100000000000000000.000000"},
		{123456789012345678, "123456789012345680.000000"},
		{100000000000000016, "100000000000000020.000000"},
		{1152921504606846976, "1152921504606847000.000000"},
		{-1152921504606846976, "-1152921504606847000.000000"},
		{9007199254740993, "9007199254740992.000000"},
		{1e23, "99999999999999992000000.000000"},
		{-1e23, "-99999999999999992000000.000000"},
		{1e39, "999999999999999940000000000000000000000.000000"},
		{1e300, "10000000000000001" + strings.Repeat("0", 284) + ".000000"},
		{123456789012.3456, "123456789012.345600"},
		{12345678901234.567, "12345678901234.566000"},
		{1234567890123456.7, "1234567890123456.700000"},
		{9999999999.123456789, "9999999999.123457"},
		{99999999999.123456789, "99999999999.123459"},
		{-12345678901234.567, "-12345678901234.566000"},
		{922337203685477.6, "922337203685477.620000"},
		{math.Inf(1), "+Inf"},
		{5000000000.0078125, "5000000000.007813"},
		{5000000000.0390625, "5000000000.039063"},
		{20000000000.0234375, "20000000000.023437"},
		{50000000000.0546875, "50000000000.054687"},
		{1234567890123456.25, "1234567890123456.200000"},
		{1234567890123456.75, "1234567890123456.700000"},
		{123456789012345.375, "123456789012345.370000"},
		{123456789012345.625, "123456789012345.620000"},
		{200000000000.0234375, "200000000000.023440"},
		{0.5, "0.500000"},
		{-2.5, "-2.500000"},
	} {
		if got := floatText(c.x); got != c.want {
			t.Errorf("%v is written %s, want %s", c.x, got, c.want)
		}
	}
}

func dateOf(target string, left *tds.ValueExpr) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValCast, Cast: target, Left: left, CastLen: 7}
}

func TestACastToADateTypeRaisesAsSQLServerDoes(t *testing.T) {
	dec := func(s string, p, sc int) *tds.ValueExpr {
		d, _ := sqlvalue.DecimalOf(s, p, sc)
		return &tds.ValueExpr{Kind: tds.ValLit, Lit: d}
	}
	flt := func(f float64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: f} }
	row := func(i int, v any) []any {
		r := make([]any, 6)
		r[i] = v
		return r
	}
	const (
		bad241 = "Conversion failed when converting date and/or time from character string."
		bad295 = "Conversion failed when converting character string to smalldatetime data type."
	)
	out := func(name, src string) string {
		return "The conversion of a " + src + " data type to a " + name + " data type resulted in an out-of-range value."
	}
	not := func(src, target string) string {
		return "Explicit conversion from data type " + src + " to " + target + " is not allowed."
	}
	cases := []struct {
		name    string
		target  string
		left    *tds.ValueExpr
		row     []any
		errNum  int
		errText string
	}{
		{"a text that is no date", "DATE", colOf("t"), row(0, "abc"), 241, bad241},
		{"the 30th of February", "DATE", colOf("t"), row(0, "2026-02-30"), 241, bad241},
		{"hour 25", "TIME", colOf("t"), row(0, "25:00:00"), 241, bad241},
		{"a text that is no date for a datetime2", "DATETIME2", colOf("t"), row(0, "abc"), 241, bad241},
		{"a text that is no date for a datetimeoffset", "DATETIMEOFFSET", colOf("t"), row(0, "abc"), 241, bad241},
		{"a text that is no date for a datetime", "DATETIME", colOf("t"), row(0, "abc"), 241, bad241},
		{"the 30th of February for a datetime", "DATETIME", colOf("t"), row(0, "2026-02-30"), 242, out("datetime", "varchar")},
		{"the 30th of February for an nvarchar datetime", "DATETIME", colOf("n"), row(1, "2026-02-30"), 242, out("datetime", "nvarchar")},
		{"a time of no hour for a datetime", "DATETIME", colOf("t"), row(0, "25:00:00"), 242, out("datetime", "varchar")},
		{"five fraction digits for a datetime", "DATETIME", colOf("t"), row(0, "2026-03-06 10:30:15.12345"), 241, bad241},
		{"a text before 1753", "DATETIME", colOf("t"), row(0, "1752-12-31"), 242, out("datetime", "varchar")},
		{"a text that rounds past 9999", "DATETIME", colOf("t"), row(0, "9999-12-31 23:59:59.999"), 242, out("datetime", "varchar")},
		{"a text that is no date for a smalldatetime", "SMALLDATETIME", colOf("t"), row(0, "abc"), 295, bad295},
		{"five fraction digits for a smalldatetime", "SMALLDATETIME", colOf("t"), row(0, "2026-03-06 10:30:15.12345"), 295, bad295},
		{"a text before 1753 in an nvarchar", "DATETIME", colOf("n"), row(1, "1752-12-31"), 242, out("datetime", "nvarchar")},
		{"a text before 1900 in an nvarchar for a smalldatetime", "SMALLDATETIME", colOf("n"), row(1, "1899-12-31"), 242, out("smalldatetime", "nvarchar")},
		{"a real for a date", "DATE", castOf("REAL", wholeLit(5)), nil, 529, not("real", "date")},
		{"an nvarchar that is no date for a smalldatetime", "SMALLDATETIME", colOf("n"), row(1, "abc"), 295, bad295},
		{"the 30th of February for a smalldatetime", "SMALLDATETIME", colOf("t"), row(0, "2026-02-30"), 242, out("smalldatetime", "varchar")},
		{"a text before 1900 for a smalldatetime", "SMALLDATETIME", colOf("t"), row(0, "1899-12-31"), 242, out("smalldatetime", "varchar")},
		{"a text past 2079-06-06 for a smalldatetime", "SMALLDATETIME", colOf("t"), row(0, "2079-06-07"), 242, out("smalldatetime", "varchar")},
		{"half a minute past the last smalldatetime", "SMALLDATETIME", colOf("t"), row(0, "2079-06-06 23:59:30"), 242, out("smalldatetime", "varchar")},
		{"an int for a date", "DATE", colOf("i"), row(3, int64(5)), 529, not("int", "date")},
		{"a smallint for a date", "DATE", colOf("s"), row(2, int64(5)), 529, not("smallint", "date")},
		{"a tinyint for a time", "TIME", colOf("y"), row(5, int64(5)), 529, not("tinyint", "time")},
		{"a bigint for a datetime2", "DATETIME2", colOf("g"), row(4, int64(5)), 529, not("bigint", "datetime2")},
		{"an int for a datetimeoffset", "DATETIMEOFFSET", colOf("i"), row(3, int64(5)), 529, not("int", "datetimeoffset")},
		{"a decimal literal for a date", "DATE", dec("5.50", 10, 2), nil, 529, not("numeric", "date")},
		{"a decimal for a date", "DATE", &tds.ValueExpr{Kind: tds.ValCast, Cast: "DECIMAL", CastPrec: 5, CastScale: 1, Left: dec("5.50", 10, 2)}, nil, 529, not("decimal", "date")},
		{"a float for a time", "TIME", flt(5.5), nil, 529, not("float", "time")},
		{"a bit for a date", "DATE", &tds.ValueExpr{Kind: tds.ValLit, Lit: true}, nil, 529, not("bit", "date")},
		{"a number past a datetime", "DATETIME", wholeLit(3000000), nil, 8115, "Arithmetic overflow error converting expression to data type datetime."},
		{"a number before a datetime", "DATETIME", wholeLit(-53691), nil, 8115, "Arithmetic overflow error converting expression to data type datetime."},
		{"a number past a smalldatetime", "SMALLDATETIME", wholeLit(100000), nil, 8115, "Arithmetic overflow error converting expression to data type smalldatetime."},
		{"a negative number for a smalldatetime", "SMALLDATETIME", wholeLit(-1), nil, 8115, "Arithmetic overflow error converting expression to data type smalldatetime."},
		{"a float past a datetime", "DATETIME", flt(1e300), nil, 8115, "Arithmetic overflow error converting expression to data type datetime."},
	}
	for _, c := range cases {
		ve := dateOf(c.target, c.left)
		got, err := castRun(ve, c.row)
		if sqlNumber(err) != c.errNum || err == nil || err.Error() != c.errText {
			t.Errorf("%s: got %#v, %v; want Msg %d %s", c.name, got, err, c.errNum, c.errText)
		}
		ve.Try = true
		got, err = castRun(ve, c.row)
		if c.errNum == 529 {
			if sqlNumber(err) != 529 {
				t.Errorf("%s: a TRY_CAST is %#v, %v; want Msg 529 still", c.name, got, err)
			}
			continue
		}
		if err != nil || got != nil {
			t.Errorf("%s: a TRY_CAST is %#v, %v; want NULL", c.name, got, err)
		}
	}
}

func TestACastToADateTypeReadsWhatSQLServerReads(t *testing.T) {
	flt := func(f float64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: f} }
	row := func(i int, v any) []any {
		r := make([]any, 6)
		r[i] = v
		return r
	}
	utc := func(y int, m time.Month, d, h, mi, s, ns int) time.Time {
		return time.Date(y, m, d, h, mi, s, ns, time.UTC)
	}
	cases := []struct {
		name   string
		target string
		left   *tds.ValueExpr
		row    []any
		want   time.Time
	}{
		{"an empty text for a date", "DATE", colOf("t"), row(0, ""), utc(1900, 1, 1, 0, 0, 0, 0)},
		{"a space for a datetime", "DATETIME", colOf("t"), row(0, " "), utc(1900, 1, 1, 0, 0, 0, 0)},
		{"the first day of 1753", "DATETIME", colOf("t"), row(0, "1753-01-01"), utc(1753, 1, 1, 0, 0, 0, 0)},
		{"the last smalldatetime second", "SMALLDATETIME", colOf("t"), row(0, "2079-06-06 23:59:29"), utc(2079, 6, 6, 23, 59, 0, 0)},
		{"a second that rounds into 1900", "SMALLDATETIME", colOf("t"), row(0, "1899-12-31 23:59:59"), utc(1900, 1, 1, 0, 0, 0, 0)},
		{"an int days past 1900", "DATETIME", wholeLit(5), nil, utc(1900, 1, 6, 0, 0, 0, 0)},
		{"a float with a fraction", "DATETIME", flt(5.5), nil, utc(1900, 1, 6, 12, 0, 0, 0)},
		{"a tiny fraction rounds to 1/300 second", "DATETIME", flt(0.00001), nil, utc(1900, 1, 1, 0, 0, 0, 863000000)},
		{"a bit", "DATETIME", &tds.ValueExpr{Kind: tds.ValLit, Lit: true}, nil, utc(1900, 1, 2, 0, 0, 0, 0)},
		{"the last day of 9999", "DATETIME", wholeLit(2958463), nil, utc(9999, 12, 31, 0, 0, 0, 0)},
		{"the first day of 1753 by its number", "DATETIME", wholeLit(-53690), nil, utc(1753, 1, 1, 0, 0, 0, 0)},
		{"a half day for a smalldatetime", "SMALLDATETIME", flt(41820.5), nil, utc(2014, 7, 2, 12, 0, 0, 0)},
	}
	for _, c := range cases {
		got, err := castRun(dateOf(c.target, c.left), c.row)
		tm, ok := got.(time.Time)
		if err != nil || !ok || !tm.Equal(c.want) {
			t.Errorf("%s: got %#v, %v; want %s", c.name, got, err, c.want)
		}
	}
}

func TestADateAndATimeAreNotConvertedToOneAnother(t *testing.T) {
	env := envOver([]catalog.Column{
		{Name: "d", Type: types.Type{Kind: types.Time, Name: "date"}},
		{Name: "tm", Type: types.Type{Kind: types.Time, Name: "time", Scale: 7, ScaleDeclared: true}},
		{Name: "dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
	})
	idx := map[string]int{"d": 0, "tm": 1, "dt": 2}
	cols := map[string]types.Type{"d": {Kind: types.Time, Name: "date"}, "tm": {Kind: types.Time, Name: "time", Scale: 7, ScaleDeclared: true}, "dt": {Kind: types.Time, Name: "datetime"}}
	env.colType = func(name string) (types.Type, bool) { t, ok := cols[name]; return t, ok }
	now := time.Date(2026, 3, 6, 10, 30, 0, 0, time.UTC)
	row := []any{now, now, now}
	for _, c := range []struct {
		col, target, text string
	}{
		{"d", "TIME", "Explicit conversion from data type date to time is not allowed."},
		{"tm", "DATE", "Explicit conversion from data type time to date is not allowed."},
	} {
		_, err := evalValue(idx, row, dateOf(c.target, colOf(c.col)), env)
		if sqlNumber(err) != 529 || err.Error() != c.text {
			t.Errorf("%s as %s: %v; want Msg 529 %s", c.col, c.target, err, c.text)
		}
	}
	for _, c := range []struct{ col, target string }{{"dt", "TIME"}, {"dt", "DATE"}, {"d", "DATETIME"}, {"tm", "DATETIME"}} {
		if got, err := evalValue(idx, row, dateOf(c.target, colOf(c.col)), env); err != nil || got == nil {
			t.Errorf("%s as %s: %v, %v; want a value", c.col, c.target, got, err)
		}
	}
}

func TestACastToUniqueidentifierRaisesAsSQLServerDoes(t *testing.T) {
	const bad = "Conversion failed when converting from a character string to uniqueidentifier."
	row := func(i int, v any) []any {
		r := make([]any, 6)
		r[i] = v
		return r
	}
	not := func(src string) string {
		return "Explicit conversion from data type " + src + " to uniqueidentifier is not allowed."
	}
	dec := &tds.ValueExpr{Kind: tds.ValLit, Lit: func() any { d, _ := sqlvalue.DecimalOf("5.50", 10, 2); return d }()}
	cases := []struct {
		name    string
		left    *tds.ValueExpr
		row     []any
		errNum  int
		errText string
	}{
		{"a text that is no GUID", colOf("t"), row(0, "abc"), 8169, bad},
		{"an empty text", colOf("t"), row(0, ""), 8169, bad},
		{"a text padded with spaces", colOf("t"), row(0, " F9BF2F19-A21A-47F8-9999-2F0DEECB6AFE "), 8169, bad},
		{"a nvarchar that is no GUID", colOf("n"), row(1, "abc"), 8169, bad},
		{"an int", colOf("i"), row(3, int64(5)), 529, not("int")},
		{"a Go int", colOf("i"), row(3, 5), 529, not("int")},
		{"a bigint", colOf("g"), row(4, int64(5)), 529, not("bigint")},
		{"a decimal literal", dec, nil, 529, not("numeric")},
		{"a float", &tds.ValueExpr{Kind: tds.ValLit, Lit: 5.5}, nil, 529, not("float")},
		{"a bit", &tds.ValueExpr{Kind: tds.ValLit, Lit: true}, nil, 529, not("bit")},
		{"a date", &tds.ValueExpr{Kind: tds.ValCast, Cast: "DATE", Left: textLit("2026-03-06")}, nil, 529, not("date")},
	}
	for _, c := range cases {
		ve := castOf("UNIQUEIDENTIFIER", c.left)
		got, err := castRun(ve, c.row)
		if sqlNumber(err) != c.errNum || err == nil || err.Error() != c.errText {
			t.Errorf("%s: got %#v, %v; want Msg %d %s", c.name, got, err, c.errNum, c.errText)
		}
		ve.Try = true
		got, err = castRun(ve, c.row)
		if c.errNum == 529 {
			if sqlNumber(err) != 529 {
				t.Errorf("%s: a TRY_CAST is %#v, %v; want Msg 529 still", c.name, got, err)
			}
			continue
		}
		if err != nil || got != nil {
			t.Errorf("%s: a TRY_CAST is %#v, %v; want NULL", c.name, got, err)
		}
	}
	for text, want := range map[string]string{
		"f9bf2f19-a21a-47f8-9999-2f0deecb6afe":   "F9BF2F19-A21A-47F8-9999-2F0DEECB6AFE",
		"{F9BF2F19-A21A-47F8-9999-2F0DEECB6AFE}": "F9BF2F19-A21A-47F8-9999-2F0DEECB6AFE",
		"F9BF2F19-A21A-47F8-9999-2F0DEECB6AFEXX": "F9BF2F19-A21A-47F8-9999-2F0DEECB6AFE",
	} {
		if got, err := castRun(castOf("UNIQUEIDENTIFIER", colOf("t")), row(0, text)); err != nil || got != want {
			t.Errorf("%s: got %#v, %v; want %s", text, got, err, want)
		}
	}
}
