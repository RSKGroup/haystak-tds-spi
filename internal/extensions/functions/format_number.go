// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// number is the argument of FORMAT as exact digits: its value is digits * 10^-scale.
type number struct {
	neg    bool
	digits string
	scale  int
	whole  bool
	float  bool
}

func numberOf(v any) (number, bool) {
	switch x := v.(type) {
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
	case string:
		f, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return number{}, false
		}
		return floatNumber(f, 64)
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
	prec := 14
	if bits == 32 {
		prec = 6
	}
	mant, exp, _ := strings.Cut(strconv.FormatFloat(math.Abs(x), 'e', prec, bits), "e")
	e, _ := strconv.Atoi(exp)
	digits, scale := strings.Replace(mant, ".", "", 1), prec-e
	if scale < 0 {
		digits, scale = digits+strings.Repeat("0", -scale), 0
	}
	return number{neg: x < 0, digits: trimZeros(digits), scale: scale, float: true}, true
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

// scaledDown is n divided by 10^places.
func (n number) scaledDown(places int) number {
	n.scale += places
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

func group(d string) string {
	var b strings.Builder
	for i, c := range d {
		if i > 0 && (len(d)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

func withPoint(ip, fp string) string {
	if fp == "" {
		return ip
	}
	return ip + "." + fp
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
	if err != nil || p < 0 {
		return 0, 0, false, false
	}
	return f[0], p, true, true
}

func formatNumber(n number, f string) any {
	if kind, places, given, ok := isStandard(f); ok {
		return standardNumber(n, kind, places, given)
	}
	return customNumber(n, f)
}

func standardNumber(n number, kind byte, places int, given bool) any {
	dflt := func() int {
		if given {
			return places
		}
		return 2
	}
	switch kind | 0x20 {
	case 'n', 'f', 'c':
		ip, fp := n.fixed(dflt())
		sign := n.neg && trimZeros(ip+fp) != "0"
		var out string
		switch kind | 0x20 {
		case 'n':
			out = withPoint(group(ip), fp)
		case 'f':
			out = withPoint(ip, fp)
		default:
			out = "$" + withPoint(group(ip), fp)
			if sign {
				return "(" + out + ")"
			}
		}
		if sign {
			out = "-" + out
		}
		return out
	case 'p':
		ip, fp := n.shifted(2).fixed(dflt())
		out := withPoint(group(ip), fp) + "%"
		if n.neg && trimZeros(ip+fp) != "0" {
			out = "-" + out
		}
		return out
	case 'd':
		if !n.whole {
			return nil
		}
		d := n.digits
		if len(d) < places {
			d = strings.Repeat("0", places-len(d)) + d
		}
		if n.neg {
			d = "-" + d
		}
		return d
	case 'x':
		return hexNumber(n, kind, places)
	case 'e':
		return scientific(n, kind, given, places)
	case 'g', 'r':
		if kind|0x20 == 'r' && !n.float {
			return nil
		}
		return general(n)
	}
	return nil
}

func hexNumber(n number, kind byte, places int) any {
	if !n.whole {
		return nil
	}
	u, _ := new(big.Int).SetString(n.digits, 10)
	v := u.Uint64()
	if n.neg {
		if v <= 1<<31 {
			v = uint64(uint32(-int64(v)))
		} else {
			v = ^v + 1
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

func general(n number) string {
	sign := ""
	if n.neg {
		sign = "-"
	}
	if !n.float {
		ip, fp := n.fixed(n.scale)
		return sign + withPoint(ip, fp)
	}
	d := strings.TrimRight(n.digits, "0")
	if d == "" {
		return "0"
	}
	exp := len(n.digits) - n.scale - 1
	if exp >= 15 || exp <= -5 {
		m := d[:1]
		if len(d) > 1 {
			m += "." + d[1:]
		}
		es := "+"
		if exp < 0 {
			es, exp = "-", -exp
		}
		return sign + m + "E" + es + pad2(strconv.Itoa(exp), 2)
	}
	ip, fp := n.fixed(n.scale)
	return sign + withPoint(ip, strings.TrimRight(fp, "0"))
}

func pad2(s string, width int) string {
	for len(s) < width {
		s = "0" + s
	}
	return s
}

func scientific(n number, kind byte, given bool, places int) string {
	if !given {
		places = 6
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
	m := withPoint(d[:1], d[1:])
	es := "+"
	if exp < 0 {
		es, exp = "-", -exp
	}
	out := m + string(kind) + es + pad2(strconv.Itoa(exp), 3)
	if n.neg {
		out = "-" + out
	}
	return out
}

// section is one ;-separated part of a custom pattern: literal text around one run of digit placeholders.
type section struct {
	pre, post         string
	intPat, fracPat   string
	hasPlaceholder    bool
	percents, commasT int
	groups            bool
	bad               bool
}

func parseSection(p string) section {
	var s section
	state := 0
	for i := 0; i < len(p); i++ {
		c := p[i]
		isDigit := c == '0' || c == '#'
		switch {
		case state == 0 && isDigit:
			state, s.hasPlaceholder = 1, true
			s.intPat += string(c)
		case state == 0 && c == '.' && i+1 < len(p) && (p[i+1] == '0' || p[i+1] == '#'):
			state, s.hasPlaceholder = 2, true
		case state == 0 && (c == '.' || c == ','):
			s.pre += string(c)
		case state == 0:
			if c == '%' {
				s.percents++
			}
			s.pre += string(c)
		case state == 1 && isDigit:
			s.intPat += string(c)
		case state == 1 && c == ',':
			s.intPat += ","
		case state == 1 && c == '.':
			state = 2
		case state == 2 && isDigit:
			s.fracPat += string(c)
		case state == 2 && c == ',':
		case isDigit:
			s.bad = true
		default:
			state = 3
			if c == '%' {
				s.percents++
			}
			s.post += string(c)
		}
	}
	if s.hasPlaceholder {
		trailing := len(s.intPat) - len(strings.TrimRight(s.intPat, ","))
		s.commasT = trailing
		s.intPat = strings.TrimRight(s.intPat, ",")
		s.groups = strings.Contains(s.intPat, ",")
		s.intPat = strings.ReplaceAll(s.intPat, ",", "")
	}
	return s
}

func customNumber(n number, f string) any {
	parts := strings.Split(f, ";")
	pick := 0
	switch {
	case n.isZero() && len(parts) == 3:
		pick = 2
	case n.neg && len(parts) >= 2 && !n.isZero():
		pick = 1
	}
	out, zero, ok := renderSection(n, parts[pick], pick == 1)
	if !ok {
		return nil
	}
	if zero && pick != 2 {
		pick = 0
		if len(parts) == 3 {
			pick = 2
		}
		out, _, ok = renderSection(n, parts[pick], false)
		if !ok {
			return nil
		}
	}
	return out
}

// renderSection writes n in one section of a custom pattern; zero says the digits it wrote are all zero, and abs that the pattern is the negative one, which writes no minus.
func renderSection(n number, pattern string, abs bool) (string, bool, bool) {
	s := parseSection(pattern)
	if !s.hasPlaceholder {
		return pattern, false, true
	}
	if s.bad {
		return "", false, false
	}
	v := n
	for i := 0; i < s.percents; i++ {
		v = v.shifted(2)
	}
	v = v.scaledDown(3 * s.commasT)
	fracMin := strings.Count(s.fracPat, "0")
	ip, fp := v.fixed(len(s.fracPat))
	zero := trimZeros(ip+fp) == "0"
	fp = strings.TrimRight(fp, "0")
	for len(fp) < fracMin {
		fp += "0"
	}
	if ip = strings.TrimLeft(ip, "0"); len(ip) < strings.Count(s.intPat, "0") {
		ip = strings.Repeat("0", strings.Count(s.intPat, "0")-len(ip)) + ip
	}
	if s.groups {
		ip = group(ip)
	}
	out := s.pre + withPoint(ip, fp) + s.post
	if n.neg && !abs && !zero {
		out = "-" + out
	}
	return out, zero, true
}
