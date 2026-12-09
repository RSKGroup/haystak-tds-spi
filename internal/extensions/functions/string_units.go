// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/internal/units"
)

// The string functions that give or take a position count UTF-16 code units, as SQL Server does: a character above U+FFFF is two. A cut that falls between the two units of one character leaves a unit with no partner, which the engine's UTF-8 text cannot hold, so it reads as U+FFFD (one unit, as it was).

// charIndex is CHARINDEX(find, s, start): the 1-based position, in code units, of the first match at or after start; 0 for no match, an empty find or an empty s; a start below 1 reads as 1, and one that falls inside a character begins after it.
func charIndex(find, s string, start int64) int64 {
	if find == "" {
		return 0
	}
	if start < 1 {
		start = 1
	}
	off, unit := units.Offset(s, int(start-1))
	j := strings.Index(fold.Key(s[off:]), fold.Key(find))
	if j < 0 {
		return 0
	}
	return int64(unit + units.Len(s[off:off+j]) + 1)
}

// leftRight is LEFT and RIGHT: the first or last n code units of the text.
func leftRight(a []any, left bool) any {
	n, ok := argInt(a, 1)
	if !ok {
		return nil
	}
	str, ok := textOrNull(a, 0)
	if !ok {
		return nil
	}
	u := units.Of(str)
	if n <= 0 {
		return ""
	}
	if int(n) >= len(u) {
		return units.Text(u)
	}
	if left {
		return units.Text(u[:n])
	}
	return units.Text(u[len(u)-int(n):])
}

// substr is SQL Server's 1-based SUBSTRING over code units.
func substr(str string, start, length int) string {
	u := units.Of(str)
	if start < 1 {
		length += start - 1
		start = 1
	}
	if start > len(u) || length <= 0 {
		return ""
	}
	end := start - 1 + length
	if end > len(u) {
		end = len(u)
	}
	return units.Text(u[start-1 : end])
}

// stuff is STUFF: length code units from start are replaced by ins; NULL where start is not inside the text or length is negative.
func stuff(str string, start, length int, ins string) any {
	u := units.Of(str)
	if start < 1 || start > len(u) || length < 0 {
		return nil
	}
	st, end := start-1, start-1+length
	if end > len(u) {
		end = len(u)
	}
	out := append(append(append(make([]uint16, 0, len(u)+len(ins)), u[:st]...), units.Of(ins)...), u[end:]...)
	return units.Text(out)
}

// patIndex is PATINDEX: the 1-based position, in code units, of the first character the pattern matches from; the pattern reads as LIKE reads it, a pattern with no % before it begins at the first character, one with no % at its end ends at the end of the text (the spaces there that the pattern does not reach do not count), and one with a [ that no ] closes matches nothing. Both arrive folded.
func patIndex(pattern, s string) int64 {
	p, str := []rune(pattern), []rune(s)
	if !closedSets(p) {
		return 0
	}
	anywhere := len(p) > 0 && p[0] == '%'
	for len(p) > 0 && p[0] == '%' {
		p = p[1:]
	}
	if anywhere && len(p) == 0 {
		return 1
	}
	for i := 0; i <= len(str); i++ {
		if likeRunes(str[i:], p) {
			return int64(i+astral(str[:i])) + 1
		}
		if !anywhere {
			break
		}
	}
	return 0
}

// astral is how many of the characters are above U+FFFF, which count one unit more than they take places.
func astral(r []rune) int {
	n := 0
	for _, c := range r {
		if c > 0xFFFF {
			n++
		}
	}
	return n
}

// closedSets is whether every [ of the pattern has a ] after it, the first one ending the set.
func closedSets(p []rune) bool {
	for i := 0; i < len(p); i++ {
		if p[i] != '[' {
			continue
		}
		j := i + 1
		for j < len(p) && p[j] != ']' {
			j++
		}
		if j == len(p) {
			return false
		}
	}
	return true
}

// likeRunes is LIKE of the default collation over folded texts: % any run, _ any one character, [set] and [^set] one character of the set, [a-f] a range.
func likeRunes(str, pat []rune) bool {
	si, pi, starP, starS := 0, 0, -1, 0
	for si < len(str) {
		if pi == len(pat) && blank(str[si:]) {
			return true // the spaces at the end of the text that the pattern does not reach do not count
		}
		matched := false
		if pi < len(pat) {
			switch c := pat[pi]; c {
			case '%':
				starP, starS = pi, si
				pi++
				continue
			case '_':
				matched, pi = true, pi+1
			case '[':
				var n int
				matched, n = likeSet(pat[pi:], str[si])
				pi += n
			default:
				matched, pi = c == str[si], pi+1
			}
		}
		if matched {
			si++
			continue
		}
		if starP < 0 {
			return false
		}
		starS++
		si, pi = starS, starP+1
	}
	for pi < len(pat) && pat[pi] == '%' {
		pi++
	}
	return pi == len(pat)
}

// blank is whether r holds nothing but spaces.
func blank(r []rune) bool {
	for _, c := range r {
		if c != ' ' {
			return false
		}
	}
	return true
}

// likeSet matches c against the [set] that opens p, which a ] closes; n is its length. The first ] ends the set, so [] holds nothing and [^] is every character.
func likeSet(p []rune, c rune) (in bool, n int) {
	i := 1
	neg := p[i] == '^'
	if neg {
		i++
	}
	start := i
	for p[i] != ']' {
		i++
	}
	set := p[start:i]
	for k := 0; k < len(set); k++ {
		if k+2 < len(set) && set[k+1] == '-' {
			in = in || fold.CompareRune(c, set[k]) >= 0 && fold.CompareRune(c, set[k+2]) <= 0
			k += 2
			continue
		}
		in = in || set[k] == c
	}
	return in != neg, i + 1
}
