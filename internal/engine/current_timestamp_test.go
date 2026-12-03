// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// The bare keyword CURRENT_TIMESTAMP is GETDATE() wherever a value is read. Each answer is SQL Server 2022's for the same statement over the same rows; the clock reads are relative, since the two hosts differ.
var currentTimestampCases = []struct{ sql, want string }{
	{"SELECT LEN(CONVERT(varchar(30), CURRENT_TIMESTAMP, 121)) AS r", "23"},
	{"SELECT LEN(CONVERT(varchar(30), CURRENT_TIMESTAMP, 120)) AS r", "19"},
	{"SELECT CASE WHEN DATEDIFF(second, CURRENT_TIMESTAMP, GETDATE()) BETWEEN 0 AND 2 THEN 1 ELSE 0 END AS r", "1"},
	{"SELECT CASE WHEN YEAR(CURRENT_TIMESTAMP) = YEAR(GETDATE()) THEN 1 ELSE 0 END AS r", "1"},
	{"SELECT DATEDIFF(day, CURRENT_TIMESTAMP, DATEADD(day, 3, CURRENT_TIMESTAMP)) AS r", "3"},
	{"SELECT CASE WHEN CURRENT_TIMESTAMP > CAST('2026-01-01' AS datetime) THEN 'after' ELSE 'before' END AS r", "after"},
	{"SELECT LEN(CAST(CURRENT_TIMESTAMP AS varchar(30))) AS r", "19"},
	{"SELECT LEN(CAST(CAST(CURRENT_TIMESTAMP AS date) AS varchar(30))) AS r", "10"},
	{"SELECT CASE WHEN CAST(CURRENT_TIMESTAMP AS date) = CAST(GETDATE() AS date) THEN 1 ELSE 0 END AS r", "1"},
	{"SELECT CASE WHEN CURRENT_TIMESTAMP < GETDATE() + 1 THEN 1 ELSE 0 END AS r", "1"},
	{"SELECT id FROM E WHERE d < CURRENT_TIMESTAMP ORDER BY id", "1 ; 2 ; 3 ; 5"},
	{"SELECT id, CASE WHEN d < CURRENT_TIMESTAMP THEN 'past' ELSE 'future' END AS r FROM E ORDER BY id", "1|past ; 2|past ; 3|past ; 4|future ; 5|past"},
	{"SELECT id, CASE WHEN COALESCE(d, CURRENT_TIMESTAMP) > CAST('2026-03-01' AS datetime) THEN 1 ELSE 0 END AS r FROM E ORDER BY id", "1|0 ; 2|1 ; 3|1 ; 4|1 ; 5|1"},
	{"SELECT COUNT(*) AS r FROM E WHERE DATEADD(day, 1, d) <= CURRENT_TIMESTAMP", "4"},
	{"SELECT CASE WHEN LEN(CONVERT(varchar(30), current_timestamp, 121)) = 23 THEN 1 ELSE 0 END AS r", "1"},
	{"SELECT id FROM E ORDER BY CURRENT_TIMESTAMP, id", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT MAX(CURRENT_TIMESTAMP) AS m FROM E WHERE id > 99", "NULL"},
	{"SELECT CASE WHEN MAX(CURRENT_TIMESTAMP) > CAST('2026-01-01' AS datetime) THEN 1 ELSE 0 END AS r FROM E", "1"},
	{"SELECT [CURRENT_TIMESTAMP] FROM (VALUES (1)) AS v([CURRENT_TIMESTAMP])", "1"},
	{"SELECT v.[CURRENT_TIMESTAMP] FROM (VALUES (7)) AS v([CURRENT_TIMESTAMP])", "7"},
}

func TestCurrentTimestampIsGETDATEWhereAValueIsRead(t *testing.T) {
	for _, c := range currentTimestampCases {
		rows, err := runToError(strings.ReplaceAll(c.sql, "FROM E", "FROM "+windowValueRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

// The column is a datetime named as the select item names it, as SQL Server's describe says.
func TestCurrentTimestampIsADatetime(t *testing.T) {
	cases := []struct{ sql, name, typeName string }{
		{"SELECT CURRENT_TIMESTAMP", "", "datetime"},
		{"SELECT CURRENT_TIMESTAMP AS now", "now", "datetime"},
		{"SELECT CURRENT_TIMESTAMP - 1 AS r", "r", "datetime"},
		{"SELECT CURRENT_TIMESTAMP + 1", "", "datetime"},
		{"SELECT DATEADD(day, 1, CURRENT_TIMESTAMP) AS r", "r", "datetime"},
		{"SELECT CAST(CURRENT_TIMESTAMP AS date) AS r", "r", "date"},
	}
	for _, c := range cases {
		rs, err := queryText(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		col := rs.Columns()[0]
		collect(t, rs)
		if col.Name != c.name || col.Type.Kind != types.Time || !strings.EqualFold(col.Type.Name, c.typeName) || col.Type.Scale != 0 {
			t.Errorf("%s: column %q is %+v, want %q %s", c.sql, col.Name, col.Type, c.name, c.typeName)
		}
	}
}

// A column that is named CURRENT_TIMESTAMP in brackets is still a column.
func TestABracketedCurrentTimestampColumnIsAColumn(t *testing.T) {
	rows, err := runToError("SELECT v.[CURRENT_TIMESTAMP] + 1 AS r FROM (VALUES (7)) AS v([CURRENT_TIMESTAMP])")
	if err != nil {
		t.Fatal(err)
	}
	if got := rowText(rows); got != "8" {
		t.Errorf("got %s, want 8", got)
	}
}

func TestCurrentTimestampAnswersTheSameFromManyGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				c := currentTimestampCases[(g+i)%len(currentTimestampCases)]
				rows, err := runToError(strings.ReplaceAll(c.sql, "FROM E", "FROM "+windowValueRows))
				if err != nil {
					t.Errorf("%s: %v", c.sql, err)
					return
				}
				if got := rowText(rows); got != c.want {
					t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
					return
				}
			}
		}()
	}
	wg.Wait()
}
