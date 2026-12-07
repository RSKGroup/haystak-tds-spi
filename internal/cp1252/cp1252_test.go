// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package cp1252

import "testing"

// SQL Server 2022 gives these sums over ASCII(NCHAR(n)) for n from 128 to 65535: of n * the byte, and of the byte.
func TestByteOfEveryCharacterIsSQLServers(t *testing.T) {
	var weighted, plain, kept int64
	for r := rune(128); r < 65536; r++ {
		b := int64(Byte(r))
		weighted += int64(r) * b
		plain += b
		if b != '?' {
			kept++
		}
	}
	if weighted != 135443798312 || plain != 4149326 || kept != 569 {
		t.Errorf("sums %d %d, %d characters kept; want 135443798312 4149326, 569", weighted, plain, kept)
	}
}

func TestByteOfTheLowAndTheLatinCharacters(t *testing.T) {
	for r, want := range map[rune]byte{'A': 65, 0: 0, 127: 127, 160: 160, 233: 233, 255: 255, 0x20ac: 128, 0x81: 129, 0x80: '?', 0x9f: '?', 0x100: 'A', 0x3a9: 'O', 0xff21: 'A', 0x4e2d: '?', 0x1f600: '?', 0xfffd: '?', -1: '?'} {
		if got := Byte(r); got != want {
			t.Errorf("Byte(%#x) = %d, want %d", r, got, want)
		}
	}
}
