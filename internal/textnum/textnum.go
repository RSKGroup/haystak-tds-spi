// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package textnum reads a text as a number the way SQL Server converts a varchar or an nvarchar to a number type, with the error it raises for a text that is no number or does not fit.
package textnum

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// Error is a conversion error that carries the number SQL Server gives it.
type Error struct {
	Number int
	Text   string
}

func (e *Error) Error() string  { return e.Text }
func (e *Error) SQLNumber() int { return e.Number }

func typeOf(national bool) string {
	if national {
		return "nvarchar"
	}
	return "varchar"
}

var wholeRange = map[string][2]int64{
	"int":      {math.MinInt32, math.MaxInt32},
	"smallint": {math.MinInt16, math.MaxInt16},
	"tinyint":  {0, math.MaxUint8},
}

var overflowText = map[string]string{
	"smallint": "INT2",
	"tinyint":  "INT1",
}

// Whole is text read as a bigint, int, smallint, tinyint or bit (typ); spaces around it are ignored, an empty text is 0, and a bit is also read from true and false.
func Whole(text, typ string, national bool) (int64, error) {
	s := strings.Trim(text, " ")
	if typ == "bit" {
		switch strings.ToLower(s) {
		case "true":
			return 1, nil
		case "false":
			return 0, nil
		}
	}
	sign, digits, ok := wholeDigits(s)
	if !ok {
		return 0, invalidWhole(text, typ, national)
	}
	if typ == "bit" {
		if strings.Trim(digits, "0") != "" {
			return 1, nil
		}
		return 0, nil
	}
	if digits == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(sign+digits, 10, 64)
	if err != nil {
		return 0, overflowWhole(text, typ, national)
	}
	if r, bounded := wholeRange[typ]; bounded && (n < r[0] || n > r[1]) {
		return 0, overflowWhole(text, typ, national)
	}
	return n, nil
}

// wholeDigits splits an optional sign from the digits of a text that is nothing else; a sign alone has no digits.
func wholeDigits(s string) (sign, digits string, ok bool) {
	if s != "" && (s[0] == '+' || s[0] == '-') {
		sign, s = s[:1], s[1:]
	}
	if skipDigits(s, 0) != len(s) {
		return "", "", false
	}
	return sign, s, true
}

func invalidWhole(text, typ string, national bool) error {
	if typ == "bigint" {
		return &Error{8114, "Error converting data type " + typeOf(national) + " to bigint."}
	}
	return &Error{245, "Conversion failed when converting the " + typeOf(national) + " value '" + text + "' to data type " + typ + "."}
}

func overflowWhole(text, typ string, national bool) error {
	switch typ {
	case "bigint":
		return &Error{8115, "Arithmetic overflow error converting expression to data type bigint."}
	case "int":
		return &Error{248, "The conversion of the " + typeOf(national) + " value '" + text + "' overflowed an int column."}
	}
	return &Error{244, "The conversion of the " + typeOf(national) + " value '" + text + "' overflowed an " + overflowText[typ] + " column. Use a larger integer column."}
}

// Float is text read as a float or a real (typ); white space in front of it and spaces after it are ignored, an empty text is 0, d is read as an exponent mark as e is, a value too small for the type is 0, and one too large is error 8115.
func Float(text, typ string, national bool) (float64, error) {
	s := strings.TrimRight(strings.TrimLeftFunc(text, IsSpace), " ")
	if s == "" {
		return 0, nil
	}
	if !floatGrammar(s) {
		return 0, invalidFloat(typ, national)
	}
	s = strings.NewReplacer("d", "e", "D", "e").Replace(s)
	bits := 64
	if typ == "real" {
		bits = 32
	}
	f, err := strconv.ParseFloat(s, bits)
	if err != nil {
		if errors.Is(err, strconv.ErrRange) {
			return 0, &Error{8115, "Arithmetic overflow error converting expression to data type " + typ + "."}
		}
		return 0, invalidFloat(typ, national)
	}
	if f == 0 {
		return 0, nil
	}
	if bits == 32 {
		f, _ = strconv.ParseFloat(s, 64)
	}
	if typ == "float" && math.Abs(f) < minNormal {
		return 0, nil
	}
	return f, nil
}

// minNormal is the smallest positive double that is not a denormal; SQL Server reads a smaller one as 0.
const minNormal = 2.2250738585072014e-308

func invalidFloat(typ string, national bool) error {
	return &Error{8114, "Error converting data type " + typeOf(national) + " to " + typ + "."}
}

// floatGrammar says s has only the characters of a float, which keeps out the words and forms Go reads that SQL Server does not (inf, nan, 0x1p3, 1_0); ParseFloat refuses what is left but misshapen.
func floatGrammar(s string) bool {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	i = skipDigits(s, i)
	if i < len(s) && s[i] == '.' {
		i = skipDigits(s, i+1)
	}
	if i < len(s) && strings.ContainsRune("eEdD", rune(s[i])) {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		i = skipDigits(s, i)
	}
	return i == len(s)
}

func skipDigits(s string, i int) int {
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i
}

// IsSpace is a character SQL Server skips in front of a float and after a money: ASCII white space, the no-break space and the Unicode spaces an nvarchar can hold.
func IsSpace(r rune) bool {
	switch {
	case r >= 9 && r <= 13, r == ' ', r == 0x85, r == 0xA0, r == 0x1680, r == 0x180E, r >= 0x2000 && r <= 0x200A, r == 0x2028, r == 0x2029, r == 0x202F, r == 0x205F, r == 0x3000:
		return true
	}
	return false
}
