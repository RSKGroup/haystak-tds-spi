// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package crmath

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

func ulps(a, b float64) float64 {
	if a == b {
		return 0
	}
	return math.Abs(a-b) / math.Abs(math.Nextafter(b, math.Inf(1))-b)
}

// The answers of SQL Server 2022 (testdata/oracle.json: the function, its arguments as written and its result as CONVERT style 3 writes it): the results of LOG, LOG10, POWER and ATN2 are the nearest double in every row; the others agree for eight rows in ten and no row is farther than a bit, SQL Server's library not rounding every result it answers to the nearest.
func TestResultsAreTheAnswersOfSQLServer(t *testing.T) {
	raw, err := os.ReadFile("testdata/oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	one := map[string]func(float64) float64{"SIN": Sin, "COS": Cos, "TAN": Tan, "ASIN": Asin, "ACOS": Acos, "ATAN": Atan, "EXP": Exp, "LOG": Log, "LOG10": Log10,
		"COT": func(x float64) float64 { return Cos(x) / Sin(x) }}
	exact := map[string]bool{"LOG": true, "LOG10": true, "POWER": true, "ATN2": true}
	same, total := map[string]int{}, map[string]int{}
	for _, r := range rows {
		name := r[0].(string)
		var a []float64
		for _, x := range r[1].([]any) {
			f, err := strconv.ParseFloat(x.(string), 64)
			if err != nil {
				t.Fatal(err)
			}
			a = append(a, f)
		}
		want, err := strconv.ParseFloat(strings.TrimSpace(r[2].(string)), 64)
		if err != nil {
			t.Fatal(err)
		}
		var got float64
		switch name {
		case "POWER":
			got = Pow(a[0], a[1])
		case "ATN2":
			got = Atan2(a[0], a[1])
		default:
			got = one[name](a[0])
		}
		total[name]++
		if got == want {
			same[name]++
		}
		if u := ulps(got, want); u > 2 {
			t.Errorf("%s%v = %v, SQL Server answers %v (%.1f bits apart)", name, a, got, want, u)
		}
		if exact[name] && got != want {
			t.Errorf("%s%v = %v, SQL Server answers %v", name, a, got, want)
		}
	}
	for name, n := range total {
		if same[name]*10 < n*8 {
			t.Errorf("%s: %d of %d rows are SQL Server's answer, want eight in ten", name, same[name], n)
		}
	}
}

func TestExactResultsAreExact(t *testing.T) {
	for _, c := range []struct {
		name      string
		got, want float64
	}{
		{"Pow(2,10)", Pow(2, 10), 1024},
		{"Pow(10,2)", Pow(10, 2), 100},
		{"Pow(3,4)", Pow(3, 4), 81},
		{"Pow(-2,3)", Pow(-2, 3), -8},
		{"Pow(-2,2)", Pow(-2, 2), 4},
		{"Pow(2,-1)", Pow(2, -1), 0.5},
		{"Pow(4,0.5)", Pow(4, 0.5), 2},
		{"Pow(2,0.5)", Pow(2, 0.5), math.Sqrt2},
		{"Log10(1000)", Log10(1000), 3},
		{"Log10(0.001)", Log10(0.001), -3},
		{"Log10(1e15)", Log10(1e15), 15},
		{"Log(e)", Log(math.E), 1},
		{"Exp(1)", Exp(1), math.E},
		{"Sin(pi)", Sin(math.Pi), 1.2246467991473532e-16},
		{"Cos(pi/2)", Cos(math.Pi / 2), 6.123233995736766e-17},
		{"Tan(pi/4)", Tan(math.Pi / 4), 0.9999999999999999},
		{"Asin(1)", Asin(1), math.Pi / 2},
		{"Asin(-1)", Asin(-1), -math.Pi / 2},
		{"Acos(1)", Acos(1), 0},
		{"Acos(-1)", Acos(-1), math.Pi},
		{"Acos(0.5)", Acos(0.5), 1.0471975511965979},
		{"Atan(1)", Atan(1), math.Pi / 4},
		{"Atan(-1)", Atan(-1), -math.Pi / 4},
		{"Atan2(1,1)", Atan2(1, 1), math.Pi / 4},
		{"Atan2(1,-1)", Atan2(1, -1), 3 * math.Pi / 4},
		{"Atan2(-1,-1)", Atan2(-1, -1), -3 * math.Pi / 4},
		{"Atan2(-1,1)", Atan2(-1, 1), -math.Pi / 4},
		{"Atan(1e200)", Atan(1e200), math.Pi / 2},
		{"Atan(-1e200)", Atan(-1e200), -math.Pi / 2},
	} {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestWhatThePackageDoesNotCoverIsAnsweredByTheMathPackage(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	same := func(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }
	for _, c := range []struct {
		name      string
		got, want float64
	}{
		{"Sin(nan)", Sin(nan), math.Sin(nan)},
		{"Sin(inf)", Sin(inf), math.Sin(inf)},
		{"Sin(0)", Sin(0), 0},
		{"Sin(1e300)", Sin(1e300), math.Sin(1e300)},
		{"Cos(0)", Cos(0), 1},
		{"Cos(inf)", Cos(inf), math.Cos(inf)},
		{"Tan(0)", Tan(0), 0},
		{"Asin(2)", Asin(2), math.Asin(2)},
		{"Asin(0)", Asin(0), 0},
		{"Acos(2)", Acos(2), math.Acos(2)},
		{"Atan(0)", Atan(0), 0},
		{"Atan(inf)", Atan(inf), math.Pi / 2},
		{"Atan2(0,1)", Atan2(0, 1), 0},
		{"Atan2(0,-1)", Atan2(0, -1), math.Pi},
		{"Atan2(1,0)", Atan2(1, 0), math.Pi / 2},
		{"Atan2(-1,0)", Atan2(-1, 0), -math.Pi / 2},
		{"Exp(0)", Exp(0), 1},
		{"Exp(800)", Exp(800), math.Exp(800)},
		{"Exp(-800)", Exp(-800), math.Exp(-800)},
		{"Exp(1e300)", Exp(1e300), inf},
		{"Exp(-1e300)", Exp(-1e300), 0},
		{"Exp(710)", Exp(710), inf},
		{"Exp(-746)", Exp(-746), 0},
		{"Exp(1e-200)", Exp(1e-200), 1},
		{"Sin(-0)", Sin(math.Copysign(0, -1)), math.Copysign(0, -1)},
		{"Sin(1e-200)", Sin(1e-200), 1e-200},
		{"Cos(1e-200)", Cos(1e-200), 1},
		{"Tan(1e-200)", Tan(1e-200), 1e-200},
		{"Atan(1e-200)", Atan(1e-200), 1e-200},
		{"Asin(1e-200)", Asin(1e-200), 1e-200},
		{"Acos(1e-200)", Acos(1e-200), math.Pi / 2},
		{"Pow(1e-200,2)", Pow(1e-200, 2), 0},
		{"Pow(1e-200,0.5)", Pow(1e-200, 0.5), 1e-100},
		{"Pow(1e200,0.5)", Pow(1e200, 0.5), 1e100},
		{"Pow(1e300,2)", Pow(1e300, 2), inf},
		{"Exp(nan)", Exp(nan), nan},
		{"Log(0)", Log(0), math.Log(0)},
		{"Log(-1)", Log(-1), math.Log(-1)},
		{"Log(1)", Log(1), 0},
		{"Log10(0)", Log10(0), math.Log10(0)},
		{"Log10(-1)", Log10(-1), math.Log10(-1)},
		{"Pow(0,0)", Pow(0, 0), 1},
		{"Pow(0,2)", Pow(0, 2), 0},
		{"Pow(2,0)", Pow(2, 0), 1},
		{"Pow(-2,0.5)", Pow(-2, 0.5), math.Pow(-2, 0.5)},
		{"Pow(10,400)", Pow(10, 400), inf},
		{"Pow(-10,401)", Pow(-10, 401), math.Inf(-1)},
		{"Pow(10,-400)", Pow(10, -400), 0},
	} {
		if !same(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}
