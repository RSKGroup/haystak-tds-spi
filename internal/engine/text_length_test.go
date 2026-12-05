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

func textLengthBackend(t *testing.T) tds.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "tl", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int32}},
		{Name: "v", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 40}},
		{Name: "w", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 5000}},
		{Name: "u", Type: types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 10}},
		{Name: "m", Type: types.Type{Kind: types.String, Name: "varchar"}},
		{Name: "c", Type: types.Type{Kind: types.String, Name: "char", MaxLen: 10}},
		{Name: "n", Type: types.Type{Kind: types.Int32}},
		{Name: "p", Type: types.Type{Kind: types.Decimal, Precision: 10, Scale: 2}},
	}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Insert(ctx, &tds.Insert{Table: "tl", Rows: [][]any{{int64(1), "Hello", "Hello", "Hello", "Hello", "Hello", int64(5), "19.99"}}}); err != nil {
		t.Fatal(err)
	}
	return b
}

// LEN, DATALENGTH, CHARINDEX and PATINDEX answer an int of a text that is no max type, so a varchar(n) up to 8000 and an nvarchar(n) up to 4000 are no max, and a text of no declared length is a bigint, as is the arithmetic on it.
func TestTheLengthOfASizedTextIsAnIntAndOfAnUnboundedOneABigint(t *testing.T) {
	b := textLengthBackend(t)
	cases := []struct {
		expr string
		want types.Kind
		prec int
		sc   int
	}{
		{"LEN(v)", types.Int32, 0, 0},
		{"DATALENGTH(v)", types.Int32, 0, 0},
		{"CHARINDEX('l', v)", types.Int32, 0, 0},
		{"PATINDEX('%l%', v)", types.Int32, 0, 0},
		{"LEN(w)", types.Int32, 0, 0},
		{"DATALENGTH(w)", types.Int32, 0, 0},
		{"CHARINDEX('l', w)", types.Int32, 0, 0},
		{"LEN(u)", types.Int32, 0, 0},
		{"LEN(c)", types.Int32, 0, 0},
		{"LEN(m)", types.Int64, 0, 0},
		{"DATALENGTH(m)", types.Int64, 0, 0},
		{"CHARINDEX('l', m)", types.Int64, 0, 0},
		{"PATINDEX('%l%', m)", types.Int64, 0, 0},
		{"LEN(CAST('abc' AS varchar(5000)))", types.Int32, 0, 0},
		{"LEN(CAST('abc' AS varchar(8000)))", types.Int32, 0, 0},
		{"DATALENGTH(CAST('abc' AS varchar(5000)))", types.Int32, 0, 0},
		{"CHARINDEX('b', CAST('abc' AS varchar(5000)))", types.Int32, 0, 0},
		{"LEN(CAST('abc' AS nvarchar(4000)))", types.Int32, 0, 0},
		{"LEN(CAST('abc' AS varchar(max)))", types.Int64, 0, 0},
		{"LEN(CAST('abc' AS nvarchar(max)))", types.Int64, 0, 0},
		{"n * LEN(v)", types.Int32, 0, 0},
		{"n * LEN(m)", types.Int64, 0, 0},
		{"p * LEN(v)", types.Decimal, 21, 2},
		{"p * LEN(m)", types.Decimal, 30, 2},
		{"p * DATALENGTH(w)", types.Decimal, 21, 2},
		{"LEN(v) * 1.5", types.Decimal, 13, 1},
		{"LEN(m) * 1.5", types.Decimal, 22, 1},
	}
	for _, c := range cases {
		rows, cols, err := runAllRows(b, "SELECT "+c.expr+" FROM tl")
		if err != nil || len(rows) != 1 {
			t.Errorf("%s: rows %v err %v", c.expr, rows, err)
			continue
		}
		if got := cols[0]; got.Kind != c.want || got.Precision != c.prec || got.Scale != c.sc {
			t.Errorf("%s is %s(%d,%d), want %s(%d,%d)", c.expr, fmt.Sprint(got.Kind), got.Precision, got.Scale, fmt.Sprint(c.want), c.prec, c.sc)
		}
	}
}

// COL_LENGTH of a stored text is the bytes of its declared length: the length of a varchar or a char, twice that of an nvarchar, and -1 of one that declares none.
func TestTheColumnLengthOfASizedTextIsItsBytes(t *testing.T) {
	b := textLengthBackend(t)
	for _, c := range []struct {
		col  string
		want int64
	}{{"v", 40}, {"w", 5000}, {"u", 20}, {"c", 10}, {"m", -1}, {"n", 4}} {
		rows, _, err := runAllRows(b, "SELECT COL_LENGTH('tl', '"+c.col+"') FROM tl")
		if err != nil || len(rows) != 1 || rows[0][0] != c.want {
			t.Errorf("COL_LENGTH('tl', '%s') = %v, %v, want %d", c.col, rows, err, c.want)
		}
	}
}
