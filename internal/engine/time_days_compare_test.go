// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func mustDecimal(t *testing.T, s string) sqlvalue.Decimal {
	t.Helper()
	d, ok := sqlvalue.ParseDecimal(s)
	if !ok {
		t.Fatalf("not a decimal: %s", s)
	}
	return d
}

func timeDaysBackend(t *testing.T, rows bool) tds.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "td", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int32}},
		{Name: "dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "sm", Type: types.Type{Kind: types.Time, Name: "smalldatetime"}},
		{Name: "f", Type: types.Type{Kind: types.Float64}},
		{Name: "bg", Type: types.Type{Kind: types.Int64}},
		{Name: "nu", Type: types.Type{Kind: types.Decimal, Name: "numeric", Precision: 9, Scale: 2}},
		{Name: "mo", Type: types.Type{Kind: types.Decimal, Name: "money", Precision: 19, Scale: 4}},
		{Name: "bt", Type: types.Type{Kind: types.Bool}},
	}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	if rows {
		noon := time.Date(1900, 1, 2, 12, 0, 0, 0, time.UTC)
		midnight := time.Date(1900, 1, 3, 0, 0, 0, 0, time.UTC)
		data := [][]any{
			{int64(1), noon, noon, 1.5, int64(3000000), mustDecimal(t, "1.50"), mustDecimal(t, "1.5000"), true},
			{int64(2), midnight, midnight, 2.0, int64(2), mustDecimal(t, "2.00"), mustDecimal(t, "2.0000"), false},
		}
		if _, err := b.Insert(ctx, &tds.Insert{Table: "td", Rows: data}); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func daysAnswer(b tds.Backend, sql string) (string, string) {
	rows, _, err := runAllRows(b, sql)
	if err != nil {
		var num interface{ SQLNumber() int }
		n := 0
		if errors.As(err, &num) {
			n = num.SQLNumber()
		}
		return "", fmt.Sprintf("%d %s", n, err.Error())
	}
	var ids []string
	for _, r := range rows {
		ids = append(ids, fmt.Sprint(r[0]))
	}
	return strings.Join(ids, ","), ""
}

// A datetime or a smalldatetime beside a number in a comparison reads the number as the datetime it counts days to (1900-01-01 is 0), and a number past the type is error 8115; each answer is SQL Server 2022's for the same rows.
func TestADatetimeBesideANumberIsComparedAsTheDatetimeTheNumberCountsDaysTo(t *testing.T) {
	cases := []struct{ sql, ids, err string }{
		{"SELECT id FROM td WHERE dt = f ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE f = dt ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE sm = f ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE dt > id ORDER BY id", "1", ""},
		{"SELECT id FROM td WHERE dt < f ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE dt = bg ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE bg = dt ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE id = 2 AND dt = bg ORDER BY id", "2", ""},
		{"SELECT id FROM td WHERE id = 1 AND dt = bg ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt = nu ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE dt = mo ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE dt = bt ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE sm = bt ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE dt = 1.5 ORDER BY id", "1", ""},
		{"SELECT id FROM td WHERE dt > 1 ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE dt <= 1.5 ORDER BY id", "1", ""},
		{"SELECT id FROM td WHERE dt <> 1.5 ORDER BY id", "2", ""},
		{"SELECT id FROM td WHERE dt = 2 ORDER BY id", "2", ""},
		{"SELECT id FROM td WHERE 1.5 = dt ORDER BY id", "1", ""},
		{"SELECT id FROM td WHERE 2 < dt ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE dt IN (1.5, 2) ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE dt IN (1, 3) ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE dt NOT IN (1.5) ORDER BY id", "2", ""},
		{"SELECT id FROM td WHERE dt BETWEEN 1 AND 2 ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE dt BETWEEN 1.6 AND 2 ORDER BY id", "2", ""},
		{"SELECT id FROM td WHERE sm BETWEEN 1.6 AND 2 ORDER BY id", "2", ""},
		{"SELECT id FROM td WHERE sm = 1.5 ORDER BY id", "1", ""},
		{"SELECT id FROM td WHERE sm = 1.4999 ORDER BY id", "1", ""},
		{"SELECT id FROM td WHERE sm = 1.5001 ORDER BY id", "1", ""},
		{"SELECT id FROM td WHERE dt = 3000000 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE sm = 65535 ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE sm = 65536 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type smalldatetime."},
		{"SELECT id FROM td WHERE sm = -1 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type smalldatetime."},
		{"SELECT id FROM td WHERE dt = -53690 ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE dt = -53691 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt = 2958463 ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE dt = 2958464 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt IN (3000000, 1.5) ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt IN (1.5, 3000000) ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE 1 = 0 AND dt = 3000000 ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE dt = 3000000 AND 1 = 0 ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE dt BETWEEN 1 AND 3000000 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt = (SELECT 3000000) ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt = (SELECT 1.5) ORDER BY id", "1", ""},
		{"SELECT id FROM td WHERE dt IN (SELECT f FROM td) ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE dt IN (SELECT bg FROM td) ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt = ANY (SELECT f FROM td) ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE NULLIF(dt, f) IS NULL ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE NULLIF(dt, bg) IS NULL ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE id = 2 AND NULLIF(dt, bg) IS NULL ORDER BY id", "2", ""},
		{"SELECT id FROM td WHERE CASE dt WHEN f THEN 1 ELSE 0 END = 1 ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE CASE dt WHEN bg THEN 1 ELSE 0 END = 1 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt + 1 > 1 ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE sm + 1 > 1 ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE dt - 1 > 1 ORDER BY id", "", ""},
		{"SELECT a.id FROM td a JOIN td b ON a.dt = b.f ORDER BY a.id", "1,2", ""},
		{"SELECT a.id FROM td a JOIN td b ON a.dt = b.bg ORDER BY a.id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td GROUP BY id HAVING MAX(dt) = 2 ORDER BY id", "2", ""},
		{"SELECT id FROM td WHERE dt = NULL ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE dt IN (NULL, 2) ORDER BY id", "2", ""},
		{"SELECT id FROM td WHERE dt = CAST(NULL AS int) ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE dt = CAST(2 AS int) ORDER BY id", "2", ""},
		{"SELECT id FROM td WHERE dt = CAST(3000000 AS int) ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt = 1 + 1 ORDER BY id", "2", ""},
		{"SELECT a.id FROM td a JOIN td b ON a.dt + '7' = b.dt ORDER BY a.id", "", "241 Conversion failed when converting date and/or time from character string."},
		{"SELECT a.id FROM td a JOIN td b ON a.sm + '7' = b.sm ORDER BY a.id", "", "295 Conversion failed when converting character string to smalldatetime data type."},
		{"SELECT a.id FROM td a JOIN td b ON a.dt = 'abc' ORDER BY a.id", "", "241 Conversion failed when converting date and/or time from character string."},
		{"SELECT a.id FROM td a LEFT JOIN td b ON a.dt + '7' = b.dt ORDER BY a.id", "", "241 Conversion failed when converting date and/or time from character string."},
		{"SELECT a.id FROM td a JOIN td b ON a.id = b.id AND a.dt + 1 > 1 ORDER BY a.id", "1,2", ""},
		{"SELECT a.id FROM td a JOIN td b ON a.id = b.id WHERE a.dt + '7' = b.dt ORDER BY a.id", "", "241 Conversion failed when converting date and/or time from character string."},
		{"SELECT id FROM td WHERE dt + '7' = dt ORDER BY id", "", "241 Conversion failed when converting date and/or time from character string."},
		{"SELECT id FROM td GROUP BY id HAVING MAX(dt) = 'abc' ORDER BY id", "", "241 Conversion failed when converting date and/or time from character string."},
		{"SELECT id FROM td GROUP BY id HAVING MAX(dt) > 3000000 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td GROUP BY id HAVING MIN(sm) < 65536 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type smalldatetime."},
		{"SELECT id FROM td GROUP BY id HAVING MAX(dt) = '1900-01-03' ORDER BY id", "2", ""},
		{"SELECT id FROM td GROUP BY id HAVING MAX(dt) > 1 ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE dt LIKE 3000000 ORDER BY id", "", ""},
		{"SELECT id FROM td WHERE dt LIKE f ORDER BY id", "", ""},
		{"SELECT id FROM td a WHERE dt IN (SELECT f FROM td b WHERE b.id = a.id) ORDER BY id", "1,2", ""},
		{"SELECT id FROM td a WHERE dt IN (SELECT bg FROM td b WHERE b.id = a.id) ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE NULLIF(f, dt) IS NULL ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE NULLIF(bg, dt) IS NULL ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE CASE f WHEN dt THEN 1 ELSE 0 END = 1 ORDER BY id", "1,2", ""},
		{"SELECT id FROM td WHERE dt = 1.5 AND sm = 1.5 ORDER BY id", "1", ""},
		{"SELECT id FROM td WHERE dt = 1.5 OR sm = 3000000 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type smalldatetime."},
	}
	b := timeDaysBackend(t, true)
	for _, c := range cases {
		ids, err := daysAnswer(b, c.sql)
		if ids != c.ids || err != c.err {
			t.Errorf("%s\n got ids %q error %q\nwant ids %q error %q", c.sql, ids, err, c.ids, c.err)
		}
	}
}

// A constant number past the type is read when SQL Server compiles the statement, so a table with no row raises error 8115 too.
func TestAConstantNumberPastADatetimeIsError8115BeforeAnyRow(t *testing.T) {
	cases := []struct{ sql, ids, err string }{
		{"SELECT id FROM td WHERE dt = 3000000 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE sm = 65536 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type smalldatetime."},
		{"SELECT id FROM td WHERE dt IN (1.5, 3000000) ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt = CAST(3000000 AS int) ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE 3000000 = dt ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt = 1 + 3000000 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt = -53691 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE sm = -1 ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type smalldatetime."},
		{"SELECT id FROM td WHERE dt IN (1.5, 3000000) ORDER BY id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT id FROM td WHERE dt = 1.5 ORDER BY id", "", ""},
		{"SELECT TOP 0 id FROM td WHERE dt = 3000000 ORDER BY id", "", ""},
		{"SELECT a.id FROM td a JOIN td b ON a.dt = 3000000 ORDER BY a.id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
		{"SELECT a.id FROM td a JOIN td b ON a.id = b.id WHERE b.dt = 3000000 ORDER BY a.id", "", "8115 Arithmetic overflow error converting expression to data type datetime."},
	}
	b := timeDaysBackend(t, false)
	for _, c := range cases {
		ids, err := daysAnswer(b, c.sql)
		if ids != c.ids || err != c.err {
			t.Errorf("%s\n got ids %q error %q\nwant ids %q error %q", c.sql, ids, err, c.ids, c.err)
		}
	}
}
