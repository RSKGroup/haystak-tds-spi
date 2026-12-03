// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A time column the source gave a scale of 0 is a datetime2(0) with no fraction; one the source said nothing of is the datetime2(7) a store's nanosecond needs, and the text of a CAST follows.
func TestATimeColumnTheSourceGaveAScaleOfZeroKeepsNoFraction(t *testing.T) {
	b := inmem.New()
	ctx := context.Background()
	if err := b.CreateTable(ctx, &catalog.Table{Name: "stamps", Columns: []catalog.Column{
		{Name: "zero", Type: types.Type{Kind: types.Time, ScaleDeclared: true}},
		{Name: "none", Type: types.Type{Kind: types.Time}},
		{Name: "six", Type: types.Type{Kind: types.Time, Scale: 6}},
		{Name: "named", Type: types.Type{Kind: types.Time, Name: "datetime2", Scale: 0}},
	}}); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 3, 6, 16, 25, 13, 123456000, time.UTC)
	if _, err := b.Insert(ctx, &tds.Insert{Table: "stamps", Rows: [][]any{{at, at, at, at}}}); err != nil {
		t.Fatal(err)
	}
	rs, err := engine.Query(ctx, b, "SELECT zero, none, six, named, CAST(zero AS varchar(40)) AS zt, CAST(none AS varchar(40)) AS nt, CAST(six AS varchar(40)) AS st, CAST(named AS varchar(40)) AS dt FROM stamps")
	if err != nil {
		t.Fatal(err)
	}
	cols := rs.Columns()
	for i, want := range []struct {
		scale    int
		declared bool
	}{{0, true}, {0, false}, {6, false}, {0, false}} {
		if cols[i].Type.Scale != want.scale || cols[i].Type.ScaleDeclared != want.declared {
			t.Errorf("column %s: scale %d declared %v, want %d %v", cols[i].Name, cols[i].Type.Scale, cols[i].Type.ScaleDeclared, want.scale, want.declared)
		}
	}
	row := collect(t, rs)[0]
	if got := row[4]; got != "2026-03-06 16:25:13" {
		t.Errorf("the text of the time with a declared scale of 0 is %q, want no fraction", got)
	}
	if got := row[5]; got != "Mar  6 2026  4:25PM" {
		t.Errorf("the text of the time with no declared scale is %q, want the datetime text it had", got)
	}
	if got := row[6]; got != "Mar  6 2026  4:25PM" {
		t.Errorf("the text of the unnamed time with a scale of 6 is %q, want the datetime text it had", got)
	}
	if got := row[7]; got != "2026-03-06 16:25:13" {
		t.Errorf("the text of the named datetime2(0) is %q, want no fraction", got)
	}
}

func TestTheDeclaredScaleSurvivesADerivedTableAndDATEADD(t *testing.T) {
	b := inmem.New()
	ctx := context.Background()
	if err := b.CreateTable(ctx, &catalog.Table{Name: "stamps", Columns: []catalog.Column{{Name: "zero", Type: types.Type{Kind: types.Time, ScaleDeclared: true}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Insert(ctx, &tds.Insert{Table: "stamps", Rows: [][]any{{time.Date(2026, 3, 6, 16, 25, 13, 0, time.UTC)}}}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{"SELECT z FROM (SELECT zero AS z FROM stamps) q", "SELECT DATEADD(day, 1, zero) AS z FROM stamps", "SELECT MAX(zero) AS z FROM stamps", "SELECT ISNULL(zero, zero) AS z FROM stamps"} {
		rs, err := engine.Query(ctx, b, sql)
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		typ := rs.Columns()[0].Type
		collect(t, rs)
		if typ.Kind != types.Time || typ.Scale != 0 || !typ.ScaleDeclared {
			t.Errorf("%s: scale %d declared %v, want 0 true", sql, typ.Scale, typ.ScaleDeclared)
		}
	}
}
