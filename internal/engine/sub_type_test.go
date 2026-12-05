// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func subTypeBackend(t *testing.T) tds.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "tbv", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int32}},
		{Name: "nv", Type: types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 10, Nullable: true}},
		{Name: "vc", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 10, Nullable: true}},
		{Name: "vb", Type: types.Type{Kind: types.Bytes, MaxLen: 20, Nullable: true}},
		{Name: "rl", Type: types.Type{Kind: types.Float64, Name: "real", Nullable: true}},
		{Name: "fl", Type: types.Type{Kind: types.Float64, Nullable: true}},
		{Name: "dd", Type: types.Type{Kind: types.Time, Name: "date", Nullable: true}},
	}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	data := [][]any{
		{int64(1), "Hello", "Hello", []byte{0x48, 0, 0x65, 0, 0x6C, 0, 0x6C, 0, 0x6F, 0}, float64(float32(0.1)), 0.1},
		{int64(2), "A", "A", []byte{0x41, 0}, float64(float32(1234.5677)), 1234.5678},
		{int64(3), nil, nil, nil, float64(float32(16777216)), 16777217.0},
		{int64(4), "B", "B", []byte{0x42}, nil, nil},
		{int64(5), nil, nil, nil, float64(float32(3.4028235e38)), 1e300},
		{int64(6), nil, nil, nil, float64(float32(-0.5)), -0.5},
	}
	for i := range data {
		data[i] = append(data[i], nil)
	}
	data[0][6] = time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC)
	if _, err := b.Insert(ctx, &tds.Insert{Table: "tbv", Rows: data}); err != nil {
		t.Fatal(err)
	}
	return b
}

// The column a sub-select answers is typed before any row, so its values are read beside the left side as SQL Server reads those two types: a binary beside an nvarchar as UTF-16 text, a real beside a float as the float it is, a number beside a datetime as days; each answer is SQL Server 2022's for the same rows.
func TestTheValuesOfASubSelectAreReadByTheTypeOfItsColumn(t *testing.T) {
	cases := []struct{ sql, ids, err string }{
		{"SELECT id FROM tbv WHERE nv IN (SELECT vb FROM tbv) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE nv NOT IN (SELECT vb FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT vb FROM tbv) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE nv < ALL (SELECT vb FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv <> ALL (SELECT vb FROM tbv WHERE id < 4) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT vb FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT vb FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT nv FROM tbv) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE vb NOT IN (SELECT nv FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT nv FROM tbv) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE vb < ALL (SELECT nv FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb <> ALL (SELECT nv FROM tbv WHERE id < 4) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT nv FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT nv FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT vb FROM tbv) ORDER BY id", "4", ""},
		{"SELECT id FROM tbv WHERE vc NOT IN (SELECT vb FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT vb FROM tbv) ORDER BY id", "4", ""},
		{"SELECT id FROM tbv WHERE vc < ALL (SELECT vb FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc <> ALL (SELECT vb FROM tbv WHERE id < 4) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT vb FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "4", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT vb FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "4", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT vc FROM tbv) ORDER BY id", "4", ""},
		{"SELECT id FROM tbv WHERE vb NOT IN (SELECT vc FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT vc FROM tbv) ORDER BY id", "4", ""},
		{"SELECT id FROM tbv WHERE vb < ALL (SELECT vc FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb <> ALL (SELECT vc FROM tbv WHERE id < 4) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT vc FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "4", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT vc FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "4", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT vc FROM tbv) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE nv NOT IN (SELECT vc FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT vc FROM tbv) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE nv < ALL (SELECT vc FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv <> ALL (SELECT vc FROM tbv WHERE id < 4) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT vc FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT vc FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT nv FROM tbv) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE vc NOT IN (SELECT nv FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT nv FROM tbv) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE vc < ALL (SELECT nv FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc <> ALL (SELECT nv FROM tbv WHERE id < 4) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT nv FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT nv FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT 0x480065006C006C006F00) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT 0x480065006C006C006F00) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT 0x480065006C006C006F00) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT 0x480065006C006C006F00) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT 0x480065006C006C006F00) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT 0x480065006C006C006F00) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT 0x4100) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT 0x4100) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT 0x4100) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT 0x4100) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT 0x4100) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT 0x4100) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT 0x41) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT 0x41) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT 0x41) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT 0x41) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT 0x41) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT 0x41) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT 0x) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT 0x) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT 0x) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT 0x) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT 0x) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT 0x) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT N'A') ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT N'A') ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT N'A') ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT N'A') ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT N'A') ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT N'A') ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT 'A') ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT 'A') ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT 'A') ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT 'A') ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT 'A') ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT 'A') ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT NULL) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT NULL) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT NULL) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT NULL) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT NULL) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT NULL) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT CAST(0x4100 AS varbinary(20))) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT CAST(0x4100 AS varbinary(20))) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT CAST(0x4100 AS varbinary(20))) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT CAST(0x4100 AS varbinary(20))) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT CAST(0x4100 AS varbinary(20))) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT CAST(0x4100 AS varbinary(20))) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT CAST(0x4100 AS binary(4))) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT CAST(0x4100 AS binary(4))) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT CAST(0x4100 AS binary(4))) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT CAST(0x4100 AS binary(4))) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE vc IN (SELECT CAST(0x4100 AS binary(4))) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vc = ANY (SELECT CAST(0x4100 AS binary(4))) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 0x4100 IN (SELECT nv FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x4100 = ANY (SELECT nv FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x4100 IN (SELECT vb FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x4100 = ANY (SELECT vb FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x4100 IN (SELECT vc FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 0x4100 = ANY (SELECT vc FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 0x41 IN (SELECT nv FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x41 = ANY (SELECT nv FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x41 IN (SELECT vb FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x41 = ANY (SELECT vb FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x41 IN (SELECT vc FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x41 = ANY (SELECT vc FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'A' IN (SELECT nv FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'A' = ANY (SELECT nv FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'A' IN (SELECT vb FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'A' = ANY (SELECT vb FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'A' IN (SELECT vc FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'A' = ANY (SELECT vc FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 'A' IN (SELECT nv FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 'A' = ANY (SELECT nv FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 'A' IN (SELECT vb FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 'A' = ANY (SELECT vb FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 'A' IN (SELECT vc FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 'A' = ANY (SELECT vc FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'Hello' IN (SELECT nv FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'Hello' = ANY (SELECT nv FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'Hello' IN (SELECT vb FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'Hello' = ANY (SELECT vb FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'Hello' IN (SELECT vc FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE N'Hello' = ANY (SELECT vc FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT vb FROM tbv UNION ALL SELECT 0x41) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT nv FROM tbv UNION ALL SELECT vc FROM tbv) ORDER BY id", "1,2,4", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT vb FROM tbv WHERE 1 = 0) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv NOT IN (SELECT vb FROM tbv WHERE 1 = 0) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT fl FROM tbv) ORDER BY id", "6", ""},
		{"SELECT id FROM tbv WHERE rl NOT IN (SELECT fl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl = ANY (SELECT fl FROM tbv) ORDER BY id", "6", ""},
		{"SELECT id FROM tbv WHERE rl >= ALL (SELECT fl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl < ANY (SELECT fl FROM tbv) ORDER BY id", "1,2,3,5,6", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT fl FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "6", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT rl FROM tbv) ORDER BY id", "6", ""},
		{"SELECT id FROM tbv WHERE fl NOT IN (SELECT rl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE fl = ANY (SELECT rl FROM tbv) ORDER BY id", "6", ""},
		{"SELECT id FROM tbv WHERE fl >= ALL (SELECT rl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE fl < ANY (SELECT rl FROM tbv) ORDER BY id", "1,2,3,6", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT rl FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "6", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT rl FROM tbv) ORDER BY id", "1,2,3,5,6", ""},
		{"SELECT id FROM tbv WHERE rl NOT IN (SELECT rl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl = ANY (SELECT rl FROM tbv) ORDER BY id", "1,2,3,5,6", ""},
		{"SELECT id FROM tbv WHERE rl >= ALL (SELECT rl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl < ANY (SELECT rl FROM tbv) ORDER BY id", "1,2,3,6", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT rl FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "1,2,3,5,6", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT fl FROM tbv) ORDER BY id", "1,2,3,5,6", ""},
		{"SELECT id FROM tbv WHERE fl NOT IN (SELECT fl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE fl = ANY (SELECT fl FROM tbv) ORDER BY id", "1,2,3,5,6", ""},
		{"SELECT id FROM tbv WHERE fl >= ALL (SELECT fl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE fl < ANY (SELECT fl FROM tbv) ORDER BY id", "1,2,3,6", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT fl FROM (SELECT * FROM tbv) y WHERE y.id = tbv.id) ORDER BY id", "1,2,3,5,6", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT 0.1) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE rl = ANY (SELECT 0.1) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE 0.1 IN (SELECT rl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT 0.1) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE fl = ANY (SELECT 0.1) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE 0.1 IN (SELECT fl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT CAST(0.1 AS float)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl = ANY (SELECT CAST(0.1 AS float)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE CAST(0.1 AS float) IN (SELECT rl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT CAST(0.1 AS float)) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE fl = ANY (SELECT CAST(0.1 AS float)) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE CAST(0.1 AS float) IN (SELECT fl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT CAST(0.1 AS real)) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE rl = ANY (SELECT CAST(0.1 AS real)) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE CAST(0.1 AS real) IN (SELECT rl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT CAST(0.1 AS real)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE fl = ANY (SELECT CAST(0.1 AS real)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE CAST(0.1 AS real) IN (SELECT fl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT 0.1e0) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl = ANY (SELECT 0.1e0) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 0.1e0 IN (SELECT rl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT 0.1e0) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE fl = ANY (SELECT 0.1e0) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE 0.1e0 IN (SELECT fl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT 1234.5677) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE rl = ANY (SELECT 1234.5677) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE 1234.5677 IN (SELECT rl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT 1234.5677) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE fl = ANY (SELECT 1234.5677) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 1234.5677 IN (SELECT fl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT 1234.5678) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE rl = ANY (SELECT 1234.5678) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE 1234.5678 IN (SELECT rl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT 1234.5678) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE fl = ANY (SELECT 1234.5678) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE 1234.5678 IN (SELECT fl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT 16777216) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE rl = ANY (SELECT 16777216) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE 16777216 IN (SELECT rl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT 16777216) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE fl = ANY (SELECT 16777216) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 16777216 IN (SELECT fl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT 16777217) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE rl = ANY (SELECT 16777217) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE 16777217 IN (SELECT rl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT 16777217) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE fl = ANY (SELECT 16777217) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE 16777217 IN (SELECT fl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT CAST(1234.5678 AS float)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl = ANY (SELECT CAST(1234.5678 AS float)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE CAST(1234.5678 AS float) IN (SELECT rl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE fl IN (SELECT CAST(1234.5678 AS float)) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE fl = ANY (SELECT CAST(1234.5678 AS float)) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE CAST(1234.5678 AS float) IN (SELECT fl FROM tbv) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT CAST(1 AS smallint)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb IN (SELECT id FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE vb = ANY (SELECT id FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE nv IN (SELECT vb FROM tbv WHERE id = 4) ORDER BY id", "4", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT CAST(16777217 AS bigint)) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT 16777216.5) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT CAST(0.1 AS decimal(5,2))) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE rl IN (SELECT CAST(0.1 AS money)) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE dd IN (SELECT 1.5) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT 1.5 + 1) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CAST(1.5 AS numeric(5,2))) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CAST(1.5 AS decimal(5,2))) ORDER BY id", "", "206 Operand type clash: date is incompatible with decimal"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CAST(1 AS decimal(5,2)) + 1) ORDER BY id", "", "206 Operand type clash: date is incompatible with decimal"},
		{"SELECT id FROM tbv WHERE dd = ANY (SELECT 5000000000) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT fl FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with float"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT rl FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with real"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT id FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with int"},
		{"SELECT id FROM tbv WHERE '$1.5' = ANY (SELECT CAST(1.5 AS money)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE '1.5' = ANY (SELECT CAST(1.5 AS money)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 'abc' = ANY (SELECT CAST(1.5 AS money)) ORDER BY id", "", "235 Cannot convert a char value to money. The char value has incorrect syntax."},
		{"SELECT id FROM tbv WHERE '$1.5' IN (SELECT CAST(1.5 AS money)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE '1,000.5' = ANY (SELECT CAST(1000.5 AS money)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x00010001 = ANY (SELECT CAST(1 AS smallint)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x00010001 = ANY (SELECT CAST(65537 AS int)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x00010001 = ANY (SELECT CAST(1 AS int)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 0x0000000100000001 = ANY (SELECT CAST(1 AS int)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x0000000100000001 = ANY (SELECT CAST(4294967297 AS bigint)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x00010001 IN (SELECT CAST(1 AS smallint)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x00010001 IN (SELECT CAST(65537 AS int)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x00010001 IN (SELECT CAST(1 AS int)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 0x0000000100000001 IN (SELECT CAST(1 AS int)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x00010001 IN (SELECT CAST(1 AS smallint) FROM tbv y WHERE y.id = tbv.id) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x00010001 = ANY (SELECT CAST(1 AS smallint) FROM tbv y WHERE y.id = tbv.id) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CAST(id AS numeric(5,2)) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CAST(id AS decimal(5,2)) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with decimal"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CAST(id AS numeric(5,2)) + 1 FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT 1 + CAST(id AS numeric(5,2)) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CAST(id AS decimal(5,2)) + 1.5 FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT 1.5 + CAST(id AS decimal(5,2)) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CAST(id AS numeric(5,2)) + CAST(id AS decimal(5,2)) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CAST(id AS decimal(5,2)) + CAST(id AS numeric(5,2)) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT -CAST(id AS numeric(5,2)) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT -1.5) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT ABS(CAST(id AS numeric(5,2))) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT ROUND(1.55, 1)) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT SUM(CAST(id AS numeric(5,2))) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CAST(1.5 AS money)) ORDER BY id", "", "206 Operand type clash: date is incompatible with money"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CASE WHEN 1 = 1 THEN 1.5 ELSE 2.5 END) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT 2147483648) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT 2147483647) ORDER BY id", "", "206 Operand type clash: date is incompatible with int"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CAST(id AS decimal(5,2)) + 1 FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with decimal"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT MAX(CAST(id AS numeric(5,2))) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with numeric"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT MAX(CAST(id AS decimal(5,2))) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with decimal"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT ROUND(CAST(id AS decimal(5,2)), 1) FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with decimal"},
		{"SELECT id FROM tbv WHERE dd IN (SELECT CASE WHEN id = 1 THEN CAST(id AS decimal(5,2)) ELSE CAST(id AS decimal(5,2)) END FROM tbv) ORDER BY id", "", "206 Operand type clash: date is incompatible with decimal"},
		{"SELECT id FROM tbv WHERE 0x00010001 <= ANY (SELECT CAST(1 AS smallint)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x00010001 > ALL (SELECT CAST(1 AS smallint)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 0x00010001 >= ANY (SELECT CAST(65537 AS int)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE 0x00010001 < ALL (SELECT CAST(65537 AS int)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE '$1.5' <= ANY (SELECT CAST(1.5 AS money)) ORDER BY id", "1,2,3,4,5,6", ""},
		{"SELECT id FROM tbv WHERE '$1.5' < ALL (SELECT CAST(1.5 AS money)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE 'abc' <= ANY (SELECT CAST(1.5 AS money)) ORDER BY id", "", "235 Cannot convert a char value to money. The char value has incorrect syntax."},
	}
	b := subTypeBackend(t)
	for _, c := range cases {
		ids, err := daysAnswer(b, c.sql)
		if ids != c.ids || err != c.err {
			t.Errorf("%s\n got ids %q error %q\nwant ids %q error %q", c.sql, ids, err, c.ids, c.err)
		}
	}
}

type subTypeSpy struct {
	tds.Backend
	preds []tds.Predicate
	strip bool
}

func (s *subTypeSpy) Scan(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	var walk func(e *tds.Expr) *tds.Expr
	walk = func(e *tds.Expr) *tds.Expr {
		if e == nil {
			return nil
		}
		c := *e
		if e.Pred != nil {
			p := *e.Pred
			s.preds = append(s.preds, p)
			if s.strip {
				p.SubType = nil
			}
			c.Pred = &p
		}
		for i, m := range e.And {
			if i == 0 {
				c.And = nil
			}
			c.And = append(c.And, walk(m))
		}
		for i, m := range e.Or {
			if i == 0 {
				c.Or = nil
			}
			c.Or = append(c.Or, walk(m))
		}
		c.Not = walk(e.Not)
		return &c
	}
	cp := *q
	cp.Where = walk(q.Where)
	return s.Backend.(tds.Scanner).Scan(ctx, &cp)
}

// The engine keeps the type of the column of a sub-select with the list it reads it into, and only there; a list written out, a comparison and a sub-select that reads the outer row stay as they were, and a backend that is handed none of it answers the same rows.
func TestTheEngineKeepsTheTypeOfASubSelectOnlyWhereItReadsItIntoTheList(t *testing.T) {
	cases := []struct {
		sql     string
		subType bool
		ids     string
	}{
		{"SELECT id FROM tbv WHERE nv IN (SELECT vb FROM tbv) ORDER BY id", true, "1,2,4"},
		{"SELECT id FROM tbv WHERE nv = ANY (SELECT vb FROM tbv) ORDER BY id", true, "1,2,4"},
		{"SELECT id FROM tbv WHERE nv < ALL (SELECT vb FROM tbv WHERE id = 0) ORDER BY id", true, "1,2,3,4,5,6"},
		{"SELECT id FROM tbv WHERE nv NOT IN (SELECT vb FROM tbv WHERE id = 1) ORDER BY id", true, "2,4"},
		{"SELECT id FROM tbv WHERE nv IN (N'A', 'B') ORDER BY id", false, "2,4"},
		{"SELECT id FROM tbv WHERE nv = N'A' ORDER BY id", false, "2"},
		{"SELECT id FROM tbv WHERE nv IN (SELECT vb FROM tbv y WHERE y.id = tbv.id) ORDER BY id", false, "1,2,4"},
		{"SELECT id FROM tbv WHERE nv = (SELECT vb FROM tbv WHERE id = 2) ORDER BY id", false, "2"},
		{"SELECT id FROM tbv WHERE EXISTS (SELECT 1 FROM tbv y WHERE y.id = tbv.id) ORDER BY id", false, "1,2,3,4,5,6"},
	}
	for _, c := range cases {
		spy := &subTypeSpy{Backend: subTypeBackend(t)}
		ids, err := daysAnswer(spy, c.sql)
		if err != "" || ids != c.ids {
			t.Errorf("%s: rows %q, error %q; want %q", c.sql, ids, err, c.ids)
		}
		set := slices.ContainsFunc(spy.preds, func(p tds.Predicate) bool { return p.SubType != nil })
		if set != c.subType {
			t.Errorf("%s: the backend was handed a type of a sub-select: %v, want %v", c.sql, set, c.subType)
		}
		stripped := &subTypeSpy{Backend: subTypeBackend(t), strip: true}
		if sids, serr := daysAnswer(stripped, c.sql); sids != ids || serr != err {
			t.Errorf("%s: a backend that is handed no type answers %q %q, want %q %q", c.sql, sids, serr, ids, err)
		}
	}
}
