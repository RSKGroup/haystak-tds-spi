// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// textBranchType is the type of a CASE, COALESCE or CHOOSE whose branches are all texts or binaries, with a text among them: the longest of their lengths (a max outranks a number, an unknown length stays unknown; a binary counts as a text of as many characters as it has bytes, 8000 where its source gave no length) and national when any branch is; false where a branch is no text or binary, or none is a text.
func textBranchType(branches []*tds.ValueExpr, t func(*tds.ValueExpr) types.Type) (types.Type, bool) {
	var out types.Type
	have, national, max, unknown := false, false, 0, false
	for _, b := range branches {
		bt := t(b)
		if bt.Kind == types.Unknown {
			continue
		}
		if bt.Kind != types.String && !isBytes(bt) {
			return types.Type{}, false
		}
		if !have && bt.Kind == types.String {
			out, have = bt, true
		}
		national = national || isNationalType(bt)
		n := bt.MaxLen
		if isBytes(bt) {
			n = binaryWidth(bt)
		}
		switch {
		case n < 0:
			max = -1
		case n == 0:
			unknown = true
		case max >= 0 && n > max:
			max = n
		}
	}
	if !have {
		return types.Type{}, false
	}
	switch {
	case max < 0:
		out.MaxLen = -1
	case unknown:
		out.MaxLen = 0
	default:
		out.MaxLen = max
	}
	if national && !isNationalType(out) {
		out.Name = "nvarchar"
	}
	return out, true
}

// binaryBesideText is whether a binary and a text stand among the branches, which SQL Server answers as the text.
func binaryBesideText(branches []*tds.ValueExpr, t func(*tds.ValueExpr) types.Type) bool {
	bin, text := false, false
	for _, b := range branches {
		bt := t(b)
		bin = bin || isBytes(bt)
		text = text || bt.Kind == types.String
	}
	return bin && text
}

// isnullCut is the length an ISNULL cuts its replacement to: the length the first argument is declared with, which a CAST or a column states; 0 where it is not declared (an expression of unknown length is not cut).
func (e *Env) isnullCut(ve *tds.ValueExpr, branch *tds.ValueExpr) int {
	first := ve.Args[0]
	if branch != ve.Args[1] || first.Kind != tds.ValCol && (first.Kind != tds.ValCast || first.CastLen <= 0) {
		return 0
	}
	return e.typeOf(first).MaxLen
}

func cutText(s string, n int) string {
	if n <= 0 || utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}
