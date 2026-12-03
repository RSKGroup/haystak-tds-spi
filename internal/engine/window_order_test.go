// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"sync"
	"testing"
)

const windowOrderE = windowValueRows

const windowOrderF = "(VALUES (1,CAST(1.10 AS decimal(10,2))), (2,CAST(2.25 AS decimal(10,2))), (3,CAST(NULL AS decimal(10,2))), (4,CAST(0.05 AS decimal(10,2))), (5,CAST(2.25 AS decimal(10,2))), (6,CAST(NULL AS decimal(10,2)))) AS v(id,x)"

// A window's ORDER BY puts a NULL key first for an ascending key and last for a descending one, and two NULL keys are peers. Each answer is SQL Server 2022's for the same statement over the same rows.
var windowOrderCases = []struct{ sql, want string }{
	{"SELECT id, ROW_NUMBER() OVER (ORDER BY x, id) AS r FROM F ORDER BY id", "1|4 ; 2|5 ; 3|1 ; 4|3 ; 5|6 ; 6|2"},
	{"SELECT id, ROW_NUMBER() OVER (ORDER BY x DESC, id) AS r FROM F ORDER BY id", "1|3 ; 2|1 ; 3|5 ; 4|4 ; 5|2 ; 6|6"},
	{"SELECT id, RANK() OVER (ORDER BY x) AS r FROM F ORDER BY id", "1|4 ; 2|5 ; 3|1 ; 4|3 ; 5|5 ; 6|1"},
	{"SELECT id, RANK() OVER (ORDER BY x DESC) AS r FROM F ORDER BY id", "1|3 ; 2|1 ; 3|5 ; 4|4 ; 5|1 ; 6|5"},
	{"SELECT id, DENSE_RANK() OVER (ORDER BY x) AS r FROM F ORDER BY id", "1|3 ; 2|4 ; 3|1 ; 4|2 ; 5|4 ; 6|1"},
	{"SELECT id, DENSE_RANK() OVER (ORDER BY x DESC) AS r FROM F ORDER BY id", "1|2 ; 2|1 ; 3|4 ; 4|3 ; 5|1 ; 6|4"},
	{"SELECT id, SUM(id) OVER (ORDER BY x) AS r FROM F ORDER BY id", "1|14 ; 2|21 ; 3|9 ; 4|13 ; 5|21 ; 6|9"},
	{"SELECT id, SUM(id) OVER (ORDER BY x DESC) AS r FROM F ORDER BY id", "1|8 ; 2|7 ; 3|21 ; 4|12 ; 5|7 ; 6|21"},
	{"SELECT id, COUNT(*) OVER (ORDER BY x) AS r FROM F ORDER BY id", "1|4 ; 2|6 ; 3|2 ; 4|3 ; 5|6 ; 6|2"},
	{"SELECT id, COUNT(x) OVER (ORDER BY x) AS r FROM F ORDER BY id", "1|2 ; 2|4 ; 3|0 ; 4|1 ; 5|4 ; 6|0"},
	{"SELECT id, SUM(x) OVER (ORDER BY x) AS r FROM F ORDER BY id", "1|1.15 ; 2|5.65 ; 3|NULL ; 4|0.05 ; 5|5.65 ; 6|NULL"},
	{"SELECT id, MIN(id) OVER (ORDER BY x) AS lo, MAX(id) OVER (ORDER BY x) AS hi FROM F ORDER BY id", "1|1|6 ; 2|1|6 ; 3|3|6 ; 4|3|6 ; 5|1|6 ; 6|3|6"},
	{"SELECT id, LAG(id) OVER (ORDER BY x, id) AS r FROM F ORDER BY id", "1|4 ; 2|1 ; 3|NULL ; 4|6 ; 5|2 ; 6|3"},
	{"SELECT id, LEAD(id) OVER (ORDER BY x, id) AS r FROM F ORDER BY id", "1|2 ; 2|5 ; 3|6 ; 4|1 ; 5|NULL ; 6|4"},
	{"SELECT id, FIRST_VALUE(id) OVER (ORDER BY x, id) AS r FROM F ORDER BY id", "1|3 ; 2|3 ; 3|3 ; 4|3 ; 5|3 ; 6|3"},
	{"SELECT id, NTILE(3) OVER (ORDER BY x, id) AS r FROM F ORDER BY id", "1|2 ; 2|3 ; 3|1 ; 4|2 ; 5|3 ; 6|1"},
	{"SELECT id, PERCENT_RANK() OVER (ORDER BY x) AS r FROM F ORDER BY id", "1|0.6 ; 2|0.8 ; 3|0 ; 4|0.4 ; 5|0.8 ; 6|0"},
	{"SELECT id, CUME_DIST() OVER (ORDER BY x) AS r FROM F ORDER BY id", "1|0.6666666666666666 ; 2|1 ; 3|0.3333333333333333 ; 4|0.5 ; 5|1 ; 6|0.3333333333333333"},
	{"SELECT id, RANK() OVER (ORDER BY x DESC, id DESC) AS r FROM F ORDER BY id", "1|3 ; 2|2 ; 3|6 ; 4|4 ; 5|1 ; 6|5"},
	{"SELECT id, ROW_NUMBER() OVER (ORDER BY x DESC, id DESC) AS r FROM F ORDER BY id", "1|3 ; 2|2 ; 3|6 ; 4|4 ; 5|1 ; 6|5"},
	{"SELECT id FROM F ORDER BY ROW_NUMBER() OVER (ORDER BY x DESC, id)", "2 ; 5 ; 1 ; 4 ; 3 ; 6"},
	{"SELECT id FROM F ORDER BY ROW_NUMBER() OVER (ORDER BY x, id)", "3 ; 6 ; 4 ; 1 ; 2 ; 5"},
	{"SELECT id, ROW_NUMBER() OVER (ORDER BY x * 2, id) AS r FROM F ORDER BY id", "1|4 ; 2|5 ; 3|1 ; 4|3 ; 5|6 ; 6|2"},
	{"SELECT id, RANK() OVER (ORDER BY ISNULL(x, 0)) AS r FROM F ORDER BY id", "1|4 ; 2|5 ; 3|1 ; 4|3 ; 5|5 ; 6|1"},
	{"SELECT id, RANK() OVER (ORDER BY CASE WHEN id > 3 THEN x END) AS r FROM F ORDER BY id", "1|1 ; 2|1 ; 3|1 ; 4|5 ; 5|6 ; 6|1"},
	{"SELECT id, SUM(id) OVER (ORDER BY CASE WHEN id > 3 THEN x END) AS r FROM F ORDER BY id", "1|12 ; 2|12 ; 3|12 ; 4|16 ; 5|21 ; 6|12"},
	{"SELECT id, ROW_NUMBER() OVER (PARTITION BY g ORDER BY x, id) AS r FROM E ORDER BY id", "1|1 ; 2|2 ; 3|1 ; 4|3 ; 5|2"},
	{"SELECT id, ROW_NUMBER() OVER (PARTITION BY g ORDER BY x DESC, id) AS r FROM E ORDER BY id", "1|2 ; 2|1 ; 3|3 ; 4|1 ; 5|2"},
	{"SELECT id, SUM(id) OVER (PARTITION BY g ORDER BY x) AS r FROM E ORDER BY id", "1|1 ; 2|3 ; 3|3 ; 4|12 ; 5|8"},
	{"SELECT id, RANK() OVER (ORDER BY d) AS r FROM E ORDER BY id", "1|2 ; 2|4 ; 3|3 ; 4|1 ; 5|5"},
	{"SELECT id, RANK() OVER (ORDER BY d DESC) AS r FROM E ORDER BY id", "1|4 ; 2|2 ; 3|3 ; 4|5 ; 5|1"},
	{"SELECT id, MIN(d) OVER (ORDER BY d) AS r FROM E ORDER BY id", "1|2026-03-01 ; 2|2026-03-01 ; 3|2026-03-01 ; 4|NULL ; 5|2026-03-01"},
	{"SELECT id, RANK() OVER (ORDER BY NULLIF(g, 'a')) AS r FROM E ORDER BY id", "1|1 ; 2|1 ; 3|3 ; 4|3 ; 5|3"},
	{"SELECT id, RANK() OVER (ORDER BY NULLIF(g, 'b') DESC) AS r FROM E ORDER BY id", "1|1 ; 2|1 ; 3|3 ; 4|3 ; 5|3"},
	{"SELECT id, ROW_NUMBER() OVER (ORDER BY x) AS r FROM E ORDER BY r", "3|1 ; 5|2 ; 1|3 ; 2|4 ; 4|5"},
	{"SELECT id, SUM(x) OVER (ORDER BY x, id) AS r FROM E ORDER BY id", "1|19.75 ; 2|40.00 ; 3|NULL ; 4|80.00 ; 5|9.25"},
	{"SELECT id, SUM(x) OVER (ORDER BY id) AS r FROM F ORDER BY id", "1|1.10 ; 2|3.35 ; 3|3.35 ; 4|3.40 ; 5|5.65 ; 6|5.65"},
	{"SELECT id, RANK() OVER (ORDER BY x, id) AS r FROM F ORDER BY id", "1|4 ; 2|5 ; 3|1 ; 4|3 ; 5|6 ; 6|2"},
	{"SELECT id, RANK() OVER (ORDER BY id, x) AS r FROM F ORDER BY id", "1|1 ; 2|2 ; 3|3 ; 4|4 ; 5|5 ; 6|6"},
	{"SELECT g, RANK() OVER (ORDER BY MAX(x)) AS r FROM E GROUP BY g ORDER BY g", "a|1 ; b|2"},
	{"SELECT g, RANK() OVER (ORDER BY MIN(d) DESC) AS r FROM E GROUP BY g ORDER BY g", "a|2 ; b|1"},
	{"SELECT id, PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x) OVER () AS r FROM F ORDER BY id", "1|1.675 ; 2|1.675 ; 3|1.675 ; 4|1.675 ; 5|1.675 ; 6|1.675"},
}

func windowOrderSQL(sql string) string {
	sql = strings.ReplaceAll(sql, "FROM E", "FROM "+windowOrderE)
	return strings.ReplaceAll(sql, "FROM F", "FROM "+windowOrderF)
}

func TestAWindowOrdersANullKeyAsSQLServerDoes(t *testing.T) {
	for _, c := range windowOrderCases {
		rows, err := runToError(windowOrderSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestWindowOrderingOfNullKeysAnswersTheSameFromManyGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				c := windowOrderCases[(g+i)%len(windowOrderCases)]
				rows, err := runToError(windowOrderSQL(c.sql))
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
