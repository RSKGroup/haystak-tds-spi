// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const aggWholeRows = "(VALUES (1,'a',CAST(5 AS int),CAST(5000000000 AS bigint),CAST(2.5 AS float)), (2,'a',CAST(8 AS int),CAST(1 AS bigint),CAST(3.5 AS float)), (3,'b',CAST(NULL AS int),CAST(NULL AS bigint),CAST(NULL AS float)), (4,'b',CAST(-7 AS int),CAST(-2 AS bigint),CAST(1 AS float)), (5,'b',CAST(100 AS int),CAST(7 AS bigint),CAST(0.5 AS float))) AS r(id,g,i,b,f)"

func aggWholeSQL(sql string) string {
	return strings.ReplaceAll(strings.ReplaceAll(sql, "FROM R", "FROM "+aggWholeRows), "FROM E", "FROM "+windowValueRows)
}

func aggTypeName(t types.Type) string {
	switch t.Kind {
	case types.Int32:
		return "int"
	case types.Int64:
		return "bigint"
	case types.Float64:
		return "float"
	case types.Decimal:
		return fmt.Sprintf("decimal(%d,%d)", t.Precision, t.Scale)
	}
	return "*"
}

// Each error is SQL Server 2022's: a SUM or an AVG of whole numbers is the type of its argument and stops at its range, in the order the rows come.
var aggWholeErrors = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT SUM(i) * 1000000000 AS s FROM R", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT SUM(x) AS s FROM (VALUES (CAST(2147483647 AS int)), (CAST(1 AS int))) v(x)", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT SUM(x) AS s FROM (VALUES (CAST(2147483647 AS int)), (CAST(1 AS int)), (CAST(-5 AS int))) v(x)", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT AVG(x) AS s FROM (VALUES (CAST(2147483647 AS int)), (CAST(2147483647 AS int))) v(x)", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT SUM(x) AS s FROM (VALUES (CAST(9223372036854775807 AS bigint)), (CAST(1 AS bigint))) v(x)", 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT AVG(x) AS s FROM (VALUES (CAST(9223372036854775807 AS bigint)), (CAST(9223372036854775807 AS bigint))) v(x)", 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"SELECT SUM(x) AS s FROM (VALUES (CAST(-2147483648 AS int)), (CAST(-1 AS int))) v(x)", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT SUM(x) AS s FROM (VALUES (CAST(1000000000 AS int)), (CAST(1000000000 AS int)), (CAST(1000000000 AS int))) v(x)", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT id, SUM(x) OVER () AS t FROM (VALUES (1, CAST(2147483647 AS int)), (2, CAST(1 AS int))) v(id, x) ORDER BY id", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT id, AVG(x) OVER () AS t FROM (VALUES (1, CAST(2147483647 AS int)), (2, CAST(2147483647 AS int))) v(id, x) ORDER BY id", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT id, SUM(x) OVER (ORDER BY id) AS t FROM (VALUES (1, CAST(2147483647 AS int)), (2, CAST(1 AS int))) v(id, x) ORDER BY id", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT COUNT(*) * 1000000000 AS c FROM R", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT SUM(t) AS s, AVG(t) AS a, SUM(t) * 100000 AS m FROM (VALUES (CAST(30000 AS smallint)), (CAST(10000 AS smallint))) v(t)", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT SUM(CASE WHEN g = 'a' THEN 1 ELSE 0 END) AS s, SUM(1) AS o, AVG(1) AS a, SUM(2147483647) AS big FROM R", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT SUM(x) AS s FROM (VALUES (CAST(-9223372036854775807 AS bigint) - 1), (CAST(-1 AS bigint))) v(x)", 8115, "Arithmetic overflow error converting expression to data type bigint."},
}

func TestASumOrAnAvgOfWholeNumbersStopsWhereItsTypeEnds(t *testing.T) {
	for _, c := range aggWholeErrors {
		_, err := runToError(aggWholeSQL(c.sql))
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s: error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

// Each answer and each column type (a star is a text column, the columns split by a space) is SQL Server 2022's for the same statement, the types from sys.dm_exec_describe_first_result_set.
var aggWholeValues = []struct{ sql, want, types string }{
	{"SELECT SUM(i) AS s, AVG(i) AS a, COUNT(*) AS c, COUNT(i) AS ci, COUNT_BIG(*) AS cb FROM R", "106|26|5|4|5", "int int int int bigint"},
	{"SELECT SUM(b) AS s, AVG(b) AS a FROM R", "5000000006|1250000001", "bigint bigint"},
	{"SELECT SUM(f) AS s, AVG(f) AS a FROM R", "7.5|1.875", "float float"},
	{"SELECT g, SUM(i) AS s, AVG(i) AS a, COUNT(*) AS c FROM R GROUP BY g ORDER BY g", "a|13|6|2 ; b|93|46|3", "* int int int"},
	{"SELECT g, SUM(b) AS s, AVG(b) AS a FROM R GROUP BY g ORDER BY g", "a|5000000001|2500000000 ; b|5|2", "* bigint bigint"},
	{"SELECT g, SUM(i) AS s FROM R GROUP BY g HAVING SUM(i) > 5 ORDER BY g", "a|13 ; b|93", "* int"},
	{"SELECT g, COUNT(*) AS c FROM R GROUP BY g HAVING COUNT(*) > 2 ORDER BY g", "b|3", "* int"},
	{"SELECT SUM(i) * 2 AS a, SUM(i) / 2 AS b, AVG(i) * 2 AS c, AVG(i) / 2.0 AS d, SUM(i) * 1.5 AS e, COUNT(*) * 1.0 AS f FROM R", "212|53|52|13.000000|159.0|5.0", "int int int decimal(17,6) decimal(13,1) decimal(13,1)"},
	{"SELECT SUM(i) / COUNT(*) AS a, SUM(i) % 7 AS b FROM R", "21|1", "int int"},
	{"SELECT SUM(i) AS s FROM R WHERE i > 1000", "NULL", "int"},
	{"SELECT AVG(i) AS s FROM R WHERE i > 1000", "NULL", "int"},
	{"SELECT SUM(i) AS s FROM R WHERE g = 'zz'", "NULL", "int"},
	{"SELECT SUM(CAST(i AS bigint)) * 1000000000 AS s FROM R", "106000000000", "bigint"},
	{"SELECT SUM(b) * 1000000000 AS s FROM R", "5000000006000000000", "bigint"},
	{"SELECT SUM(DISTINCT i) AS s, AVG(DISTINCT i) AS a, COUNT(DISTINCT g) AS c FROM R", "106|26|2", "int int int"},
	{"SELECT SUM(i * 2) AS s, AVG(i + 1) AS a FROM R", "212|27", "int int"},
	{"SELECT SUM(i + b) AS s FROM R", "5000000112", "bigint"},
	{"SELECT SUM(i * 1.5) AS s FROM R", "159.0", "decimal(38,1)"},
	{"SELECT SUM(CASE WHEN i > 6 THEN i ELSE 0 END) AS s FROM R", "108", "int"},
	{"SELECT MIN(i) AS a, MAX(i) AS b, MAX(b) AS c FROM R", "-7|100|5000000000", "int int bigint"},
	{"SELECT SUM(x) AS s FROM (VALUES (CAST(2147483647 AS int)), (CAST(-5 AS int)), (CAST(1 AS int))) v(x)", "2147483643", "int"},
	{"SELECT SUM(x) AS s FROM (VALUES (CAST(5000000000 AS bigint)), (CAST(1 AS bigint))) v(x)", "5000000001", "bigint"},
	{"SELECT SUM(x) AS s, AVG(x) AS a FROM (VALUES (CAST(NULL AS int)), (CAST(NULL AS int))) v(x)", "NULL|NULL", "int int"},
	{"SELECT AVG(x) AS a FROM (VALUES (CAST(-5 AS int)), (CAST(-8 AS int))) v(x)", "-6", "int"},
	{"SELECT AVG(x) AS a FROM (VALUES (CAST(1 AS int)), (CAST(2 AS int))) v(x)", "1", "int"},
	{"SELECT AVG(x) AS a FROM (VALUES (CAST(5 AS int)), (CAST(8 AS int)), (CAST(NULL AS int))) v(x)", "6", "int"},
	{"SELECT SUM(x) AS s, AVG(x) AS a FROM (VALUES (CAST(5 AS smallint)), (CAST(7 AS smallint))) v(x)", "12|6", "int int"},
	{"SELECT id, SUM(i) OVER () AS t, AVG(i) OVER (PARTITION BY g) AS a, COUNT(*) OVER () AS c, SUM(i) OVER (ORDER BY id) AS run FROM R ORDER BY id", "1|106|6|5|5 ; 2|106|6|5|13 ; 3|106|46|5|13 ; 4|106|46|5|6 ; 5|106|46|5|106", "int int int int int"},
	{"SELECT id, SUM(b) OVER () AS t, AVG(b) OVER () AS a, COUNT(b) OVER (PARTITION BY g) AS c FROM R ORDER BY id", "1|5000000006|1250000001|2 ; 2|5000000006|1250000001|2 ; 3|5000000006|1250000001|2 ; 4|5000000006|1250000001|2 ; 5|5000000006|1250000001|2", "int bigint bigint int"},
	{"SELECT id, SUM(f) OVER () AS t, AVG(f) OVER () AS a FROM R ORDER BY id", "1|7.5|1.875 ; 2|7.5|1.875 ; 3|7.5|1.875 ; 4|7.5|1.875 ; 5|7.5|1.875", "int float float"},
	{"SELECT id, SUM(i) OVER () * 2 AS t, i * 100.0 / SUM(i) OVER () AS p FROM R ORDER BY id", "1|212|4.716981132075 ; 2|212|7.547169811320 ; 3|212|NULL ; 4|212|-6.603773584905 ; 5|212|94.339622641509", "int int decimal(26,12)"},
	{"SELECT id, SUM(i) OVER (PARTITION BY g ORDER BY id) AS run, AVG(i) OVER (PARTITION BY g ORDER BY id) AS ra FROM R ORDER BY id", "1|5|5 ; 2|13|6 ; 3|NULL|NULL ; 4|-7|-7 ; 5|93|46", "int int int"},
	{"SELECT g, COUNT(*) * 1.0 / SUM(COUNT(*)) OVER () AS share FROM E GROUP BY g ORDER BY g", "a|0.400000000000 ; b|0.600000000000", "* decimal(24,12)"},
	{"SELECT id, x / COUNT(*) OVER () AS r FROM E ORDER BY id", "1|2.1000000000000 ; 2|4.0500000000000 ; 3|NULL ; 4|8.0000000000000 ; 5|1.8500000000000", "int decimal(21,13)"},
	{"SELECT g, SUM(i) AS s, SUM(SUM(i)) OVER () AS t FROM R GROUP BY g ORDER BY g", "a|13|106 ; b|93|106", "* int int"},
	{"SELECT g, COUNT(*) AS c, SUM(COUNT(*)) OVER () AS t, AVG(COUNT(*)) OVER () AS a FROM R GROUP BY g ORDER BY g", "a|2|5|2 ; b|3|5|2", "* int int int"},
	{"SELECT COUNT(*) AS c FROM R", "5", "int"},
	{"SELECT COUNT_BIG(*) * 1000000000 AS c FROM R", "5000000000", "bigint"},
	{"SELECT COUNT(i) / 2 AS c, COUNT(*) / 2 AS d FROM R", "2|2", "int int"},
	{"SELECT g, MAX(i) - MIN(i) AS r, SUM(i) - AVG(i) AS d FROM R GROUP BY g ORDER BY g", "a|3|7 ; b|107|47", "* int int"},
	{"SELECT SUM(i) + SUM(b) AS s FROM R", "5000000112", "bigint"},
	{"SELECT id, SUM(i) OVER (ORDER BY g) AS t, AVG(i) OVER (ORDER BY g) AS a, COUNT(i) OVER (ORDER BY g) AS c FROM R ORDER BY id", "1|13|6|2 ; 2|13|6|2 ; 3|106|26|4 ; 4|106|26|4 ; 5|106|26|4", "int int int int"},
	{"SELECT id, SUM(i) OVER (PARTITION BY g ORDER BY id DESC) AS t FROM R ORDER BY id", "1|13 ; 2|8 ; 3|93 ; 4|93 ; 5|100", "int int"},
	{"SELECT id, SUM(i) OVER (PARTITION BY g) / COUNT(*) OVER (PARTITION BY g) AS m FROM R ORDER BY id", "1|6 ; 2|6 ; 3|31 ; 4|31 ; 5|31", "int int"},
	{"SELECT id, AVG(i) OVER () * 1.5 AS m, COUNT(*) OVER () * 1.5 AS n FROM R ORDER BY id", "1|39.0|7.5 ; 2|39.0|7.5 ; 3|39.0|7.5 ; 4|39.0|7.5 ; 5|39.0|7.5", "int decimal(13,1) decimal(13,1)"},
	{"SELECT id, SUM(b) OVER (ORDER BY id) AS t, COUNT_BIG(*) OVER () AS c FROM R ORDER BY id", "1|5000000000|5 ; 2|5000000001|5 ; 3|5000000001|5 ; 4|4999999999|5 ; 5|5000000006|5", "int bigint bigint"},
	{"SELECT g, [p], [q] FROM (SELECT g, CASE WHEN id < 4 THEN 'p' ELSE 'q' END AS k, i FROM R) s PIVOT (SUM(i) FOR k IN ([p],[q])) AS pv ORDER BY g", "a|13|NULL ; b|NULL|93", "* int int"},
	{"SELECT g, [p], [q] FROM (SELECT g, CASE WHEN id < 4 THEN 'p' ELSE 'q' END AS k, i FROM R) s PIVOT (AVG(i) FOR k IN ([p],[q])) AS pv ORDER BY g", "a|6|NULL ; b|NULL|46", "* int int"},
	{"SELECT g, [p], [q] FROM (SELECT g, CASE WHEN id < 4 THEN 'p' ELSE 'q' END AS k, i FROM R) s PIVOT (COUNT(i) FOR k IN ([p],[q])) AS pv ORDER BY g", "a|2|0 ; b|0|2", "* int int"},
	{"SELECT g, [p], [q] FROM (SELECT g, CASE WHEN id < 4 THEN 'p' ELSE 'q' END AS k, b FROM R) s PIVOT (SUM(b) FOR k IN ([p],[q])) AS pv ORDER BY g", "a|5000000001|NULL ; b|NULL|5", "* bigint bigint"},
	{"SELECT g, [p], [q] FROM (SELECT g, CASE WHEN id < 4 THEN 'p' ELSE 'q' END AS k, f FROM R) s PIVOT (SUM(f) FOR k IN ([p],[q])) AS pv ORDER BY g", "a|6|NULL ; b|NULL|1.5", "* float float"},
	{"SELECT g, [p], [q] FROM (SELECT g, CASE WHEN id < 4 THEN 'p' ELSE 'q' END AS k, x FROM E) s PIVOT (SUM(x) FOR k IN ([p],[q])) AS pv ORDER BY g", "a|30.75|NULL ; b|NULL|49.25", "* decimal(38,2) decimal(38,2)"},
	{"SELECT COALESCE(SUM(i), 0) AS a, ISNULL(AVG(i), 0) AS b FROM R WHERE id > 99", "0|0", "int int"},
	{"SELECT COALESCE(SUM(i), 0) + 1 AS a FROM R", "107", "int"},
	{"SELECT CAST(SUM(i) AS varchar(20)) AS a, CAST(AVG(i) AS varchar(20)) AS b FROM R", "106|26", "* *"},
	{"SELECT id FROM R WHERE i > (SELECT AVG(i) FROM R) ORDER BY id", "5", "int"},
	{"SELECT AVG(i * 1.0) AS a, AVG(CAST(i AS decimal(10,2))) AS b, AVG(CAST(i AS float)) AS c FROM R", "26.500000|26.500000|26.5", "decimal(38,6) decimal(38,6) float"},
	{"SELECT SUM(t) AS s, AVG(t) AS a, SUM(t) * 100 AS m FROM (VALUES (CAST(200 AS tinyint)), (CAST(100 AS tinyint))) v(t)", "300|150|30000", "int int int"},
	{"SELECT SUM(t) AS s FROM (VALUES (CAST(30000 AS smallint)), (CAST(30000 AS smallint)), (CAST(30000 AS smallint))) v(t)", "90000", "int"},
	{"SELECT g, SUM(i) AS s FROM R GROUP BY g HAVING AVG(i) > 20 ORDER BY SUM(i) DESC", "b|93", "* int"},
	{"SELECT g, SUM(i) AS s FROM R GROUP BY g HAVING SUM(i) / COUNT(*) > 20 ORDER BY g", "b|93", "* int"},
	{"SELECT TOP 1 g, SUM(i) AS s FROM R GROUP BY g ORDER BY SUM(i) DESC", "b|93", "* int"},
	{"SELECT g, SUM(i) AS s, COUNT(*) AS c FROM R GROUP BY g, id ORDER BY id", "a|5|1 ; a|8|1 ; b|NULL|1 ; b|-7|1 ; b|100|1", "* int int"},
	{"SELECT SUM(i) AS s FROM R GROUP BY ROLLUP(g) ORDER BY s", "13 ; 93 ; 106", "int"},
	{"SELECT SUM(i) AS s, COUNT(*) AS c FROM R WHERE id > 99", "NULL|0", "int int"},
	{"SELECT g, SUM(i) AS s FROM R WHERE id > 99 GROUP BY g", "", "* int"},
	{"SELECT SUM(5000000000) AS a FROM R", "25000000000", "decimal(38,0)"},
	{"SELECT SUM(CAST(i AS smallint)) * 1.5 AS a FROM (VALUES (1, 5), (2, 8)) R(id, i)", "19.5", "decimal(13,1)"},
	{"SELECT SUM(i) * 1.000000000000000000000000000 AS a, AVG(i) * 1.000000000000000000000000000 AS b, COUNT(*) * 1.000000000000000000000000000 AS c FROM R", "106.00000000000000000000000000|26.00000000000000000000000000|5.00000000000000000000000000", "decimal(38,26) decimal(38,26) decimal(38,26)"},
	{"SELECT SUM(b) * 1.000000000000000000000000000 AS a FROM R", "5000000006.00000000000000000", "decimal(38,17)"},
	{"SELECT id, SUM(i) OVER () * 1.000000000000000000000000000 AS a, COUNT(*) OVER () * 1.000000000000000000000000000 AS c FROM R ORDER BY id", "1|106.00000000000000000000000000|5.00000000000000000000000000 ; 2|106.00000000000000000000000000|5.00000000000000000000000000 ; 3|106.00000000000000000000000000|5.00000000000000000000000000 ; 4|106.00000000000000000000000000|5.00000000000000000000000000 ; 5|106.00000000000000000000000000|5.00000000000000000000000000", "int decimal(38,26) decimal(38,26)"},
	{"SELECT g, SUM(i) * 1.000000000000000000000000000 AS a FROM R GROUP BY g HAVING SUM(i) * 1.000000000000000000000000000 > 20 ORDER BY g", "b|93.00000000000000000000000000", "* decimal(38,26)"},
	{"SELECT SUM(x) AS s FROM (VALUES (CAST(-9223372036854775807 AS bigint) - 1), (CAST(0 AS bigint))) v(x)", "-9223372036854775808", "bigint"},
	{"SELECT SUM(x) AS s FROM (VALUES (CAST(-2147483648 AS int)), (CAST(0 AS int))) v(x)", "-2147483648", "int"},
	{"SELECT AVG(x) AS s FROM (VALUES (CAST(2147483647 AS int)), (CAST(-2147483648 AS int))) v(x)", "0", "int"},
	{"SELECT CHECKSUM_AGG(i) AS c, APPROX_COUNT_DISTINCT(i) AS a FROM R", "-112|4", "int bigint"},
	{"SELECT APPROX_COUNT_DISTINCT(i) + 2147483647 AS a FROM R", "2147483651", "bigint"},
	{"SELECT CHECKSUM_AGG(i) * 1.0 AS c, APPROX_COUNT_DISTINCT(i) * 1.0 AS a FROM R", "-112.0|4.0", "decimal(13,1) decimal(22,1)"},
	{"SELECT g, CHECKSUM_AGG(i) AS c FROM R GROUP BY g ORDER BY g", "a|13 ; b|-99", "* int"},
}

func TestASumAnAvgAndACountOfWholeNumbersAreTypedAndAnsweredAsSQLServerDoes(t *testing.T) {
	for _, c := range aggWholeValues {
		rs, err := queryText(aggWholeSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		var names []string
		for _, col := range rs.Columns() {
			names = append(names, aggTypeName(col.Type))
		}
		got := rowText(collect(t, rs))
		if got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
		want := strings.Fields(c.types)
		for i, n := range names {
			if want[i] != "*" && n != want[i] {
				t.Errorf("%s: column %d is %s, want %s", c.sql, i, n, want[i])
			}
		}
	}
}

func TestSumsAndAveragesOfWholeNumbersAnswerTheSameFromManyGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	errs := make(chan string, 8*len(aggWholeValues))
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range aggWholeValues {
				c := aggWholeValues[(i+g*7)%len(aggWholeValues)]
				rows, err := runToError(aggWholeSQL(c.sql))
				if err != nil || rowText(rows) != c.want {
					errs <- fmt.Sprintf("%s: %v %v", c.sql, rowText(rows), err)
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}
