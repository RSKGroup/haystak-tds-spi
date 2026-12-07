// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const (
	csLabel  = "Latin1_General_CS_AS"
	binLabel = "Latin1_General_BIN"
	sqlLabel = "SQL_Latin1_General_CP1_CS_AS"
	ciLabel  = "Latin1_General_CI_AS"
)

func labelledCol(name, label string) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValCol, Col: name, Collate: label}
}

// An ORDER BY term reads the COLLATE written on itself, or on the column an expression of it takes its text from, before the one its column was named with elsewhere (1534).
func TestAnOrderTermReadsItsOwnCollateFirst(t *testing.T) {
	elsewhere := &Env{collated: []*tds.ValueExpr{labelledCol("g", binLabel)}, kinds: map[string]collKind{"alias": collCode}}
	upper := &tds.ValueExpr{Kind: tds.ValFunc, Func: "UPPER", Args: []*tds.ValueExpr{labelledCol("g", csLabel)}}
	for _, c := range []struct {
		name string
		env  *Env
		o    tds.OrderItem
		want collKind
	}{
		{"label on the column", elsewhere, tds.OrderItem{Column: "g", Collate: csLabel}, collDict},
		{"label wins over the statement", elsewhere, tds.OrderItem{Column: "g", Collate: csLabel, CaseSensitive: true}, collDict},
		{"label in an expression", elsewhere, tds.OrderItem{Column: "__ord0", Expr: upper}, collDict},
		{"case-insensitive label", elsewhere, tds.OrderItem{Column: "g", Collate: ciLabel, CaseSensitive: true}, collNone},
		{"label over a column noted", elsewhere, tds.OrderItem{Column: "alias", Collate: ciLabel}, collNone},
		{"no label, no case", elsewhere, tds.OrderItem{Column: "alias"}, collCode},
		{"no label, case, noted column", elsewhere, tds.OrderItem{Column: "alias", CaseSensitive: true}, collCode},
		{"no label, case, named elsewhere", elsewhere, tds.OrderItem{Column: "g", CaseSensitive: true}, collCode},
		{"no label, no case, unnoted", elsewhere, tds.OrderItem{Column: "g"}, collNone},
		{"nil Env, label", nil, tds.OrderItem{Column: "g", Collate: binLabel}, collCode},
		{"nil Env, none", nil, tds.OrderItem{Column: "g", CaseSensitive: true}, collNone},
		{"sql label, varchar", &Env{}, tds.OrderItem{Column: "g", Collate: sqlLabel}, collDictUpper},
	} {
		if got := c.env.orderKind(c.o); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	nv := func(string) (types.Type, bool) { return types.Type{Name: "nvarchar", Kind: types.String}, true }
	national := &Env{colType: nv}
	if got := national.orderKind(tds.OrderItem{Column: "g", Collate: sqlLabel}); got != collDict {
		t.Errorf("a SQL_ label over an nvarchar term orders as %v", got)
	}
	named := []*tds.ValueExpr{labelledCol("g", sqlLabel)}
	if got := (&Env{collated: named}).orderKind(tds.OrderItem{Column: "g", CaseSensitive: true}); got != collDictUpper {
		t.Errorf("a SQL_ label named elsewhere over a varchar term orders as %v", got)
	}
	if got := (&Env{collated: named, colType: nv}).orderKind(tds.OrderItem{Column: "g", CaseSensitive: true}); got != collDict {
		t.Errorf("a SQL_ label named elsewhere over an nvarchar term orders as %v", got)
	}
}

// A comparison reads the COLLATE written in itself before that of either side or of its column named elsewhere in the statement (1534).
func TestAComparisonReadsItsOwnCollateFirst(t *testing.T) {
	elsewhere := &Env{collated: []*tds.ValueExpr{labelledCol("g", binLabel)}}
	lit := func(label string) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: "x", Collate: label} }
	for _, c := range []struct {
		name string
		env  *Env
		p    *tds.Predicate
		want collKind
	}{
		{"own", elsewhere, &tds.Predicate{Column: "g", CaseSensitive: true, Collate: csLabel}, collDict},
		{"own over the left", elsewhere, &tds.Predicate{Column: "g", CaseSensitive: true, Collate: csLabel, LeftExpr: lit(binLabel)}, collDict},
		{"own case-insensitive falls to the left", elsewhere, &tds.Predicate{Column: "g", CaseSensitive: true, Collate: ciLabel, LeftExpr: lit(binLabel)}, collCode},
		{"none falls to the statement", elsewhere, &tds.Predicate{Column: "g", CaseSensitive: true}, collCode},
		{"other column", elsewhere, &tds.Predicate{Column: "h", CaseSensitive: true, Collate: csLabel}, collDict},
		{"not case-sensitive", elsewhere, &tds.Predicate{Column: "g", Collate: csLabel}, collNone},
		{"nil Env", nil, &tds.Predicate{Column: "g", CaseSensitive: true, Collate: csLabel}, collDict},
		{"sql label, varchar", &Env{}, &tds.Predicate{Column: "g", CaseSensitive: true, Collate: sqlLabel}, collDictUpper},
	} {
		if got := c.env.predicateKind(c.p); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	nv := types.Type{Name: "nvarchar", Kind: types.String}
	national := &Env{srcCols: []catalog.Column{{Name: "g", Type: nv}}, srcIdx: map[string]int{"g": 0}}
	if got := national.predicateKind(&tds.Predicate{Column: "g", CaseSensitive: true, Collate: sqlLabel, LeftExpr: labelledCol("g", "")}); got != collDict {
		t.Errorf("a SQL_ label over an nvarchar comparison orders as %v", got)
	}
}
