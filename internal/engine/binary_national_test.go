// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func binaryNationalBackend(t *testing.T) tds.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "tb", Columns: []catalog.Column{
		{Name: "Id", Type: types.Type{Kind: types.Int32}},
		{Name: "s", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 40, Nullable: true}},
		{Name: "nv", Type: types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 10, Nullable: true}},
		{Name: "c", Type: types.Type{Kind: types.String, Name: "char", MaxLen: 10, Nullable: true}},
		{Name: "n", Type: types.Type{Kind: types.Int32, Nullable: true}},
		{Name: "price", Type: types.Type{Kind: types.Decimal, Name: "decimal", Precision: 10, Scale: 2, Nullable: true}},
	}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	empty := *def
	empty.Name = "tb0"
	if err := b.CreateTable(ctx, &empty); err != nil {
		t.Fatal(err)
	}
	data := [][]any{
		{int64(1), "abc", "Hello", "abc       ", int64(5), mustDecimal(t, "19.99")},
		{int64(2), "11111111-2222-3333-4444-555555555555", "xy", "q         ", int64(7), mustDecimal(t, "5.01")},
		{int64(3), nil, nil, nil, nil, nil},
		{int64(4), "x", nil, nil, nil, nil},
	}
	if _, err := b.Insert(ctx, &tds.Insert{Table: "tb", Rows: data}); err != nil {
		t.Fatal(err)
	}
	return b
}

// A binary beside an nvarchar (a column, an N'..' literal, a cast or a sub-select) is compared as the text its bytes spell two a character; each answer is SQL Server 2022's for the same rows.
func TestABinaryBesideAnNvarcharIsComparedAsUTF16Text(t *testing.T) {
	b := binaryNationalBackend(t)
	cases := []struct{ sql, ids, err string }{
		{"SELECT Id FROM tb WHERE nv = CAST(N'Hello' AS varbinary(20)) ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE CAST(N'Hello' AS varbinary(20)) = nv ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE nv = 0x480065006C006C006F00 ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE nv = 0x480065006C006C006F ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE nv > 0x480065006C006C006F00 ORDER BY Id", "2", ""},
		{"SELECT Id FROM tb WHERE nv < 0x480065006C006C006F00 ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE nv <> 0x480065006C006C006F00 ORDER BY Id", "2", ""},
		{"SELECT Id FROM tb WHERE nv = 0x68006500 ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) = N'Hello' ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) = N'hello' ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) > N'Hello' ORDER BY Id", "2", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) = 'Hello' ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE CAST(s AS varbinary(20)) = N'abc' ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE CAST(s AS varbinary(20)) = 'abc' ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE CAST(s AS varbinary(20)) = nv ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) = nv ORDER BY Id", "1,2", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) = c ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE CAST(c AS varbinary(20)) = nv ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) = CAST(nv AS nvarchar(20)) ORDER BY Id", "1,2", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) BETWEEN N'Hello' AND N'Hellp' ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) BETWEEN N'Hellp' AND N'Hellq' ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) BETWEEN 'Hello' AND 'Hellp' ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE CASE CAST(nv AS varbinary(20)) WHEN N'Hello' THEN 1 ELSE 0 END = 1 ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb GROUP BY Id, nv HAVING CAST(nv AS varbinary(20)) = N'Hello' ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb GROUP BY Id, nv HAVING MAX(CAST(nv AS varbinary(20))) = N'Hello' ORDER BY Id", "1", ""},
		{"SELECT tb.Id FROM tb JOIN (SELECT * FROM tb) y ON CAST(tb.nv AS varbinary(20)) = y.nv ORDER BY tb.Id", "1,2", ""},
		{"SELECT tb.Id FROM tb JOIN (SELECT * FROM tb) y ON tb.nv = CAST(y.nv AS varbinary(20)) ORDER BY tb.Id", "1,2", ""},
		{"SELECT Id FROM tb WHERE NULLIF(CAST(nv AS varbinary(20)), N'Hello') IS NULL ORDER BY Id", "1,3,4", ""},
		{"SELECT Id FROM tb WHERE NULLIF(nv, CAST(N'Hello' AS varbinary(20))) IS NULL ORDER BY Id", "1,3,4", ""},
		{"SELECT Id FROM tb WHERE Id IN (SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) = N'Hello') ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE EXISTS (SELECT 1 FROM (SELECT * FROM tb) y WHERE CAST(y.nv AS varbinary(20)) = tb.nv) ORDER BY Id", "1,2", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) = (SELECT TOP 1 nv FROM tb ORDER BY Id) ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE nv = 0x480065006C006C006F00 AND Id = 1 ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE nv BETWEEN 0x480065006C006C006F00 AND 0x78007900 ORDER BY Id", "1,2", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) NOT BETWEEN N'Hello' AND N'Hellp' ORDER BY Id", "2", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) <> N'Hello' ORDER BY Id", "2", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) = N'Hello' OR CAST(nv AS varbinary(20)) = N'xy' ORDER BY Id", "1,2", ""},
		{"SELECT Id FROM tb WHERE NOT CAST(nv AS varbinary(20)) = N'Hello' ORDER BY Id", "2", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) = N'Hello' COLLATE Latin1_General_CS_AS ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) = N'HELLO' COLLATE Latin1_General_CS_AS ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE CAST(c AS varbinary(20)) = c ORDER BY Id", "1,2", ""},
		{"SELECT TOP 0 Id FROM tb WHERE CAST(nv AS varbinary(20)) = N'Hello' ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE n IN (N'abc') ORDER BY Id", "", "245 Conversion failed when converting the nvarchar value 'abc' to data type int."},
		{"SELECT Id FROM tb WHERE n IN (N'1', N'abc') ORDER BY Id", "", "245 Conversion failed when converting the nvarchar value 'abc' to data type int."},
		{"SELECT Id FROM tb WHERE n IN ('1', N'abc') ORDER BY Id", "", "245 Conversion failed when converting the nvarchar value 'abc' to data type int."},
		{"SELECT Id FROM tb WHERE n IN (N'abc', 1) ORDER BY Id", "", "245 Conversion failed when converting the nvarchar value 'abc' to data type int."},
		{"SELECT Id FROM tb WHERE n IN (1, N'abc') ORDER BY Id", "", "245 Conversion failed when converting the nvarchar value 'abc' to data type int."},
		{"SELECT Id FROM tb WHERE n IN (N'5', '7') ORDER BY Id", "1,2", ""},
		{"SELECT Id FROM tb WHERE n IN ('5', N'7') ORDER BY Id", "1,2", ""},
		{"SELECT Id FROM tb WHERE n NOT IN (N'5', '7') ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE price IN (N'abc') ORDER BY Id", "", "8114 Error converting data type nvarchar to numeric."},
		{"SELECT Id FROM tb WHERE price IN (N'19.99') ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE price IN ('abc', 1) ORDER BY Id", "", "8114 Error converting data type varchar to numeric."},
		{"SELECT Id FROM tb WHERE Id IN (N'abc') ORDER BY Id", "", "245 Conversion failed when converting the nvarchar value 'abc' to data type int."},
		{"SELECT Id FROM tb0 WHERE n IN (N'abc') ORDER BY Id", "", "245 Conversion failed when converting the nvarchar value 'abc' to data type int."},
		{"SELECT Id FROM tb0 WHERE n IN ('abc') ORDER BY Id", "", "245 Conversion failed when converting the varchar value 'abc' to data type int."},
		{"SELECT Id FROM tb0 WHERE price IN (N'abc') ORDER BY Id", "", "8114 Error converting data type nvarchar to numeric."},
		{"SELECT TOP 0 Id FROM tb WHERE n IN (N'abc') ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) IN (N'Hello') ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) IN (N'xy', N'Hello') ORDER BY Id", "1,2", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) IN ('Hello', N'Hello') ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) IN (N'Hello', 'xy') ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) IN (N'Hello', 1) ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) NOT IN (N'Hello') ORDER BY Id", "2", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) NOT IN (N'Hello', NULL) ORDER BY Id", "", ""},
		{"SELECT Id FROM tb WHERE CAST(nv AS varbinary(20)) IN (N'Hello', CAST(nv AS nvarchar(10))) ORDER BY Id", "1,2", ""},
		{"SELECT Id FROM tb WHERE nv IN (CAST(N'Hello' AS varbinary(20))) ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE nv IN (0x7800790, 0x480065006C006C006F00) ORDER BY Id", "1", ""},
		{"SELECT Id FROM tb WHERE nv IN (N'xy', 0x480065006C006C006F00) ORDER BY Id", "1,2", ""},
		{"SELECT Id FROM tb WHERE nv IN ('xy', 0x480065006C006C006F00) ORDER BY Id", "1,2", ""},
	}
	for _, c := range cases {
		ids, err := daysAnswer(b, c.sql)
		if ids != c.ids || err != c.err {
			t.Errorf("%s\n got %q, %q\nwant %q, %q", c.sql, ids, err, c.ids, c.err)
		}
	}
}

type inSpy struct {
	tds.Backend
	lists [][]any
	flags [][]bool
}

func (s *inSpy) Scan(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	var walk func(e *tds.Expr)
	walk = func(e *tds.Expr) {
		if e == nil {
			return
		}
		if p := e.Pred; p != nil && p.Op == tds.OpIn {
			list, _ := p.Value.([]any)
			s.lists = append(s.lists, append([]any(nil), list...))
			s.flags = append(s.flags, append([]bool(nil), p.ValueNational...))
		}
		for _, c := range e.And {
			walk(c)
		}
		for _, c := range e.Or {
			walk(c)
		}
		walk(e.Not)
	}
	walk(q.Where)
	return s.Backend.(tds.Scanner).Scan(ctx, q)
}

// The N of an IN list's member rides beside the bare list, which is pushed as it always was; a backend that ignores the field sees the same list and the engine answers the same rows.
func TestAnInListOfNLiteralsIsPushedAsTheBareListAndKeepsItsNs(t *testing.T) {
	cases := []struct {
		sql   string
		flags []bool
	}{
		{"SELECT Id FROM tb WHERE nv IN ('Hello', 'xy') ORDER BY Id", nil},
		{"SELECT Id FROM tb WHERE nv IN (N'Hello', N'xy') ORDER BY Id", []bool{true, true}},
		{"SELECT Id FROM tb WHERE nv IN (N'Hello', 'xy') ORDER BY Id", []bool{true, false}},
		{"SELECT Id FROM tb WHERE nv IN ('Hello', N'xy') ORDER BY Id", []bool{false, true}},
	}
	for _, c := range cases {
		spy := &inSpy{Backend: binaryNationalBackend(t)}
		ids, err := daysAnswer(spy, c.sql)
		if err != "" || ids != "1,2" {
			t.Errorf("%s: rows %q, error %q", c.sql, ids, err)
		}
		if len(spy.lists) == 0 || len(spy.lists[0]) != 2 || spy.lists[0][0] != "Hello" || spy.lists[0][1] != "xy" {
			t.Errorf("%s: pushed %v", c.sql, spy.lists)
			continue
		}
		if fmt.Sprint(spy.flags[0]) != fmt.Sprint(c.flags) {
			t.Errorf("%s: marks %v, want %v", c.sql, spy.flags[0], c.flags)
		}
	}
}
