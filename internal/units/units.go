// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package units reads a text as the UTF-16 code units SQL Server counts and positions by: a character above U+FFFF is two of them.
package units

import "unicode/utf16"

// Len is the number of code units of s.
func Len(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xFFFF {
			n++
		}
	}
	return n
}

// Of is the code units of s.
func Of(s string) []uint16 { return utf16.Encode([]rune(s)) }

// Text is the text of the code units u. The engine's text is UTF-8, which has no carrier for a surrogate that has no partner (a character cut in two), so such a unit reads as U+FFFD.
func Text(u []uint16) string { return string(utf16.Decode(u)) }

// Offset is the byte offset in s of the first character that begins at code unit n or later, and the code unit at which that character begins: a character that holds unit n as its second unit is passed over, and a n past the end is the end of s.
func Offset(s string, n int) (off, unit int) {
	for i, r := range s {
		if unit >= n {
			return i, unit
		}
		unit++
		if r > 0xFFFF {
			unit++
		}
	}
	return len(s), unit
}
