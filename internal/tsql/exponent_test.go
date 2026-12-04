// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

func tokenTexts(t *testing.T, sql string) string {
	t.Helper()
	toks, err := lex(sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	var out []string
	for _, tk := range toks {
		if tk.kind != tEOF {
			out = append(out, tk.text)
		}
	}
	return strings.Join(out, "|")
}

// A number with an exponent is one token; an e that starts a name after a number is a name.
func TestANumberWithAnExponentIsOneToken(t *testing.T) {
	for sql, want := range map[string]string{
		"SELECT 1.5e0":                 "SELECT|1.5e0",
		"SELECT 1e3 AS a":              "SELECT|1e3|AS|a",
		"SELECT 1E-2":                  "SELECT|1E-2",
		"SELECT 2e+2":                  "SELECT|2e+2",
		"SELECT 0.5E1":                 "SELECT|0.5E1",
		"SELECT 1.e3":                  "SELECT|1.e3",
		"SELECT 1e03":                  "SELECT|1e03",
		"SELECT 3e2+1":                 "SELECT|3e2|+|1",
		"SELECT 1e":                    "SELECT|1|e",
		"SELECT 1 e":                   "SELECT|1|e",
		"SELECT 1e+":                   "SELECT|1|e|+",
		"SELECT 1e-":                   "SELECT|1|e|-",
		"SELECT 1e+x":                  "SELECT|1|e|+|x",
		"SELECT 1 e2":                  "SELECT|1|e2",
		"SELECT 5else":                 "SELECT|5|else",
		"SELECT 5 ELSE 6":              "SELECT|5|ELSE|6",
		"SELECT 1e3e":                  "SELECT|1e3|e",
		"SELECT 0x1e3":                 "SELECT|0x1e3",
		"SELECT 0x1E":                  "SELECT|0x1E",
		"SELECT 12":                    "SELECT|12",
		"SELECT 12.5":                  "SELECT|12.5",
		"SELECT a1e3 FROM t":           "SELECT|a1e3|FROM|t",
		"SELECT 1e3e3":                 "SELECT|1e3|e3",
		"SELECT 9223372036854775808e0": "SELECT|9223372036854775808e0",
	} {
		if got := tokenTexts(t, sql); got != want {
			t.Errorf("%s: tokens %s, want %s", sql, got, want)
		}
	}
}

func TestAnExponentLiteralIsAFloatNotADecimalOrAnInt(t *testing.T) {
	for sql, want := range map[string]float64{
		"SELECT 1.5e0": 1.5, "SELECT 1e3": 1000, "SELECT 1E-2": 0.01, "SELECT 2e+2": 200, "SELECT 1.e3": 1000, "SELECT 9223372036854775808e0": 9.223372036854775808e18, "SELECT 1e-400": 0,
	} {
		ve := selectLiteral(t, sql)
		got, isFloat := ve.Lit.(float64)
		if !isFloat || got != want || ve.Dec != nil {
			t.Errorf("%s: Lit %T %v Dec %v, want the float %v and no decimal", sql, ve.Lit, ve.Lit, ve.Dec, want)
		}
	}
}

func TestAnExponentLiteralPastADoubleIsError168(t *testing.T) {
	for sql, text := range map[string]string{
		"SELECT 1e309": "1e309", "SELECT -9e999": "9e999", "SELECT 1 + 1.5E400": "1.5E400", "SELECT x FROM t WHERE x IN (1e309)": "1e309",
	} {
		_, err := Parse(sql)
		var num interface{ SQLNumber() int }
		want := "The floating point value '" + text + "' is out of the range of computer representation (8 bytes)."
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 168 || err.Error() != want {
			t.Errorf("%s: error %v, want Msg 168 %s", sql, err, want)
		}
	}
}

// A point followed by a digit starts a number, unless a name comes before it: t.5 is a name, a point and a number.
func TestANumberMayStartWithAPoint(t *testing.T) {
	for sql, want := range map[string]string{
		"SELECT .5":                  "SELECT|.5",
		"SELECT .5e1":                "SELECT|.5e1",
		"SELECT .5E-1 AS a":          "SELECT|.5E-1|AS|a",
		"SELECT -.5":                 "SELECT|-|.5",
		"SELECT 1+.5":                "SELECT|1|+|.5",
		"SELECT (.25)":               "SELECT|(|.25|)",
		"SELECT x FROM t WHERE x=.5": "SELECT|x|FROM|t|WHERE|x|=|.5",
		"SELECT a,.5":                "SELECT|a|,|.5",
		"SELECT a.b":                 "SELECT|a|.|b",
		"SELECT [a].b":               "SELECT|a|.|b",
		"SELECT .5e":                 "SELECT|.5|e",
		"SELECT .a":                  "SELECT|.|a",
		"SELECT .":                   "SELECT|.",
		"SELECT a.5":                 "SELECT|a|.|5",
		"SELECT 1.5":                 "SELECT|1.5",
		"SELECT .5.3":                "SELECT|.5|.3",
	} {
		if got := tokenTexts(t, sql); got != want {
			t.Errorf("%s: tokens %s, want %s", sql, got, want)
		}
	}
}

func TestANumberThatStartsWithAPointIsADecimalOrAFloat(t *testing.T) {
	for sql, want := range map[string]string{
		"SELECT .5":    "numeric(1) 0.5",
		"SELECT .50":   "numeric(2) 0.50",
		"SELECT .0":    "numeric(1) 0.0",
		"SELECT .5e1":  "float 5",
		"SELECT .5E-1": "float 0.05",
		"SELECT -.5":   "numeric(1) -0.5",
	} {
		ve := selectLiteral(t, sql)
		got := "float " + strings.TrimRight(strings.TrimRight(strconv.FormatFloat(floatOf(ve.Lit), 'f', -1, 64), "0"), ".")
		if ve.Dec != nil {
			got = "numeric(" + strconv.Itoa(ve.Dec.Precision()) + ") " + ve.Dec.String()
		}
		if got != want {
			t.Errorf("%s: %s, want %s", sql, got, want)
		}
	}
}

func floatOf(v any) float64 {
	f, _ := v.(float64)
	return f
}

func TestAPointWithNoDigitAfterItIsNotANumber(t *testing.T) {
	for sql, kind := range map[string]tokKind{"SELECT .a": tDot, "SELECT a.b": tDot, "SELECT a.5": tDot, "SELECT .": tDot} {
		toks, err := lex(sql)
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		found := false
		for _, tk := range toks {
			if tk.text == "." {
				found = true
				if tk.kind != kind {
					t.Errorf("%s: the point is token kind %v, want %v", sql, tk.kind, kind)
				}
			}
		}
		if !found {
			t.Errorf("%s: no point token", sql)
		}
	}
}
