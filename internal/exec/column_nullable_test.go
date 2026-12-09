// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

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

// A COALESCE is never NULL when its first argument after its leading NULLs is a constant, or when every argument is and no NULL opens a list of two or more; the wire and the catalog read it alike (SQL Server 2022, sys.dm_exec_describe_first_result_set and sys.columns of a # table: COALESCE(ISNULL(x, 0), x), COALESCE(ISNULL(x, 0), NULL), COALESCE(NULL, ISNULL(x, 0), 5) and COALESCE(NULL, id, id) are nullable, COALESCE(ISNULL(x, 0), 5), COALESCE(NULL, ISNULL(x, 0)) and COALESCE(NULL, 1, x) are not).
func TestACoalesceIsNeverNullWhenItsFirstArgumentIsAConstantOrEveryArgumentIs(t *testing.T) {
	x := &tds.ValueExpr{Kind: tds.ValCol, Col: "x"}
	zero := &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(0)}
	null := &tds.ValueExpr{Kind: tds.ValLit}
	isnull := &tds.ValueExpr{Kind: tds.ValFunc, Func: "ISNULL", Args: []*tds.ValueExpr{x, zero}}
	cols := []catalog.Column{{Name: "x", Type: types.Type{Kind: types.Int32, Nullable: true}}}
	idx := map[string]int{"x": 0}
	coalesce := func(args ...*tds.ValueExpr) *tds.ValueExpr {
		return &tds.ValueExpr{Kind: tds.ValFunc, Func: "COALESCE", Args: args}
	}
	if nonNull(coalesce(isnull, x), cols, idx) {
		t.Error("COALESCE(ISNULL(x, 0), x) is described NOT NULL on the wire")
	}
	if !nonNull(coalesce(isnull, zero), cols, idx) || !nonNull(coalesce(null, isnull), cols, idx) || !nonNull(coalesce(null, zero, x), cols, idx) {
		t.Error("a COALESCE of a constant first or of never-NULL arguments is described nullable on the wire")
	}
	if nonNull(coalesce(isnull, null), cols, idx) || nonNull(coalesce(isnull, zero, null), cols, idx) {
		t.Error("a NULL after the first argument of a COALESCE is not read as a branch that may be NULL on the wire")
	}
	if nonNullIn(coalesce(isnull, null), cols, idx, true) {
		t.Error("the catalog leaves out a NULL after the first argument of a COALESCE")
	}
	for _, declared := range []bool{false, true} {
		if nonNullIn(coalesce(null, isnull, zero), cols, idx, declared) || nonNullIn(coalesce(null, isnull, isnull), cols, idx, declared) {
			t.Errorf("declared %v: a COALESCE of two or more arguments after a NULL that opens it is read as never NULL", declared)
		}
		if !nonNullIn(coalesce(null, null, isnull), cols, idx, declared) || !nonNullIn(coalesce(null, zero, x), cols, idx, declared) {
			t.Errorf("declared %v: one argument after the opening NULLs, or a constant there, is not the answer", declared)
		}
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
