// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"errors"
	"testing"
)

// An OFFSET or a FETCH takes a whole number or the CAST of one to a whole-number type; any other number or type is Msg 10743 (OFFSET) or Msg 1060 (FETCH), as SQL Server answers.
func TestARowCountOfAnOffsetOrAFetchMustBeAWholeNumber(t *testing.T) {
	const offset, fetch = "The number of rows provided for a OFFSET clause must be an integer.", "The number of rows provided for a TOP or FETCH clauses row count parameter must be an integer."
	for _, c := range []struct {
		sql           string
		offset, limit int
		number        int
		message       string
	}{
		{"SELECT id FROM t ORDER BY id OFFSET 2 ROWS", 2, 0, 0, ""},
		{"SELECT id FROM t ORDER BY id OFFSET 2 ROWS FETCH NEXT 3 ROWS ONLY", 2, 3, 0, ""},
		{"SELECT id FROM t ORDER BY id OFFSET CAST((2) AS int) ROWS", 2, 0, 0, ""},
		{"SELECT id FROM t ORDER BY id OFFSET CAST(2 AS bigint) ROWS FETCH NEXT CAST((3) AS smallint) ROWS ONLY", 2, 3, 0, ""},
		{"SELECT id FROM t ORDER BY id OFFSET CAST((2) AS tinyint) ROWS", 2, 0, 0, ""},
		{"SELECT id FROM t ORDER BY id OFFSET 2.5 ROWS", 0, 0, 10743, offset},
		{"SELECT id FROM t ORDER BY id OFFSET 1e0 ROWS", 0, 0, 10743, offset},
		{"SELECT id FROM t ORDER BY id OFFSET 0x10 ROWS", 0, 0, 10743, offset},
		{"SELECT id FROM t ORDER BY id OFFSET 0 ROWS FETCH NEXT 0x1e ROWS ONLY", 0, 0, 1060, fetch},
		{"SELECT id FROM t ORDER BY id OFFSET CAST((2.50) AS decimal(10,2)) ROWS", 0, 0, 10743, offset},
		{"SELECT id FROM t ORDER BY id OFFSET CAST((2) AS numeric(5,1)) ROWS", 0, 0, 10743, offset},
		{"SELECT id FROM t ORDER BY id OFFSET CAST((2) AS float) ROWS", 0, 0, 10743, offset},
		{"SELECT id FROM t ORDER BY id OFFSET CAST((2) AS money) ROWS", 0, 0, 10743, offset},
		{"SELECT id FROM t ORDER BY id OFFSET CAST((1) AS bit) ROWS", 0, 0, 10743, offset},
		{"SELECT id FROM t ORDER BY id OFFSET CAST(1 AS varchar(5)) ROWS", 0, 0, 10743, offset},
		{"SELECT id FROM t ORDER BY id OFFSET 0 ROWS FETCH NEXT 2.5 ROWS ONLY", 0, 0, 1060, fetch},
		{"SELECT id FROM t ORDER BY id OFFSET 0 ROWS FETCH NEXT CAST((2.50) AS decimal(10,2)) ROWS ONLY", 0, 0, 1060, fetch},
		{"SELECT id FROM t ORDER BY id OFFSET 0 ROWS FETCH NEXT CAST((2) AS real) ROWS ONLY", 0, 0, 1060, fetch},
		{"SELECT id FROM t ORDER BY id OFFSET 0 ROWS FETCH NEXT CAST((2) AS smallmoney) ROWS ONLY", 0, 0, 1060, fetch},
	} {
		q, err := Parse(c.sql)
		var num interface{ SQLNumber() int }
		switch {
		case c.number == 0 && err != nil:
			t.Errorf("%s: %v", c.sql, err)
		case c.number == 0 && (q.Offset != c.offset || q.Limit != c.limit):
			t.Errorf("%s: offset %d limit %d, want %d and %d", c.sql, q.Offset, q.Limit, c.offset, c.limit)
		case c.number != 0 && (err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.message):
			t.Errorf("%s: %v, want error %d %q", c.sql, err, c.number, c.message)
		}
	}
	if _, err := Parse("SELECT id FROM t ORDER BY id OFFSET CAST((-2) AS int) ROWS"); err == nil {
		t.Error("a negative whole number is no row count the parser reads")
	}
	if _, err := Parse("SELECT id FROM t ORDER BY id OFFSET CAST(x AS int) ROWS"); err == nil {
		t.Error("the cast of a column is no row count the parser reads")
	}
}
