// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/culture"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// Whole is an integer argument of FORMAT with the width of its SQL type (8, 16, 32 or 64 bits), which a negative number written as hexadecimal takes.
type Whole struct {
	V    int64
	Bits int
}

// number is the argument of FORMAT as exact digits: its value is digits * 10^-scale.
type number struct {
	neg    bool
	digits string
	scale  int
	whole  bool
	float  bool
	bits   int
	x      float64
	single bool
}

func numberOf(v any) (number, bool) {
	switch x := v.(type) {
	case Whole:
		n := wholeNumber(x.V)
		n.bits = x.Bits
		return n, true
	case int64:
		return wholeNumber(x), true
	case int:
		return wholeNumber(int64(x)), true
	case sqlvalue.Decimal:
		u := x.Unscaled()
		return number{neg: u.Sign() < 0, digits: trimZeros(new(big.Int).Abs(u).String()), scale: x.Scale()}, true
	case float64:
		return floatNumber(x, 64)
	case float32:
		return floatNumber(float64(x), 32)
	}
	return number{}, false
}

func wholeNumber(n int64) number {
	u := uint64(n)
	if n < 0 {
		u = ^u + 1
	}
	return number{neg: n < 0, digits: strconv.FormatUint(u, 10), whole: true}
}

// floatNumber keeps the digits .NET Framework writes for a double (15 significant) or a real (7).
func floatNumber(x float64, bits int) (number, bool) {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return number{}, false
	}
	n := number{neg: x < 0, float: true, x: math.Abs(x), single: bits == 32}
	return n.at(15 - 8*boolInt(bits == 32)), true
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// at is a float read at prec significant digits.
func (n number) at(prec int) number {
	bits := 64
	if n.single {
		bits = 32
	}
	mant, exp, _ := strings.Cut(strconv.FormatFloat(n.x, 'e', prec-1, bits), "e")
	e, _ := strconv.Atoi(exp)
	digits, scale := strings.Replace(mant, ".", "", 1), prec-1-e
	if scale < 0 {
		digits, scale = digits+strings.Repeat("0", -scale), 0
	}
	n.digits, n.scale = trimZeros(digits), scale
	return n
}

// roundTrip is a float at the fewest of its usual digits and the most that read back as the same number.
func (n number) roundTrip() number {
	usual, most := 15, 17
	bits := 64
	if n.single {
		usual, most, bits = 7, 9, 32
	}
	short := n.at(usual)
	if f, err := strconv.ParseFloat(short.text(), bits); err == nil && f == n.x {
		return short
	}
	return n.at(most)
}

// text is the digits of a number as a plain decimal.
func (n number) text() string {
	ip, fp := n.fixed(n.scale)
	return withPoint(ip, fp, ".")
}

func trimZeros(d string) string {
	if d = strings.TrimLeft(d, "0"); d == "" {
		return "0"
	}
	return d
}

func (n number) isZero() bool { return n.digits == "0" }

// shifted is n times 10^places.
func (n number) shifted(places int) number {
	if n.scale >= places {
		n.scale -= places
	} else {
		n.digits, n.scale = n.digits+strings.Repeat("0", places-n.scale), 0
	}
	return n
}

// fixed rounds n half away from zero to places fraction digits and returns its integer and fraction digits.
func (n number) fixed(places int) (string, string) {
	d, s := n.digits, n.scale
	if s > places {
		cut := s - places
		up := cut <= len(d) && d[len(d)-cut] >= '5'
		d = d[:max(len(d)-cut, 0)]
		if up {
			d = increment(d)
		}
		s = places
	}
	if s < places {
		d += strings.Repeat("0", places-s)
	}
	for len(d) <= places {
		d = "0" + d
	}
	return trimLeadingZeros(d[:len(d)-places]), d[len(d)-places:]
}

func trimLeadingZeros(d string) string {
	if d = strings.TrimLeft(d, "0"); d == "" {
		return "0"
	}
	return d
}

func increment(d string) string {
	b := []byte(d)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] != '9' {
			b[i]++
			return string(b)
		}
		b[i] = '0'
	}
	return "1" + string(b)
}

// boundary is whether a separator follows the digit that has k digits to its right: the group sizes count from the right, the last repeats, and a 0 ends the list.
func boundary(sizes []int, k int) bool {
	if k <= 0 {
		return false
	}
	sum := 0
	for i := 0; ; i++ {
		size := sizes[min(i, len(sizes)-1)]
		if len(sizes) == 0 || size <= 0 {
			return false
		}
		sum += size
		if sum == k {
			return true
		}
		if sum > k {
			return false
		}
	}
}

func group(d, sep string, sizes []int) string {
	if len(sizes) == 0 || sep == "" {
		return d
	}
	var b strings.Builder
	for i, c := range d {
		if i > 0 && boundary(sizes, len(d)-i) {
			b.WriteString(sep)
		}
		b.WriteRune(c)
	}
	return b.String()
}

func withPoint(ip, fp, dec string) string {
	if fp == "" {
		return ip
	}
	return ip + dec + fp
}

func isStandard(f string) (kind byte, places int, given, ok bool) {
	if f == "" {
		return 'G', 0, false, true
	}
	c := f[0] | 0x20
	if len(f) > 3 || c < 'a' || c > 'z' {
		return 0, 0, false, false
	}
	if len(f) == 1 {
		return f[0], 0, false, true
	}
	p, err := strconv.Atoi(f[1:])
	if err != nil || p < 0 || f[1] == '+' || f[1] == '-' {
		return 0, 0, false, false
	}
	return f[0], p, true, true
}

func formatNumber(n number, f string, c *culture.Culture) any {
	if kind, places, given, ok := isStandard(f); ok {
		return standardNumber(n, kind, places, given, c)
	}
	return customNumber(n, f, c)
}

// pattern writes a number into a culture's pattern: n is the number, the symbol stands for sym, and - for the culture's sign.
func pattern(pat, body, symMark, sym, neg string) string {
	var b strings.Builder
	for _, r := range pat {
		switch string(r) {
		case "n":
			b.WriteString(body)
		case symMark:
			b.WriteString(sym)
		case "-":
			b.WriteString(neg)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func standardNumber(n number, kind byte, places int, given bool, c *culture.Culture) any {
	sign := func(ip, fp string) bool { return n.neg && trimZeros(ip+fp) != "0" }
	switch kind | 0x20 {
	case 'n':
		ip, fp := n.fixed(digitsOr(places, given, c.Num.Digits))
		body := withPoint(group(ip, c.Num.Grp, c.Num.Sizes), fp, c.Num.Dec)
		if sign(ip, fp) {
			return pattern(c.Num.NegPat, body, "", "", c.Num.Neg)
		}
		return body
	case 'f':
		ip, fp := n.fixed(digitsOr(places, given, c.Num.Digits))
		return signed(sign(ip, fp), c, withPoint(ip, fp, c.Num.Dec))
	case 'c':
		ip, fp := n.fixed(digitsOr(places, given, c.Cur.Digits))
		body := withPoint(group(ip, c.Cur.Grp, c.Cur.Sizes), fp, c.Cur.Dec)
		if sign(ip, fp) {
			return pattern(c.Cur.Negate, body, "¤", c.Cur.Sym, c.Num.Neg)
		}
		return pattern(c.Cur.Pos, body, "¤", c.Cur.Sym, c.Num.Neg)
	case 'p':
		ip, fp := n.shifted(2).fixed(digitsOr(places, given, c.Pct.Digits))
		body := withPoint(group(ip, c.Pct.Grp, c.Pct.Sizes), fp, c.Pct.Dec)
		if sign(ip, fp) {
			return pattern(c.Pct.Negate, body, "%", c.Pct.Sym, c.Num.Neg)
		}
		return pattern(c.Pct.Pos, body, "%", c.Pct.Sym, c.Num.Neg)
	case 'd':
		if !n.whole {
			return nil
		}
		d := n.digits
		if len(d) < places {
			d = strings.Repeat("0", places-len(d)) + d
		}
		return signed(n.neg, c, d)
	case 'x':
		return hexNumber(n, kind, places)
	case 'e':
		return scientific(n, kind, given, places, c)
	case 'g', 'r':
		if kind|0x20 == 'r' && !n.float {
			return nil
		}
		return general(n, given, places, kind, c)
	}
	return nil
}

func digitsOr(places int, given bool, dflt int) int {
	if given {
		return places
	}
	return dflt
}

func signed(neg bool, c *culture.Culture, s string) string {
	if neg {
		return c.Num.Neg + s
	}
	return s
}

// hexNumber is a whole number in hexadecimal; a negative one is its two's complement at the width of its type, 32 bits where the type is not known and the number fits.
func hexNumber(n number, kind byte, places int) any {
	if !n.whole {
		return nil
	}
	u, _ := new(big.Int).SetString(n.digits, 10)
	v := u.Uint64()
	if n.neg {
		bits := n.bits
		if bits == 0 {
			bits = 64
			if v <= 1<<31 {
				bits = 32
			}
		}
		if v = ^v + 1; bits < 64 {
			v &= 1<<uint(bits) - 1
		}
	}
	h := strconv.FormatUint(v, 16)
	if kind == 'X' {
		h = strings.ToUpper(h)
	}
	if len(h) < places {
		h = strings.Repeat("0", places-len(h)) + h
	}
	return h
}

// general is the G and R formats: a float is read at 15 digits (7 for a real), 17 (9) where the precision asks for more, and an exponent form is written for an exponent of the precision or more, or below -5.
func general(n number, given bool, places int, kind byte, c *culture.Culture) string {
	prec, limit := 0, 0
	if given {
		prec, limit = places, places
	}
	if n.float {
		usual := 15 - 8*boolInt(n.single)
		switch {
		case kind|0x20 == 'r':
			n = n.roundTrip()
			prec, limit = 0, usual
		case prec > usual:
			n = n.at(usual + 2)
		case prec == 0:
			prec, limit = usual, usual
		}
	}
	d := n.digits
	if prec > 0 && len(d) > prec {
		cut := len(d) - prec
		up := d[prec] >= '5'
		d = d[:prec]
		if up {
			d = increment(d)
		}
		n.digits, n.scale = d, n.scale-cut
		if n.scale < 0 {
			n.digits, n.scale = n.digits+strings.Repeat("0", -n.scale), 0
		}
	}
	sign := ""
	if n.neg && !n.isZero() {
		sign = c.Num.Neg
	}
	if limit == 0 {
		ip, fp := n.fixed(n.scale)
		return sign + withPoint(ip, fp, c.Num.Dec)
	}
	t := strings.TrimRight(n.digits, "0")
	if t == "" {
		return sign + "0"
	}
	exp := len(n.digits) - n.scale - 1
	if exp >= limit || exp <= -5 {
		m := t[:1]
		if len(t) > 1 {
			m += c.Num.Dec + t[1:]
		}
		es := "+"
		if exp < 0 {
			es, exp = "-", -exp
		}
		return sign + m + expChar(kind) + es + pad2(strconv.Itoa(exp), 2)
	}
	ip, fp := n.fixed(n.scale)
	return sign + withPoint(ip, strings.TrimRight(fp, "0"), c.Num.Dec)
}

func expChar(kind byte) string {
	if kind == 'g' {
		return "e"
	}
	return "E"
}

func pad2(s string, width int) string {
	for len(s) < width {
		s = "0" + s
	}
	return s
}

func scientific(n number, kind byte, given bool, places int, c *culture.Culture) string {
	if !given {
		places = 6
	}
	if n.float {
		usual, most := 15, 17
		if n.single {
			usual, most = 7, 9
		}
		if places+1 > usual {
			n = n.at(most)
		}
	}
	d, exp := n.digits, len(n.digits)-n.scale-1
	if n.isZero() {
		d, exp = "0", 0
	}
	if len(d) > places+1 {
		up := d[places+1] >= '5'
		d = d[:places+1]
		if up {
			if d = increment(d); len(d) > places+1 {
				d, exp = d[:places+1], exp+1
			}
		}
	}
	d += strings.Repeat("0", places+1-len(d))
	m := withPoint(d[:1], d[1:], c.Num.Dec)
	es := "+"
	if exp < 0 {
		es, exp = "-", -exp
	}
	out := m + string(kind) + es + pad2(strconv.Itoa(exp), 3)
	if n.neg {
		out = c.Num.Neg + out
	}
	return out
}

// buffer is a number as .NET keeps it for a custom format: its digits with no trailing zero, and the place of the point (the value is 0.dig times 10^scale); no digit is zero.
type buffer struct {
	dig   []byte
	scale int
	neg   bool
}

func (n number) buffer() buffer {
	d := strings.TrimRight(n.digits, "0")
	if d == "" {
		return buffer{neg: n.neg}
	}
	return buffer{dig: []byte(d), scale: len(n.digits) - n.scale, neg: n.neg}
}

// round keeps pos digits, half up; a number that rounds to nothing is zero and loses its sign.
func (b *buffer) round(pos int) {
	i := 0
	for i < pos && i < len(b.dig) {
		i++
	}
	if i == pos && i < len(b.dig) && b.dig[i] >= '5' {
		for i > 0 && b.dig[i-1] == '9' {
			i--
		}
		if i > 0 {
			b.dig[i-1]++
		} else {
			b.scale++
			b.dig = []byte{'1'}
			i = 1
		}
	} else {
		for i > 0 && b.dig[i-1] == '0' {
			i--
		}
	}
	if i == 0 {
		b.scale, b.neg = 0, false
	}
	b.dig = b.dig[:i]
}

// findSection is where section 0, 1 or 2 of a custom pattern starts, 0 where the pattern has no such section or it is empty.
func findSection(f []rune, section int) int {
	if section == 0 {
		return 0
	}
	for src := 0; src < len(f); {
		ch := f[src]
		src++
		switch ch {
		case '\'', '"':
			for src < len(f) && f[src] != ch {
				src++
			}
			if src < len(f) {
				src++
			}
		case '\\':
			if src < len(f) {
				src++
			}
		case ';':
			if section--; section != 0 {
				continue
			}
			if src < len(f) && f[src] != ';' {
				return src
			}
			return 0
		}
	}
	return 0
}

// customNumber is .NET's custom numeric format: the digits fill the placeholders from the right, text between them is copied, and up to three sections choose by the sign and zero.
func customNumber(n number, f string, c *culture.Culture) any {
	fr := []rune(f)
	b := n.buffer()
	pick := 0
	if len(b.dig) == 0 {
		pick = 2
	} else if b.neg {
		pick = 1
	}
	section := findSection(fr, pick)
	var digitCount, decimalPos, firstDigit, lastDigit, thousandPos, thousandCount, scaleAdjust int
	var scientificForm, thousandSeps bool
	for {
		digitCount, decimalPos, firstDigit, lastDigit = 0, -1, 1<<30, 0
		thousandPos, thousandCount, scaleAdjust = -1, 0, 0
		scientificForm, thousandSeps = false, false
		for src := section; src < len(fr); {
			ch := fr[src]
			src++
			if ch == ';' {
				break
			}
			switch ch {
			case '#':
				digitCount++
			case '0':
				if firstDigit == 1<<30 {
					firstDigit = digitCount
				}
				digitCount++
				lastDigit = digitCount
			case '.':
				if decimalPos < 0 {
					decimalPos = digitCount
				}
			case ',':
				if digitCount > 0 && decimalPos < 0 {
					if thousandPos >= 0 {
						if thousandPos == digitCount {
							thousandCount++
							break
						}
						thousandSeps = true
					}
					thousandPos, thousandCount = digitCount, 1
				}
			case '%':
				scaleAdjust += 2
			case '‰':
				scaleAdjust += 3
			case '\'', '"':
				for src < len(fr) && fr[src] != ch {
					src++
				}
				if src < len(fr) {
					src++
				}
			case '\\':
				if src < len(fr) {
					src++
				}
			case 'E', 'e':
				if (src < len(fr) && fr[src] == '0') || (src+1 < len(fr) && (fr[src] == '+' || fr[src] == '-') && fr[src+1] == '0') {
					for src++; src < len(fr) && fr[src] == '0'; src++ {
					}
					scientificForm = true
				}
			}
		}
		if decimalPos < 0 {
			decimalPos = digitCount
		}
		if thousandPos >= 0 {
			if thousandPos == decimalPos {
				scaleAdjust -= thousandCount * 3
			} else {
				thousandSeps = true
			}
		}
		if len(b.dig) != 0 {
			b.scale += scaleAdjust
			pos := b.scale + digitCount - decimalPos
			if scientificForm {
				pos = digitCount
			}
			b.round(pos)
			if len(b.dig) == 0 {
				if next := findSection(fr, 2); next != section {
					section = next
					continue
				}
			}
		} else {
			b.neg, b.scale = false, 0
		}
		break
	}
	if firstDigit < decimalPos {
		firstDigit = decimalPos - firstDigit
	} else {
		firstDigit = 0
	}
	if lastDigit > decimalPos {
		lastDigit = decimalPos - lastDigit
	} else {
		lastDigit = 0
	}
	var digPos, adjust int
	if scientificForm {
		digPos, adjust = decimalPos, 0
	} else {
		digPos, adjust = max(b.scale, decimalPos), b.scale-decimalPos
	}
	var out strings.Builder
	if b.neg && section == 0 {
		out.WriteString(c.Num.Neg)
	}
	cur := 0
	next := func() byte {
		if cur < len(b.dig) {
			cur++
			return b.dig[cur-1]
		}
		if digPos > lastDigit {
			return '0'
		}
		return 0
	}
	sep := func() {
		if thousandSeps && digPos > 1 && boundary(c.Num.Sizes, digPos-1) {
			out.WriteString(c.Num.Grp)
		}
	}
	decimalWritten := false
	for src := section; src < len(fr); {
		ch := fr[src]
		src++
		if ch == ';' {
			break
		}
		if adjust > 0 && (ch == '#' || ch == '0' || ch == '.') {
			for ; adjust > 0; adjust-- {
				if d := next(); d != 0 {
					out.WriteByte(d)
				}
				sep()
				digPos--
			}
		}
		switch ch {
		case '#', '0':
			var d byte
			if adjust < 0 {
				adjust++
				if digPos <= firstDigit {
					d = '0'
				}
			} else {
				d = next()
			}
			if d != 0 {
				out.WriteByte(d)
				sep()
			}
			digPos--
		case '.':
			if digPos != 0 || decimalWritten {
				break
			}
			if lastDigit < 0 || (decimalPos < digitCount && cur < len(b.dig)) {
				out.WriteString(c.Num.Dec)
				decimalWritten = true
			}
		case '‰':
			out.WriteString(c.Num.Mille)
		case '%':
			out.WriteString(c.Pct.Sym)
		case ',':
		case '\'', '"':
			for src < len(fr) && fr[src] != ch {
				out.WriteRune(fr[src])
				src++
			}
			if src < len(fr) {
				src++
			}
		case '\\':
			if src < len(fr) {
				out.WriteRune(fr[src])
				src++
			}
		case 'E', 'e':
			if !scientificForm {
				out.WriteRune(ch)
				if src < len(fr) {
					if fr[src] == '+' || fr[src] == '-' {
						out.WriteRune(fr[src])
						src++
					}
					for src < len(fr) && fr[src] == '0' {
						out.WriteRune(fr[src])
						src++
					}
				}
				break
			}
			positive, digits := false, 0
			switch {
			case src < len(fr) && fr[src] == '0':
				digits++
			case src+1 < len(fr) && fr[src] == '+' && fr[src+1] == '0':
				positive = true
			case src+1 < len(fr) && fr[src] == '-' && fr[src+1] == '0':
			default:
				out.WriteRune(ch)
				continue
			}
			for src++; src < len(fr) && fr[src] == '0'; src++ {
				digits++
			}
			digits = min(digits, 10)
			exp := 0
			if len(b.dig) != 0 {
				exp = b.scale - decimalPos
			}
			out.WriteRune(ch)
			if exp < 0 {
				out.WriteString(c.Num.Neg)
				exp = -exp
			} else if positive {
				out.WriteString("+")
			}
			out.WriteString(pad2(strconv.Itoa(exp), digits))
			scientificForm = false
		default:
			out.WriteRune(ch)
		}
	}
	return out.String()
}
