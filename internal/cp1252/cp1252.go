// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package cp1252 gives the byte SQL Server writes for a character in a varchar of the default collation's code page.
package cp1252

// Byte is the byte of r in a varchar: r itself below 128 and from 160 to 255, the byte or the nearest letter SQL Server gives the others it maps, and 63 (a question mark) for the rest.
func Byte(r rune) byte {
	if r >= 0 && r < 128 || r >= 160 && r < 256 {
		return byte(r)
	}
	if b, ok := fit[r]; ok {
		return b
	}
	return '?'
}
