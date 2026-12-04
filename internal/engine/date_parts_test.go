// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func datePartBackend(t *testing.T) tds.Backend {
	t.Helper()
	b := inmem.New()
	scaled := func(name string, scale int) types.Type {
		return types.Type{Kind: types.Time, Name: name, Scale: scale, ScaleDeclared: true}
	}
	def := &catalog.Table{Name: "dp", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int32}},
		{Name: "sm", Type: types.Type{Kind: types.Time, Name: "smalldatetime"}},
		{Name: "tm", Type: scaled("time", 3)},
		{Name: "d2", Type: scaled("datetime2", 2)},
		{Name: "dto", Type: scaled("datetimeoffset", 7)},
		{Name: "n", Type: types.Type{Kind: types.Int32}},
		{Name: "p", Type: types.Type{Kind: types.Decimal, Precision: 10, Scale: 2}},
		{Name: "b", Type: types.Type{Kind: types.Bool}},
	}}
	if err := b.CreateTable(context.Background(), def); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 3, 6, 10, 11, 12, 120000000, time.UTC)
	rows := [][]any{{int64(1), at, at, at, at, int64(5), nil, true}}
	if _, err := b.Insert(context.Background(), &tds.Insert{Table: "dp", Rows: rows}); err != nil {
		t.Fatal(err)
	}
	return b
}

// Error 9810 names the type of a column as it is (smalldatetime, int, decimal, bit) where a constant of a smalldatetime or a number is a datetime, and DATETRUNC cuts a time, a datetime2 and a datetimeoffset at a millisecond only from 3 digits and at a microsecond from 6.
func TestADatePartOfAStoredColumnNamesItsTypeAndScale(t *testing.T) {
	b := datePartBackend(t)
	for _, c := range []struct {
		sql, want string
	}{
		{"SELECT DATEPART(tzoffset, sm) FROM dp", "datepart for data type smalldatetime."},
		{"SELECT DATENAME(tzoffset, sm) FROM dp", "datename for data type smalldatetime."},
		{"SELECT DATEPART(tzoffset, CAST('2026-03-06 10:00' AS smalldatetime)) FROM dp", "datepart for data type datetime."},
		{"SELECT DATEPART(tzoffset, n) FROM dp", "datepart for data type int."},
		{"SELECT DATENAME(tzoffset, b) FROM dp", "datename for data type bit."},
		{"SELECT DATEPART(tzoffset, 5) FROM dp", "datepart for data type datetime."},
		{"SELECT DATEADD(tzoffset, 1, n) FROM dp", "dateadd for data type datetime."},
		{"SELECT DATEADD(microsecond, 1, sm) FROM dp", "dateadd for data type smalldatetime."},
		{"SELECT DATETRUNC(microsecond, tm) FROM dp", "datetrunc for data type time."},
		{"SELECT DATETRUNC(millisecond, d2) FROM dp", "datetrunc for data type datetime2."},
		{"SELECT DATETRUNC(microsecond, dto) FROM dp", ""},
		{"SELECT DATETRUNC(millisecond, tm) FROM dp", ""},
		{"SELECT DATETRUNC(millisecond, dto) FROM dp", ""},
		{"SELECT DATETRUNC(nanosecond, dto) FROM dp", "datetrunc for data type datetimeoffset."},
		{"SELECT DATETRUNC(microsecond, '2026-03-06 10:11:12.123') FROM dp", ""},
	} {
		_, _, err := runAllRows(b, c.sql)
		switch {
		case c.want == "" && err != nil && strings.Contains(err.Error(), "is not supported by date function"):
			t.Errorf("%s: %v", c.sql, err)
		case c.want != "" && (err == nil || !strings.HasSuffix(err.Error(), c.want)):
			t.Errorf("%s: %v, want an error ending %q", c.sql, err, c.want)
		}
	}
}
