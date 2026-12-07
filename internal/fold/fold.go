// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package fold implements the default string collation: ASCII case-insensitive, everything else exact.
package fold

import (
	"bytes"
	"fmt"
	"strings"
)

func lower(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

// Key is s as it equals: each letter read as the one its capital shares a place with, so two strings SQL Server finds equal (apart from trailing spaces) have one key.
func Key(s string) string {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 || 'A' <= c && c <= 'Z' {
			return keyFrom(s, i)
		}
	}
	return s
}

// Pad drops trailing spaces: SQL Server compares and groups strings as if the shorter were space-padded.
func Pad(s string) string { return strings.TrimRight(s, " ") }

// Compare orders a and b as SQL Server does under SQL_Latin1_General_CP1_CI_AS for a varchar: by the weight of each character (punctuation, digits, then letters, an accented letter inside its base letter), the shorter text padded with spaces, then by accents.
func Compare(a, b string) int {
	if c, ok := compareASCII(a, b); ok {
		return c
	}
	var ba, bb [32]elem
	return compareElems(elemsOf(a, ba[:0]), elemsOf(b, bb[:0]), space)
}

func Equal(a, b string) bool { return Compare(a, b) == 0 }

// Value is v as it groups: a string folded and without its trailing spaces, a binary without its trailing zero bytes (SQL Server compares the shorter binary as if it were zero-padded), anything else as it is.
func Value(v any) any {
	switch x := v.(type) {
	case string:
		return Key(Pad(x))
	case []byte:
		return bytes.TrimRight(x, "\x00")
	}
	return v
}

// RowKey is a grouping key for vals with string parts folded; exact[i] true keeps part i unfolded.
func RowKey(vals []any, exact []bool) string { return RowKeyKinds(vals, exact, nil) }

// RowKeyKinds is RowKey where national[i] true folds part i as an nvarchar.
func RowKeyKinds(vals []any, exact, national []bool) string {
	parts := make([]any, len(vals))
	for i, v := range vals {
		if i < len(exact) && exact[i] {
			if s, ok := v.(string); ok {
				v = Pad(s)
			}
			parts[i] = v
			continue
		}
		if i < len(national) && national[i] {
			parts[i] = ValueKind(v, National)
			continue
		}
		parts[i] = Value(v)
	}
	return fmt.Sprintf("%v", parts)
}

// CaseSensitive is whether a collation compares letters of another case as different: a _CS_ collation, and a _BIN or _BIN2 one, which compares code points.
func CaseSensitive(collation string) bool {
	return strings.Contains(strings.ToUpper(collation), "_CS_") || Binary(collation)
}

// Binary is whether a collation is a _BIN or _BIN2 one, which orders and compares by code point.
func Binary(collation string) bool {
	for _, part := range strings.Split(strings.ToUpper(collation), "_") {
		if part == "BIN" || part == "BIN2" {
			return true
		}
	}
	return false
}
