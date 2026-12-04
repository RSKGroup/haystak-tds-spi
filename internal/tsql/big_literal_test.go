// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"errors"
	"strconv"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func selectLiteral(t *testing.T, sql string) *tds.ValueExpr {
	t.Helper()
	q, err := Parse(sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	if len(q.Select) != 1 || q.Select[0].Expr == nil {
		t.Fatalf("%s: select %v", sql, q.Select)
	}
	return q.Select[0].Expr
}

// An integer past an int is a numeric of its digits, SQL Server's reading; the int stays in Lit for a backend that filters on it, and past an int64 Lit is the nearest float.
func TestAnIntegerLiteralPastAnIntIsANumericOfItsDigits(t *testing.T) {
	for _, c := range []struct {
		sql    string
		digits string
		prec   int
		whole  bool
	}{
		{"SELECT 2147483647", "", 0, false},
		{"SELECT 2147483648", "2147483648", 10, true},
		{"SELECT 5000000000", "5000000000", 10, true},
		{"SELECT 9223372036854775807", "9223372036854775807", 19, true},
		{"SELECT 9223372036854775808", "9223372036854775808", 19, false},
		{"SELECT 12345678901234567890", "12345678901234567890", 20, false},
		{"SELECT 99999999999999999999999999999999999999", "99999999999999999999999999999999999999", 38, false},
		{"SELECT 000000000000000000000000000000000000000000000001", "", 0, false},
		{"SELECT 0x100000000", "", 0, false},
	} {
		ve := selectLiteral(t, c.sql)
		if c.digits == "" {
			if ve.Dec != nil && ve.Dec.Precision() > 1 {
				t.Errorf("%s: a numeric of %d digits, want a plain literal", c.sql, ve.Dec.Precision())
			}
			continue
		}
		if ve.Dec == nil || ve.Dec.String() != c.digits || ve.Dec.Precision() != c.prec || ve.Dec.Scale() != 0 {
			t.Errorf("%s: Dec %v, want numeric(%d,0) %s", c.sql, ve.Dec, c.prec, c.digits)
		}
		if n, isInt := ve.Lit.(int64); isInt != c.whole || (isInt && ve.Dec != nil && n < 0) {
			t.Errorf("%s: Lit %T %v, want an int64 only when it fits one", c.sql, ve.Lit, ve.Lit)
		}
	}
}

func TestTheMinusOfAnIntegerLiteralPastAnIntFoldsIntoItAndAnIntStaysAnInt(t *testing.T) {
	for sql, want := range map[string]string{
		"SELECT -2147483648":                             "int -2147483648",
		"SELECT -2147483649":                             "numeric -2147483649",
		"SELECT -5000000000":                             "numeric -5000000000",
		"SELECT -9223372036854775809":                    "numeric -9223372036854775809",
		"SELECT -99999999999999999999999999999999999999": "numeric -99999999999999999999999999999999999999",
	} {
		ve := selectLiteral(t, sql)
		got := "int"
		if ve.Dec != nil {
			got = "numeric " + ve.Dec.String()
		} else if n, ok := ve.Lit.(int64); ok {
			got = "int " + strconv.FormatInt(n, 10)
		}
		if got != want {
			t.Errorf("%s: %s, want %s", sql, got, want)
		}
	}
}

// More than 38 digits is SQL Server's error 1007 at compile, with the digits as written and no sign.
func TestAnIntegerLiteralOfMoreThanThirtyEightDigitsIsError1007(t *testing.T) {
	for sql, digits := range map[string]string{
		"SELECT 999999999999999999999999999999999999999":                        "999999999999999999999999999999999999999",
		"SELECT -999999999999999999999999999999999999999":                       "999999999999999999999999999999999999999",
		"SELECT 1000000000000000000000000000000000000000":                       "1000000000000000000000000000000000000000",
		"SELECT 0001234567890123456789012345678901234567890":                    "0001234567890123456789012345678901234567890",
		"SELECT 1 + 99999999999999999999999999999999999999999999":               "99999999999999999999999999999999999999999999",
		"SELECT x FROM t WHERE x IN (999999999999999999999999999999999999999)":  "999999999999999999999999999999999999999",
		"SELECT CAST(999999999999999999999999999999999999999 AS decimal(38,0))": "999999999999999999999999999999999999999",
	} {
		_, err := Parse(sql)
		var num interface{ SQLNumber() int }
		want := "The number '" + digits + "' is out of the range for numeric representation (maximum precision 38)."
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 1007 || err.Error() != want {
			t.Errorf("%s: error %v, want Msg 1007 %s", sql, err, want)
		}
	}
}

// A number with a decimal point is error 1007 when its digits, or its decimals, pass 38; the text is as written and has no sign.
func TestAPointLiteralOfMoreThanThirtyEightDigitsIsError1007(t *testing.T) {
	for sql, text := range map[string]string{
		"SELECT 1234567890123456789012345678901234567890.5":                         "1234567890123456789012345678901234567890.5",
		"SELECT -1234567890123456789012345678901234567890.5":                        "1234567890123456789012345678901234567890.5",
		"SELECT 1.23456789012345678901234567890123456789":                           "1.23456789012345678901234567890123456789",
		"SELECT 0.000000000000000000000000000000000000001":                          "0.000000000000000000000000000000000000001",
		"SELECT 1234567890123456789012345678901234567890.":                          "1234567890123456789012345678901234567890.",
		"SELECT 0001234567890123456789012345678901234567890.5":                      "0001234567890123456789012345678901234567890.5",
		"SELECT x FROM t WHERE x = 12345678901234567890123456789012345678.50":       "12345678901234567890123456789012345678.50",
		"SELECT x FROM t WHERE x IN (1, 1.23456789012345678901234567890123456789)":  "1.23456789012345678901234567890123456789",
		"SELECT CAST(0.000000000000000000000000000000000000001 AS decimal(38, 38))": "0.000000000000000000000000000000000000001",
	} {
		_, err := Parse(sql)
		var num interface{ SQLNumber() int }
		want := "The number '" + text + "' is out of the range for numeric representation (maximum precision 38)."
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 1007 || err.Error() != want {
			t.Errorf("%s: error %v, want Msg 1007 %s", sql, err, want)
		}
	}
}

func TestAPointLiteralOfThirtyEightDigitsIsKeptAndABadNumberIsNotError1007(t *testing.T) {
	for _, sql := range []string{"SELECT 1.2345678901234567890123456789012345678", "SELECT 0.00000000000000000000000000000000000000", "SELECT 00000000000000000000000000000000000000001.5"} {
		if ve := selectLiteral(t, sql); ve.Dec == nil {
			t.Errorf("%s: no exact decimal", sql)
		}
	}
	_, err := Parse("SELECT 1.2.3")
	var num interface{ SQLNumber() int }
	if err == nil || errors.As(err, &num) && num.SQLNumber() == 1007 {
		t.Errorf("SELECT 1.2.3: error %v, want a syntax error", err)
	}
}

// An integer literal written in more than 11 characters is a numeric of the digits after its zeros, so 000000000001 is numeric(1,0) where 00000000001 is an int; -002147483648 is an int.
func TestAnIntegerLiteralOfMoreThanElevenCharactersIsANumericOfItsDigits(t *testing.T) {
	for sql, want := range map[string]string{
		"SELECT 00000000001":                  "int 1",
		"SELECT 000000000001":                 "numeric(1) 1",
		"SELECT 000000000000":                 "numeric(1) 0",
		"SELECT 0002147483647":                "numeric(10) 2147483647",
		"SELECT 02147483648":                  "numeric(10) 2147483648",
		"SELECT -00000000001":                 "int -1",
		"SELECT -000000000001":                "numeric(1) -1",
		"SELECT -02147483648":                 "int -2147483648",
		"SELECT -002147483648":                "int -2147483648",
		"SELECT -0002147483647":               "numeric(10) -2147483647",
		"SELECT 0000000000000000000000000001": "numeric(1) 1",
	} {
		ve := selectLiteral(t, sql)
		got := "int"
		if ve.Dec != nil {
			got = "numeric(" + strconv.Itoa(ve.Dec.Precision()) + ") " + ve.Dec.String()
		} else if n, ok := ve.Lit.(int64); ok {
			got = "int " + strconv.FormatInt(n, 10)
		}
		if got != want {
			t.Errorf("%s: %s, want %s", sql, got, want)
		}
	}
}

func TestAnIntegerLiteralOfThirtyEightDigitsWithLeadingZerosIsNotTooLong(t *testing.T) {
	ve := selectLiteral(t, "SELECT 000099999999999999999999999999999999999999")
	if ve.Dec == nil || ve.Dec.Precision() != 38 {
		t.Errorf("Dec %v, want numeric(38,0)", ve.Dec)
	}
}
