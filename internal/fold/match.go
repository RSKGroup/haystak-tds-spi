// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package fold

import (
	"unicode/utf8"
)

// Unit is one character of a national text as a search reads it: the weights it stands for, none for a character that weighs nothing, two for a ligature or a sharp s. A weight is a number two characters share where SQL Server finds them equal; a character that counts only by its place is its own weight.
type Unit struct {
	Rune     rune
	Off, End int // the bytes of the text that hold the character
	N        int // how many of W count
	W        [2]uint64
}

const specialWeight = 1 << 63

// Units is the characters of s with the weights of the Windows rules, the trailing spaces kept: a search does not pad.
func Units(s string) []Unit {
	out := make([]Unit, 0, len(s))
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		u := Unit{Rune: r, Off: i, End: i + n}
		if r == utf8.RuneError && n == 1 {
			u.N, u.W[0] = 1, uint64(foreign+utf8.MaxRune+1+uint32(s[i]))<<16
			out = append(out, u)
			i++
			continue
		}
		i += n
		el, k, rank := natRune(r)
		for j := 0; j < k; j++ {
			u.W[j] = uint64(el[j].p)<<16 | uint64(el[j].s)
		}
		u.N = k
		if k == 0 && rank != 0 {
			u.N, u.W[0] = 1, specialWeight|uint64(rank)
		}
		out = append(out, u)
	}
	return out
}

// Weights is the weights of the characters of s one after another: what a text equals another by.
func Weights(us []Unit) []uint64 {
	var w []uint64
	for _, u := range us {
		w = append(w, u.W[:u.N]...)
	}
	return w
}

// Matches is whether the weights ws are those of the characters us[at:] begin with, whole characters only; it answers the index of the first character after them.
func Matches(us []Unit, at int, ws []uint64) (end int, ok bool) {
	k := 0
	j := at
	for k < len(ws) && j < len(us) {
		u := us[j]
		j++
		for e := 0; e < u.N; e++ {
			if k >= len(ws) || ws[k] != u.W[e] {
				return 0, false
			}
			k++
		}
	}
	return j, k == len(ws)
}

// Search is the first place at or after the character index from where the weights ws are those of whole characters of us: the bytes of s it spans and the index of its first character; ok is false where there is none, and for no weights at all, which no text holds.
func Search(us []Unit, from int, ws []uint64) (first, last int, ok bool) {
	if len(ws) == 0 {
		return 0, 0, false
	}
	for i := from; i < len(us); i++ {
		if us[i].N == 0 {
			continue
		}
		if end, ok := Matches(us, i, ws); ok {
			return i, end - 1, true
		}
	}
	return 0, 0, false
}
