// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// textUnion is the type of column j of the arms of a set operation when every arm gives a text there or a bare NULL: the first text arm's type as wide as the widest arm, a width that is not bounded staying so.
func textUnion(armCols [][]catalog.Column, armSel [][]tds.SelectItem, j int) (types.Type, bool) {
	var out types.Type
	texts, national := 0, false
	for a, cols := range armCols {
		if j >= len(cols) {
			return types.Type{}, false
		}
		t := cols[j].Type
		switch {
		case t.Kind == types.Unknown:
			continue
		case t.Kind != types.String:
			return types.Type{}, false
		}
		national = national || isNationalType(t)
		width := t.MaxLen
		if n, ok := literalTextWidth(armSel, a, j, len(cols)); ok {
			width = n
		}
		if texts == 0 {
			out, out.MaxLen = t, width
		} else if out.MaxLen > 0 && (width <= 0 || width > out.MaxLen) {
			out.MaxLen = width
		}
		texts++
	}
	if national && !isNationalType(out) {
		out.Name = "nvarchar"
	}
	return out, texts > 0
}

// literalTextWidth is the length in characters of the text literal that arm a writes as its column j, where its select items are its columns one to one; a literal that carries a type is not read.
func literalTextWidth(armSel [][]tds.SelectItem, a, j, columns int) (int, bool) {
	if a >= len(armSel) || len(armSel[a]) != columns {
		return 0, false
	}
	ve := armSel[a][j].Expr
	if ve == nil || ve.Kind != tds.ValLit || ve.LitType != nil {
		return 0, false
	}
	s, ok := ve.Lit.(string)
	return max(utf8.RuneCountInString(s), 1), ok
}
