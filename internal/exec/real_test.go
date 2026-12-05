// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var (
	realT  = types.Type{Kind: types.Float64, Name: "real", Nullable: true}
	floatT = types.Type{Kind: types.Float64}
)

func TestRealArithmeticIsARealBesideEveryTypeButAFloat(t *testing.T) {
	for _, c := range []struct {
		name string
		l, r types.Type
		want bool
	}{
		{"real real", realT, realT, true},
		{"real int", realT, types.Type{Kind: types.Int32}, true},
		{"int real", types.Type{Kind: types.Int64}, realT, true},
		{"real decimal", realT, types.Type{Kind: types.Decimal, Precision: 5, Scale: 2}, true},
		{"real money", realT, types.Type{Kind: types.Decimal, Precision: 19, Scale: 4, Name: "money"}, true},
		{"real float", realT, floatT, false},
		{"float real", floatT, realT, false},
		{"int int", types.Type{Kind: types.Int32}, types.Type{Kind: types.Int32}, false},
		{"float float", floatT, floatT, false},
	} {
		if got := realArithmetic(c.l, c.r); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRealRowsHoldsEachRealCellAsItsFloat32WithoutWritingTheBackendRows(t *testing.T) {
	cols := []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int64}}, {Name: "level", Type: realT}, {Name: "ratio", Type: floatT}}
	data := [][]any{{int64(1), 0.1, 0.1}, {int64(2), float64(float32(0.5)), 0.5}, {int64(3), nil, nil}, {int64(4), math.Inf(1), 1.0}, {int64(5), 1e39, 1.0}}
	got := RealCells(cols, data)
	if got[0][1] != float64(float32(0.1)) || got[0][2] != 0.1 {
		t.Errorf("row 1 = %v, want the real as its float32 and the float as it was", got[0])
	}
	if data[0][1] != 0.1 {
		t.Errorf("the backend row was written: %v", data[0])
	}
	if &got[1][0] != &data[1][0] {
		t.Errorf("a row whose real is already a float32 was copied")
	}
	if got[2][1] != nil {
		t.Errorf("a NULL real = %v, want NULL", got[2][1])
	}
	if f, ok := got[3][1].(float64); !ok || !math.IsInf(f, 1) {
		t.Errorf("an infinity = %v, want it kept", got[3][1])
	}
	if got[4][1] != 1e39 {
		t.Errorf("a double past a real = %v, want it left as it was", got[4][1])
	}
	if same := RealCells([]catalog.Column{{Name: "x", Type: floatT}}, data); &same[0] != &data[0] {
		t.Errorf("rows with no real column were copied")
	}
}

func TestARealAsTextIsSixDigitsInTheStyleOfTheCLibrary(t *testing.T) {
	r := func(f float64) float64 { return float64(float32(f)) }
	for _, c := range []struct {
		name  string
		v     float64
		style int
		want  string
		ok    bool
	}{
		{"a tenth", r(0.1), 0, "0.1", true},
		{"no style is style 0", r(1234.5678), -1, "1234.57", true},
		{"seven digits are rounded to six", r(123456.789), 0, "123457", true},
		{"eight digits go scientific", r(1234567.89), 0, "1.23457e+006", true},
		{"a small number goes scientific", r(0.000012345678), 0, "1.23457e-005", true},
		{"a denormal", r(1e-45), 0, "1.4013e-045", true},
		{"zero", 0, 0, "0", true},
		{"a negative", r(-0.5), 0, "-0.5", true},
		{"style 1", r(1234.5678), 1, "1.2345677e+003", true},
		{"style 126 is style 1", r(1234.5678), 126, "1.2345677e+003", true},
		{"style 2", r(1234.5678), 2, "1.234567749023438e+003", true},
		{"style 3", r(1234.5678), 3, "1.2345677490234375e+003", true},
		{"a style it does not know is style 0", r(1234.5678), 4, "1234.57", true},
		{"a style of 100 is style 0", r(1234.5678), 100, "1234.57", true},
		{"not a number", math.NaN(), 0, "", false},
		{"an infinity", math.Inf(1), 0, "", false},
	} {
		got, ok := realText(c.v, c.style, true)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: %q %v, want %q %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestAFloatAsTextIsSixDigitsAndStyle126IsStyle2(t *testing.T) {
	for _, c := range []struct {
		name  string
		v     float64
		style int
		want  string
	}{
		{"six digits", 1234.5678, 0, "1234.57"},
		{"no style is style 0", 1234.5678, -1, "1234.57"},
		{"a big float goes scientific", 1e10, 0, "1e+010"},
		{"a small float goes scientific", 1e-5, 0, "1e-005"},
		{"a three-digit exponent", 1e100, 0, "1e+100"},
		{"style 1", 1234.5678, 1, "1.2345678e+003"},
		{"style 2", 1234.5678, 2, "1.234567800000000e+003"},
		{"style 3", 1234.5678, 3, "1.2345678000000000e+003"},
		{"style 126 is style 2", 1234.5678, 126, "1.234567800000000e+003"},
		{"a style it does not know is style 0", 123456.789, 121, "123457"},
	} {
		got, ok := realText(c.v, c.style, false)
		if got != c.want || !ok {
			t.Errorf("%s: %q %v, want %q", c.name, got, ok, c.want)
		}
	}
}

func TestARealAsADecimalIsTheExactValueOfItsFloat32(t *testing.T) {
	f := float64(float32(0.1))
	got, ok := realDecimal(f, 38, 20).(sqlvalue.Decimal)
	if !ok || got.String() != "0.10000000149011611938" {
		t.Errorf("0.1 as decimal(38,20) = %v, want 0.10000000149011611938", got)
	}
	if realDecimal(f, 3, 2) == nil {
		t.Errorf("0.1 as decimal(3,2) did not fit, want 0.10")
	}
	if realDecimal(float64(float32(1234.5678)), 5, 2) != nil {
		t.Errorf("1234.5678 as decimal(5,2) = a value, want none")
	}
	if realDecimal(math.NaN(), 10, 2) != nil || realDecimal(math.Inf(1), 10, 2) != nil {
		t.Errorf("a NaN or an infinity as a decimal = a value, want none")
	}
}

func TestARealBesideAnotherTypeInAComparisonIsConvertedToAReal(t *testing.T) {
	r := float64(float32(0.1))
	if got := realBeside(0.1, types.Type{Kind: types.Decimal, Precision: 3, Scale: 1}); got != r {
		t.Errorf("a decimal beside a real = %v, want %v", got, r)
	}
	if got := realBeside(0.1, floatT); got != 0.1 {
		t.Errorf("a float beside a real = %v, want it kept as the float", got)
	}
	if got := realBeside(int64(16777217), types.Type{Kind: types.Int64}); got != float64(16777216) {
		t.Errorf("a bigint beside a real = %v, want 16777216", got)
	}
	d, _ := sqlvalue.ParseDecimal("0.1")
	if got := realBeside(d, types.Type{Kind: types.Decimal}); got != r {
		t.Errorf("a decimal value beside a real = %v, want %v", got, r)
	}
	if got := realBeside("x", types.Type{Kind: types.String}); got != "x" {
		t.Errorf("a text beside a real = %v, want it kept", got)
	}
}

func floatFrameOver(fn string, vals ...any) (any, error) {
	a := &floatFrame{avg: fn == "AVG"}
	for _, v := range vals {
		if err := a.add(v); err != nil {
			return nil, err
		}
	}
	return a.result()
}

func TestAWindowSumOrAverageOfFloatsPastADoubleIsError8115(t *testing.T) {
	for _, fn := range []string{"SUM", "AVG"} {
		_, err := floatFrameOver(fn, 1e308, 1e308)
		if e, ok := err.(*sqlError); !ok || e.number != 8115 || e.msg != "Arithmetic overflow error converting expression to data type float." {
			t.Errorf("%s past a double: %v, want error 8115 naming float", fn, err)
		}
	}
	if v, err := floatFrameOver("SUM", math.Inf(1), 1.0); err != nil || !math.IsInf(v.(float64), 1) {
		t.Errorf("SUM of an infinity = %v %v, want the infinity", v, err)
	}
	if v, err := floatFrameOver("SUM", 1e308, nil); err != nil || v != 1e308 {
		t.Errorf("SUM of one float = %v %v, want 1e308", v, err)
	}
	if v, err := floatFrameOver("AVG", nil, nil); err != nil || v != nil {
		t.Errorf("AVG of NULLs = %v %v, want NULL", v, err)
	}
}
