// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"strings"
	"sync"
	"testing"
)

// An IN list takes any expression for a member, as SQL Server reads one: arithmetic, a function, a CAST, a column, a unary sign, a scalar sub-select. The answers and each refusal's number and text are SQL Server 2022's own.

var inListExpressionCases = []struct{ sql, want string }{
	{"SELECT id FROM W WHERE x IN (0 - 5, 20) ORDER BY id", "2 ; 3"},
	{"SELECT id FROM W WHERE x IN (ABS(-20), 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (CAST(20 AS int), 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (10 + 10, 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (+20) ORDER BY id", "2 ; 3"},
	{"SELECT id FROM W WHERE x IN (20, 10 + 5) ORDER BY id", "2 ; 3 ; 7"},
	{"SELECT id FROM W WHERE x NOT IN (10 + 10, 5) ORDER BY id", "1 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x NOT IN (10 + 10, NULL) ORDER BY id", ""},
	{"SELECT id FROM W WHERE x IN (10 + 10, NULL) ORDER BY id", "2 ; 3"},
	{"SELECT id FROM W WHERE x NOT IN (20, NULL) ORDER BY id", ""},
	{"SELECT id FROM W WHERE x IN (NULLIF(20, 20), 5) ORDER BY id", "5"},
	{"SELECT id FROM W WHERE x NOT IN (NULLIF(20, 20), 5) ORDER BY id", ""},
	{"SELECT id FROM W WHERE x IN (id * 5, 100) ORDER BY id", ""},
	{"SELECT id FROM W WHERE x IN (id, id * 5) ORDER BY id", "5"},
	{"SELECT id FROM W WHERE x NOT IN (id * 10, 100) ORDER BY id", "3 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x IN (1 + 1) ORDER BY id", ""},
	{"SELECT id FROM W WHERE x IN ((SELECT 20), 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (2.5 * 8, 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (CAST(20.0 AS float), 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE d IN (1.10, 2 + 0.25) ORDER BY id", "1 ; 2"},
	{"SELECT id FROM W WHERE d IN (1.10 + 0, 4) ORDER BY id", "1 ; 4"},
	{"SELECT id FROM W WHERE dt IN (CAST('2026-03-05' AS date), '2026-03-01') ORDER BY id", "1 ; 2"},
	{"SELECT id FROM W WHERE dt IN (DATEADD(day, 1, '2026-03-01'), '2026-03-09') ORDER BY id", "5 ; 6"},
	{"SELECT id FROM W WHERE dt IN (DATEADD(day, 1, CAST('2026-03-01' AS date)), '2026-03-09') ORDER BY id", "5 ; 6"},
	{"SELECT id FROM W WHERE g IN (UPPER('a'), 'b') ORDER BY id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE g IN (LOWER('A'), 'zz') ORDER BY id", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE g IN ('a' + 'b', 'b') ORDER BY id", "5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE g IN (CAST(1 AS varchar(5)), 'b') ORDER BY id", "5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE x IN ('20', 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (5, 10 + 10) AND g = 'a' ORDER BY id", "2 ; 3"},
	{"SELECT id FROM W WHERE x IN (5, 10 + 10) OR g = 'b' ORDER BY id", "2 ; 3 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE NOT x IN (5, 10 + 10) ORDER BY id", "1 ; 4 ; 7"},
	{"SELECT id, CASE WHEN x IN (5, 10 + 10) THEN 1 ELSE 0 END AS r FROM W ORDER BY id", "1|0 ; 2|1 ; 3|1 ; 4|0 ; 5|1 ; 6|0 ; 7|0"},
	{"SELECT id FROM W WHERE x IN (20 + 0, 20 + 0) ORDER BY id", "2 ; 3"},
	{"SELECT id FROM W WHERE x IN (3000000000 - 2999999980, 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (CAST(NULL AS int), 5) ORDER BY id", "5"},
	{"SELECT id FROM W WHERE x NOT IN (CAST(NULL AS int), 5) ORDER BY id", ""},
	{"SELECT id FROM W WHERE 20 IN (x, 5) ORDER BY id", "2 ; 3"},
	{"SELECT id FROM W WHERE 20 IN (x + 0, 5) ORDER BY id", "2 ; 3"},
	{"SELECT id FROM W WHERE d IN (x / 10.0, 0) ORDER BY id", "4"},
	{"SELECT id FROM W WHERE x IN (SELECT 20 + 0) ORDER BY id", "2 ; 3"},
	{"SELECT id FROM W WHERE x IN (COALESCE(NULL, 20), 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (IIF(1 = 1, 20, 0), 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (CASE WHEN 1 = 1 THEN 20 END, 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT COUNT(*) FROM W WHERE x IN (10 + 10, 5)", "3"},
	{"SELECT id FROM W WHERE x + 1 IN (11, 21) ORDER BY id", "1 ; 2 ; 3"},
	{"SELECT id FROM W WHERE x * 2 IN (20 + 20, 10) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE ABS(x) IN (2 * 10, 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (10 + 10, 5) AND x IN (20 + 0) ORDER BY id", "2 ; 3"},
	{"SELECT id FROM W WHERE x IN (1, 2 + 3, (4 + 4)) ORDER BY id", "5"},
	{"SELECT id FROM W WHERE x IN (-20, +5, -(-20)) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (- 20 + 40, 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (5, 20) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE g IN ('a') ORDER BY id", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE g NOT IN ('a', 'c') ORDER BY id", "5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE x NOT IN (5, 20) ORDER BY id", "1 ; 4 ; 7"},
	{"SELECT g, SUM(x) AS s FROM W GROUP BY g HAVING SUM(x) IN (45 + 45, 1) ORDER BY g", "a|90"},
	{"SELECT g, SUM(x) AS s FROM W GROUP BY g HAVING SUM(x) NOT IN (45 + 45, 1) ORDER BY g", "b|20"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g HAVING COUNT(*) IN (2 + 2, 0) ORDER BY g", "a|4"},
	{"SELECT id FROM W WHERE id IN (1 + 1, 2 * 3, 7 - 0) ORDER BY id", "2 ; 6 ; 7"},
	{"SELECT id FROM W WHERE id IN (1, 2) OR id IN (3 + 3) ORDER BY id", "1 ; 2 ; 6"},
	{"SELECT id FROM W WHERE id NOT IN (1 + 1, 2 * 3) AND g = 'b' ORDER BY id", "5 ; 7"},
	{"SELECT id FROM W WHERE NOT (id IN (1 + 1, 2 * 3)) ORDER BY id", "1 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT q.id FROM (SELECT id, x FROM W) q WHERE q.x IN (10 + 10, 5) ORDER BY q.id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (10 + 10, NULL) OR g = 'b' ORDER BY id", "2 ; 3 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE x NOT IN (10 + 10, NULL) OR g = 'b' ORDER BY id", "5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE NOT (x IN (10 + 10, NULL)) ORDER BY id", ""},
	{"SELECT id FROM W WHERE NOT (x NOT IN (10 + 10, NULL)) ORDER BY id", "2 ; 3"},
	{"SELECT id, CASE WHEN x NOT IN (10 + 10, NULL) THEN 'n' WHEN x IN (10 + 10, NULL) THEN 'y' ELSE 'u' END AS r FROM W ORDER BY id", "1|u ; 2|y ; 3|y ; 4|u ; 5|u ; 6|u ; 7|u"},
	{"SELECT id FROM W WHERE x IN (LEN('ab') * 5, ABS(-5)) ORDER BY id", "1 ; 5"},
	{"SELECT id FROM W WHERE x IN (ROUND(19.6, 0), 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (CAST(1.9 AS int) * 10, 5) ORDER BY id", "1 ; 5"},
	{"SELECT id FROM W WHERE x IN (CONVERT(int, '20'), 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (DATEDIFF(day, '2026-03-01', '2026-03-06') + 15, 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (YEAR('2026-03-01') - 2006, 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (id + 9, id + 18) ORDER BY id", "1 ; 2"},
	{"SELECT id FROM W WHERE x IN (x, 1) ORDER BY id", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x NOT IN (x, 1) ORDER BY id", ""},
	{"SELECT id FROM W WHERE x IN (ISNULL(x, 0), 1) ORDER BY id", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x IN (COALESCE(x, 5) + 0, 1) ORDER BY id", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE d IN (CAST(2.25 AS decimal(10,2)), 6.50 + 0) ORDER BY id", "2 ; 6"},
	{"SELECT id FROM W WHERE d IN (0.05 * 1, 7.75 + 0.00) ORDER BY id", "5 ; 7"},
	{"SELECT id FROM W WHERE CAST(x AS float) IN (10.0 + 10, 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE CAST(x AS bigint) IN (CAST(20 AS bigint) + 0, 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE dt IN (DATEADD(day, 2, CAST('2026-03-01' AS date)), CAST('2026-03-09' AS date)) ORDER BY id", "3 ; 5"},
	{"SELECT id FROM W WHERE g IN (LEFT('abc', 1), RIGHT('xb', 1)) ORDER BY id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE g IN ('a' + '', 'z' + 'z') ORDER BY id", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE g IN (SUBSTRING('xa', 2, 1)) ORDER BY id", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE x IN (5, 20) AND x IN (10 + 10, 40) ORDER BY id", "2 ; 3"},
	{"SELECT id FROM W WHERE x BETWEEN 1 + 4 AND 10 + 10 AND x IN (5 + 15, 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT COUNT(*) AS c FROM W WHERE x IN (10 + 10, 5)", "3"},
	{"SELECT g, COUNT(*) AS c FROM W WHERE x IN (10 + 10, 5, 15) GROUP BY g ORDER BY g", "a|2 ; b|2"},
	{"SELECT id FROM W WHERE x IN (10 + 10, 5) ORDER BY id DESC", "5 ; 3 ; 2"},
	{"SELECT TOP 1 id FROM W WHERE x IN (10 + 10, 5) ORDER BY id", "2"},
	{"SELECT id FROM W WHERE x IN (SELECT 10 + 10 UNION SELECT 5) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (10 + 10, (SELECT 5)) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (20, 10 + 10 + 10, ((5))) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (-5, -(-5)) ORDER BY id", "5"},
	{"SELECT id FROM W WHERE x IN (+5, +20) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x IN (- 5 + 10, 20) ORDER BY id", "2 ; 3 ; 5"},
	{"SELECT a.id, b.id AS bid FROM (SELECT * FROM W) a JOIN (SELECT * FROM W) b ON b.id IN (a.id + 1, a.id + 2) ORDER BY a.id, b.id", "1|2 ; 1|3 ; 2|3 ; 2|4 ; 3|4 ; 3|5 ; 4|5 ; 4|6 ; 5|6 ; 5|7 ; 6|7"},
	{"SELECT a.id, b.id AS bid FROM (SELECT * FROM W) a JOIN (SELECT * FROM W) b ON a.x IN (b.x, b.x + 5) AND a.id < b.id ORDER BY a.id, b.id", "1|5 ; 2|3 ; 2|7 ; 3|7"},
	{"SELECT a.id FROM (SELECT * FROM W) a WHERE a.x IN (SELECT b.x + 5 FROM (SELECT * FROM W) b WHERE b.id = 1) ORDER BY a.id", "7"},
	{"SELECT a.id FROM (SELECT * FROM W) a WHERE a.x IN (a.id * 10, 5) ORDER BY a.id", "1 ; 2 ; 4 ; 5"},
	{"SELECT a.id FROM (SELECT * FROM W) a LEFT JOIN (SELECT * FROM W) b ON b.id = a.id AND b.x IN (10 + 10, 5) WHERE b.id IS NULL ORDER BY a.id", "1 ; 4 ; 6 ; 7"},
	{"SELECT id FROM W WHERE g IN ('A' COLLATE Latin1_General_CS_AS, 'y') ORDER BY id", ""},
	{"SELECT id FROM W WHERE g IN ('a' COLLATE Latin1_General_CS_AS, 'y') ORDER BY id", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE g IN (UPPER('b') COLLATE Latin1_General_CS_AS, 'y') ORDER BY id", ""},
	{"SELECT id FROM W WHERE g IN (LOWER('B') COLLATE Latin1_General_CS_AS, 'y') ORDER BY id", "5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE g COLLATE Latin1_General_CS_AS IN (UPPER('b'), 'y') ORDER BY id", ""},
	{"SELECT id FROM W WHERE g COLLATE Latin1_General_CS_AS IN (LOWER('B'), 'y') ORDER BY id", "5 ; 6 ; 7"},
	{"SELECT a.id, b.id AS bid FROM (SELECT * FROM W) a JOIN (SELECT * FROM W) b ON b.id IN (a.id) ORDER BY a.id", "1|1 ; 2|2 ; 3|3 ; 4|4 ; 5|5 ; 6|6 ; 7|7"},
	{"SELECT a.id, b.id AS bid FROM (SELECT * FROM W) a JOIN (SELECT * FROM W) b ON a.id IN (b.id + 0) ORDER BY a.id", "1|1 ; 2|2 ; 3|3 ; 4|4 ; 5|5 ; 6|6 ; 7|7"},
	{"SELECT a.id, b.id AS bid FROM (SELECT * FROM W) a JOIN (SELECT * FROM W) b ON a.id IN (b.id) AND a.id > 5 ORDER BY a.id", "6|6 ; 7|7"},
	{"SELECT a.id, b.id AS bid FROM (SELECT * FROM W) a LEFT JOIN (SELECT * FROM W) b ON a.id IN (b.id - 1) ORDER BY a.id", "1|2 ; 2|3 ; 3|4 ; 4|5 ; 5|6 ; 6|7 ; 7|NULL"},
}

var inListExpressionErrors = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT id FROM W WHERE x IN (1/0, 5) ORDER BY id", 8134, "Divide by zero error encountered."},
	{"SELECT id FROM W WHERE x IN (5, 1/0) ORDER BY id", 8134, "Divide by zero error encountered."},
	{"SELECT id FROM W WHERE x IN (1 / 0) ORDER BY id", 8134, "Divide by zero error encountered."},
	{"SELECT id FROM W WHERE x IN (id / 0, 5) ORDER BY id", 8134, "Divide by zero error encountered."},
	{"SELECT id FROM W WHERE x IN (CAST('x' AS int), 5) ORDER BY id", 245, "Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT id FROM W WHERE x IN (2147483647 + 1, 5) ORDER BY id", 8115, "Arithmetic overflow error converting expression to data type int."},
}

func TestAnInListExpressionAnswersAsSQLServerDoesIt(t *testing.T) {
	for _, c := range inListExpressionCases {
		rows, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAnInListExpressionSQLServerRefusesIsRefusedWithItsNumberAndText(t *testing.T) {
	for _, c := range inListExpressionErrors {
		_, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s\n error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

func TestInListExpressionsAnswerTheSameFromManyGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				c := inListExpressionCases[(g*40+i)%len(inListExpressionCases)]
				rows, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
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
