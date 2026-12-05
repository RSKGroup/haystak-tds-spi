// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func floatTextBackend(t *testing.T) tds.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "tf", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int32}},
		{Name: "f", Type: types.Type{Kind: types.Float64}},
		{Name: "r", Type: types.Type{Kind: types.Float64, Name: "real"}},
		{Name: "p", Type: types.Type{Kind: types.Decimal, Precision: 10, Scale: 4}},
	}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	row := []any{int64(1), float64(1234.5678), float64(float32(1234.5678)), "1234.5678"}
	if _, err := b.Insert(ctx, &tds.Insert{Table: "tf", Rows: [][]any{row}}); err != nil {
		t.Fatal(err)
	}
	return b
}

// Each want is SQL Server 2022's answer: a float as text is six significant digits (1234.57, 1e+010), style 1, 2 and 3 are eight, sixteen and seventeen digits, 126 is style 2 for a float and style 1 for a real, any other style is style 0, and a decimal keeps its own text.
func TestAFloatAsTextIsSixDigitsAndTheStylesOfTheCLibrary(t *testing.T) {
	cases := []struct{ expr, want string }{
		{"CAST(f AS varchar(30))", "1234.57"},
		{"CAST(f AS nvarchar(30))", "1234.57"},
		{"CAST(f AS varchar(7))", "1234.57"},
		{"CAST(CAST(1234.5678 AS float) AS varchar(30))", "1234.57"},
		{"CAST(CAST(1e10 AS float) AS varchar(30))", "1e+010"},
		{"CAST(CAST(1e-5 AS float) AS nvarchar(30))", "1e-005"},
		{"CAST(CAST(1e100 AS float) AS varchar(30))", "1e+100"},
		{"CONVERT(varchar(30), f, 1)", "1.2345678e+003"},
		{"CONVERT(varchar(30), f, 2)", "1.234567800000000e+003"},
		{"CONVERT(varchar(30), f, 3)", "1.2345678000000000e+003"},
		{"CONVERT(varchar(30), f, 126)", "1.234567800000000e+003"},
		{"CONVERT(varchar(30), r, 126)", "1.2345677e+003"},
		{"CONVERT(varchar(30), f, 4)", "1234.57"},
		{"CONVERT(varchar(30), f, 121)", "1234.57"},
		{"CONVERT(varchar(30), r, 100)", "1234.57"},
		{"CONCAT('x', f)", "x1234.57"},
		{"LEFT(f, 4)", "1234"},
		{"UPPER(CAST(1e10 AS float))", "1E+010"},
		{"CAST(p AS varchar(30))", "1234.5678"},
		{"CAST(p * 2 AS varchar(30))", "2469.1356"},
		{"CAST(f * 2 AS varchar(30))", "2469.14"},
		{"CAST(SQRT(f) AS varchar(30))", "35.1364"},
		{"TRY_CAST(CAST(1e10 AS float) AS varchar(3))", "NULL"},
	}
	for _, c := range cases {
		rows, _, err := runAllRows(floatTextBackend(t), "SELECT "+c.expr+" FROM tf")
		if err != nil || len(rows) != 1 {
			t.Errorf("%s: %v %v", c.expr, rows, err)
			continue
		}
		got := "NULL"
		if rows[0][0] != nil {
			got = rows[0][0].(string)
		}
		if got != c.want {
			t.Errorf("%s = %q, want %q", c.expr, got, c.want)
		}
	}
}

func TestAFloatToATextTooShortIsError232(t *testing.T) {
	for _, c := range []struct{ expr, want string }{
		{"CAST(f AS varchar(6))", "Arithmetic overflow error for type varchar, value = 1234.567800."},
		{"CAST(CAST(1e10 AS float) AS varchar(3))", "Arithmetic overflow error for type varchar, value = 10000000000.000000."},
	} {
		_, _, err := runAllRows(floatTextBackend(t), "SELECT "+c.expr+" FROM tf")
		if err == nil || err.Error() != c.want {
			t.Errorf("%s: got %v, want %q", c.expr, err, c.want)
		}
	}
}
