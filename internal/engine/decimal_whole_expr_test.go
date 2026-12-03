// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const decimalWholeRows = "(VALUES (1, CAST(19.99 AS decimal(10,2)), 5), (2, CAST(5.01 AS decimal(10,2)), 7), (3, CAST(0.50 AS decimal(10,2)), 9), (4, CAST(NULL AS decimal(10,2)), 4), (5, CAST(12.50 AS decimal(10,2)), 11), (6, CAST(1.00 AS decimal(10,2)), NULL)) AS d(Id, price, n)"

// Each answer and each type of the last column is SQL Server 2022's: a decimal beside a whole-number expression is a decimal, the expression read as an int or a bigint by its type.
var decimalWholeCases = []struct {
	sql, want   string
	prec, scale int
}{
	{"SELECT 1.5 + (CAST(5 AS int) + 1)", "7.5", 12, 1},
	{"SELECT 1.5 + (0 - 5)", "-3.5", 12, 1},
	{"SELECT 1.5 + -(0 - 5)", "6.5", 12, 1},
	{"SELECT 1.5 + (0 - -5)", "6.5", 12, 1},
	{"SELECT CAST(1.5 AS decimal(5,2)) + (CAST(5 AS int) + 1)", "7.50", 13, 2},
	{"SELECT 1.5 + (CAST(5 AS bigint) + 1)", "7.5", 21, 1},
	{"SELECT 1.5 - (CAST(5 AS int) * 2)", "-8.5", 12, 1},
	{"SELECT 1.5 * (CAST(5 AS int) * 2)", "15.0", 13, 1},
	{"SELECT 1.5 / (CAST(5 AS int) * 2)", "0.150000000000", 13, 12},
	{"SELECT (CAST(5 AS int) * 2) / 1.5", "6.666666", 17, 6},
	{"SELECT (CAST(5 AS int) * 2) % 1.5", "1.0", 2, 1},
	{"SELECT CAST(7.5 AS decimal(10,2)) / (CAST(2 AS int) + 1)", "2.5000000000000", 21, 13},
	{"SELECT CAST(7.5 AS decimal(10,2)) / (CAST(2 AS bigint) + 1)", "2.5000000000000000000000", 30, 22},
	{"SELECT 1.5 + ABS(CAST(-5 AS int))", "6.5", 12, 1},
	{"SELECT 1.5 + ABS(-5)", "6.5", 12, 1},
	{"SELECT 1.5 + (ABS(CAST(-5 AS int)) + 1)", "7.5", 12, 1},
	{"SELECT 1.5 * LEN('abc')", "4.5", 0, 0},
	{"SELECT 1.5 + (CAST(5 AS int) + 1) + (CAST(2 AS int) * 3)", "13.5", 13, 1},
	{"SELECT Id, price * (n + 1) AS v FROM R ORDER BY Id", "1|119.94 ; 2|40.08 ; 3|5.00 ; 4|NULL ; 5|150.00 ; 6|NULL", 21, 2},
	{"SELECT Id, price + (n * 2) AS v FROM R ORDER BY Id", "1|29.99 ; 2|19.01 ; 3|18.50 ; 4|NULL ; 5|34.50 ; 6|NULL", 13, 2},
	{"SELECT Id, price / (n + 1) AS v FROM R ORDER BY Id", "1|3.3316666666666 ; 2|0.6262500000000 ; 3|0.0500000000000 ; 4|NULL ; 5|1.0416666666666 ; 6|NULL", 21, 13},
	{"SELECT Id, (n + 1) * price AS v FROM R ORDER BY Id", "1|119.94 ; 2|40.08 ; 3|5.00 ; 4|NULL ; 5|150.00 ; 6|NULL", 21, 2},
	{"SELECT Id, price * (n + 1) * 2 AS v FROM R ORDER BY Id", "1|239.88 ; 2|80.16 ; 3|10.00 ; 4|NULL ; 5|300.00 ; 6|NULL", 23, 2},
	{"SELECT Id, price * (CAST(n AS bigint) + 1) AS v FROM R ORDER BY Id", "1|119.94 ; 2|40.08 ; 3|5.00 ; 4|NULL ; 5|150.00 ; 6|NULL", 30, 2},
	{"SELECT Id, price / (CAST(n AS bigint) + 1) AS v FROM R ORDER BY Id", "1|3.3316666666666666666666 ; 2|0.6262500000000000000000 ; 3|0.0500000000000000000000 ; 4|NULL ; 5|1.0416666666666666666666 ; 6|NULL", 30, 22},
	{"SELECT SUM(price * (n + 1)) AS v FROM R", "315.02", 38, 2},
	{"SELECT MAX(price * (n + 1)) AS v FROM R", "150.00", 21, 2},
	{"SELECT Id FROM R WHERE price * (n + 1) > 100 ORDER BY Id", "1 ; 5", 0, 0}, // int
	{"SELECT Id, CASE WHEN n > 5 THEN price * (n + 1) ELSE price END AS v FROM R ORDER BY Id", "1|19.99 ; 2|40.08 ; 3|5.00 ; 4|NULL ; 5|150.00 ; 6|1.00", 21, 2},
	{"SELECT Id, price * (n + 1) AS v FROM R ORDER BY price * (n + 1) DESC, Id", "5|150.00 ; 1|119.94 ; 2|40.08 ; 3|5.00 ; 4|NULL ; 6|NULL", 21, 2},
}

func TestADecimalBesideAWholeNumberExpressionIsADecimal(t *testing.T) {
	for _, c := range decimalWholeCases {
		sql := strings.ReplaceAll(c.sql, "FROM R", "FROM "+decimalWholeRows)
		rs, err := queryText(sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		cols := rs.Columns()
		got := rowText(collect(t, rs))
		last := cols[len(cols)-1].Type
		if got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
		if c.prec == 0 {
			continue
		}
		if last.Kind != types.Decimal || last.Precision != c.prec || last.Scale != c.scale {
			t.Errorf("%s: type kind %v (%d,%d), want decimal (%d,%d)", c.sql, last.Kind, last.Precision, last.Scale, c.prec, c.scale)
		}
	}
}

func TestADecimalBesideAWholeNumberExpressionIsTheSameFromManyGoroutines(t *testing.T) {
	sql := "SELECT Id, price * (n + 1) AS v FROM " + decimalWholeRows + " ORDER BY Id"
	const want = "1|119.94 ; 2|40.08 ; 3|5.00 ; 4|NULL ; 5|150.00 ; 6|NULL"
	var wg sync.WaitGroup
	bad := make(chan string, 8*50)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				rs, err := queryText(sql)
				if err != nil {
					bad <- err.Error()
					continue
				}
				if got := rowText(collect(t, rs)); got != want {
					bad <- got
				}
			}
		}()
	}
	wg.Wait()
	close(bad)
	for b := range bad {
		t.Errorf("got %s, want %s", b, want)
	}
}
