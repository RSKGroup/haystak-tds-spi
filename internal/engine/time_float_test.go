// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"testing"
)

func TestADatetimeColumnGivenToAFloatFunctionNamesItsTableInError260(t *testing.T) {
	b := timeArithBackend(t)
	cases := []struct{ sql, table, col, from string }{
		{"SELECT ABS(at) FROM ev", "ev", "at", "datetime"},
		{"SELECT SQRT(sm) FROM ev", "ev", "sm", "smalldatetime"},
		{"SELECT POWER(at, 2) FROM ev", "ev", "at", "datetime"},
		{"SELECT POWER(2, sm) FROM ev", "ev", "sm", "smalldatetime"},
		{"SELECT ROUND(at, 1) FROM ev", "ev", "at", "datetime"},
		{"SELECT LOG(at, 2) FROM ev", "ev", "at", "datetime"},
		{"SELECT LOG(2, at) FROM ev", "ev", "at", "datetime"},
		{"SELECT ATN2(at, sm) FROM ev", "ev", "at", "datetime"},
		{"SELECT ATN2(1, sm) FROM ev", "ev", "sm", "smalldatetime"},
		{"SELECT CEILING(at) FROM ev", "ev", "at", "datetime"},
		{"SELECT SIGN(sm) FROM ev", "ev", "sm", "smalldatetime"},
		{"SELECT ABS(x.at) FROM ev x", "ev", "at", "datetime"},
		{"SELECT ABS(CAST(at AS datetime)) FROM ev", "ev", "at", "datetime"},
		{"SELECT id FROM ev WHERE ABS(at) > 1", "ev", "at", "datetime"},
		{"SELECT id FROM ev WHERE id = 99 AND SQRT(sm) > 1", "ev", "sm", "smalldatetime"},
		{"SELECT id FROM ev ORDER BY ABS(at)", "ev", "at", "datetime"},
		{"SELECT id FROM ev GROUP BY id, ABS(at)", "ev", "at", "datetime"},
		{"SELECT ABS(e) FROM (SELECT at AS e FROM ev) q", "q", "e", "datetime"},
		{"SELECT x.id FROM ev x JOIN ev y ON ABS(y.at) > 1", "ev", "at", "datetime"},
	}
	for _, c := range cases {
		_, _, err := runAllRows(b, c.sql)
		want := "Disallowed implicit conversion from data type " + c.from + " to data type float, table '" + c.table + "', column '" + c.col + "'. Use the CONVERT function to run this query."
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 260 || err.Error() != want {
			t.Errorf("%s: %v, want error 260 %q", c.sql, err, want)
		}
	}
	other := []struct {
		sql    string
		number int
		text   string
	}{
		{"SELECT ABS(at + 1) FROM ev", 257, "Implicit conversion from data type datetime to float is not allowed. Use the CONVERT function to run this query."},
		{"SELECT ABS(ISNULL(at, at)) FROM ev", 257, "Implicit conversion from data type datetime to float is not allowed. Use the CONVERT function to run this query."},
		{"SELECT ABS(MAX(at)) FROM ev", 257, "Implicit conversion from data type datetime to float is not allowed. Use the CONVERT function to run this query."},
		{"SELECT ABS(CAST('2026-03-06' AS datetime))", 257, "Implicit conversion from data type datetime to float is not allowed. Use the CONVERT function to run this query."},
		{"SELECT ABS(CAST('2026-03-06' AS smalldatetime))", 257, "Implicit conversion from data type smalldatetime to float is not allowed. Use the CONVERT function to run this query."},
		{"SELECT ABS(d) FROM ev", 206, "Operand type clash: date is incompatible with float"},
		{"SELECT ROUND(1.5, at) FROM ev", 8116, "Argument data type datetime is invalid for argument 2 of round function."},
	}
	for _, c := range other {
		_, _, err := runAllRows(b, c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s: %v, want error %d %q", c.sql, err, c.number, c.text)
		}
	}
}
