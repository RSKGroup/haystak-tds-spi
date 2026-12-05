// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// ~ is described in the type of its operand, a bit staying a bit and a tinyint a tinyint, as an int for a NULL, and NOT NULL where its operand is a constant or a column that is (sys.dm_exec_describe_first_result_set of SQL Server 2022).
func TestTheBitwiseNotIsDescribedInTheTypeOfItsOperand(t *testing.T) {
	cases := []struct {
		sql  string
		kind []types.Kind
		not  []bool
	}{
		{"SELECT ~ 1 AS a, ~ ~ 1 AS b, ~ (1) AS c", []types.Kind{types.Int32, types.Int32, types.Int32}, []bool{true, true, true}},
		{"SELECT ~ CAST(1 AS bit) AS a, ~ CAST(1 AS tinyint) AS b, ~ CAST(1 AS smallint) AS c, ~ CAST(1 AS bigint) AS d", []types.Kind{types.Bool, types.Int8, types.Int16, types.Int64}, []bool{false, false, false, false}},
		{"SELECT ~ NULL AS a, ~ CAST(NULL AS int) AS b, ~ ABS(1) AS c, ~ (1 + 1) AS d", []types.Kind{types.Int32, types.Int32, types.Int32, types.Int32}, []bool{false, false, false, false}},
		{"SELECT ~ id AS a, ~ x AS b, ~ ~ id AS c, ~ ISNULL(x, 1) AS d FROM W", []types.Kind{types.Int32, types.Int32, types.Int32, types.Int32}, []bool{true, false, true, true}},
		{"SELECT ~ CAST(1 AS tinyint) + CAST(1 AS tinyint) AS a", []types.Kind{types.Int8}, []bool{false}},
	}
	for _, c := range cases {
		rs, err := queryText(sourceSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		cols := rs.Columns()
		collect(t, rs)
		for i, col := range cols {
			if col.Type.Kind != c.kind[i] || col.Type.NonNull != c.not[i] {
				t.Errorf("%s: column %d (%q) is kind %v NonNull %v, want kind %v NonNull %v", c.sql, i+1, col.Name, col.Type.Kind, col.Type.NonNull, c.kind[i], c.not[i])
			}
		}
	}
}

// ~ of a whole number beside a decimal keeps the digits of the operand's own type, a tinyint 3 and not the 5 of the smallint a minus would make of it (sys.dm_exec_describe_first_result_set of SQL Server 2022).
func TestTheBitwiseNotBesideADecimalKeepsTheDigitsOfItsOperand(t *testing.T) {
	cases := []struct {
		sql         string
		prec, scale int
		rows        string
	}{
		{"SELECT ~ 1 + 1.5 AS a", 12, 1, "-0.5"},
		{"SELECT ~ CAST(1 AS tinyint) + 1.5 AS a", 5, 1, "255.5"},
		{"SELECT ~ CAST(1 AS bigint) * 1.5 AS a", 22, 1, "-3.0"},
		{"SELECT ~ CAST(1 AS smallint) / 2.5 AS a", 12, 6, "-0.800000"},
		{"SELECT ~ 1 * CAST(2.5 AS decimal(5,2)) AS a", 16, 2, "-5.00"},
		{"SELECT ~ CAST(5 AS tinyint) * CAST(1.25 AS decimal(5,2)) AS a", 9, 2, "312.50"},
	}
	for _, c := range cases {
		rs, err := queryText(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		col := rs.Columns()[0]
		rows := collect(t, rs)
		if col.Type.Kind != types.Decimal || col.Type.Precision != c.prec || col.Type.Scale != c.scale || rowText(rows) != c.rows {
			t.Errorf("%s: %v(%d,%d) %q, want decimal(%d,%d) %q", c.sql, col.Type.Kind, col.Type.Precision, col.Type.Scale, rowText(rows), c.prec, c.scale, c.rows)
		}
	}
}
