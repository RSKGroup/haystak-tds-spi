// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"encoding/json"
	"fmt"
	"github.com/RSKGroup/haystak-tds-spi/internal/cp1252"
	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

func init() {
	// LEN counts characters, not bytes, and ignores trailing spaces, as SQL Server does.
	register("LEN", func(a []any) any {
		if s, ok := textOrNull(a, 0); ok {
			return sqlvalue.Len(s)
		}
		return nil
	})
	dataLength := func(a []any) any {
		if len(a) > 0 {
			if a[0] == nil {
				return nil
			}
			if b, ok := a[0].([]byte); ok {
				return int64(len(b))
			}
		}
		return int64(len(argStr(a, 0)))
	}
	register("DATALEN", dataLength)
	register("DATALENGTH", dataLength)
	register("UPPER", func(a []any) any { return textFn(a, strings.ToUpper) })
	register("LOWER", func(a []any) any { return textFn(a, strings.ToLower) })
	register("LTRIM", func(a []any) any {
		if len(a) == 2 {
			return trimSet(a, 0, 1, "leading")
		}
		return textFn(a, sqlvalue.LTrim)
	})
	register("RTRIM", func(a []any) any {
		if len(a) == 2 {
			return trimSet(a, 0, 1, "trailing")
		}
		return textFn(a, sqlvalue.RTrim)
	})
	register("TRIM", func(a []any) any {
		switch len(a) {
		case 2:
			return trimSet(a, 1, 0, "both")
		case 3:
			mode, _ := a[0].(string)
			return trimSet(a, 2, 1, mode)
		}
		return textFn(a, sqlvalue.Trim)
	})
	register("CONCAT", func(a []any) any {
		var b strings.Builder
		for i := range a {
			if s, ok := textOrNull(a, i); ok {
				b.WriteString(s)
			}
		}
		return b.String()
	})
	register("REPLACE", func(a []any) any {
		if len(a) == 3 {
			s, ok0 := textOrNull(a, 0)
			find, ok1 := textOrNull(a, 1)
			repl, ok2 := textOrNull(a, 2)
			if ok0 && ok1 && ok2 {
				return sqlvalue.Replace(s, find, repl)
			}
		}
		return nil
	})
	register("SUBSTRING", func(a []any) any {
		s, ok := textOrNull(a, 0)
		start, ok1 := argInt(a, 1)
		length, ok2 := argInt(a, 2)
		if len(a) != 3 || !ok || !ok1 || !ok2 {
			return nil
		}
		return substr(s, int(start), int(length))
	})
	register("QUOTENAME", func(a []any) any {
		return quoteName(a)
	})
	register("CHARINDEX", func(a []any) any {
		if len(a) < 2 {
			return nil
		}
		find, ok0 := textOrNull(a, 0)
		s, ok1 := textOrNull(a, 1)
		if !ok0 || !ok1 {
			return nil
		}
		start, ok2 := argInt(a, 2)
		if len(a) > 2 && !ok2 {
			return nil
		}
		return sqlvalue.CharIndex(find, s, start)
	})
	register("LEFT", func(a []any) any { return leftRight(a, true) })
	register("RIGHT", func(a []any) any { return leftRight(a, false) })
	register("REPLICATE", func(a []any) any {
		s, ok := textOrNull(a, 0)
		n, ok1 := argInt(a, 1)
		if !ok || !ok1 || n < 0 {
			return nil
		}
		return strings.Repeat(s, int(n))
	})
	register("STUFF", func(a []any) any {
		str, ok := textOrNull(a, 0)
		start, ok1 := argInt(a, 1)
		length, ok2 := argInt(a, 2)
		if len(a) < 4 || !ok || !ok1 || !ok2 {
			return nil
		}
		ins, _ := textOrNull(a, 3)
		s := []rune(str)
		if start < 1 || int(start) > len(s) || length < 0 {
			return nil
		}
		st, end := int(start)-1, int(start)-1+int(length)
		if end > len(s) {
			end = len(s)
		}
		return string(s[:st]) + ins + string(s[end:])
	})
	register("REVERSE", func(a []any) any { return textFn(a, sqlvalue.Reverse) })
	register("SPACE", func(a []any) any {
		n, ok := argInt(a, 0)
		if !ok || n < 0 {
			return nil
		}
		return strings.Repeat(" ", int(n))
	})
	register("ASCII", func(a []any) any {
		s, _ := textOrNull(a, 0)
		if s == "" {
			return nil
		}
		r, _ := utf8.DecodeRuneInString(s)
		return int64(cp1252.Byte(r))
	})
	register("CHAR", func(a []any) any {
		n, ok := argInt(a, 0)
		if !ok {
			return nil
		}
		if c, ok := sqlvalue.Char(n); ok {
			return c
		}
		return nil
	})
	register("UNICODE", func(a []any) any {
		s, _ := textOrNull(a, 0)
		if s == "" {
			return nil
		}
		r := []rune(s)[0]
		if r > 0xFFFF {
			r = 0xD800 + (r-0x10000)>>10
		}
		return int64(r)
	})
	register("NCHAR", func(a []any) any {
		n, ok := argInt(a, 0)
		if !ok || n < 0 || n > 0x10FFFF {
			return nil
		}
		return string(rune(n))
	})
	register("PATINDEX", func(a []any) any {
		pattern, ok := textOrNull(a, 0)
		s, ok1 := textOrNull(a, 1)
		if len(a) < 2 || !ok || !ok1 {
			return nil
		}
		return patIndex(fold.Key(pattern), fold.Key(s))
	})
	register("CONCAT_WS", func(a []any) any {
		if len(a) < 1 {
			return nil
		}
		sep, _ := textOrNull(a, 0)
		var parts []string
		for i := 1; i < len(a); i++ {
			if s, ok := textOrNull(a, i); ok {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, sep)
	})
	register("TRANSLATE", func(a []any) any {
		str, ok := textOrNull(a, 0)
		fromText, ok1 := textOrNull(a, 1)
		toText, ok2 := textOrNull(a, 2)
		if len(a) < 3 || !ok || !ok1 || !ok2 {
			return nil
		}
		from, to := []rune(fromText), []rune(toText)
		if len(from) != len(to) {
			return nil
		}
		m := make(map[rune]rune, len(from))
		for i, c := range from {
			if _, seen := m[foldRune(c)]; !seen {
				m[foldRune(c)] = to[i]
			}
		}
		out := []rune(str)
		for i, c := range out {
			if r, ok := m[foldRune(c)]; ok {
				out[i] = r
			}
		}
		return string(out)
	})
	register("STR", func(a []any) any {
		f, ok := toFloatOk(arg0(a))
		if !ok {
			return nil
		}
		length, dec := int64(10), int64(0)
		if len(a) > 1 {
			n, ok := argInt(a, 1)
			if !ok {
				return nil
			}
			length = n
		}
		if n, ok := argInt(a, 2); ok {
			dec = n
		}
		if length < 1 || length > 8000 || dec < 0 {
			return nil
		}
		return strText(f, int(length), int(min(dec, 16)))
	})
	register("STRING_ESCAPE", func(a []any) any {
		if len(a) < 2 || a[0] == nil || !strings.EqualFold(argStr(a, 1), "json") {
			return nil
		}
		b, err := json.Marshal(argStr(a, 0))
		if err != nil {
			return nil
		}
		return string(b[1 : len(b)-1]) // strip the quotes Marshal wraps around the escaped text
	})
	register("SOUNDEX", func(a []any) any { return textFn(a, soundex) })
	register("DIFFERENCE", func(a []any) any {
		x, ok := textOrNull(a, 0)
		y, ok1 := textOrNull(a, 1)
		if !ok || !ok1 {
			return nil
		}
		return difference(x, y)
	})
	register("FORMATMESSAGE", func(a []any) any {
		if len(a) == 0 {
			return nil
		}
		return formatMessage(argStr(a, 0), a[1:])
	})
}

// strText is STR: the 17 significant digits of the float cut to the decimals the width leaves (16 at most) and rounded half away from zero, right-aligned in length; stars where the whole part does not fit.
func strText(f float64, length, dec int) any {
	neg := f < 0
	e := strconv.FormatFloat(math.Abs(f), 'e', 16, 64)
	mant, exp, _ := strings.Cut(e, "e")
	digits, ok := new(big.Int).SetString(strings.Replace(mant, ".", "", 1), 10)
	exp10, _ := strconv.Atoi(exp)
	if !ok {
		return nil
	}
	whole := 1
	if exp10 >= 0 {
		whole = exp10 + 1
	}
	sign := 0
	if neg {
		sign = 1
	}
	dec = max(min(dec, length-whole-sign-1), 0)
	shift := exp10 - 16 + dec
	q := new(big.Int).Set(digits)
	if shift >= 0 {
		q.Mul(q, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(shift)), nil))
	} else {
		unit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-shift)), nil)
		r := new(big.Int)
		q.QuoRem(q, unit, r)
		if r.Lsh(r, 1).Cmp(unit) >= 0 {
			q.Add(q, big.NewInt(1))
		}
	}
	text := sqlvalue.FormatExact(q, dec)
	if neg {
		text = "-" + text
	}
	if len(text) > length {
		return strings.Repeat("*", length)
	}
	return strings.Repeat(" ", length-len(text)) + text
}

// foldRune is a character as the default collation compares it: ASCII letters in either case are one.
func foldRune(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + 'a' - 'A'
	}
	return r
}

// quoteName is QUOTENAME: the text in the delimiter of its first quote character, a closing character doubled; NULL for a NULL, a text over 128 characters or a quote character SQL Server does not take.
func quoteName(a []any) any {
	s, ok := textOrNull(a, 0)
	if !ok || utf8.RuneCountInString(s) > 128 {
		return nil
	}
	open := byte('[')
	if len(a) > 1 {
		q, ok := textOrNull(a, 1)
		if !ok {
			return nil
		}
		if q != "" {
			open = q[0]
		}
	}
	closing := open
	switch open {
	case '[', ']':
		open, closing = '[', ']'
	case '(', ')':
		open, closing = '(', ')'
	case '<', '>':
		open, closing = '<', '>'
	case '{', '}':
		open, closing = '{', '}'
	case '\'', '"', '`':
	default:
		return nil
	}
	c := string(closing)
	return string(open) + strings.ReplaceAll(s, c, c+c) + c
}

// soundex is the phonetic code as SQL Server computes it: the first letter and up to three consonant digits, a vowel, H or W between two equal codes keeping both, 0000 for a text that does not start with a letter.
func soundex(s string) string {
	s = strings.ToUpper(s)
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		return "0000"
	}
	out := []byte{s[0]}
	prev := soundexCode(s[0])
	for i := 1; i < len(s) && len(out) < 4; i++ {
		c := s[i]
		if c < 'A' || c > 'Z' {
			continue
		}
		d := soundexCode(c)
		if d != '0' && d != prev {
			out = append(out, d)
		}
		prev = d
	}
	for len(out) < 4 {
		out = append(out, '0')
	}
	return string(out)
}

func soundexCode(c byte) byte {
	switch c {
	case 'B', 'F', 'P', 'V':
		return '1'
	case 'C', 'G', 'J', 'K', 'Q', 'S', 'X', 'Z':
		return '2'
	case 'D', 'T':
		return '3'
	case 'L':
		return '4'
	case 'M', 'N':
		return '5'
	case 'R':
		return '6'
	}
	return '0'
}

func difference(a, b string) int64 {
	x, y := soundex(a), soundex(b)
	for len(x) < 4 {
		x += "0"
	}
	for len(y) < 4 {
		y += "0"
	}
	var n int64
	for i := 0; i < 4; i++ {
		if x[i] == y[i] {
			n++
		}
	}
	return n
}

// formatMessage substitutes printf-style %s/%d/%i/%u/%x placeholders (and %%) with the trailing args.
func formatMessage(msg string, args []any) string {
	var b strings.Builder
	ai := 0
	for i := 0; i < len(msg); i++ {
		if msg[i] != '%' || i+1 >= len(msg) {
			b.WriteByte(msg[i])
			continue
		}
		c := msg[i+1]
		switch {
		case c == '%':
			b.WriteByte('%')
		case strings.IndexByte("sdiux", c) >= 0 && ai < len(args):
			if c == 's' {
				b.WriteString(argText(args[ai]))
			} else if n, ok := toInt64(args[ai]); ok {
				if c == 'x' {
					b.WriteString(strconv.FormatInt(n, 16))
				} else {
					b.WriteString(strconv.FormatInt(n, 10))
				}
			}
			ai++
		default:
			b.WriteByte('%')
			b.WriteByte(c)
		}
		i++
	}
	return b.String()
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case sqlvalue.Decimal:
		return int64(n.Float64()), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	}
	return 0, false
}

func argText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

func leftRight(a []any, left bool) any {
	n, ok := argInt(a, 1)
	if !ok {
		return nil
	}
	str, ok := textOrNull(a, 0)
	if !ok {
		return nil
	}
	s := []rune(str)
	if n <= 0 {
		return ""
	}
	if int(n) >= len(s) {
		return string(s)
	}
	if left {
		return string(s[:n])
	}
	return string(s[len(s)-int(n):])
}

// patIndex is PATINDEX: 1-based start of the first LIKE-pattern match, else 0.
func patIndex(pattern, s string) int64 {
	re, err := regexp.Compile(likeToRegexp(pattern))
	if err != nil {
		return 0
	}
	if loc := re.FindStringIndex(s); loc != nil {
		return int64(utf8.RuneCountInString(s[:loc[0]]) + 1)
	}
	return 0
}

// likeToRegexp converts a LIKE pattern to regexp; a leading % stays unanchored for PATINDEX.
func likeToRegexp(pattern string) string {
	var b strings.Builder
	if strings.HasPrefix(pattern, "%") {
		pattern = pattern[1:]
	} else {
		b.WriteByte('^')
	}
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '%':
			b.WriteString(".*")
		case '_':
			b.WriteByte('.')
		case '[', ']':
			b.WriteByte(c)
		case '\\', '.', '+', '*', '?', '(', ')', '{', '}', '^', '$', '|':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// substr is SQL Server's 1-based SUBSTRING.
func substr(str string, start, length int) string {
	s := []rune(str)
	if start < 1 {
		length += start - 1
		start = 1
	}
	if start > len(s) || length <= 0 {
		return ""
	}
	end := start - 1 + length
	if end > len(s) {
		end = len(s)
	}
	return string(s[start-1 : end])
}

// replaceFold finds matches under the default collation and keeps the unmatched text as stored; ASCII folding preserves byte offsets.

// trimSet is the string a[si] without the characters of the set a[ci] at the end or ends the mode names ("leading", "trailing" or else both), compared as the default collation does; NULL when either is NULL.
func trimSet(a []any, si, ci int, mode string) any {
	chars, ok0 := textOrNull(a, ci)
	s, ok1 := textOrNull(a, si)
	if !ok0 || !ok1 {
		return nil
	}
	set := fold.Key(chars)
	in := func(r rune) bool { return strings.Contains(set, fold.Key(string(r))) }
	if mode != "trailing" {
		s = strings.TrimLeftFunc(s, in)
	}
	if mode != "leading" {
		s = strings.TrimRightFunc(s, in)
	}
	return s
}
