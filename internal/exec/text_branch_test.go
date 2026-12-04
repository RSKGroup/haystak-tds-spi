// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func bigInt(n int64) *big.Int { return big.NewInt(n) }

func textLit(s string) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: s} }

func funcOf(name string, args ...*tds.ValueExpr) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValFunc, Func: name, Args: args}
}

func sqlNumber(err error) int {
	var n interface{ SQLNumber() int }
	if errors.As(err, &n) {
		return n.SQLNumber()
	}
	return 0
}

func textEnv() *Env {
	return envOver([]catalog.Column{
		{Name: "t", Type: types.Type{Kind: types.String}},
		{Name: "n", Type: types.Type{Kind: types.String, Name: "nvarchar"}},
		{Name: "i", Type: types.Type{Kind: types.Int32}},
		{Name: "g", Type: types.Type{Kind: types.Int64}},
		{Name: "f", Type: types.Type{Kind: types.Float64}},
		{Name: "d", Type: types.Type{Kind: types.Decimal, Precision: 5, Scale: 2}},
		{Name: "b", Type: types.Type{Kind: types.Bool}},
	})
}

func TestATextChosenBesideANumberIsReadAsTheNumber(t *testing.T) {
	env := textEnv()
	cases := []struct {
		name    string
		ve      *tds.ValueExpr
		in      any
		want    any
		errNum  int
		errText string
	}{
		{"digits beside an int", caseOf(colOf("t"), colOf("i")), "5", int64(5), 0, ""},
		{"padded digits beside an int", caseOf(colOf("t"), colOf("i")), " 5 ", int64(5), 0, ""},
		{"empty beside an int", caseOf(colOf("t"), colOf("i")), "", int64(0), 0, ""},
		{"text beside an int", caseOf(colOf("t"), colOf("i")), "a", nil, 245, "Conversion failed when converting the varchar value 'a' to data type int."},
		{"a point beside an int", caseOf(colOf("t"), colOf("i")), "2.5", nil, 245, "Conversion failed when converting the varchar value '2.5' to data type int."},
		{"past an int beside an int", caseOf(colOf("t"), colOf("i")), "99999999999", nil, 248, "The conversion of the varchar value '99999999999' overflowed an int column."},
		{"past an int beside a bigint", caseOf(colOf("t"), colOf("g")), "99999999999", int64(99999999999), 0, ""},
		{"text beside a bigint", caseOf(colOf("t"), colOf("g")), "a", nil, 8114, "Error converting data type varchar to bigint."},
		{"text beside a float", caseOf(colOf("t"), colOf("f")), "a", nil, 8114, "Error converting data type varchar to float."},
		{"a point beside a float", caseOf(colOf("t"), colOf("f")), "2.5", 2.5, 0, ""},
		{"an exponent beside a float", caseOf(colOf("t"), colOf("f")), "1e2", 100.0, 0, ""},
		{"past a double beside a float", caseOf(colOf("t"), colOf("f")), "1e400", nil, 8115, "Arithmetic overflow error converting expression to data type float."},
		{"text beside a decimal", caseOf(colOf("t"), colOf("d")), "a", nil, 8114, "Error converting data type varchar to numeric."},
		{"digits beside a decimal", caseOf(colOf("t"), colOf("d")), "2.5", sqlvalue.NewDecimal(bigInt(250), 5, 2), 0, ""},
		{"text beside a bit", caseOf(colOf("t"), colOf("b")), "a", nil, 245, "Conversion failed when converting the varchar value 'a' to data type bit."},
		{"digits beside a bit", caseOf(colOf("t"), colOf("b")), "5", true, 0, ""},
		{"true beside a bit", caseOf(colOf("t"), colOf("b")), "true", true, 0, ""},
		{"zero beside a bit", caseOf(colOf("t"), colOf("b")), "0", false, 0, ""},
		{"an nvarchar beside an int", caseOf(colOf("n"), colOf("i")), "a", nil, 245, "Conversion failed when converting the nvarchar value 'a' to data type int."},
		{"an nvarchar beside a bigint", caseOf(colOf("n"), colOf("g")), "a", nil, 8114, "Error converting data type nvarchar to bigint."},
		{"an nvarchar and a varchar beside an int", caseOf(colOf("n"), colOf("t"), colOf("i")), "a", nil, 245, "Conversion failed when converting the varchar value 'a' to data type int."},
		{"a string function beside an int", caseOf(funcOf("UPPER", colOf("t")), colOf("i")), "a", nil, 245, "Conversion failed when converting the varchar value 'a' to data type int."},
		{"digits of a string function beside an int", caseOf(funcOf("LTRIM", colOf("t")), colOf("i")), " 12", int64(12), 0, ""},
		{"a sum of texts beside an int", caseOf(&tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: colOf("t"), Right: textLit("2")}, colOf("i")), "12", int64(12), 0, ""},
		{"a sum of a text and an int is no text", caseOf(&tds.ValueExpr{Kind: tds.ValBinary, Op: "+", Left: colOf("t"), Right: colOf("i")}, colOf("g")), int64(7), int64(7), 0, ""},
		{"a text literal beside an int", caseOf(textLit("a"), colOf("i")), "a", nil, 245, "Conversion failed when converting the varchar value 'a' to data type int."},
		{"a COALESCE of a text and an int", funcOf("COALESCE", colOf("t"), colOf("i")), "a", nil, 245, "Conversion failed when converting the varchar value 'a' to data type int."},
		{"an ISNULL of an int and a text", funcOf("ISNULL", colOf("i"), colOf("t")), "a", nil, 245, "Conversion failed when converting the varchar value 'a' to data type int."},
		{"an ISNULL of a bigint and a text", funcOf("ISNULL", colOf("g"), colOf("t")), "a", nil, 8114, "Error converting data type varchar to bigint."},
		{"an ISNULL of an int and a text past an int", funcOf("ISNULL", colOf("i"), colOf("t")), "99999999999", nil, 248, "The conversion of the varchar value '99999999999' overflowed an int column."},
		{"a CHOOSE of a text and an int", funcOf("CHOOSE", colOf("i"), colOf("t"), colOf("i")), "a", nil, 245, "Conversion failed when converting the varchar value 'a' to data type int."},
	}
	for _, c := range cases {
		got, err := env.chosen(nil, nil, c.ve, c.in, nil)
		if c.errNum != 0 {
			if sqlNumber(err) != c.errNum || err.Error() != c.errText {
				t.Errorf("%s: got %#v, %v; want Msg %d %s", c.name, got, err, c.errNum, c.errText)
			}
			continue
		}
		if err != nil || !sameValue(got, c.want) {
			t.Errorf("%s: got %#v, %v; want %#v", c.name, got, err, c.want)
		}
	}
}

func sameValue(a, b any) bool {
	if da, ok := a.(sqlvalue.Decimal); ok {
		db, ok := b.(sqlvalue.Decimal)
		return ok && da.String() == db.String() && da.Scale() == db.Scale()
	}
	return a == b
}

func TestATextBesideTextOrNoNumberIsNotRead(t *testing.T) {
	env := textEnv()
	for name, ve := range map[string]*tds.ValueExpr{
		"two texts":                 caseOf(colOf("t"), colOf("n")),
		"a text and a NULL":         caseOf(colOf("t"), &tds.ValueExpr{Kind: tds.ValLit}),
		"a text and a function":     caseOf(colOf("t"), funcOf("UPPER", colOf("t"))),
		"an ISNULL of a text first": funcOf("ISNULL", colOf("t"), colOf("i")),
	} {
		if got, err := env.chosen(nil, nil, ve, "a", nil); err != nil || got != "a" {
			t.Errorf("%s: got %#v, %v; want a left as it was", name, got, err)
		}
	}
}

func TestAChooseIsTypedByItsChoicesAndNotItsIndex(t *testing.T) {
	env := textEnv()
	cases := []struct {
		name string
		ve   *tds.ValueExpr
		kind types.Kind
		ok   bool
	}{
		{"an int and a bigint", funcOf("CHOOSE", colOf("f"), colOf("i"), colOf("g")), types.Int64, true},
		{"an index of a float over ints", funcOf("CHOOSE", colOf("f"), colOf("i"), colOf("i")), types.Int32, true},
		{"a float choice", funcOf("CHOOSE", colOf("i"), colOf("i"), colOf("f")), types.Float64, true},
		{"a decimal and an int", funcOf("CHOOSE", colOf("i"), colOf("d"), colOf("i")), types.Decimal, true},
		{"a text and an int", funcOf("CHOOSE", colOf("i"), colOf("t"), colOf("i")), types.Int32, true},
		{"two texts", funcOf("CHOOSE", colOf("i"), colOf("t"), colOf("t")), 0, false},
	}
	for _, c := range cases {
		typ, _, ok := env.resultType(c.ve)
		if ok != c.ok || (ok && typ.Kind != c.kind) {
			t.Errorf("%s: typed %+v %v, want kind %v %v", c.name, typ, ok, c.kind, c.ok)
		}
	}
	if got := branchesOf(funcOf("CHOOSE", colOf("i"), colOf("t"))); len(got) != 1 || got[0].Col != "t" {
		t.Errorf("a CHOOSE has %d branches, want only its choices", len(got))
	}
}

func TestAChooseReadsItsIndexAsAnInt(t *testing.T) {
	env := textEnv()
	choose := func(index *tds.ValueExpr) *tds.ValueExpr {
		return funcOf("CHOOSE", index, wholeLit(10), wholeLit(20))
	}
	date := typedLit(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), types.Type{Kind: types.Time, Name: "date"})
	datetime := typedLit(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), types.Type{Kind: types.Time, Name: "datetime"})
	cases := []struct {
		name    string
		index   *tds.ValueExpr
		want    any
		errNum  int
		errText string
	}{
		{"text", textLit("2"), int64(20), 0, ""},
		{"padded text", textLit(" 2 "), int64(20), 0, ""},
		{"empty text", textLit(""), nil, 0, ""},
		{"text that is no number", textLit("x"), nil, 245, "Conversion failed when converting the varchar value 'x' to data type int."},
		{"text that a function wrote", funcOf("UPPER", textLit("x")), nil, 245, "Conversion failed when converting the varchar value 'X' to data type int."},
		{"text with a point", textLit("1.5"), nil, 245, "Conversion failed when converting the varchar value '1.5' to data type int."},
		{"text past an int", textLit("99999999999"), nil, 248, "The conversion of the varchar value '99999999999' overflowed an int column."},
		{"an nvarchar column that is no number", colOf("n"), nil, 245, "Conversion failed when converting the nvarchar value 'x' to data type int."},
		{"a bigint past an int", wholeLit(5000000000), nil, 8115, "Arithmetic overflow error converting expression to data type int."},
		{"a decimal is cut", &tds.ValueExpr{Kind: tds.ValLit, Lit: sqlvalue.NewDecimal(bigInt(290), 3, 2)}, int64(20), 0, ""},
		{"a float is cut", &tds.ValueExpr{Kind: tds.ValLit, Lit: 1.99}, int64(10), 0, ""},
		{"a float past an int", &tds.ValueExpr{Kind: tds.ValLit, Lit: 1e10}, nil, 232, "Arithmetic overflow error for type int, value = 10000000000.000000."},
		{"a date", date, nil, 206, "Operand type clash: date is incompatible with int"},
		{"a datetime", datetime, nil, 257, "Implicit conversion from data type datetime to int is not allowed. Use the CONVERT function to run this query."},
		{"a NULL", &tds.ValueExpr{Kind: tds.ValLit}, nil, 0, ""},
	}
	for _, c := range cases {
		row := []any{"x", "x", nil, nil, nil, nil, nil}
		idx := map[string]int{"t": 0, "n": 1}
		got, err := evalValue(idx, row, choose(c.index), env)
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

func TestACharacterCastIsTheDigitOfABit(t *testing.T) {
	for in, want := range map[bool]string{true: "1", false: "0"} {
		if got := convertValue(in, "VARCHAR", 5, sqlvalue.NoStyle); got != want {
			t.Errorf("%v as varchar is %#v, want %q", in, got, want)
		}
	}
}
