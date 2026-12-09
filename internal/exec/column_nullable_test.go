// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A computed column whose text is not an expression the engine reads is one that may be NULL, as is any computed column SQL Server cannot show to be never NULL.
func TestAComputedColumnOfUnreadableTextMayBeNull(t *testing.T) {
	cols := []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int32}}}
	for _, text := range []string{")(", "SUM([id])", "[id], [id]", "(select 1)"} {
		c := catalog.Column{Name: "c", Type: types.Type{Kind: types.Int32}, Computed: text}
		if !ColumnNullable(c, cols) {
			t.Errorf("computed %q: ColumnNullable = false, want true", text)
		}
	}
	plain := catalog.Column{Name: "p", Type: types.Type{Kind: types.Int32}}
	if ColumnNullable(plain, cols) {
		t.Error("a column that is not computed and not nullable is nullable")
	}
	plain.Type.Nullable = true
	if !ColumnNullable(plain, cols) {
		t.Error("a nullable column that is not computed is not nullable")
	}
}

// The wire describes float arithmetic of constants nullable (SQL Server describes it NOT NULL, an open difference); only the catalog, which asks as declared, reads it as never NULL.
func TestFloatArithmeticOfConstantsIsOnlyNeverNullForTheCatalog(t *testing.T) {
	ve := &tds.ValueExpr{Kind: tds.ValBinary, Op: "*", Left: &tds.ValueExpr{Kind: tds.ValLit, Lit: 1.0}, Right: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(2)}}
	if nonNull(ve, nil, nil) {
		t.Error("the wire describes 1e0*2 NOT NULL")
	}
	if !nonNullIn(ve, nil, nil, true) {
		t.Error("the catalog reads 1e0*2 as nullable")
	}
}

// The wire keeps its rule for a COALESCE (the first argument that is not a NULL decides), where the catalog asks for all of them unless the first is a constant.
func TestACoalesceIsDescribedByItsFirstArgumentOnTheWire(t *testing.T) {
	x := &tds.ValueExpr{Kind: tds.ValCol, Col: "x"}
	zero := &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(0)}
	null := &tds.ValueExpr{Kind: tds.ValLit}
	isnull := &tds.ValueExpr{Kind: tds.ValFunc, Func: "ISNULL", Args: []*tds.ValueExpr{x, zero}}
	cols := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.Int32, Nullable: true}}}
	idx := map[string]int{"x": 0}
	coalesce := func(args ...*tds.ValueExpr) *tds.ValueExpr {
		return &tds.ValueExpr{Kind: tds.ValFunc, Func: "COALESCE", Args: args}
	}
	if !nonNull(coalesce(isnull, x), cols, idx) {
		t.Error("COALESCE(ISNULL(x, 0), x) is described nullable on the wire")
	}
	if nonNullIn(coalesce(isnull, x), cols, idx, true) {
		t.Error("COALESCE(ISNULL(x, 0), x) is read as never NULL by the catalog")
	}
	if nonNull(coalesce(null, null), cols, idx) {
		t.Error("COALESCE(NULL, NULL) is never NULL")
	}
}

// A column a backend declares NOT NULL is described nullable on the wire and read as never NULL by the catalog.
func TestAColumnDeclaredNotNullIsNullableOnTheWireOnly(t *testing.T) {
	cols := []catalog.Column{{Name: "id", Type: types.Type{Kind: types.Int32}}}
	ve := &tds.ValueExpr{Kind: tds.ValCol, Col: "id"}
	if nonNull(ve, cols, map[string]int{"id": 0}) {
		t.Error("the wire describes a column of a backend NOT NULL")
	}
	if !nonNullIn(ve, cols, map[string]int{"id": 0}, true) {
		t.Error("the catalog reads a column its source declares NOT NULL as nullable")
	}
}
