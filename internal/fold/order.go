// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package fold

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// elem is one weight of a text: a primary one (the letter, whatever its case or accent), a secondary one (the accent) and the case (1 for a capital), which only a case-sensitive order reads.
type elem struct {
	p uint32
	s uint16
	t uint8
}

func capital(r rune) uint8 {
	if unicode.IsUpper(r) {
		return 1
	}
	return 0
}

// foreign is the primary weight of a character no code page 1252 byte stands for, above every character that does.
const foreign = 1000

var space = elem{p: uint32(varWeight[' '][0])}

func at(e []elem, i int, pad elem) elem {
	if i < len(e) {
		return e[i]
	}
	return pad
}

func cmpUint(a, b uint32) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// compareASCII orders two texts of ASCII characters alone, where no weight is secondary.
func compareASCII(a, b string) (int, bool) {
	n := max(len(a), len(b))
	for i := 0; i < n; i++ {
		pa, pb := space.p, space.p
		if i < len(a) {
			if a[i] >= 0x80 {
				return 0, false
			}
			pa = uint32(varWeight[a[i]][0])
		}
		if i < len(b) {
			if b[i] >= 0x80 {
				return 0, false
			}
			pb = uint32(varWeight[b[i]][0])
		}
		if pa != pb {
			if pa < pb {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, true
}

// elemsOf appends the weights of s, a character that stands for two letters (a ligature, the sharp s) as two.
func elemsOf(s string, dst []elem) []elem {
	for _, r := range s {
		dst = appendRune(dst, r)
	}
	return dst
}

func appendRune(dst []elem, r rune) []elem {
	b, ok := toByte(r)
	if !ok {
		return append(dst, elem{p: foreign + uint32(foldRune(r)), t: capital(r)})
	}
	t := capital(fromByte(b))
	if x, ok := varExpand[b]; ok {
		return append(dst,
			elem{p: uint32(varWeight[x[0]][0]), s: uint16(x[2]), t: t},
			elem{p: uint32(varWeight[x[1]][0]), t: t})
	}
	w := varWeight[b]
	return append(dst, elem{p: uint32(w[0]), s: uint16(w[1]), t: t})
}

// CompareRune orders two characters as Compare orders the texts that hold them alone.
func CompareRune(a, b rune) int {
	var ba, bb [2]elem
	return compareElems(appendRune(ba[:0], a), appendRune(bb[:0], b), space)
}

func compareElems(ea, eb []elem, pad elem) int {
	n := max(len(ea), len(eb))
	for i := 0; i < n; i++ {
		if c := cmpUint(at(ea, i, pad).p, at(eb, i, pad).p); c != 0 {
			return c
		}
	}
	for i := 0; i < n; i++ {
		if c := cmpUint(uint32(at(ea, i, pad).s), uint32(at(eb, i, pad).s)); c != 0 {
			return c
		}
	}
	return 0
}

// toByte is the byte of code page 1252 that r is.
func toByte(r rune) (uint8, bool) {
	switch {
	case r < 0x80, r >= 0xA0 && r <= 0xFF:
		return uint8(r), true
	case r == 0x81 || r == 0x8D || r == 0x8F || r == 0x90 || r == 0x9D:
		return uint8(r), true
	}
	for i, h := range cp1252High {
		if h == r && h != 0xFFFD {
			return uint8(0x80 + i), true
		}
	}
	return 0, false
}

// fromByte is the character a byte of code page 1252 is.
func fromByte(b uint8) rune {
	if b >= 0x80 && b < 0xA0 && cp1252High[b-0x80] != 0xFFFD {
		return cp1252High[b-0x80]
	}
	return rune(b)
}

// foldRune is r read as its small letter where that takes as many bytes, so a key keeps the places of the characters it stands for.
func foldRune(r rune) rune {
	if l := unicode.ToLower(r); utf8.RuneLen(l) == utf8.RuneLen(r) {
		return l
	}
	return r
}

func keyFrom(s string, from int) string {
	var b strings.Builder
	b.Grow(len(s))
	b.WriteString(s[:from])
	for i := from; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			b.WriteByte(s[i]) // not UTF-8: kept as it is
			i++
			continue
		}
		i += n
		if x, ok := toByte(r); ok {
			r = fromByte(varFold[x])
		} else {
			r = foldRune(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}
