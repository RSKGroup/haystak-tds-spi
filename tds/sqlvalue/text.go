// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import (
	"strings"
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
)

// Len is LEN: the characters of s, not its bytes, with the trailing spaces left out.
func Len(s string) int64 { return int64(utf8.RuneCountInString(strings.TrimRight(s, " "))) }

// LTrim is LTRIM: s without its leading spaces, which are the only characters it removes.
func LTrim(s string) string { return strings.TrimLeft(s, " ") }

// RTrim is RTRIM: s without its trailing spaces, which are the only characters it removes.
func RTrim(s string) string { return strings.TrimRight(s, " ") }

// Trim is TRIM with no character list: s without its leading and trailing spaces.
func Trim(s string) string { return strings.Trim(s, " ") }

// Reverse is REVERSE: the characters of s in the other order.
func Reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

// Replace is REPLACE: every match of find in s, compared as the default collation does (ASCII letters in either case), is replaced by repl; an empty find or s changes nothing.
func Replace(s, find, repl string) string {
	if s == "" || find == "" {
		return s
	}
	fs, ff := fold.Key(s), fold.Key(find)
	var b strings.Builder
	i := 0
	for {
		j := strings.Index(fs[i:], ff)
		if j < 0 {
			break
		}
		b.WriteString(s[i : i+j])
		b.WriteString(repl)
		i += j + len(ff)
	}
	b.WriteString(s[i:])
	return b.String()
}

// CharIndex is CHARINDEX(find, s, start): the 1-based character position of the first match at or after start, 0 for no match, an empty find or an empty s; a start below 1 reads as 1.
func CharIndex(find, s string, start int64) int64 {
	if find == "" || s == "" {
		return 0
	}
	if start < 1 {
		start = 1
	}
	if start > int64(utf8.RuneCountInString(s)) {
		return 0
	}
	from := 0
	for k := int64(1); k < start; k++ {
		_, size := utf8.DecodeRuneInString(s[from:])
		from += size
	}
	j := strings.Index(fold.Key(s[from:]), fold.Key(find))
	if j < 0 {
		return 0
	}
	return start + int64(utf8.RuneCountInString(s[from:from+j]))
}

var cp1252High = [32]rune{
	0x20ac, 0x0081, 0x201a, 0x0192, 0x201e, 0x2026, 0x2020, 0x2021, 0x02c6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008d, 0x017d, 0x008f,
	0x0090, 0x2018, 0x2019, 0x201c, 0x201d, 0x2022, 0x2013, 0x2014, 0x02dc, 0x2122, 0x0161, 0x203a, 0x0153, 0x009d, 0x017e, 0x0178,
}

// Char is CHAR(n) under the default collation's code page 1252: the character of code n for 0 to 255; false for any other number, which SQL Server answers NULL.
func Char(n int64) (string, bool) {
	switch {
	case n < 0 || n > 255:
		return "", false
	case n >= 128 && n < 160:
		return string(cp1252High[n-128]), true
	}
	return string(rune(n)), true
}
