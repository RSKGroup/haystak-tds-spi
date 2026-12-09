// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// withNonNull marks the type of a computed column that SQL Server describes NOT NULL, and sets Nullable as a catalog reports it (a column of a view, which is the select item's own nullability).
func withNonNull(t types.Type, ve *tds.ValueExpr, cols []catalog.Column, idx map[string]int) types.Type {
	t.NonNull = nonNull(ve, cols, idx)
	t.Nullable = !nonNullIn(ve, cols, idx, true)
	return t
}

// nonNull is whether an expression never answers NULL as SQL Server describes it: a constant (and a sign before one), a column an earlier step knew was never NULL, a text joined from such, a CASE with an ELSE whose branches are such, the clock functions, an ISNULL of which either argument is one, and a COALESCE whose first argument after its leading NULLs is a constant, or whose every argument is one with no NULL opening the list of two or more. A number's arithmetic, a CAST and the other functions are described nullable, and so are COALESCE(x, 1), COALESCE(ISNULL(x, 0), x), COALESCE(a, NULL) and COALESCE(NULL, a, a).
func nonNull(ve *tds.ValueExpr, cols []catalog.Column, idx map[string]int) bool {
	return nonNullIn(ve, cols, idx, false)
}

// nonNullIn is nonNull; declared adds what a catalog reports and the wire does not: a column its source declares NOT NULL is never NULL, so is the arithmetic of float and whole numbers over such columns.
func nonNullIn(ve *tds.ValueExpr, cols []catalog.Column, idx map[string]int, declared bool) bool {
	if ve == nil {
		return false
	}
	switch ve.Kind {
	case tds.ValLit:
		return ve.Lit != nil && (ve.LitType == nil || moneyName(*ve.LitType) != "")
	case tds.ValCol:
		i, ok := resolveCol(idx, ve.Col)
		return ok && (cols[i].Type.NonNull || declared && !cols[i].Type.Nullable)
	case tds.ValBinary:
		if ve.Op == "~" {
			return nonNullIn(ve.Right, cols, idx, declared)
		}
		if ve.Unary {
			return ve.Right != nil && ve.Right.Kind == tds.ValLit && nonNullIn(ve.Right, cols, idx, declared)
		}
		lt, rt := exprType(ve.Left, cols, idx), exprType(ve.Right, cols, idx)
		switch {
		case ve.Op == "+" && lt.Kind == types.String && rt.Kind == types.String:
		case declared && neverNullFloat(ve.Op, lt, rt):
		default:
			return false
		}
		return nonNullIn(ve.Left, cols, idx, declared) && nonNullIn(ve.Right, cols, idx, declared)
	case tds.ValCase:
		if ve.Else == nil || !nonNullIn(ve.Else, cols, idx, declared) {
			return false
		}
		for _, w := range ve.Whens {
			if !nonNullIn(w.Result, cols, idx, declared) {
				return false
			}
		}
		return true
	case tds.ValFunc:
		switch strings.ToUpper(ve.Func) {
		case "GETDATE", "GETUTCDATE", "SYSDATETIME", "SYSUTCDATETIME", "SYSDATETIMEOFFSET", "CURRENT_TIMESTAMP":
			return true
		case "ISNULL":
			return len(ve.Args) == 2 && (nonNullIn(ve.Args[0], cols, idx, declared) || nonNullIn(ve.Args[1], cols, idx, declared))
		case "COALESCE":
			// SQL Server (2022, read on the wire and in sys.columns alike): the NULLs that open the list are left out; a constant first is the answer by itself and one argument left decides; after a NULL that opened the list two or more arguments may be NULL; otherwise every argument must be one, a NULL among them included, as the branches of the CASE the COALESCE stands for
			args, lead := ve.Args, false
			for len(args) > 0 && args[0].Kind == tds.ValLit && args[0].Lit == nil {
				args, lead = args[1:], true
			}
			switch {
			case len(args) == 0:
				return false
			case args[0].Kind == tds.ValLit:
				return !declared || nonNullIn(args[0], cols, idx, true)
			case lead && len(args) > 1:
				return false
			}
			for _, a := range args {
				if !nonNullIn(a, cols, idx, declared) {
					return false
				}
			}
			return true
		}
	}
	return false
}

// neverNullFloat is an operator over a float and a float or whole number, which SQL Server never answers NULL for when the operands are not (a decimal or money operand, and a real beside a whole number, may be).
func neverNullFloat(op string, l, r types.Type) bool {
	switch op {
	case "+", "-", "*", "/":
	default:
		return false
	}
	float := func(t types.Type) bool { return t.Kind == types.Float64 }
	whole := func(t types.Type) bool {
		return t.Kind == types.Int8 || t.Kind == types.Int16 || t.Kind == types.Int32 || t.Kind == types.Int64
	}
	real := func(t types.Type) bool { return float(t) && strings.EqualFold(t.Name, "real") }
	if !float(l) && !float(r) || !float(l) && !whole(l) || !float(r) && !whole(r) {
		return false
	}
	return (!real(l) || !whole(r)) && (!whole(l) || !real(r))
}

// nullSupplied is the columns with the guarantee taken off, for the side of an outer join that has no row to give.
func nullSupplied(cols []catalog.Column) []catalog.Column {
	out := append([]catalog.Column(nil), cols...)
	for i := range out {
		out[i].Type.NonNull = false
		out[i].Type.Nullable = true
	}
	return out
}

// NullSupplied is nullSupplied for the engine, which builds the columns of an OUTER APPLY and of a UNION.
func NullSupplied(cols []catalog.Column) []catalog.Column { return nullSupplied(cols) }
