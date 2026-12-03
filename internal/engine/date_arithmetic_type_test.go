// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func runToError(sql string) (rows [][]any, err error) {
	rs, err := engine.Query(context.Background(), inmem.New(), sql)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	for rs.Next() {
		v, verr := rs.Values()
		if verr != nil {
			return rows, verr
		}
		rows = append(rows, v)
	}
	return rows, rs.Err()
}

// Each error is SQL Server 2022's for the same statement: the date, time, datetime2 and datetimeoffset types take no number.
func TestADateTimeDatetime2OrDatetimeoffsetPlusANumberIsATypeClash(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT CAST('2026-03-06' AS date) + 1", "date is incompatible with int"},
		{"SELECT 1 + CAST('2026-03-06' AS date)", "date is incompatible with int"},
		{"SELECT CAST('2026-03-06' AS date) - 1", "date is incompatible with int"},
		{"SELECT CAST('2026-03-06' AS date) + 1.5", "date is incompatible with numeric"},
		{"SELECT CAST('2026-03-06' AS date) + 5000000000", "date is incompatible with numeric"},
		{"SELECT CAST('2026-03-06' AS date) + CAST(1 AS tinyint)", "date is incompatible with tinyint"},
		{"SELECT CAST('2026-03-06' AS date) + CAST(1 AS smallint)", "date is incompatible with smallint"},
		{"SELECT CAST('2026-03-06' AS date) + CAST(1 AS bigint)", "date is incompatible with bigint"},
		{"SELECT CAST('2026-03-06' AS date) + CAST(1 AS decimal(5,0))", "date is incompatible with decimal"},
		{"SELECT CAST('2026-03-06' AS date) + CAST(1 AS float)", "date is incompatible with float"},
		{"SELECT CAST('2026-03-06' AS date) + CAST(1 AS real)", "date is incompatible with real"},
		{"SELECT CAST('2026-03-06' AS date) + CAST(1 AS money)", "date is incompatible with money"},
		{"SELECT CAST('2026-03-06 10:00' AS datetime2) + 1", "datetime2 is incompatible with int"},
		{"SELECT CAST('10:00' AS time) + 1", "time is incompatible with int"},
		{"SELECT CAST('2026-03-06 10:00 +01:00' AS datetimeoffset) + 1", "datetimeoffset is incompatible with int"},
		{"SELECT d + 1 FROM (VALUES (CAST('2026-03-06' AS date))) v(d)", "date is incompatible with int"},
		{"SELECT d + n FROM (VALUES (CAST('2026-03-06' AS date), CAST(1 AS bigint))) v(d, n)", "date is incompatible with bigint"},
		{"SELECT d + n FROM (VALUES (CAST('2026-03-06' AS date), 1)) v(d, n)", "date is incompatible with int"},
		{"SELECT x + 1 FROM (SELECT DATEFROMPARTS(2026,3,6) AS x) v", "date is incompatible with int"},
		{"SELECT x + 1 FROM (SELECT EOMONTH('2026-03-06') AS x) v", "date is incompatible with int"},
		{"SELECT x - 1 FROM (SELECT TODATETIMEOFFSET('2026-03-06 10:00', '+01:00') AS x) v", "datetimeoffset is incompatible with int"},
		{"SELECT DATEADD(day, 1, CAST('2026-03-06' AS date)) + 1", "date is incompatible with int"},
		{"SELECT id FROM items WHERE CAST('2026-03-06' AS date) + 1 > made", "date is incompatible with int"},
	}
	for _, c := range cases {
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 206 || err.Error() != "Operand type clash: "+c.want {
			t.Errorf("%s: error %v, want Msg 206 Operand type clash: %s", c.sql, err, c.want)
		}
	}
}

func TestADatetimeOrSmalldatetimePlusANumberIsAnswered(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT CAST(d AS datetime) + 1 FROM (VALUES (CAST('2026-03-06' AS date))) v(d)", "[[2026-03-07 00:00:00 +0000 UTC]]"},
		{"SELECT CONVERT(varchar(23), CAST('2026-03-06 00:00:00' AS datetime) + 0.3333, 121)", "[[2026-03-06 07:59:57.120]]"},
		{"SELECT CONVERT(varchar(23), CAST('2026-03-06 10:00' AS smalldatetime) + 0.3333, 121)", "[[2026-03-06 18:00:00.000]]"},
		{"SELECT CONVERT(varchar(23), CAST('2026-03-06 10:00:29' AS smalldatetime) - 0.5, 121)", "[[2026-03-05 22:00:00.000]]"},
		{"SELECT CONVERT(varchar(23), CAST('2026-03-06 10:00' AS smalldatetime) + 1, 121)", "[[2026-03-07 10:00:00.000]]"},
		{"SELECT CONVERT(varchar(23), made + 0.3333, 121) FROM items", "[[2026-06-10 07:59:57.120]]"},
	}
	for _, c := range cases {
		rows, err := runToError(c.sql)
		if err != nil || cell(rows) != c.want {
			t.Errorf("%s = %s, %v, want %s", c.sql, cell(rows), err, c.want)
		}
	}
}

// SQL Server stops at compile time for a date plus a number, so a statement over no row stops too (1257).
func TestATypeClashOfADateAndANumberStopsOverNoRow(t *testing.T) {
	rows, err := runToError("SELECT d + 1 FROM (VALUES (CAST('2026-03-06' AS date))) v(d) WHERE 1 = 0")
	if err == nil || err.Error() != "Operand type clash: date is incompatible with int" || len(rows) != 0 {
		t.Errorf("no row reaches the operator: got %v, %v, want Msg 206", rows, err)
	}
}

func TestADatetimeKeepsItsTypeNameThroughPlusANumber(t *testing.T) {
	rs, err := engine.Query(context.Background(), inmem.New(), "SELECT CAST('2026-03-06 10:00' AS datetime) + 0.5 AS a, CAST('2026-03-06 10:00' AS smalldatetime) + 1 AS b")
	if err != nil {
		t.Fatal(err)
	}
	cols := rs.Columns()
	for i, name := range []string{"datetime", "smalldatetime"} {
		if cols[i].Type.Kind != types.Time || cols[i].Type.Name != name {
			t.Errorf("column %s is kind %v name %q, want a time named %q", cols[i].Name, cols[i].Type.Kind, cols[i].Type.Name, name)
		}
	}
	row := collect(t, rs)[0]
	if got, ok := row[1].(time.Time); !ok || got.Minute() != 0 || got.Second() != 0 {
		t.Errorf("the smalldatetime holds %#v, want a time on its minute", row[1])
	}
}
