// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

func TestADatetimeColumnOfTheOuterQueryReadInASubSelectNamesItsTableInError260(t *testing.T) {
	b := timeArithBackend(t)
	const refuse = ". Use the CONVERT function to run this query."
	cases := []struct{ sql, table, col, from, to string }{
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE x.at * 1 > 0)", "ev", "at", "datetime", "int"},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE y.id = x.id AND x.at * 1 > 0)", "ev", "at", "datetime", "int"},
		{"SELECT id FROM ev x WHERE NOT EXISTS (SELECT 1 FROM ev y WHERE x.at * 1 > 0)", "ev", "at", "datetime", "int"},
		{"SELECT id FROM ev x WHERE id IN (SELECT y.id FROM ev y WHERE x.at * 1 > 0)", "ev", "at", "datetime", "int"},
		{"SELECT id FROM ev x WHERE id = ANY (SELECT y.id FROM ev y WHERE x.at * 1 > 0)", "ev", "at", "datetime", "int"},
		{"SELECT (SELECT TOP 1 x.at * 1 FROM ev y) FROM ev x", "ev", "at", "datetime", "int"},
		{"SELECT (SELECT TOP 1 ABS(x.at) FROM ev y) FROM ev x", "ev", "at", "datetime", "float"},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE ABS(x.at) > 0)", "ev", "at", "datetime", "float"},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE x.sm * 1 > 0)", "ev", "sm", "smalldatetime", "int"},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE CAST(x.at AS datetime) * 1 > 0)", "ev", "at", "datetime", "int"},
		{"SELECT id FROM ev WHERE EXISTS (SELECT 1 FROM ev y WHERE ev.at * 1 > 0)", "ev", "at", "datetime", "int"},
		{"SELECT id FROM main.dbo.ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE x.at * 1 > 0)", "main.dbo.ev", "at", "datetime", "int"},
		{"SELECT id FROM main..ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE x.at * 1 > 0)", "main..ev", "at", "datetime", "int"},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE EXISTS (SELECT 1 FROM ev z WHERE x.at * 1 > 0))", "ev", "at", "datetime", "int"},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE EXISTS (SELECT 1 FROM ev z WHERE y.at * 1 > 0))", "ev", "at", "datetime", "int"},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE EXISTS (SELECT 1 FROM ev z WHERE z.id = y.id AND x.at * 1 > 0))", "ev", "at", "datetime", "int"},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE EXISTS (SELECT 1 FROM ev z WHERE z.id = x.id AND y.at * 1 > 0))", "ev", "at", "datetime", "int"},
		{"SELECT x.id FROM ev x JOIN ev y ON x.id = y.id WHERE EXISTS (SELECT 1 FROM ev z WHERE y.id = z.id AND x.at * 1 > 0)", "ev", "at", "datetime", "int"},
		{"SELECT x.id FROM ev x CROSS APPLY (SELECT 1 AS v FROM ev y WHERE x.at * 1 > 0) a", "ev", "at", "datetime", "int"},
		{"SELECT x.id FROM ev x OUTER APPLY (SELECT 1 AS v FROM ev y WHERE x.at * 1 > 0) a", "ev", "at", "datetime", "int"},
		{"SELECT x.id FROM ev x CROSS APPLY (SELECT x.at * 1 AS v FROM ev y) a", "ev", "at", "datetime", "int"},
		{"SELECT x.id FROM main.dbo.ev x CROSS APPLY (SELECT ABS(x.at) AS v FROM ev y) a", "main.dbo.ev", "at", "datetime", "float"},
		{"SELECT x.id FROM ev x JOIN ev w ON x.id = w.id CROSS APPLY (SELECT 1 AS v FROM ev y WHERE w.at * 1 > 0) a", "ev", "at", "datetime", "int"},
		{"SELECT q.id FROM (SELECT id, at FROM ev) q WHERE EXISTS (SELECT 1 FROM ev y WHERE q.at * 1 > 0)", "q", "at", "datetime", "int"},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE x.at * 1 > 0 AND 1 = 0)", "ev", "at", "datetime", "int"},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE 1 = 0 AND x.at * 1 > 0)", "ev", "at", "datetime", "int"},
	}
	for _, c := range cases {
		_, _, _, err := engine.NewSession(b, "main").Exec(context.Background(), c.sql)
		want := "Disallowed implicit conversion from data type " + c.from + " to data type " + c.to + ", table '" + c.table + "', column '" + c.col + "'" + refuse
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 260 || err.Error() != want {
			t.Errorf("%s: %v, want error 260 %q", c.sql, err, want)
		}
	}
}

func TestAnExpressionOrAnotherTypeInASubSelectKeepsItsOwnError(t *testing.T) {
	b := timeArithBackend(t)
	cases := []struct {
		sql    string
		number int
		want   string
	}{
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE (x.at + 1) * 1 > 0)", 257, "Implicit conversion from data type datetime to int is not allowed. Use the CONVERT function to run this query."},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE y.at * 1 > 0)", 260, "Disallowed implicit conversion from data type datetime to data type int, table 'ev', column 'at'. Use the CONVERT function to run this query."},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE GETDATE() * 1 > 0)", 257, "Implicit conversion from data type datetime to int is not allowed. Use the CONVERT function to run this query."},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE x.d * 1 > 0)", 206, "Operand type clash: date is incompatible with int"},
		{"SELECT id FROM ev x WHERE EXISTS (SELECT 1 FROM ev y WHERE x.at * NULL > 0)", 402, "The data types datetime and NULL are incompatible in the multiply operator."},
	}
	for _, c := range cases {
		_, _, _, err := engine.NewSession(b, "main").Exec(context.Background(), c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.want {
			t.Errorf("%s: %v, want error %d %q", c.sql, err, c.number, c.want)
		}
	}
}
