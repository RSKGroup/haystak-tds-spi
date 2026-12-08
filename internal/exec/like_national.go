// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// likeItem is a part of a LIKE pattern read for an nvarchar: the weights of a run of literal characters, a %, a _, or a [set].
type likeItem struct {
	kind    byte // 'L' literal, '%', '_', '[' set
	weights []uint64
	members []likeMember
	negated bool
}

// likeMember is one member of a [set]: a character, or a range of them; unit is the character, or the range's first.
type likeMember struct {
	lo, hi rune
	ranged bool
	unit   fold.Unit
}

// likeNational is whether a LIKE of an nvarchar holds: the characters of the text and of the pattern are compared by the weights SQL Server gives them, so a letter that stands for two (ae and its ligature, ss and the sharp s) is found as the two, a _ or a [set] takes one whole character, and a character that weighs nothing is not there. The trailing blanks of the text count.
func likeNational(s, pattern string, esc rune, in func(c, lo, hi rune) bool) bool {
	items, ok := parseNationalLike([]rune(pattern), esc)
	if !ok {
		return false
	}
	var us []fold.Unit
	for _, u := range fold.Units(s) {
		if u.N > 0 {
			us = append(us, u)
		}
	}
	return matchNationalLike(us, items, in)
}

func parseNationalLike(pat []rune, esc rune) ([]likeItem, bool) {
	var items []likeItem
	literal := func(r rune) {
		w := fold.Weights(fold.Units(string(r)))
		if n := len(items); n > 0 && items[n-1].kind == 'L' {
			items[n-1].weights = append(items[n-1].weights, w...)
			return
		}
		items = append(items, likeItem{kind: 'L', weights: w})
	}
	for i := 0; i < len(pat); i++ {
		switch c := pat[i]; {
		case esc != 0 && c == esc:
			if i+1 >= len(pat) {
				return nil, false // an escape with nothing after it makes the pattern invalid: FALSE
			}
			i++
			literal(pat[i])
		case c == '%':
			items = append(items, likeItem{kind: '%'})
		case c == '_':
			items = append(items, likeItem{kind: '_'})
		case c == '[':
			it, n, ok := parseLikeSet(pat[i:], esc)
			if !ok {
				return nil, false
			}
			items = append(items, it)
			i += n - 1
		default:
			literal(c)
		}
	}
	return items, true
}

// parseLikeSet reads the [set] opening p (n its length): a ] closes it wherever it stands, so [] holds nothing, and a set left open closes at the end of the pattern; esc makes ^ - ] plain members, and ends the pattern only where the pattern is invalid.
func parseLikeSet(p []rune, esc rune) (it likeItem, n int, ok bool) {
	i := 1
	it = likeItem{kind: '[', negated: i < len(p) && p[i] == '^'}
	if it.negated {
		i++
	}
	var set []rune
	var plain []bool
	for i < len(p) && p[i] != ']' {
		if esc != 0 && p[i] == esc {
			if i+1 >= len(p) {
				return it, 0, false
			}
			set, plain = append(set, p[i+1]), append(plain, true)
			i += 2
			continue
		}
		set, plain = append(set, p[i]), append(plain, false)
		i++
	}
	single := func(r rune) likeMember {
		us := fold.Units(string(r))
		return likeMember{lo: r, hi: r, unit: us[0]}
	}
	for k := 0; k < len(set); k++ {
		if k+2 < len(set) && set[k+1] == '-' && !plain[k+1] && !plain[k] {
			it.members = append(it.members, likeMember{lo: set[k], hi: set[k+2], ranged: true, unit: single(set[k]).unit})
			k += 2
			continue
		}
		it.members = append(it.members, single(set[k]))
	}
	return it, i + 1, true
}

// inSet is whether the character u is one the set takes: a member weighs as the character does, except that a character of two weights (a ligature, the sharp s) is taken by itself alone, or by a character and a next member, or the first of a next range, that weigh as its two letters.
func (it likeItem) inSet(u fold.Unit, in func(c, lo, hi rune) bool) bool {
	for i, m := range it.members {
		switch {
		case m.ranged:
			if in(u.Rune, m.lo, m.hi) {
				return !it.negated
			}
		case u.N == 2:
			next := i+1 < len(it.members) && it.members[i+1].unit.N == 1 && m.unit.N == 1
			if m.lo == u.Rune || next && m.unit.W[0] == u.W[0] && it.members[i+1].unit.W[0] == u.W[1] {
				return !it.negated
			}
		case m.unit.N == u.N && m.unit.W == u.W:
			return !it.negated
		}
	}
	return it.negated
}

func matchNationalLike(us []fold.Unit, items []likeItem, in func(c, lo, hi rune) bool) bool {
	ii, ui, starI, starU := 0, 0, -1, 0
	for {
		if ii == len(items) && ui == len(us) {
			return true
		}
		if ii < len(items) {
			switch it := items[ii]; it.kind {
			case '%':
				starI, starU = ii, ui
				ii++
				continue
			case 'L':
				if end, ok := fold.Matches(us, ui, it.weights); ok {
					ui, ii = end, ii+1
					continue
				}
			case '_':
				if ui < len(us) {
					ui, ii = ui+1, ii+1
					continue
				}
			case '[':
				if ui < len(us) && it.inSet(us[ui], in) {
					ui, ii = ui+1, ii+1
					continue
				}
			}
		}
		starU++
		if starI < 0 || starU > len(us) {
			return false
		}
		ii, ui = starI+1, starU
	}
}

// likeNationalOf is whether a LIKE predicate is made as nvarchar texts: its text or its pattern is one, or the pattern was written N'...'.
func (e *Env) likeNationalOf(p *tds.Predicate) bool {
	if listNational(p, 0) {
		return true
	}
	if isNationalType(e.collatedType(sideExpr(p.LeftExpr, p.Column))) {
		return true
	}
	right := rightExpr(p)
	return right != nil && isNationalType(e.collatedType(right))
}
