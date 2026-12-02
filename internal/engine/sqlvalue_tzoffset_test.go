// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

func TestTzoffsetOfACastOrALiteralIsItsOffset(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT DATENAME(tzoffset, CAST('2026-03-06 10:00 +01:00' AS datetimeoffset))", "[[+01:00]]"},
		{"SELECT DATENAME(tz, CAST('2026-03-06 10:00 -05:30' AS datetimeoffset))", "[[-05:30]]"},
		{"SELECT DATENAME(tzoffset, CAST('2026-03-06 10:00 +14:00' AS datetimeoffset))", "[[+14:00]]"},
		{"SELECT DATENAME(tzoffset, '2026-03-06 10:00 -00:30')", "[[-00:30]]"},
		{"SELECT DATEPART(tzoffset, '2026-03-06 10:00 +05:45')", "[[345]]"},
		{"SELECT DATEPART(tzoffset, '2026-03-06T10:00:00Z')", "[[0]]"},
		{"SELECT DATEPART(tzoffset, '2026-03-06 10:00:00.123 -03:00')", "[[-180]]"},
		{"SELECT DATEPART(tzoffset, CAST('2026-03-06 10:00 +01:00' AS datetimeoffset)) + 1", "[[61]]"},
		{"SELECT DATEADD(tzoffset, 1, CAST('2026-03-06 10:00 +01:00' AS datetimeoffset))", "[[<nil>]]"},
		{"SELECT DATEDIFF(tzoffset, '2026-03-06 10:00 +01:00', '2026-03-06 10:00 +02:00')", "[[<nil>]]"},
	}
	for _, c := range cases {
		if got := cell(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %s, want %s", c.sql, got, c.want)
		}
	}
}

func TestTzoffsetOfAStoredColumnIsRefusedWithItsReason(t *testing.T) {
	for _, sql := range []string{
		"SELECT DATEPART(tzoffset, made) FROM items",
		"SELECT DATEPART(tz, made) FROM items",
		"SELECT DATENAME(tzoffset, made) FROM items",
		"SELECT DATEPART(tzoffset, DATEADD(day, 1, made)) FROM items",
		"SELECT id FROM items WHERE DATEPART(tzoffset, made) = 0",
	} {
		rs, err := engine.Query(context.Background(), inmem.New(), sql)
		if err == nil {
			collect(t, rs)
			t.Errorf("%s: answered", sql)
			continue
		}
		if !strings.Contains(err.Error(), "stored column") || !strings.Contains(err.Error(), "0 would be wrong") {
			t.Errorf("%s: %v, want the reason", sql, err)
		}
	}
	if got := cell(qry(t, "SELECT DATEPART(hour, made) FROM items")); got != "[[0]]" {
		t.Errorf("another datepart of a column answers: %s", got)
	}
}
