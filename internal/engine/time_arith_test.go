// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func timeArithBackend(t *testing.T) tds.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "ev", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int32}},
		{Name: "at", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "sm", Type: types.Type{Kind: types.Time, Name: "smalldatetime"}},
		{Name: "d", Type: types.Type{Kind: types.Time, Name: "date"}},
		{Name: "n", Type: types.Type{Kind: types.Int32}},
		{Name: "s", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 20}},
	}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	day := func(y int, m time.Month, d, h int) time.Time { return time.Date(y, m, d, h, 0, 0, 0, time.UTC) }
	rows := [][]any{
		{int64(1), day(2026, 3, 6, 12), day(2026, 3, 6, 12), day(2026, 3, 6, 0), int64(5), "7"},
		{int64(2), day(2024, 12, 29, 0), day(2024, 12, 29, 0), day(2024, 12, 29, 0), int64(7), "abc"},
	}
	if _, err := b.Insert(ctx, &tds.Insert{Table: "ev", Rows: rows}); err != nil {
		t.Fatal(err)
	}
	return b
}

func runAllRows(b tds.Backend, sql string) ([][]any, []types.Type, error) {
	rs, err := engine.Query(context.Background(), b, sql)
	if err != nil {
		return nil, nil, err
	}
	defer rs.Close()
	var cols []types.Type
	for _, c := range rs.Columns() {
		cols = append(cols, c.Type)
	}
	var out [][]any
	for rs.Next() {
		v, err := rs.Values()
		if err != nil {
			return nil, nil, err
		}
		out = append(out, v)
	}
	return out, cols, rs.Err()
}

func TestADateBesideANullOrABinaryHasTheTypeSQLServerGivesIt(t *testing.T) {
	b := inmem.New()
	cases := []struct{ expr, name string }{
		{"CAST('2026-03-06 12:00' AS datetime) + NULL", "datetime"},
		{"NULL + CAST('2026-03-06 12:00' AS datetime)", "datetime"},
		{"CAST('2026-03-06 12:00' AS datetime) - NULL", "datetime"},
		{"NULL - CAST('2026-03-06 12:00' AS datetime)", "datetime"},
		{"CAST('2026-03-06 12:00' AS smalldatetime) + NULL", "smalldatetime"},
		{"NULL + CAST('2026-03-06 12:00' AS smalldatetime)", "smalldatetime"},
		{"CAST('2026-03-06 12:00' AS smalldatetime) - NULL", "smalldatetime"},
		{"NULL - CAST('2026-03-06 12:00' AS smalldatetime)", "smalldatetime"},
		{"CAST('2026-03-06 12:00' AS smalldatetime) + CAST(NULL AS varbinary(2))", "smalldatetime"},
		{"CAST(NULL AS varbinary(2)) - CAST('2026-03-06 12:00' AS smalldatetime)", "smalldatetime"},
		{"CAST('2026-03-06 12:00' AS smalldatetime) + CAST(0x10 AS varbinary(2))", "smalldatetime"},
		{"CAST(0x10 AS varbinary(2)) + CAST('2026-03-06 12:00' AS smalldatetime)", "smalldatetime"},
		{"CAST('2026-03-06 12:00' AS smalldatetime) - CAST(0x10 AS varbinary(2))", "smalldatetime"},
		{"CAST('2026-03-06 12:00' AS datetime) + CAST(NULL AS varbinary(2))", "datetime"},
		{"CAST('2026-03-06 12:00' AS smalldatetime) + ''", "smalldatetime"},
		{"CAST('2026-03-06 12:00' AS datetime) + '1900-01-02'", "datetime"},
		{"'1900-01-02' + CAST('2026-03-06 12:00' AS smalldatetime)", "smalldatetime"},
	}
	for _, c := range cases {
		_, cols, err := runAllRows(b, "SELECT "+c.expr)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if len(cols) != 1 || cols[0].Kind != types.Time || !strings.EqualFold(cols[0].Name, c.name) {
			t.Errorf("%s: type %v %q, want a %s", c.expr, cols[0].Kind, cols[0].Name, c.name)
		}
	}
}

func TestASmalldatetimeBesideANumberReadsTheNumberAsASmalldatetime(t *testing.T) {
	b := inmem.New()
	over := "Arithmetic overflow error converting expression to data type smalldatetime."
	cases := []struct{ expr, want string }{
		{"CAST('2026-03-06 16:26' AS smalldatetime) + -2", over},
		{"CAST('2026-03-06 16:26' AS smalldatetime) - CAST(-2 AS int)", over},
		{"CAST(-1 AS int) + CAST('2026-03-06 16:26' AS smalldatetime)", over},
		{"CAST('2026-03-06 16:26' AS smalldatetime) + CAST(-1 AS smallint)", over},
		{"CAST('2026-03-06 16:26' AS smalldatetime) + CAST(-1 AS decimal(3,0))", over},
		{"CAST('2026-03-06 16:26' AS smalldatetime) + CAST(-1 AS real)", over},
		{"CAST('2026-03-06 16:26' AS smalldatetime) + CAST(-1 AS money)", over},
		{"CAST('2026-03-06 16:26' AS smalldatetime) + CAST(-0.0004 AS float)", over},
		{"CAST('2026-03-06 16:26' AS smalldatetime) + CAST(-0.0003 AS float)", ""},
		{"CAST('2026-03-06 16:26' AS smalldatetime) - 2", ""},
		{"CAST('2026-03-06 16:26' AS datetime) + CAST(-2 AS int)", ""},
		{"CAST(2147483647 AS int) - CAST('2026-03-06 16:26' AS datetime)", "Arithmetic overflow error converting expression to data type datetime."},
		{"CAST(9223372036854775807 AS bigint) - CAST('2026-03-06 16:26' AS datetime)", "Arithmetic overflow error converting expression to data type datetime."},
		{"1e300 - CAST('2026-03-06 16:26' AS datetime)", "Arithmetic overflow error converting expression to data type datetime."},
		{"CAST(2147483647 AS int) - CAST('2026-03-06 16:26' AS smalldatetime)", over},
	}
	for _, c := range cases {
		_, _, err := runAllRows(b, "SELECT "+c.expr)
		var num interface{ SQLNumber() int }
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v, want a value", c.expr, err)
		case c.want != "" && (err == nil || !errors.As(err, &num) || num.SQLNumber() != 8115 || err.Error() != c.want):
			t.Errorf("%s: %v, want error 8115 %q", c.expr, err, c.want)
		}
	}
}

func TestError260NamesTheTableAsTheFromWroteIt(t *testing.T) {
	b := timeArithBackend(t)
	cases := []struct{ sql, table string }{
		{"SELECT at * 1 FROM ev", "ev"},
		{"SELECT at * 1 FROM dbo.ev", "dbo.ev"},
		{"SELECT at * 1 FROM DBO.ev", "DBO.ev"},
		{"SELECT at * 1 FROM [dbo].[ev]", "dbo.ev"},
		{"SELECT at * 1 FROM main.dbo.ev", "main.dbo.ev"},
		{"SELECT at * 1 FROM main..ev", "main..ev"},
		{"SELECT at * 1 FROM [main].[dbo].[ev]", "main.dbo.ev"},
		{"SELECT at * 1 FROM Main.dbo.ev", "Main.dbo.ev"},
		{"SELECT x.at * 1 FROM main.dbo.ev x", "main.dbo.ev"},
		{"SELECT id FROM main.dbo.ev WHERE at * 1 > 1", "main.dbo.ev"},
		{"SELECT 1 FROM main..ev ORDER BY at * 1", "main..ev"},
		{"SELECT ABS(at) FROM main.dbo.ev", "main.dbo.ev"},
		{"SELECT x.id FROM ev x JOIN main.dbo.ev y ON x.id = y.id WHERE y.at * 1 > 1", "main.dbo.ev"},
		{"SELECT x.id FROM ev x JOIN main..ev y ON x.at * 1 = y.id", "ev"},
		{"SELECT x.id FROM main..ev x JOIN ev y ON x.at * 1 = y.id", "main..ev"},
		{"SELECT x.id FROM ev x JOIN [Main].[dbo].[ev] y ON x.id = y.id WHERE y.at * 1 > 1", "Main.dbo.ev"},
	}
	for _, c := range cases {
		_, _, _, err := engine.NewSession(b, "main").Exec(context.Background(), c.sql)
		to := "int"
		if strings.Contains(c.sql, "ABS") {
			to = "float"
		}
		want := "Disallowed implicit conversion from data type datetime to data type " + to + ", table '" + c.table + "', column 'at'. Use the CONVERT function to run this query."
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 260 || err.Error() != want {
			t.Errorf("%s: %v, want error 260 %q", c.sql, err, want)
		}
	}
}

func TestADatetimeColumnBesideANumberNamesItsTableInError260(t *testing.T) {
	b := timeArithBackend(t)
	cases := []struct {
		sql, table, col, to, from string
	}{
		{"SELECT at * 1 FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT 1 * at FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT at / n FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT n / at FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT sm * 1.5 FROM ev", "ev", "sm", "numeric", "smalldatetime"},
		{"SELECT at * CAST(1.5 AS float) FROM ev", "ev", "at", "float", "datetime"},
		{"SELECT at * CAST(NULL AS int) FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT at * CAST(5 AS bigint) FROM ev", "ev", "at", "bigint", "datetime"},
		{"SELECT x.at * 1 FROM ev x", "ev", "at", "int", "datetime"},
		{"SELECT ev.at * 1 FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT at * 1 FROM dbo.ev", "dbo.ev", "at", "int", "datetime"},
		{"SELECT CAST(at AS datetime) * 1 FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT * FROM (SELECT at AS e FROM ev) q WHERE e * 1 > 2", "q", "e", "int", "datetime"},
		{"SELECT * FROM (SELECT at FROM ev) q WHERE q.at * 1 > 2", "q", "at", "int", "datetime"},
		{"WITH c AS (SELECT at FROM ev) SELECT at * 1 FROM c", "c", "at", "int", "datetime"},
		{"SELECT 1 FROM ev ORDER BY at * 1", "ev", "at", "int", "datetime"},
		{"SELECT 1 FROM ev GROUP BY at * 1", "ev", "at", "int", "datetime"},
		{"SELECT id FROM ev WHERE at * 1 > 1", "ev", "at", "int", "datetime"},
		{"SELECT x.id FROM ev x JOIN ev y ON x.id = y.id WHERE y.at * 1 > 1", "ev", "at", "int", "datetime"},
		{"SELECT x.id FROM ev x JOIN ev y ON x.at * 1 = y.id", "ev", "at", "int", "datetime"},
		{"SELECT y.at * 1 FROM ev x JOIN (SELECT at, id FROM ev) y ON x.id = y.id", "y", "at", "int", "datetime"},
		{"SELECT SUM(id) OVER (ORDER BY at * 1) FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT 1 + SUM(id) OVER (ORDER BY at * 1) FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT SUM(at * 1) OVER () FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT LAG(id, 1, at * 1) OVER (ORDER BY id) FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT 1 + LAG(id, 1, at * 1) OVER (ORDER BY id) FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT 1 + SUM(at * 1) OVER () FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY at * 1) OVER (PARTITION BY id) FROM ev", "ev", "at", "int", "datetime"},
		{"SELECT 1 + PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY at * 1) OVER (PARTITION BY id) FROM ev", "ev", "at", "int", "datetime"},
	}
	for _, c := range cases {
		_, _, err := runAllRows(b, c.sql)
		want := "Disallowed implicit conversion from data type " + c.from + " to data type " + c.to + ", table '" + c.table + "', column '" + c.col + "'. Use the CONVERT function to run this query."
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
		{"SELECT (at + 1) * 1 FROM ev", 257, "Implicit conversion from data type datetime to int is not allowed. Use the CONVERT function to run this query."},
		{"SELECT ISNULL(at, at) * 1 FROM ev", 257, "Implicit conversion from data type datetime to int is not allowed. Use the CONVERT function to run this query."},
		{"SELECT MAX(at) * 1 FROM ev", 257, "Implicit conversion from data type datetime to int is not allowed. Use the CONVERT function to run this query."},
		{"SELECT d * 1 FROM ev", 206, "Operand type clash: date is incompatible with int"},
		{"SELECT at * NULL FROM ev", 402, "The data types datetime and NULL are incompatible in the multiply operator."},
		{"SELECT at * sm FROM ev", 8117, "Operand data type datetime is invalid for multiply operator."},
		{"SELECT at * '7' FROM ev", 8117, "Operand data type datetime is invalid for multiply operator."},
	}
	for _, c := range other {
		_, _, err := runAllRows(b, c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s: %v, want error %d %q", c.sql, err, c.number, c.text)
		}
	}
}

func TestATextColumnBesideANumberOrADatetimeHasItsTypeBeforeAnyRow(t *testing.T) {
	b := timeArithBackend(t)
	cases := []struct {
		expr string
		kind types.Kind
		name string
	}{
		{"s + n", types.Int32, ""},
		{"n - s", types.Int32, ""},
		{"at + s", types.Time, "datetime"},
		{"s + at", types.Time, "datetime"},
		{"sm + s", types.Time, "smalldatetime"},
		{"s - sm", types.Time, "smalldatetime"},
	}
	for _, c := range cases {
		_, cols, err := runAllRows(b, "SELECT "+c.expr+" FROM ev WHERE 1 = 0")
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if len(cols) != 1 || cols[0].Kind != c.kind || !strings.EqualFold(cols[0].Name, c.name) {
			t.Errorf("%s: type %v %q, want %v %q", c.expr, cols[0].Kind, cols[0].Name, c.kind, c.name)
		}
	}
}
