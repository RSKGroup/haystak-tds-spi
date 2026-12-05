// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// ROUND with a NULL for its length is a float whatever its first argument is, and answers NULL; a NULL typed to a type keeps the type of the first argument, and a NULL third argument is no truncate.
func TestRoundWithANullLengthIsAFloat(t *testing.T) {
	b := textLengthBackend(t)
	cases := []struct {
		expr string
		kind types.Kind
		prec int
	}{
		{"ROUND(p, NULL)", types.Float64, 0},
		{"ROUND(n, NULL)", types.Float64, 0},
		{"ROUND(CAST(n AS bigint), NULL)", types.Float64, 0},
		{"ROUND(CAST(n AS smallint), NULL)", types.Float64, 0},
		{"ROUND(CAST(p AS money), NULL)", types.Float64, 0},
		{"ROUND(p, NULL, 1)", types.Float64, 0},
		{"ROUND(5.55, NULL)", types.Float64, 0},
		{"ROUND(p, NULL) * 2", types.Float64, 0},
		{"ROUND(p, NULL) + n", types.Float64, 0},
		{"ROUND(p, CAST(NULL AS int))", types.Decimal, 10},
		{"ROUND(n, CAST(NULL AS int))", types.Int32, 0},
		{"ROUND(p, 1, NULL)", types.Decimal, 10},
		{"ROUND(n, 1, NULL)", types.Int32, 0},
	}
	for _, c := range cases {
		_, cols, err := runAllRows(b, "SELECT "+c.expr+" FROM tl")
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if got := cols[0]; got.Kind != c.kind || got.Precision != c.prec {
			t.Errorf("%s is kind %d precision %d, want kind %d precision %d", c.expr, got.Kind, got.Precision, c.kind, c.prec)
		}
	}
}

// ROUND of a float works on its exact binary value and honours the truncate flag: 5.55 is 5.5499999999999998, so rounded to one place it is 5.5, and cut to one place it is 5.5 too.
func TestRoundOfAFloatIsExactAndTruncates(t *testing.T) {
	b := textLengthBackend(t)
	cases := []struct {
		expr string
		want float64
	}{
		{"ROUND(CAST(5.55 AS float), 1)", 5.5},
		{"ROUND(CAST(5.55 AS float), 1, 1)", 5.5},
		{"ROUND(CAST(5.55 AS float), 1, NULL)", 5.5},
		{"ROUND(CAST(2.675 AS float), 2)", 2.67},
		{"ROUND(CAST(1.005 AS float), 2)", 1},
		{"ROUND(CAST(0.285 AS float), 2)", 0.28},
		{"ROUND(CAST(-5.55 AS float), 1)", -5.5},
		{"ROUND(CAST(-5.56 AS float), 1, 1)", -5.5},
		{"ROUND(CAST(2.5 AS float), 0)", 3},
		{"ROUND(CAST(-2.5 AS float), 0)", -3},
		{"ROUND(CAST(2.5 AS float), 0, 1)", 2},
		{"ROUND(CAST(155 AS float), -1)", 160},
		{"ROUND(CAST(149.9 AS float), -2, 1)", 100},
		{"ROUND(CAST(1234.5678 AS float), 2)", 1234.57},
	}
	for _, c := range cases {
		rows, _, err := runAllRows(b, "SELECT "+c.expr+" FROM tl")
		if err != nil || len(rows) != 1 {
			t.Errorf("%s: %v %v", c.expr, rows, err)
			continue
		}
		if got, _ := rows[0][0].(float64); got != c.want {
			t.Errorf("%s = %v, want %v", c.expr, rows[0][0], c.want)
		}
	}
}
