// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestDatetimePlusANumberIsADatetime(t *testing.T) {
	cases := []struct {
		sql  string
		want time.Time
	}{
		{"SELECT made + 1 FROM items", time.Date(2026, 6, 11, 0, 0, 0, 0, time.UTC)},
		{"SELECT 1 + made FROM items", time.Date(2026, 6, 11, 0, 0, 0, 0, time.UTC)},
		{"SELECT made - 1 FROM items", time.Date(2026, 6, 9, 0, 0, 0, 0, time.UTC)},
		{"SELECT made + 0.5 FROM items", time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)},
		{"SELECT made - 1.25 FROM items", time.Date(2026, 6, 8, 18, 0, 0, 0, time.UTC)},
		{"SELECT made + (-1) FROM items", time.Date(2026, 6, 9, 0, 0, 0, 0, time.UTC)},
		{"SELECT made + CAST(2 AS bigint) FROM items", time.Date(2026, 6, 12, 0, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		rs, err := engine.Query(context.Background(), inmem.New(), c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		if k := rs.Columns()[0].Type.Kind; k != types.Time {
			t.Errorf("%s: column kind %v, want Time", c.sql, k)
		}
		rows := collect(t, rs)
		got, ok := rows[0][0].(time.Time)
		if !ok || !got.Equal(c.want) {
			t.Errorf("%s = %#v, want %s", c.sql, rows[0][0], c.want)
		}
	}
}

func TestDatetimePlusANumberIsNullWhereSQLServerHasNoDate(t *testing.T) {
	for _, sql := range []string{
		"SELECT made + NULL FROM items",
		"SELECT CAST('9999-12-31' AS datetime) + 1",
		"SELECT CAST('0001-01-01' AS datetime) - 1",
		"SELECT made + 1000000000000 FROM items",
	} {
		if rows := qry(t, sql); rows[0][0] != nil {
			t.Errorf("%s = %#v, want NULL", sql, rows[0][0])
		}
	}
}

func TestDatetimePlusANumberInAPredicateAndASort(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT id FROM items WHERE made + 1 > CAST('2026-06-10 12:00' AS datetime)", "[[1]]"},
		{"SELECT id FROM items WHERE made + 1 < CAST('2026-06-10 12:00' AS datetime)", "[]"},
		{"SELECT id FROM items ORDER BY made + 1", "[[1]]"},
		{"SELECT DATEDIFF(day, made, made + 7) FROM items", "[[7]]"},
		{"SELECT DATEPART(day, made + 30) FROM items", "[[10]]"},
		{"SELECT CONVERT(varchar(23), made + 0.5, 121) FROM items", "[[2026-06-10 12:00:00.000]]"},
	}
	for _, c := range cases {
		if got := cell(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %s, want %s", c.sql, got, c.want)
		}
	}
}

// SQL Server answers a date for 1 - datetime (1145 (b), not built here): the gateway keeps its NULL.
func TestANumberMinusADatetimeStaysNull(t *testing.T) {
	if rows := qry(t, "SELECT 1 - made FROM items"); rows[0][0] != nil {
		t.Errorf("1 - made = %#v, want NULL", rows[0][0])
	}
}
