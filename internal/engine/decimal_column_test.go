// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
)

const decimalColumnRows = "(VALUES (1, CAST(19.99 AS decimal(10,2)), CAST(-2.5 AS decimal(10,3)), 5), (2, CAST(5.01 AS decimal(10,2)), CAST(NULL AS decimal(10,3)), 7), (3, CAST(0.5 AS decimal(10,2)), CAST(7.125 AS decimal(10,3)), 9)) AS v(id, price, mn, n)"

// A decimal keeps its scale through arithmetic, SUM, AVG, MIN, MAX, a VALUES or UNION column and a text beside it; each answer is SQL Server 2022's for the same statement over the same rows.
var decimalColumnCases = []struct{ sql, want string }{
	{"SELECT id, price * 2.00 AS p, CAST(mn AS varchar(10)) AS m, price + 1 AS q, price / 3 AS d, price * price AS e FROM D ORDER BY id", "1|39.9800|-2.500|20.99|6.663333|399.6001 ; 2|10.0200|NULL|6.01|1.670000|25.1001 ; 3|1.0000|7.125|1.50|0.166666|0.2500"},
	{"SELECT SUM(price) AS s, AVG(price) AS a, MIN(price) AS mi, MAX(price) AS ma, COUNT(price) AS c FROM D", "25.50|8.500000|0.50|19.99|3"},
	{"SELECT SUM(mn) AS s, AVG(mn) AS a, MIN(mn) AS mi, MAX(mn) AS ma FROM D", "4.625|2.312500|-2.500|7.125"},
	{"SELECT n % 2 AS g, SUM(price) AS s, AVG(price) AS a, MAX(mn) AS m FROM D GROUP BY n % 2 ORDER BY g", "1|25.50|8.500000|7.125"},
	{"SELECT SUM(price) AS s, AVG(price) AS a, MIN(price) AS mi, MAX(price) AS ma FROM D WHERE id > 99", "NULL|NULL|NULL|NULL"},
	{"SELECT SUM(price * 2) AS a, SUM(price) * 2 AS b, AVG(price * 2) AS c FROM D", "51.00|51.00|17.000000"},
	{"SELECT SUM(1.50 + 2.50) AS a, AVG(1.50 + 2.50) AS b, MIN(1.50) AS c, MAX(2.5) AS d", "4.00|4.000000|1.50|2.5"},
	{"SELECT SUM(x) AS s, AVG(x) AS a FROM (VALUES (0.01), (0.01), (0.00)) v(x)", "0.02|0.006666"},
	{"SELECT AVG(x) AS a FROM (VALUES (CAST(-1 AS decimal(10,2))), (CAST(-1 AS decimal(10,2))), (CAST(0 AS decimal(10,2)))) v(x)", "-0.666666"},
	{"SELECT AVG(x) AS a, SUM(x) AS s, MIN(x) AS m FROM (VALUES (CAST(1 AS decimal(20,8))), (CAST(1 AS decimal(20,8))), (CAST(0.00000001 AS decimal(20,8)))) v(x)", "0.66666667|2.00000001|0.00000001"},
	{"SELECT AVG(x) AS a FROM (VALUES (CAST(2 AS decimal(10,0))), (CAST(1 AS decimal(10,0))), (CAST(1 AS decimal(10,0)))) v(x)", "1.333333"},
	{"SELECT AVG(n) AS a, SUM(n) AS s FROM D", "7|21"},
	{"SELECT SUM(x) AS s FROM (VALUES (CAST(NULL AS decimal(5,2))), (CAST(1.25 AS decimal(5,2))), (CAST(NULL AS decimal(5,2)))) v(x)", "1.25"},
	{"SELECT id FROM D WHERE price > 5 ORDER BY id", "1 ; 2"},
	{"SELECT id FROM D WHERE price BETWEEN 0.5 AND 5.01 ORDER BY id", "2 ; 3"},
	{"SELECT id FROM D WHERE price IN (5.01, 0.5) ORDER BY id", "2 ; 3"},
	{"SELECT id FROM D WHERE price = 19.990 ORDER BY id", "1"},
	{"SELECT DISTINCT price FROM D ORDER BY price DESC", "19.99 ; 5.01 ; 0.50"},
	{"SELECT x FROM (VALUES (2.5), (10.25)) v(x)", "2.50 ; 10.25"},
	{"SELECT x FROM (VALUES (1), (2.5), (3)) v(x)", "1.0 ; 2.5 ; 3.0"},
	{"SELECT x FROM (VALUES (2.5), (NULL), (10.25), (100)) v(x)", "2.50 ; NULL ; 10.25 ; 100.00"},
	{"SELECT x * 2 AS y FROM (VALUES (2.5), (10.25)) v(x)", "5.00 ; 20.50"},
	{"SELECT x FROM (VALUES (2.5), (-10.25), (0.001)) v(x)", "2.500 ; -10.250 ; 0.001"},
	{"SELECT x FROM (VALUES (CAST(2.5 AS decimal(5,1))), (10.25)) v(x)", "2.50 ; 10.25"},
	{"SELECT x FROM (VALUES (1.0), (2)) v(x)", "1.0 ; 2.0"},
	{"SELECT x FROM (VALUES (100000), (2.5)) v(x)", "100000.0 ; 2.5"},
	{"SELECT DISTINCT x FROM (VALUES (2.5), (2.50)) v(x)", "2.50"},
	{"SELECT x, COUNT(*) AS c FROM (VALUES (2.5), (2.50), (3)) v(x) GROUP BY x ORDER BY x", "2.50|2 ; 3.00|1"},
	{"SELECT x, y FROM (VALUES (2.5, 1), (10.25, 22)) v(x, y)", "2.50|1 ; 10.25|22"},
	{"SELECT SUM(x) AS s, AVG(x) AS a, MIN(x) AS m FROM (VALUES (2.5), (10.25)) v(x)", "12.75|6.375000|2.50"},
	{"SELECT x FROM (VALUES (CAST(1 AS int)), (2.5)) v(x)", "1.0 ; 2.5"},
	{"SELECT x FROM (VALUES (2.5), ('1')) v(x)", "2.5 ; 1.0"},
	{"SELECT x FROM (SELECT 2.5 AS x UNION ALL SELECT 10.25) u", "2.50 ; 10.25"},
	{"SELECT x FROM (SELECT 1 AS x UNION ALL SELECT 2.5 UNION ALL SELECT 100) u", "1.0 ; 2.5 ; 100.0"},
	{"SELECT x FROM (SELECT 0.1 AS x UNION ALL SELECT 0.25) u UNION ALL SELECT 1.125", "0.100 ; 0.250 ; 1.125"},
	{"SELECT x FROM (SELECT 2.5 AS x UNION SELECT 2.50) u", "2.50"},
	{"SELECT 2.5 + '1' AS a, '1' + 2.5 AS b, 2.50 + '1.234' AS c, 2.5 * '2' AS d, 2.5 - '1.25' AS e, 10.00 / '3' AS f", "3.5|3.5|3.73|5.00|1.2|3.3333333"},
	{"SELECT CAST(2.5 AS decimal(5,1)) + ' 3 ' AS a, CAST(2.5 AS decimal(5,1)) + '-3.25' AS b, CAST(2.5 AS decimal(5,1)) + '.5' AS c, CAST(2.5 AS decimal(5,1)) + '5.' AS d, CAST(2.5 AS decimal(5,1)) + '+4' AS e", "5.5|-0.8|3.0|7.5|6.5"},
	{"SELECT x + '1' AS a FROM (VALUES (CAST(2.5 AS decimal(5,1)))) v(x)", "3.5"},
	{"SELECT 2.5 + CAST(NULL AS varchar(5)) AS a", "NULL"},
	{"SELECT id, price + n AS a, price * n AS b, mn - price AS c, n / price AS d FROM D ORDER BY id", "1|24.99|99.95|-22.490|0.25012506253 ; 2|12.01|35.07|NULL|1.39720558882 ; 3|9.50|4.50|6.625|18.00000000000"},
}

func TestADecimalKeepsItsScaleAsSQLServerKeepsIt(t *testing.T) {
	for _, c := range decimalColumnCases {
		rs, err := queryText(strings.ReplaceAll(c.sql, "FROM D", "FROM "+decimalColumnRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
