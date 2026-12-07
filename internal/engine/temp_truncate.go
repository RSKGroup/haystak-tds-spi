// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

type ansiWarnKey struct{}

// ansiWarnOffOf is whether the session of the statement has ANSI_WARNINGS OFF.
func ansiWarnOffOf(ctx context.Context) bool {
	off, _ := ctx.Value(ansiWarnKey{}).(bool)
	return off
}

// inheritArith gives a session that runs the statements of another (a procedure, an EXEC string) the arithmetic settings of the session they run for, as the context carries them: ANSI_WARNINGS, and ARITHABORT where ANSI_WARNINGS is OFF.
func inheritArith(ns *Session, ctx context.Context) {
	null, _ := ctx.Value(arithKey{}).(bool)
	ns.ansiWarnOff = null
	if off, ok := ctx.Value(ansiWarnKey{}).(bool); ok {
		ns.ansiWarnOff = off
	}
	ns.arithAbort = ns.ansiWarnOff && !null
}

type lengthKind int

const (
	narrowText lengthKind = iota
	wideText
	binaryBytes
)

// lengthBound is the kind and the length of a declared `char`, `varchar`, `nchar`, `nvarchar`, `binary` or `varbinary`; false for any other type and for `(max)`.
func lengthBound(decl string) (lengthKind, int, bool) {
	var kind lengthKind
	switch strings.ToLower(declWord(decl)) {
	case "char", "varchar":
		kind = narrowText
	case "nchar", "nvarchar":
		kind = wideText
	case "binary", "varbinary":
		kind = binaryBytes
	default:
		return 0, 0, false
	}
	open := strings.IndexByte(decl, '(')
	if open < 0 {
		return 0, 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(decl[open+1 : len(decl)-1]))
	if err != nil {
		return 0, 0, false
	}
	return kind, n, true
}

// label is the name of the table that Msg 2628 gives: `tempdb.dbo.` and the name padded to 116 characters with `_` and the 12 digits of the table's number, as SQL Server writes a local temporary table; a global one is its own name, a table variable is `#` and 8 digits.
func (t *tempTable) label() string {
	switch {
	case strings.HasPrefix(t.name, "##"):
		return "tempdb.dbo." + t.name
	case strings.HasPrefix(t.name, "#@"):
		return fmt.Sprintf("tempdb.dbo.#%08X", uint32(t.id)*2654435761)
	}
	pad := 116 - len(t.name)
	if pad < 0 {
		pad = 0
	}
	return fmt.Sprintf("tempdb.dbo.%s%s%012X", t.name, strings.Repeat("_", pad), t.id)
}

// truncation is Msg 2628 for a value that does not fit column k of the table, nil for one that does: a text fits when what stays after its trailing blanks does, bytes when what stays after their trailing zeros does. A value that is no text or bytes (a number, which is cut or starred by its conversion) is not read.
func (t *tempTable) truncation(k int, raw any) error {
	if len(t.decls) != len(t.cols) {
		return nil
	}
	kind, n, ok := lengthBound(t.decls[k])
	if !ok {
		return nil
	}
	shown := ""
	switch v := raw.(type) {
	case string:
		if kind == binaryBytes {
			return nil
		}
		if textUnits(kind, strings.TrimRight(v, " ")) <= n {
			return nil
		}
		shown = cutUnits(kind, v, n)
	case []byte:
		units := len(trimZeros(v))
		if kind == wideText {
			units = (units + 1) / 2
		}
		if units <= n {
			return nil
		}
	default:
		return nil
	}
	return &numberedError{2628, "String or binary data would be truncated in table '" + t.label() + "', column '" + t.cols[k].Name + "'. Truncated value: '" + shown + "'."}
}

func trimZeros(b []byte) []byte {
	for len(b) > 0 && b[len(b)-1] == 0 {
		b = b[:len(b)-1]
	}
	return b
}

// textUnits is the length SQL Server measures: a character of a `char`, a UTF-16 unit of an `nchar`.
func textUnits(kind lengthKind, s string) int {
	if kind == wideText {
		return len(utf16.Encode([]rune(s)))
	}
	return len([]rune(s))
}

func cutUnits(kind lengthKind, s string, n int) string {
	if kind == wideText {
		u := utf16.Encode([]rune(s))
		if len(u) > n {
			u = u[:n]
		}
		return string(utf16.Decode(u))
	}
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// checkRow is Msg 2628 for the first cell of a row, in the order of the columns, that does not fit the table; the cells are those of the table's columns.
func (t *tempTable) checkRow(row []any) error {
	for k, v := range row {
		if err := t.truncation(k, v); err != nil {
			return err
		}
	}
	return nil
}
