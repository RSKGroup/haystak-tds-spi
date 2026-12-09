// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// ParseSelect reads the text of a SELECT for ColumnNullable; the tsql package sets it when it loads, because tsql reads collations through this package and so cannot be imported by it.
var ParseSelect func(sql string) (*tds.Query, error)

// ColumnNullable is whether the catalog of SQL Server reports column c of a table with columns cols as one that may be NULL: the column's own declaration, and for a computed column what its expression allows (a bare NOT NULL column, a constant, a joined text, a clock function and arithmetic of floats are never NULL; whole-number and decimal arithmetic, a CAST and most functions may be).
func ColumnNullable(c catalog.Column, cols []catalog.Column) bool {
	if c.Computed == "" {
		return c.Type.Nullable
	}
	if ParseSelect == nil {
		return true
	}
	q, err := ParseSelect("SELECT " + c.Computed)
	if err != nil || q == nil || len(q.Select) != 1 {
		return true
	}
	it := q.Select[0]
	ve := it.Expr
	if ve == nil && it.Agg == tds.AggNone && it.Column != "" {
		ve = &tds.ValueExpr{Kind: tds.ValCol, Col: it.Column}
	}
	if ve == nil {
		return true
	}
	return !nonNullIn(ve, cols, indexCols(cols), true)
}
