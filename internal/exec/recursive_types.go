// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// RecursiveTypeErrors is error 240 for each column of a recursive part whose type is not the type of the same column of the anchor; the two queries tell the length of a text SQL Server types from its pieces, which a column type cannot.
func RecursiveTypeErrors(name string, anchor *tds.Query, anchorCols []catalog.Column, part *tds.Query, partCols []catalog.Column) error {
	byName := map[string]textLen{}
	anchorLens := make([]textLen, len(anchorCols))
	for i, c := range anchorCols {
		anchorLens[i] = itemTextLen(anchor, i, c, nil)
		byName[strings.ToLower(c.Name)] = anchorLens[i]
	}
	var list []error
	for i := 0; i < len(anchorCols) && i < len(partCols); i++ {
		a, p := anchorCols[i].Type, partCols[i].Type
		same := true
		switch {
		case a.Kind == types.Unknown || p.Kind == types.Unknown:
		case a.Kind != p.Kind || a.Precision != p.Precision || a.Scale != p.Scale:
			same = false
		case a.Kind != types.String && a.Name != "" && p.Name != "" && !strings.EqualFold(a.Name, p.Name):
			same = false
		case a.Kind == types.String:
			same = national(a) == national(p) && anchorLens[i].equalTo(itemTextLen(part, i, partCols[i], byName))
		}
		if !same {
			list = append(list, &sqlError{240, "Types don't match between the anchor and the recursive part in column \"" + anchorCols[i].Name + "\" of recursive query \"" + name + "\"."})
		}
	}
	switch len(list) {
	case 0:
		return nil
	case 1:
		return list[0]
	}
	return sqlErrorList(list)
}

func national(t types.Type) bool { return strings.HasPrefix(strings.ToLower(t.Name), "n") }

// textLen is the length of a text as far as the statement says it: n characters more than the base, a column's own length, or nothing known.
type textLen struct {
	known bool
	base  string
	n     int
}

func (a textLen) equalTo(b textLen) bool {
	if !a.known || !b.known || a.base != b.base {
		return true
	}
	return a.n == b.n
}

func itemTextLen(q *tds.Query, i int, col catalog.Column, byName map[string]textLen) textLen {
	if q == nil || i >= len(q.Select) {
		return textLen{}
	}
	it := q.Select[i]
	switch {
	case it.Expr != nil:
		return exprTextLen(it.Expr, byName)
	case it.Column != "" && it.Agg == tds.AggNone && it.Window == nil:
		return columnTextLen(it.Column, col.Name, byName)
	}
	return textLen{}
}

func columnTextLen(written, own string, byName map[string]textLen) textLen {
	name := strings.ToLower(written)
	if dot := strings.LastIndex(name, "."); dot >= 0 {
		name = name[dot+1:]
	}
	if l, ok := byName[name]; ok {
		return l
	}
	if byName != nil {
		return textLen{}
	}
	return textLen{known: true, base: strings.ToLower(own)}
}

func exprTextLen(ve *tds.ValueExpr, byName map[string]textLen) textLen {
	switch {
	case ve == nil:
	case ve.Kind == tds.ValCol:
		return columnTextLen(ve.Col, ve.Col, byName)
	case ve.Kind == tds.ValLit && !ve.Bound:
		if s, ok := ve.Lit.(string); ok {
			return textLen{known: true, n: max(len([]rune(s)), 1)}
		}
	case ve.Kind == tds.ValCast && ve.CastLen > 0 && !ve.Try:
		switch strings.ToUpper(ve.Cast) {
		case "VARCHAR", "NVARCHAR", "CHAR", "NCHAR":
			return textLen{known: true, n: ve.CastLen}
		}
	case ve.Kind == tds.ValBinary && ve.Op == "+" && !ve.Unary:
		l, r := exprTextLen(ve.Left, byName), exprTextLen(ve.Right, byName)
		if l.known && r.known && (l.base == "" || r.base == "" || l.base == r.base) {
			base := l.base
			if base == "" {
				base = r.base
			}
			return textLen{known: true, base: base, n: l.n + r.n}
		}
	}
	return textLen{}
}

// RecursivePartError is Msg 460, 461 or 467 for a recursive part that has a DISTINCT, a TOP or OFFSET, or a GROUP BY, HAVING or aggregate, which a recursive WITH query does not take; a Msg 8121 the arm itself raised comes first.
func RecursivePartError(name string, arm *tds.Query, armErr error) error {
	var part error
	switch {
	case arm.Distinct:
		part = &sqlError{460, "DISTINCT operator is not allowed in the recursive part of a recursive common table expression '" + name + "'."}
	case arm.LimitTop || arm.Limit != 0 || arm.Offset != 0:
		part = &sqlError{461, "The TOP or OFFSET operator is not allowed in the recursive part of a recursive common table expression '" + name + "'."}
	case IsAggregate(arm):
		part = &sqlError{467, "GROUP BY, HAVING, or aggregate functions are not allowed in the recursive part of a recursive common table expression '" + name + "'."}
	}
	if part != nil && armErr != nil && errNumber(armErr) == 8121 {
		return ErrorList([]error{armErr, part})
	}
	return part
}
