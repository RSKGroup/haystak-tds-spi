// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// ISNUMERIC is 1 for what converts to any number as the text of code page 1252, read from SQL Server 2022 as a state table.
func init() {
	register("ISNUMERIC", func(a []any) any {
		if len(a) == 0 || !isNumeric(a[0]) {
			return int64(0)
		}
		return int64(1)
	})
}

const (
	classDigit = iota
	classSpace
	classTab
	classVT
	classCurrency
	classSign
	classComma
	classPoint
	classExp
	classOther
)

// numericStates[state][class] is the next state; 0 is the start and 8 refuses all that follows.
var numericStates = [23][10]uint8{
	{1, 0, 2, 3, 4, 5, 6, 7, 8, 8},
	{1, 9, 10, 3, 8, 8, 6, 11, 12, 8},
	{13, 2, 2, 3, 8, 14, 8, 15, 8, 8},
	{8, 3, 3, 3, 8, 8, 8, 8, 8, 8},
	{6, 4, 3, 3, 8, 16, 6, 17, 8, 8},
	{1, 18, 3, 3, 16, 8, 6, 7, 8, 8},
	{6, 3, 3, 3, 8, 8, 6, 17, 8, 8},
	{11, 3, 3, 3, 8, 8, 17, 8, 8, 8},
	{8, 8, 8, 8, 8, 8, 8, 8, 8, 8},
	{8, 9, 10, 3, 8, 8, 8, 8, 8, 8},
	{8, 10, 10, 3, 8, 8, 8, 8, 8, 8},
	{11, 9, 10, 3, 8, 8, 17, 8, 12, 8},
	{19, 8, 8, 8, 8, 20, 8, 8, 8, 8},
	{13, 21, 8, 8, 8, 8, 8, 22, 12, 8},
	{13, 8, 8, 8, 8, 8, 8, 15, 8, 8},
	{22, 8, 8, 8, 8, 8, 8, 8, 8, 8},
	{6, 16, 3, 3, 8, 8, 6, 17, 8, 8},
	{17, 3, 3, 3, 8, 8, 17, 8, 8, 8},
	{6, 18, 3, 3, 16, 8, 6, 17, 8, 8},
	{19, 21, 8, 8, 8, 8, 8, 8, 8, 8},
	{19, 8, 8, 8, 8, 8, 8, 8, 8, 8},
	{8, 21, 8, 8, 8, 8, 8, 8, 8, 8},
	{22, 21, 8, 8, 8, 8, 8, 8, 12, 8},
}

var numericAccepts = [23]bool{false, true, true, true, true, true, true, true, false, true, false, true, false, true, false, false, true, true, true, true, false, true, true}

// numericFit are the characters past ASCII that the default collation turns into a byte of the grammar.
var numericFit = map[rune]byte{
	0xa0: 0xa0, 0xa2: 0xa2, 0xa3: 0xa3, 0xa4: 0xa4, 0xa5: 0xa5, 0x10e: 0x44,
	0x10f: 0x64, 0x111: 0x64, 0x112: 0x45, 0x113: 0x65, 0x114: 0x45, 0x115: 0x65,
	0x116: 0x45, 0x117: 0x65, 0x118: 0x45, 0x119: 0x65, 0x11a: 0x45, 0x11b: 0x65,
	0x3b4: 0x64, 0x3b5: 0x65, 0x2000: 0x20, 0x2001: 0x20, 0x2002: 0x20, 0x2003: 0x20,
	0x2004: 0x20, 0x2005: 0x20, 0x2006: 0x20, 0x2010: 0x2d, 0x2011: 0x2d, 0x2074: 0x34,
	0x2075: 0x35, 0x2076: 0x36, 0x2077: 0x37, 0x2078: 0x38, 0x2080: 0x30, 0x2081: 0x31,
	0x2082: 0x32, 0x2083: 0x33, 0x2084: 0x34, 0x2085: 0x35, 0x2086: 0x36, 0x2087: 0x37,
	0x2088: 0x38, 0x2089: 0x39, 0x20a1: 0xa2, 0x20a4: 0xa3, 0x20ac: 0x80, 0x2107: 0x45,
	0x212e: 0x65, 0x212f: 0x65, 0x2130: 0x45, 0x2212: 0x2d, 0x2216: 0x5c, 0x221e: 0x38,
	0x2500: 0x2d, 0x250c: 0x2b, 0x2510: 0x2b, 0x2514: 0x2b, 0x2518: 0x2b, 0x251c: 0x2b,
	0x252c: 0x2d, 0x2534: 0x2d, 0x253c: 0x2b, 0x2550: 0x2d, 0x2552: 0x2b, 0x2553: 0x2b,
	0x2554: 0x2b, 0x2555: 0x2b, 0x2556: 0x2b, 0x2557: 0x2b, 0x2558: 0x2b, 0x2559: 0x2b,
	0x255a: 0x2b, 0x255b: 0x2b, 0x255c: 0x2b, 0x255d: 0x2b, 0x2564: 0x2d, 0x2565: 0x2d,
	0x2566: 0x2d, 0x2567: 0x2d, 0x2568: 0x2d, 0x2569: 0x2d, 0x256a: 0x2b, 0x256b: 0x2b,
	0x256c: 0x2b, 0x263c: 0xa4, 0x3000: 0x20, 0xff04: 0x24, 0xff0b: 0x2b, 0xff0c: 0x2c,
	0xff0d: 0x2d, 0xff0e: 0x2e, 0xff10: 0x30, 0xff11: 0x31, 0xff12: 0x32, 0xff13: 0x33,
	0xff14: 0x34, 0xff15: 0x35, 0xff16: 0x36, 0xff17: 0x37, 0xff18: 0x38, 0xff19: 0x39,
	0xff24: 0x44, 0xff25: 0x45, 0xff3c: 0x5c, 0xff44: 0x64, 0xff45: 0x65,
}

func numericClass(b byte) int {
	switch {
	case b >= '0' && b <= '9':
		return classDigit
	case b == ' ':
		return classSpace
	case b == '\t' || b == '\n' || b == '\r':
		return classTab
	case b == 0x0b || b == 0x0c || b == 0xa0:
		return classVT
	case b == '$' || b == '\\' || b == 0x80 || (b >= 0xa2 && b <= 0xa5):
		return classCurrency
	case b == '+' || b == '-':
		return classSign
	case b == ',':
		return classComma
	case b == '.':
		return classPoint
	case b == 'e' || b == 'E' || b == 'd' || b == 'D':
		return classExp
	}
	return classOther
}

func numericBytes(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case r < 0x80:
			out = append(out, byte(r))
		default:
			if b, ok := numericFit[r]; ok {
				out = append(out, b)
			} else {
				out = append(out, '?')
			}
		}
	}
	return out
}

var floatShape = regexp.MustCompile(`^[ \t\n\r]*[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eEdD][+-]?[0-9]+)? *$`)

func isNumeric(v any) bool {
	var b []byte
	switch x := v.(type) {
	case nil:
		return false
	case string:
		b = numericBytes(x)
	case []byte:
		b = x
	case int, int8, int16, int32, int64, uint8, uint16, uint32, uint64, float32, float64, bool, sqlvalue.Decimal:
		return true
	case time.Time:
		return false
	default:
		return false
	}
	state := uint8(0)
	for _, c := range b {
		state = numericStates[state][numericClass(c)]
	}
	if !numericAccepts[state] {
		return false
	}
	if floatShape.Match(b) {
		text := strings.NewReplacer("d", "e", "D", "e").Replace(strings.Trim(string(b), " \t\n\r"))
		f, err := strconv.ParseFloat(text, 64)
		return !(err != nil && math.IsInf(f, 0))
	}
	return moneyFits(b)
}

var moneyLimit = new(big.Int).SetInt64(math.MaxInt64)

// moneyFits is whether the digits of b, rounded to four places, are a money (-922337203685477.5808 to 922337203685477.5807).
func moneyFits(b []byte) bool {
	neg := false
	var whole, frac []byte
	point := false
	for _, c := range b {
		switch {
		case c == '-':
			neg = true
		case c == '.':
			point = true
		case c >= '0' && c <= '9':
			if point {
				frac = append(frac, c)
			} else {
				whole = append(whole, c)
			}
		}
	}
	for len(frac) < 5 {
		frac = append(frac, '0')
	}
	n, ok := new(big.Int).SetString(string(whole)+string(frac[:4]), 10)
	if !ok {
		n = new(big.Int)
	}
	if frac[4] >= '5' {
		n.Add(n, big.NewInt(1))
	}
	limit := moneyLimit
	if neg {
		limit = new(big.Int).Add(moneyLimit, big.NewInt(1))
	}
	return n.Cmp(limit) <= 0
}
