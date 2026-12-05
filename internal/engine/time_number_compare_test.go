// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func timeNumberBackend(t *testing.T, rows bool) tds.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "tn", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int32}},
		{Name: "dd", Type: types.Type{Kind: types.Time, Name: "date"}},
		{Name: "tm", Type: types.Type{Kind: types.Time, Name: "time", Scale: 7}},
		{Name: "d2", Type: types.Type{Kind: types.Time, Name: "datetime2", Scale: 7}},
		{Name: "o", Type: types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 7}},
		{Name: "dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "bt", Type: types.Type{Kind: types.Bool}},
		{Name: "f", Type: types.Type{Kind: types.Float64}},
		{Name: "rl", Type: types.Type{Kind: types.Float64, Name: "real"}},
		{Name: "bg", Type: types.Type{Kind: types.Int64}},
		{Name: "mo", Type: types.Type{Kind: types.Decimal, Name: "money", Precision: 19, Scale: 4}},
		{Name: "nu", Type: types.Type{Kind: types.Decimal, Name: "numeric", Precision: 9, Scale: 2}},
		{Name: "de", Type: types.Type{Kind: types.Decimal, Name: "decimal", Precision: 9, Scale: 2}},
	}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	if rows {
		at := time.Date(2026, 3, 6, 12, 0, 0, 0, time.UTC)
		row := []any{int64(1), time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC), at, at, at, at, true, 1.5, 1.5, int64(7), nil, nil, nil}
		if _, err := b.Insert(ctx, &tds.Insert{Table: "tn", Rows: [][]any{row}}); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func TestADateOrATimeBesideANumberOrABitIsError206BeforeAnyRow(t *testing.T) {
	const c = "Operand type clash: "
	cases := []struct{ sql, want string }{
		{"SELECT id FROM tn WHERE dd = 1", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd = 300", c + "date is incompatible with smallint"},
		{"SELECT id FROM tn WHERE dd = 40000", c + "date is incompatible with int"},
		{"SELECT id FROM tn WHERE dd = 3000000000", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE dd = -1", c + "date is incompatible with smallint"},
		{"SELECT id FROM tn WHERE dd = 1.5", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE dd = 1.5e0", c + "date is incompatible with float"},
		{"SELECT id FROM tn WHERE 1 = dd", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd = id", c + "date is incompatible with int"},
		{"SELECT id FROM tn WHERE id = dd", c + "date is incompatible with int"},
		{"SELECT id FROM tn WHERE dd < bt", c + "date is incompatible with bit"},
		{"SELECT id FROM tn WHERE bt >= dd", c + "date is incompatible with bit"},
		{"SELECT id FROM tn WHERE tm = f", c + "time is incompatible with float"},
		{"SELECT id FROM tn WHERE d2 <> rl", c + "datetime2 is incompatible with real"},
		{"SELECT id FROM tn WHERE o = bg", c + "datetimeoffset is incompatible with bigint"},
		{"SELECT id FROM tn WHERE dd = mo", c + "date is incompatible with money"},
		{"SELECT id FROM tn WHERE dd = nu", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE dd = de", c + "date is incompatible with decimal"},
		{"SELECT id FROM tn WHERE dd = CAST(1 AS smallmoney)", c + "date is incompatible with smallmoney"},
		{"SELECT id FROM tn WHERE dd = CAST(1 AS bit)", c + "date is incompatible with bit"},
		{"SELECT id FROM tn WHERE dd = CAST(NULL AS int)", c + "date is incompatible with int"},
		{"SELECT id FROM tn WHERE dd = 1 + 1", c + "date is incompatible with int"},
		{"SELECT id FROM tn WHERE dd = LEN('a')", c + "date is incompatible with int"},
		{"SELECT id FROM tn WHERE dd = CAST(1 AS tinyint) + CAST(1 AS tinyint)", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd = 1.5e0 + 0", c + "date is incompatible with float"},
		{"SELECT id FROM tn WHERE dd = (SELECT 1)", c + "date is incompatible with int"},
		{"SELECT id FROM tn WHERE (SELECT 1.5) = dd", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE dd = (SELECT TOP 1 id FROM tn)", c + "date is incompatible with int"},
		{"SELECT id FROM tn WHERE dd IN (1, 2)", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd IN (1, 2.5)", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE dd IN (2.5, 1)", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd NOT IN (1, 2.5)", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE dd IN (dd, 1)", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd IN (NULL, 1)", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd IN (2, 300)", c + "date is incompatible with smallint"},
		{"SELECT id FROM tn WHERE dd IN (2, 70000)", c + "date is incompatible with int"},
		{"SELECT id FROM tn WHERE dd IN (2, 3000000000)", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE dd IN (2, -1)", c + "date is incompatible with smallint"},
		{"SELECT id FROM tn WHERE dd BETWEEN 99999999999999999999 AND 1", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE dd BETWEEN -5 AND 1", c + "date is incompatible with smallint"},
		{"SELECT id FROM tn WHERE 1 IN (dd)", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE 1.5 IN (1, dd)", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE id IN (1, dd)", c + "date is incompatible with int"},
		{"SELECT id FROM tn WHERE dd BETWEEN 1 AND 2", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd BETWEEN 1 AND 2.5", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd BETWEEN 2.5 AND 1", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE dd NOT BETWEEN 1 AND 2", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd BETWEEN NULL AND 1", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE 1 BETWEEN dd AND dd", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE 1 BETWEEN dd AND 2.5", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE 2.5 BETWEEN 1 AND dd", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE id = 1 OR dd = 1", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd = 1 OR dd = 2.5", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE dd = 2.5 AND dd = 1", c + "date is incompatible with numeric"},
		{"SELECT id FROM tn WHERE dd = 1 AND id = 2.5", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE d2 = 2.5 AND dd = 1", c + "datetime2 is incompatible with numeric"},
		{"SELECT id FROM tn WHERE NOT dd = 1", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn WHERE 1 = 0 AND dd = 1", c + "date is incompatible with tinyint"},
		{"SELECT id FROM tn GROUP BY id HAVING MAX(dd) = 1", c + "date is incompatible with tinyint"},
		{"SELECT a.id FROM tn a JOIN tn b ON a.dd = b.id", c + "date is incompatible with int"},
		{"SELECT CASE WHEN dd = 1 THEN 'y' ELSE 'n' END FROM tn", c + "date is incompatible with tinyint"},
		{"SELECT CASE dd WHEN 1 THEN 'y' ELSE 'n' END FROM tn", c + "date is incompatible with tinyint"},
		{"SELECT CASE 1 WHEN dd THEN 'y' ELSE 'n' END FROM tn", c + "date is incompatible with tinyint"},
		{"SELECT CASE dd WHEN 2.5 THEN 'a' WHEN 1 THEN 'b' END FROM tn", c + "date is incompatible with numeric"},
		{"SELECT CASE dd WHEN dd THEN 'a' WHEN 1 THEN 'b' END FROM tn", c + "date is incompatible with tinyint"},
		{"SELECT NULLIF(dd, 1) FROM tn", c + "date is incompatible with tinyint"},
		{"SELECT NULLIF(1, dd) FROM tn", c + "date is incompatible with tinyint"},
		{"SELECT NULLIF(dd, 1.5) FROM tn", c + "date is incompatible with numeric"},
		{"SELECT NULLIF(dd, bt) FROM tn", c + "date is incompatible with bit"},
		{"SELECT NULLIF(dd, CAST(NULL AS int)) FROM tn", c + "date is incompatible with int"},
		{"SELECT CASE WHEN CAST('2026-03-06' AS date) = 1 THEN 'y' ELSE 'n' END", c + "date is incompatible with tinyint"},
		{"SELECT CASE WHEN CAST('12:34:56' AS time) < 1.5 THEN 'y' ELSE 'n' END", c + "time is incompatible with numeric"},
		{"SELECT CASE WHEN CAST(1 AS bit) = CAST('2026-03-06 12:34:56 +01:00' AS datetimeoffset) THEN 'y' ELSE 'n' END", c + "datetimeoffset is incompatible with bit"},
		{"SELECT CASE WHEN SYSDATETIME() = 1 THEN 'y' ELSE 'n' END", c + "datetime2 is incompatible with tinyint"},
		{"SELECT CASE WHEN CAST(GETDATE() AS date) = 1 THEN 'y' ELSE 'n' END", c + "date is incompatible with tinyint"},
	}
	for _, rows := range []bool{false, true} {
		b := timeNumberBackend(t, rows)
		for _, tc := range cases {
			_, _, err := runAllRows(b, tc.sql)
			if err == nil || err.Error() != tc.want {
				t.Errorf("rows %v, %s: got %v, want %q", rows, tc.sql, err, tc.want)
			}
		}
	}
}

func TestADateBesideADateATextOrNULLOrADatetimeBesideANumberIsNotAClash(t *testing.T) {
	cases := []string{
		"SELECT id FROM tn WHERE dd = NULL",
		"SELECT id FROM tn WHERE dd IN (NULL)",
		"SELECT id FROM tn WHERE dd IN (NULL, CAST('2026-03-06' AS date))",
		"SELECT id FROM tn WHERE dd = CAST(NULL AS date)",
		"SELECT id FROM tn WHERE dd = d2",
		"SELECT id FROM tn WHERE dd = dt",
		"SELECT id FROM tn WHERE dd = '2026-03-06'",
		"SELECT id FROM tn WHERE dd BETWEEN '2026-01-01' AND '2026-12-31'",
		"SELECT id FROM tn WHERE dd IS NULL",
		"SELECT id FROM tn WHERE dd LIKE 1",
		"SELECT id FROM tn WHERE id LIKE dd",
		"SELECT id FROM tn WHERE dd = DATEADD(day, 1, dd)",
		"SELECT id FROM tn WHERE id = 1.5",
		"SELECT id FROM tn WHERE bt = 1",
		"SELECT id FROM tn WHERE f BETWEEN 1 AND 2",
		"SELECT id FROM tn WHERE dd = dd AND id IN (1, 2.5)",
		"SELECT EOMONTH(dd, 1) FROM tn",
		"SELECT COALESCE(dd, NULL) FROM tn",
		"SELECT NULLIF(dd, NULL) FROM tn",
		"SELECT NULLIF(dd, d2) FROM tn",
		"SELECT NULLIF(id, 1.5) FROM tn",
		"SELECT CASE id WHEN 1 THEN 'a' WHEN 2.5 THEN 'b' END FROM tn",
		"SELECT CASE dd WHEN dd THEN 'a' END FROM tn",
	}
	for _, rows := range []bool{false, true} {
		b := timeNumberBackend(t, rows)
		for _, sql := range cases {
			if _, _, err := runAllRows(b, sql); err != nil {
				t.Errorf("rows %v, %s: %v", rows, sql, err)
			}
		}
	}
}
