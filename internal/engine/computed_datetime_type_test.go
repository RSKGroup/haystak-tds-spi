// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestDatetimeFromPartsAndTheOffsetFunctionsAreTimesWithTheirTypeNames(t *testing.T) {
	rs, err := engine.Query(context.Background(), inmem.New(), "SELECT DATETIMEFROMPARTS(2024,1,2,3,4,5,0) AS a, TODATETIMEOFFSET('2024-01-02 03:04:05', '+05:00') AS b, SWITCHOFFSET('2024-01-02 03:04:05 +00:00', '-02:00') AS c, SYSDATETIMEOFFSET() AS d, DATETIMEFROMPARTS(2024,1,2,3,4,5,0) + 1 AS e")
	if err != nil {
		t.Fatal(err)
	}
	cols := rs.Columns()
	want := []string{"datetime", "datetimeoffset", "datetimeoffset", "datetimeoffset", "datetime"}
	for i, name := range want {
		if cols[i].Type.Kind != types.Time || !strings.EqualFold(cols[i].Type.Name, name) {
			t.Errorf("column %s is kind %v name %q, want a time named %q", cols[i].Name, cols[i].Type.Kind, cols[i].Type.Name, name)
		}
	}
	row := collect(t, rs)[0]
	for i := range want {
		if _, ok := row[i].(time.Time); !ok {
			t.Errorf("column %s holds %#v, want a time", cols[i].Name, row[i])
		}
	}
}

// A derived table or CTE that holds the column passes its type on, so the text it converts to is the type's own; each answer is SQL Server 2022's.
func TestADatetimeoffsetColumnConvertsToTextWithItsOffset(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT CAST(x AS varchar(40)) FROM (SELECT TODATETIMEOFFSET('2024-01-02 03:04:05', '+05:00') AS x) v", "[[2024-01-02 03:04:05.0000000 +05:00]]"},
		{"SELECT CAST(x AS varchar(40)) FROM (SELECT SWITCHOFFSET('2024-01-02 03:04:05 +00:00', '+05:00') AS x) v", "[[2024-01-02 08:04:05.0000000 +05:00]]"},
		{"SELECT CONVERT(varchar(40), x, 121) FROM (SELECT SWITCHOFFSET(TODATETIMEOFFSET('2024-01-02 03:04:05', '+05:00'), '-02:00') AS x) v", "[[2024-01-01 20:04:05.0000000 -02:00]]"},
		{"WITH c AS (SELECT TODATETIMEOFFSET('2024-01-02 03:04:05', '-03:30') AS x) SELECT CAST(x AS varchar(40)) FROM c", "[[2024-01-02 03:04:05.0000000 -03:30]]"},
		{"SELECT CAST(DATEADD(day, 1, x) AS varchar(40)) FROM (SELECT TODATETIMEOFFSET('2024-01-02 03:04:05', '+05:00') AS x) v", "[[2024-01-03 03:04:05.0000000 +05:00]]"},
		{"SELECT CAST(x AS varchar(40)) FROM (SELECT DATETIMEFROMPARTS(2024,1,2,3,4,5,0) AS x) v", "[[Jan  2 2024  3:04AM]]"},
		{"SELECT CONVERT(varchar(40), x, 121) FROM (SELECT DATETIMEFROMPARTS(2024,1,2,3,4,5,123) AS x) v", "[[2024-01-02 03:04:05.123]]"},
	}
	for _, c := range cases {
		if got := cell(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %s, want %s", c.sql, got, c.want)
		}
	}
}

// A text is read as the date it names, and a text that ends in an offset keeps it; each answer is SQL Server 2022's.
func TestTheOffsetFunctionsReadATextAsADate(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT CAST(TODATETIMEOFFSET('2024-01-02 03:04:05', '+05:00') AS varchar(40))", "[[2024-01-02 03:04:05.0000000 +05:00]]"},
		{"SELECT CAST(SWITCHOFFSET('2024-01-02 03:04:05 +00:00', '+05:00') AS varchar(40))", "[[2024-01-02 08:04:05.0000000 +05:00]]"},
		{"SELECT CAST(SWITCHOFFSET('2024-01-02 03:04:05', '+05:00') AS varchar(40))", "[[2024-01-02 08:04:05.0000000 +05:00]]"},
		{"SELECT CAST(SWITCHOFFSET('2024-01-02 03:04:05 -03:30', '+00:00') AS varchar(40))", "[[2024-01-02 06:34:05.0000000 +00:00]]"},
		{"SELECT CAST(TODATETIMEOFFSET(CAST(NULL AS datetime2), '+05:00') AS varchar(40))", "[[<nil>]]"},
		{"SELECT CAST(SWITCHOFFSET(CAST(NULL AS datetimeoffset), '+05:00') AS varchar(40))", "[[<nil>]]"},
	}
	for _, c := range cases {
		if got := cell(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %s, want %s", c.sql, got, c.want)
		}
	}
}
