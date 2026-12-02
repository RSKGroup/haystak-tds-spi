// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"testing"
)

func decimalAnswer(t *testing.T, kind string, args []string) string {
	t.Helper()
	parse := func(s string) Decimal {
		d, ok := ParseDecimal(s)
		if !ok {
			t.Fatalf("ParseDecimal(%q) refused", s)
		}
		return d
	}
	var d Decimal
	var err error
	switch kind {
	case "arith":
		var ok bool
		if d, ok, err = Arith(args[0], parse(args[1]), parse(args[2])); !ok {
			t.Fatalf("Arith does not know %q", args[0])
		}
	case "round":
		n, _ := strconv.Atoi(args[1])
		d, err = parse(args[0]).Round(n, args[2] == "1")
	case "abs":
		d = parse(args[0]).Abs()
	case "sign":
		d = parse(args[0]).SignDecimal()
	case "neg":
		d = parse(args[0]).Neg()
	case "power":
		y, _ := strconv.ParseFloat(args[1], 64)
		d, err = parse(args[0]).Pow(y)
	case "cast":
		p, _ := strconv.Atoi(args[1])
		s, _ := strconv.Atoi(args[2])
		d, err = parse(args[0]).Cast(p, s)
	default:
		t.Fatalf("unknown kind %q", kind)
	}
	switch {
	case errors.Is(err, ErrDecimalOverflow):
		return "ERR 8115"
	case errors.Is(err, ErrDivideByZero):
		return "ERR 8134"
	case err != nil:
		return "ERR " + err.Error()
	}
	return fmt.Sprintf("%s|%d|%d", d, d.Precision(), d.Scale())
}

func TestDecimalAnswersAsSQLServerDoes(t *testing.T) {
	for _, c := range decimalOracle {
		if got := decimalAnswer(t, c.kind, c.args); got != c.want {
			t.Errorf("%s: got %s, want %s", c.expr, got, c.want)
		}
	}
}

func TestParseDecimalTypesALiteralAsSQLServerDoes(t *testing.T) {
	for text, want := range map[string]string{
		"2.675": "2.675|4|3", "2.50": "2.50|3|2", "0.5": "0.5|1|1", "0.00": "0.00|2|2", "12": "12|2|0", "-7.25": "-7.25|3|2", "+3": "3|1|0",
		"100.005": "100.005|6|3", "0": "0|1|0", "00012.5": "12.5|3|1",
	} {
		d, ok := ParseDecimal(text)
		if !ok || fmt.Sprintf("%s|%d|%d", d, d.Precision(), d.Scale()) != want {
			t.Errorf("ParseDecimal(%q) = %s|%d|%d, %v, want %s", text, d, d.Precision(), d.Scale(), ok, want)
		}
	}
	for _, text := range []string{"", ".", "-", "1e5", "1.2.3", "abc", "1,5", " ", "123456789012345678901234567890.1234567890", "1234567890123456789012345678901234567890"} {
		if _, ok := ParseDecimal(text); ok {
			t.Errorf("ParseDecimal(%q) accepted", text)
		}
	}
}

func TestDecimalOfPadsAndWidens(t *testing.T) {
	for _, c := range []struct {
		text        string
		prec, scale int
		want        string
	}{
		{"12.5", 10, 2, "12.50|10|2"}, {"12.345", 10, 2, "12.345|11|3"}, {"7", 5, 2, "7.00|5|2"}, {"-0.5", 3, 1, "-0.5|3|1"}, {"123456", 4, 1, "123456.0|7|1"},
	} {
		d, ok := DecimalOf(c.text, c.prec, c.scale)
		if !ok || fmt.Sprintf("%s|%d|%d", d, d.Precision(), d.Scale()) != c.want {
			t.Errorf("DecimalOf(%q, %d, %d) = %s|%d|%d, %v, want %s", c.text, c.prec, c.scale, d, d.Precision(), d.Scale(), ok, c.want)
		}
	}
	if _, ok := DecimalOf("1e3", 5, 0); ok {
		t.Errorf("DecimalOf accepted an exponent")
	}
}

func TestDecimalValueHelpers(t *testing.T) {
	var zero Decimal
	if zero.String() != "0" || zero.Sign() != 0 || zero.Precision() != 1 || zero.Float64() != 0 {
		t.Errorf("the zero value is %s, sign %d, precision %d", zero, zero.Sign(), zero.Precision())
	}
	a, _ := ParseDecimal("2.50")
	b, _ := ParseDecimal("2.5")
	if a.Cmp(b) != 0 || a.String() == b.String() {
		t.Errorf("2.50 and 2.5 must compare equal and print apart: %s %s %d", a, b, a.Cmp(b))
	}
	if c, _ := ParseDecimal("-1.5"); c.Cmp(a) >= 0 || a.Cmp(c) <= 0 {
		t.Errorf("-1.5 must be below 2.50")
	}
	if f := a.Float64(); f != 2.5 {
		t.Errorf("Float64 = %v", f)
	}
	w := WholeDecimal(12, 10)
	if w.String() != "12" || w.Precision() != 10 || w.Scale() != 0 {
		t.Errorf("WholeDecimal = %s|%d|%d", w, w.Precision(), w.Scale())
	}
	n := NewDecimal(big.NewInt(-12345), 3, 2)
	if n.String() != "-123.45" || n.Precision() != 5 {
		t.Errorf("NewDecimal raises the precision to the digits: %s|%d", n, n.Precision())
	}
}

func TestResultTypeCutsAt38Digits(t *testing.T) {
	for _, c := range []struct {
		op             string
		p1, s1, p2, s2 int
		p, s           int
	}{
		{"+", 38, 10, 38, 10, 38, 10}, {"*", 20, 10, 20, 10, 38, 17}, {"/", 38, 10, 38, 10, 38, 6}, {"*", 10, 2, 5, 0, 16, 2}, {"%", 10, 2, 5, 0, 7, 2},
	} {
		p, s, ok := ResultType(c.op, c.p1, c.s1, c.p2, c.s2)
		if !ok || p != c.p || s != c.s {
			t.Errorf("ResultType(%s, %d,%d, %d,%d) = %d,%d,%v, want %d,%d", c.op, c.p1, c.s1, c.p2, c.s2, p, s, ok, c.p, c.s)
		}
	}
	if _, _, ok := ResultType("^", 1, 0, 1, 0); ok {
		t.Errorf("ResultType knows ^")
	}
}
