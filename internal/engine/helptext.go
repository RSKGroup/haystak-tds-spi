// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import "unicode/utf16"

const (
	helpTextWidth = 255
	helpTextChunk = 4000
)

// helpTextRows cuts a definition into the rows sp_helptext answers: each ends at a CR LF and keeps it, none is longer than 255 characters.
func helpTextRows(def string) []string {
	units := utf16.Encode([]rune(def))
	var rows []string
	var line []uint16
	null, blank := true, 0
	push := func() {
		rows = append(rows, string(utf16.Decode(line)))
		line, null = nil, true
	}
	lenLine := func() int { return lenNoTrailingSpaces(line) }
	sub := func(c []uint16, start, n int) []uint16 {
		lo := start - 1
		if lo >= len(c) || n <= 0 {
			return nil
		}
		hi := lo + n
		if hi > len(c) {
			hi = len(c)
		}
		return c[lo:hi]
	}
	setLine := func(u []uint16) {
		line = append(line, u...)
		null = false
	}
	for off := 0; off < len(units); off += helpTextChunk {
		c := units[off:min(off+helpTextChunk, len(units))]
		base, textLen := 1, lenNoTrailingSpaces(c)
		for {
			cur := indexCRLF(c, base)
			if cur != 0 {
				for lenLine()+blank+cur-base+2 > helpTextWidth {
					add := helpTextWidth - (lenLine() + blank)
					setLine(sub(c, base, add))
					push()
					base, blank = base+add, 0
				}
				setLine(sub(c, base, cur-base+2))
				base = cur + 2
				push()
				continue
			}
			if base <= textLen {
				for lenLine()+blank+textLen-base+1 > helpTextWidth {
					add := helpTextWidth - (lenLine() + blank)
					setLine(sub(c, base, add))
					push()
					base, blank = base+add, 0
				}
				setLine(sub(c, base, textLen-base+1))
				if lenLine() < helpTextWidth && textLen < len(c) {
					line = append(line, ' ')
					blank = 1
				}
			}
			break
		}
	}
	if !null {
		push()
	}
	return rows
}

func lenNoTrailingSpaces(u []uint16) int {
	n := len(u)
	for n > 0 && u[n-1] == ' ' {
		n--
	}
	return n
}

// indexCRLF is the 1-based position of the first CR LF at or after the 1-based from, 0 when there is none.
func indexCRLF(c []uint16, from int) int {
	for i := from - 1; i >= 0 && i+1 < len(c); i++ {
		if c[i] == '\r' && c[i+1] == '\n' {
			return i + 1
		}
	}
	return 0
}
