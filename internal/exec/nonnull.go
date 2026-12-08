// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// withNonNull marks the type of a computed column that SQL Server describes NOT NULL.
func withNonNull(t types.Type, ve *tds.ValueExpr, cols []catalog.Column, idx map[string]int) types.Type {
	t.NonNull = nonNull(ve, cols, idx)
	return t
}

// nonNull is whether an expression never answers NULL as SQL Server describes it: a constant (and a sign before one), a column an earlier step knew was never NULL, a text joined from such, a CASE with an ELSE whose branches are such, the clock functions, an ISNULL of which either argument is one, and a COALESCE whose first argument that is not a NULL is one. A number's arithmetic, a CAST and the other functions are described nullable, and so is COALESCE(x, 1).
func nonNull(ve *tds.ValueExpr, cols []catalog.Column, idx map[string]int) bool {
	if ve == nil {
		return false
	}
	switch ve.Kind {
	case tds.ValLit:
		return ve.Lit != nil && (ve.LitType == nil || moneyName(*ve.LitType) != "")
	case tds.ValCol:
		i, ok := resolveCol(idx, ve.Col)
		return ok && cols[i].Type.NonNull
	case tds.ValBinary:
		if ve.Op == "~" {
			return nonNull(ve.Right, cols, idx)
		}
		if ve.Unary {
			return ve.Right != nil && ve.Right.Kind == tds.ValLit && nonNull(ve.Right, cols, idx)
		}
		return ve.Op == "+" && exprType(ve.Left, cols, idx).Kind == types.String && exprType(ve.Right, cols, idx).Kind == types.String && nonNull(ve.Left, cols, idx) && nonNull(ve.Right, cols, idx)
	case tds.ValCase:
		if ve.Else == nil || !nonNull(ve.Else, cols, idx) {
			return false
		}
		for _, w := range ve.Whens {
			if !nonNull(w.Result, cols, idx) {
				return false
			}
		}
		return true
	case tds.ValFunc:
		switch strings.ToUpper(ve.Func) {
		case "GETDATE", "GETUTCDATE", "SYSDATETIME", "SYSUTCDATETIME", "SYSDATETIMEOFFSET", "CURRENT_TIMESTAMP":
			return true
		case "ISNULL":
			return len(ve.Args) == 2 && (nonNull(ve.Args[0], cols, idx) || nonNull(ve.Args[1], cols, idx))
		case "COALESCE":
			// a constant first is the answer by itself; otherwise every argument must be one, as the branches of the CASE it stands for
			args := ve.Args
			for len(args) > 0 && args[0].Kind == tds.ValLit && args[0].Lit == nil {
				args = args[1:]
			}
			if len(args) > 0 && args[0].Kind == tds.ValLit {
				return true
			}
			for _, a := range args {
				if !nonNull(a, cols, idx) {
					return false
				}
			}
			return len(args) > 0
		}
	}
	return false
}

// nullSupplied is the columns with the guarantee taken off, for the side of an outer join that has no row to give.
func nullSupplied(cols []catalog.Column) []catalog.Column {
	out := append([]catalog.Column(nil), cols...)
	for i := range out {
		out[i].Type.NonNull = false
	}
	return out
}

// NullSupplied is nullSupplied for the engine, which builds the columns of an OUTER APPLY and of a UNION.
func NullSupplied(cols []catalog.Column) []catalog.Column { return nullSupplied(cols) }
