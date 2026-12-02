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

// A computed date has the type of its source, so a derived table that holds it writes it in its own form; each answer is SQL Server 2022's.
func TestAComputedDateKeepsItsTypeThroughADerivedTable(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT CONVERT(varchar(23), x, 121) FROM (SELECT DATEADD(day,1,CAST('2026-03-06' AS date)) AS x) v", "[[2026-03-07]]"},
		{"SELECT CONVERT(varchar(23), x, 121) FROM (SELECT EOMONTH('2026-03-06') AS x) v", "[[2026-03-31]]"},
		{"SELECT CONVERT(varchar(23), x, 121) FROM (SELECT DATEFROMPARTS(2026,3,6) AS x) v", "[[2026-03-06]]"},
		{"SELECT CONVERT(varchar(23), x, 121) FROM (SELECT DATETRUNC(month, CAST('2026-03-06 10:30:00' AS datetime)) AS x) v", "[[2026-03-01 00:00:00.000]]"},
		{"SELECT CONVERT(varchar(30), x, 121) FROM (SELECT DATEADD(day,1,'2026-03-06') AS x) v", "[[2026-03-07 00:00:00.000]]"},
		{"SELECT x + 1 FROM (SELECT DATEPART(day, '2026-03-06') AS x) v", "[[7]]"},
		{"SELECT SUM(x) FROM (SELECT DATEDIFF(day, '2026-03-06', '2026-03-09') AS x) v", "[[3]]"},
	}
	for _, c := range cases {
		if got := cell(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %s, want %s", c.sql, got, c.want)
		}
	}
}

func TestAComputedDateIsATimeCellAndAComputedPartIsANumber(t *testing.T) {
	rs, err := engine.Query(context.Background(), inmem.New(), "SELECT DATEADD(month, 1, made) AS a, DATEPART(year, made) AS p, DATEDIFF(day, made, DATEADD(day, 3, made)) AS d, EOMONTH(made) AS e, DATETRUNC(month, made) AS t FROM items")
	if err != nil {
		t.Fatal(err)
	}
	cols := rs.Columns()
	want := []types.Kind{types.Time, types.Int32, types.Int64, types.Time, types.Time}
	for i, k := range want {
		if cols[i].Type.Kind != k {
			t.Errorf("column %s has kind %v, want %v", cols[i].Name, cols[i].Type.Kind, k)
		}
	}
	row := collect(t, rs)[0]
	for _, i := range []int{0, 3, 4} {
		if _, ok := row[i].(time.Time); !ok {
			t.Errorf("column %s holds %#v, want a time", cols[i].Name, row[i])
		}
	}
	if row[1] != int64(2026) || row[2] != int64(3) {
		t.Errorf("the numbers are %#v and %#v, want 2026 and 3", row[1], row[2])
	}
}
