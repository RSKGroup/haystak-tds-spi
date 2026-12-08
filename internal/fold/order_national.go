// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package fold

import (
	"unicode"
	"unicode/utf8"
)

// Kind is the rules a text is ordered and equated by: a varchar's (the SQL sort order of code page 1252) or an nvarchar's (the Windows word sort of the same locale).
type Kind uint8

const (
	Varchar Kind = iota
	National
)

// special is a character that counts only by its place: after the whole text has compared equal, the one with the earlier place (the number of weights before it) and the lower rank comes first.
type special struct {
	pos  int
	rank uint8
}

var natSpace = elem{p: natSpaceP, s: natSpaceS}

// CompareKind orders a and b as SQL Server does under SQL_Latin1_General_CP1_CI_AS for a text of kind k.
func CompareKind(a, b string, k Kind) int {
	if k == National {
		return compareNational(a, b)
	}
	return Compare(a, b)
}

// EqualKind is whether SQL Server finds a and b equal as texts of kind k.
func EqualKind(a, b string, k Kind) bool { return CompareKind(a, b, k) == 0 }

// KeyKind is s as it equals among the texts of kind k; the key of a national text is not a text, only a value two equal texts share.
func KeyKind(s string, k Kind) string {
	if k == National {
		return keyNational(s)
	}
	return Key(s)
}

// ValueKind is Value for a text of kind k.
func ValueKind(v any, k Kind) any {
	if s, ok := v.(string); ok && k == National {
		return keyNational(s)
	}
	return Value(v)
}

func natLookup(r rune) (natChar, bool) {
	if r >= 0 && r < 0x250 {
		return natChars[r], true
	}
	for _, sp := range natSpans[1:] {
		if r >= sp.lo && r <= sp.hi {
			return natChars[sp.at+int(r-sp.lo)], true
		}
	}
	return natChar{}, false
}

// natRune is the weights of the character r: up to two elements (two for a ligature or a sharp s), or none and the rank of a character that counts only by its place, or none and rank 0 for a character that weighs nothing at all.
func natRune(r rune) (el [2]elem, n int, rank uint8) {
	c, ok := natLookup(r)
	switch {
	case !ok:
		if weighsNothing(r) {
			return el, 0, 0
		}
		el[0] = elem{p: foreign + uint32(unicode.ToLower(r)), t: capital(r)}
		return el, 1, 0
	case c.sp == natExpands:
		x := natExpand[r]
		t := capital(r)
		el[0], el[1] = elem{p: uint32(x[0].p), s: uint16(x[0].s), t: t}, elem{p: uint32(x[1].p), s: uint16(x[1].s), t: t}
		return el, 2, 0
	case c.p != 0:
		el[0] = elem{p: uint32(c.p), s: uint16(c.s), t: capital(r)}
		return el, 1, 0
	}
	return el, 0, c.sp
}

// natElems appends the weights of s and the places of its special characters; the trailing spaces are not kept, they pad.
func natElems(s string, el []elem, sps []special) ([]elem, []special) {
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			el = append(el, elem{p: foreign + utf8.MaxRune + 1 + uint32(s[i])})
			i++
			continue
		}
		i += n
		x, k, rank := natRune(r)
		el = append(el, x[:k]...)
		if k == 0 && rank != 0 {
			sps = append(sps, special{len(el), rank})
		}
	}
	for len(el) > 0 && el[len(el)-1].p == natSpace.p && el[len(el)-1].s == natSpace.s {
		el = el[:len(el)-1]
	}
	return el, sps
}

// compareNatASCII orders two texts of ASCII characters that all weigh something, where only the weights decide.
func compareNatASCII(a, b string) (int, bool) {
	n := max(len(a), len(b))
	for i := 0; i < n; i++ {
		pa, pb := uint16(natSpaceP), uint16(natSpaceP)
		if i < len(a) {
			if a[i] >= 0x80 || natChars[a[i]].p == 0 {
				return 0, false
			}
			pa = natChars[a[i]].p
		}
		if i < len(b) {
			if b[i] >= 0x80 || natChars[b[i]].p == 0 {
				return 0, false
			}
			pb = natChars[b[i]].p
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

func compareNational(a, b string) int {
	if c, ok := compareNatASCII(a, b); ok {
		return c
	}
	var ba, bb [32]elem
	var sa, sb [4]special
	ea, spa := natElems(a, ba[:0], sa[:0])
	eb, spb := natElems(b, bb[:0], sb[:0])
	if c := compareElems(ea, eb, natSpace); c != 0 {
		return c
	}
	return compareSpecials(spa, spb)
}

func compareSpecials(spa, spb []special) int {
	for i := 0; i < len(spa) && i < len(spb); i++ {
		if spa[i].pos != spb[i].pos {
			return cmpUint(uint32(spa[i].pos), uint32(spb[i].pos))
		}
		if spa[i].rank != spb[i].rank {
			return cmpUint(uint32(spa[i].rank), uint32(spb[i].rank))
		}
	}
	return cmpUint(uint32(len(spa)), uint32(len(spb)))
}

// CompareCS orders a and b as a case-sensitive collation of the same rules does: by the letters, by the accents, by the case of each letter (a small letter before its capital, or after it where upperFirst), then by the places of the special characters.
func CompareCS(a, b string, k Kind, upperFirst bool) int {
	var ba, bb [32]elem
	var sa, sb [4]special
	var ea, eb []elem
	var spa, spb []special
	pad := space
	if k == National {
		ea, spa = natElems(a, ba[:0], sa[:0])
		eb, spb = natElems(b, bb[:0], sb[:0])
		pad = natSpace
	} else {
		ea, eb = elemsOf(a, ba[:0]), elemsOf(b, bb[:0])
	}
	if c := compareElems(ea, eb, pad); c != 0 {
		return c
	}
	for i := 0; i < max(len(ea), len(eb)); i++ {
		if ta, tb := at(ea, i, pad).t, at(eb, i, pad).t; ta != tb {
			if (ta < tb) != upperFirst {
				return -1
			}
			return 1
		}
	}
	return compareSpecials(spa, spb)
}

// CompareChar orders two characters as a range of LIKE does under a case-sensitive Windows collation: by the first letter of each and its case, a character of two letters (a ligature) after the one letter it begins with and two ligatures by code point.
func CompareChar(a, b rune) int {
	var ba, bb [2]elem
	ea, _ := natElems(string(a), ba[:0], nil)
	eb, _ := natElems(string(b), bb[:0], nil)
	if len(ea) > 1 && len(eb) > 1 {
		return cmpUint(uint32(a), uint32(b))
	}
	fa, fb := ea[:min(1, len(ea))], eb[:min(1, len(eb))]
	if c := compareElems(fa, fb, natSpace); c != 0 {
		return c
	}
	if ta, tb := at(fa, 0, natSpace).t, at(fb, 0, natSpace).t; ta != tb {
		return cmpUint(uint32(ta), uint32(tb))
	}
	return compareElems(ea[len(fa):], eb[len(fb):], natSpace)
}

// CompareCharCI orders two characters as a range of LIKE does where the condition is case-insensitive and the text an nvarchar, or a varchar under a Windows collation: as CompareChar does without the case of a letter, so a capital and its small letter are one.
func CompareCharCI(a, b rune) int {
	var ba, bb [2]elem
	ea, _ := natElems(string(a), ba[:0], nil)
	eb, _ := natElems(string(b), bb[:0], nil)
	if len(ea) > 1 && len(eb) > 1 {
		return cmpUint(uint32(a), uint32(b))
	}
	fa, fb := ea[:min(1, len(ea))], eb[:min(1, len(eb))]
	if c := compareElems(fa, fb, natSpace); c != 0 {
		return c
	}
	return compareElems(ea[len(fa):], eb[len(fb):], natSpace)
}

func keyNational(s string) string {
	var ba [32]elem
	var sa [4]special
	el, sps := natElems(s, ba[:0], sa[:0])
	out := make([]byte, 0, 4*len(el)+1+4*len(sps))
	for _, e := range el {
		out = append(out, byte(e.p>>16), byte(e.p>>8), byte(e.p), byte(e.s))
	}
	out = append(out, 0xFF)
	for _, sp := range sps {
		out = append(out, byte(sp.pos>>16), byte(sp.pos>>8), byte(sp.pos), sp.rank)
	}
	return string(out)
}
