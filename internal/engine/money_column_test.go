// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"regexp"
	"strings"
	"testing"
)

const moneyColumnValues = "(VALUES (1, CAST(19.99 AS money), CAST(-2.5 AS smallmoney), 5), (2, CAST(5.0001 AS money), CAST(NULL AS smallmoney), 7), (3, CAST(0.5 AS money), CAST(7.125 AS smallmoney), 9), (4, CAST(NULL AS money), CAST(1000.5 AS smallmoney), 3)) AS v(id, m, s, n)"

const moneyBigValues = "(VALUES (1, CAST(922337203685477 AS money)), (2, CAST(922337203685477 AS money)), (3, CAST(1 AS money))) AS v(id, m)"

var moneyTable = regexp.MustCompile(`(FROM|JOIN) M AS (\w+)`)

func moneySQL(sql, values string) string {
	i := strings.LastIndex(values, " AS v(")
	cols := values[i+len(" AS v("):]
	cols = strings.TrimSuffix(cols, ")")
	sql = moneyTable.ReplaceAllString(sql, "$1 "+values[:i]+" AS $2("+cols+")")
	return strings.ReplaceAll(sql, "FROM M", "FROM "+values)
}

// A money and a smallmoney keep their four decimals through arithmetic, aggregates, windows, CASE, VALUES and set operations, a text beside one is read as an amount, and CONVERT writes it as SQL Server writes it; each answer is SQL Server 2022's for the same statement over the same rows.
var moneyColumnCases = []struct{ sql, want string }{
	{"SELECT id, m * 2 AS a, m / 3 AS b, m + n AS c, m - n AS d, m % 4 AS e FROM M ORDER BY id", "1|39.9800|6.6633|24.9900|14.9900|3.9900 ; 2|10.0002|1.6667|12.0001|-1.9999|1.0001 ; 3|1.0000|0.1666|9.5000|-8.5000|0.5000 ; 4|NULL|NULL|NULL|NULL|NULL"},
	{"SELECT id, s * 2 AS a, s / 3 AS b, s + n AS c, s - m AS d, s % 4 AS e FROM M ORDER BY id", "1|-5.0000|-0.8333|2.5000|-22.4900|-2.5000 ; 2|NULL|NULL|NULL|NULL|NULL ; 3|14.2500|2.3750|16.1250|6.6250|3.1250 ; 4|2001.0000|333.5000|1003.5000|NULL|0.5000"},
	{"SELECT id, s * s AS a FROM M ORDER BY id", "ERROR Arithmetic overflow error converting expression to data type smallmoney."},
	{"SELECT id, s * s AS a FROM M WHERE id < 4 ORDER BY id", "1|6.2500 ; 2|NULL ; 3|50.7656"},
	{"SELECT id, m * m AS a, n / m AS b, m * s AS c FROM M ORDER BY id", "1|399.6001|0.2501|-49.9750 ; 2|25.0010|1.3999|NULL ; 3|0.2500|18.0000|3.5625 ; 4|NULL|NULL|NULL"},
	{"SELECT id, m * 1.5 AS a, m / 1.5 AS b, m + 1.25 AS c, s * 0.5 AS d FROM M ORDER BY id", "1|29.98500|13.3266666|21.2400|-1.25000 ; 2|7.50015|3.3334000|6.2501|NULL ; 3|0.75000|0.3333333|1.7500|3.56250 ; 4|NULL|NULL|NULL|500.25000"},
	{"SELECT id, m * 1.5e0 AS a, m / 4e0 AS b FROM M ORDER BY id", "1|29.985|4.9975 ; 2|7.50015|1.250025 ; 3|0.75|0.125 ; 4|NULL|NULL"},
	{"SELECT id, -m AS a, -s AS b, ABS(s) AS c, ROUND(m, 1) AS d, FLOOR(m) AS e, CEILING(s) AS f, SIGN(m) AS g FROM M ORDER BY id", "1|-19.9900|2.5000|2.5000|20.0000|19.0000|-2.0000|1.0000 ; 2|-5.0001|NULL|NULL|5.0000|5.0000|NULL|1.0000 ; 3|-0.5000|-7.1250|7.1250|0.5000|0.0000|8.0000|1.0000 ; 4|NULL|-1000.5000|1000.5000|NULL|NULL|1001.0000|NULL"},
	{"SELECT SUM(m) AS a, AVG(m) AS b, MIN(m) AS c, MAX(m) AS d, COUNT(m) AS e FROM M", "25.4901|8.4967|0.5000|19.9900|3"},
	{"SELECT SUM(s) AS a, AVG(s) AS b, MIN(s) AS c, MAX(s) AS d, COUNT(s) AS e FROM M", "1005.1250|335.0416|-2.5000|1000.5000|3"},
	{"SELECT n % 2 AS g, SUM(m) AS a, AVG(m) AS b, MIN(s) AS c, MAX(s) AS d FROM M GROUP BY n % 2 ORDER BY g", "1|25.4901|8.4967|-2.5000|1000.5000"},
	{"SELECT SUM(m) / 3 AS a, AVG(m) * 2 AS b, SUM(s) + SUM(m) AS c FROM M", "8.4967|16.9934|1030.6151"},
	{"SELECT SUM(m) AS a, AVG(m) AS b FROM M WHERE id > 99", "NULL|NULL"},
	{"SELECT SUM(m * 2) AS a, AVG(m + 1) AS b, SUM(s * 2) AS c FROM M", "50.9802|9.4967|2010.2500"},
	{"SELECT SUM(DISTINCT m) AS a, AVG(DISTINCT s) AS b FROM M", "25.4901|335.0416"},
	{"SELECT id, SUM(m) OVER (ORDER BY id) AS a, AVG(s) OVER () AS b, MAX(m) OVER () AS c, MIN(s) OVER (ORDER BY id) AS d FROM M ORDER BY id", "1|19.9900|335.0416|19.9900|-2.5000 ; 2|24.9901|335.0416|19.9900|-2.5000 ; 3|25.4901|335.0416|19.9900|-2.5000 ; 4|25.4901|335.0416|19.9900|-2.5000"},
	{"SELECT id, SUM(s) OVER (ORDER BY id) AS a, AVG(m) OVER (ORDER BY id) AS b FROM M ORDER BY id", "1|-2.5000|19.9900 ; 2|-2.5000|12.4950 ; 3|4.6250|8.4967 ; 4|1005.1250|8.4967"},
	{"SELECT id, CASE WHEN id = 1 THEN m ELSE n END AS a, CASE WHEN id = 1 THEN s ELSE n END AS b, CASE WHEN id < 3 THEN s ELSE m END AS c FROM M ORDER BY id", "1|19.9900|-2.5000|-2.5000 ; 2|7.0000|7.0000|NULL ; 3|9.0000|9.0000|0.5000 ; 4|3.0000|3.0000|NULL"},
	{"SELECT id, CASE WHEN id = 1 THEN m ELSE 2.5 END AS a, CASE WHEN id = 1 THEN m ELSE 2.5e0 END AS b, CASE WHEN id = 1 THEN s ELSE CAST(1 AS bigint) END AS c FROM M ORDER BY id", "1|19.9900|19.99|-2.5000 ; 2|2.5000|2.5|1.0000 ; 3|2.5000|2.5|1.0000 ; 4|2.5000|2.5|1.0000"},
	{"SELECT id, ISNULL(s, 0) AS a, ISNULL(m, 1) AS b, COALESCE(s, m, 3) AS c, ISNULL(s, m) AS d FROM M ORDER BY id", "1|-2.5000|19.9900|-2.5000|-2.5000 ; 2|0.0000|5.0001|5.0001|5.0001 ; 3|7.1250|0.5000|7.1250|7.1250 ; 4|1000.5000|1.0000|1000.5000|1000.5000"},
	{"SELECT id, ISNULL(s, 0) / 3 AS a, COALESCE(m, n) / 3 AS b, NULLIF(m, 5.0001) AS c, IIF(id = 1, m, n) / 3 AS d FROM M ORDER BY id", "1|-0.8333|6.6633|19.9900|6.6633 ; 2|0.0000|1.6667|NULL|2.3333 ; 3|2.3750|0.1666|0.5000|3.0000 ; 4|333.5000|1.0000|NULL|1.0000"},
	{"SELECT id, CAST(m AS int) AS a, CAST(m AS decimal(10,2)) AS b, CAST(s AS bigint) AS c, CAST(m AS float) AS d, CAST(s AS smallmoney) AS e, CAST(m AS smallmoney) AS f FROM M WHERE id < 4 ORDER BY id", "1|20|19.99|-3|19.99|-2.5000|19.9900 ; 2|5|5.00|NULL|5.0001|NULL|5.0001 ; 3|1|0.50|7|0.5|7.1250|0.5000"},
	{"SELECT id, CAST(m AS varchar(20)) AS a, CONVERT(varchar(20), m, 1) AS b, CONVERT(varchar(20), s, 2) AS c, CONVERT(nvarchar(20), s, 1) AS d FROM M ORDER BY id", "1|19.99|19.99|-2.5000|-2.50 ; 2|5.00|5.00|NULL|NULL ; 3|0.50|0.50|7.1250|7.13 ; 4|NULL|NULL|1000.5000|1,000.50"},
	{"SELECT id, CONVERT(char(12), m) AS a, LEN(CAST(m AS varchar(20))) AS b, 'x' + CAST(s AS varchar(20)) AS c FROM M WHERE id < 4 ORDER BY id", "1|       19.99|5|x-2.50 ; 2|        5.00|4|NULL ; 3|        0.50|4|x7.13"},
	{"SELECT id FROM M WHERE m > 5 ORDER BY id", "1 ; 2"},
	{"SELECT id FROM M WHERE m = 0.5 ORDER BY id", "3"},
	{"SELECT id FROM M WHERE m BETWEEN 1 AND 20 ORDER BY id", "1 ; 2"},
	{"SELECT id FROM M WHERE m IN (0.5, 5.0001) ORDER BY id", "2 ; 3"},
	{"SELECT id FROM M WHERE s IS NULL ORDER BY id", "2"},
	{"SELECT id FROM M WHERE m = '19.99' ORDER BY id", "1"},
	{"SELECT id FROM M WHERE m > '$5' ORDER BY id", "1 ; 2"},
	{"SELECT id FROM M WHERE s < '0' ORDER BY id", "1"},
	{"SELECT id FROM M WHERE m = s ORDER BY id", ""},
	{"SELECT id FROM M WHERE m > s ORDER BY id", "1"},
	{"SELECT id FROM M WHERE m * 2 > 30 ORDER BY id", "1"},
	{"SELECT id FROM M WHERE s + m > 5 ORDER BY id", "1 ; 3"},
	{"SELECT id FROM M WHERE m / 3 > 1.6 ORDER BY id", "1 ; 2"},
	{"SELECT DISTINCT m FROM M ORDER BY m DESC", "19.9900 ; 5.0001 ; 0.5000 ; NULL"},
	{"SELECT m, COUNT(*) AS c FROM M GROUP BY m ORDER BY m", "NULL|1 ; 0.5000|1 ; 5.0001|1 ; 19.9900|1"},
	{"SELECT s, COUNT(*) AS c FROM M GROUP BY s ORDER BY s", "NULL|1 ; -2.5000|1 ; 7.1250|1 ; 1000.5000|1"},
	{"SELECT n % 2 AS g, SUM(m) AS t FROM M GROUP BY n % 2 HAVING SUM(m) > 20 ORDER BY g", "1|25.4901"},
	{"SELECT TOP 2 id, m FROM M ORDER BY m DESC", "1|19.9900 ; 2|5.0001"},
	{"SELECT TOP 2 id, s FROM M ORDER BY s", "2|NULL ; 1|-2.5000"},
	{"SELECT id, m * -1 AS a FROM M ORDER BY m * -1", "4|NULL ; 1|-19.9900 ; 2|-5.0001 ; 3|-0.5000"},
	{"SELECT x FROM (VALUES (CAST(1 AS money)), (2), (3.5)) v(x)", "1.0000 ; 2.0000 ; 3.5000"},
	{"SELECT x FROM (VALUES (CAST(1 AS smallmoney)), (CAST(2 AS money))) v(x)", "1.0000 ; 2.0000"},
	{"SELECT x FROM (VALUES (CAST(1 AS money)), (2.5e0)) v(x)", "1 ; 2.5"},
	{"SELECT x FROM (VALUES (CAST(1 AS money)), ('3')) v(x)", "1.0000 ; 3.0000"},
	{"SELECT x FROM (VALUES (CAST(1.5 AS smallmoney)), (2), (CAST(3 AS bigint))) v(x)", "1.5000 ; 2.0000 ; 3.0000"},
	{"SELECT x FROM (VALUES (2), (CAST(1.5 AS smallmoney))) v(x)", "2.0000 ; 1.5000"},
	{"SELECT x FROM (VALUES (CAST(NULL AS money)), (2)) v(x)", "NULL ; 2.0000"},
	{"SELECT x * 2 AS a, x / 3 AS b FROM (VALUES (CAST(10 AS money)), (2)) v(x)", "20.0000|3.3333 ; 4.0000|0.6666"},
	{"SELECT x * 2 AS a, x / 3 AS b FROM (VALUES (2), (CAST(10 AS money))) v(x)", "4.0000|0.6666 ; 20.0000|3.3333"},
	{"SELECT x FROM (SELECT CAST(1.5 AS money) AS x UNION ALL SELECT 2) u", "1.5000 ; 2.0000"},
	{"SELECT x FROM (SELECT CAST(1 AS money) AS x UNION ALL SELECT 2.5) u", "1.0000 ; 2.5000"},
	{"SELECT x FROM (SELECT CAST(1 AS smallmoney) AS x UNION ALL SELECT CAST(2 AS money)) u", "1.0000 ; 2.0000"},
	{"SELECT x FROM (SELECT CAST(1 AS money) AS x UNION SELECT CAST(1 AS smallmoney)) u", "1.0000"},
	{"SELECT x FROM (SELECT CAST(1 AS money) AS x UNION ALL SELECT 2.5e0) u", "1 ; 2.5"},
	{"SELECT x FROM (SELECT CAST(1 AS money) AS x UNION ALL SELECT '3') u", "1.0000 ; 3.0000"},
	{"SELECT x FROM (SELECT CAST(1 AS money) AS x UNION ALL SELECT 'abc') u", "ERROR Cannot convert a char value to money. The char value has incorrect syntax."},
	{"SELECT x FROM (SELECT CAST(1 AS smallmoney) AS x UNION ALL SELECT CAST(5000000000 AS bigint)) u", "ERROR Arithmetic overflow error converting expression to data type smallmoney."},
	{"SELECT x FROM (SELECT CAST(1 AS smallmoney) AS x UNION ALL SELECT 300000) u", "ERROR Arithmetic overflow error for data type smallmoney, value = 300000."},
	{"SELECT x FROM (SELECT CAST(1 AS money) AS x UNION ALL SELECT CAST(1 AS bit)) u", "1.0000 ; 1.0000"},
	{"SELECT x FROM (SELECT CAST(1.5 AS money) AS x INTERSECT SELECT 1.5) u", "1.5000"},
	{"SELECT x FROM (SELECT CAST(1.5 AS money) AS x EXCEPT SELECT CAST(2 AS smallmoney)) u", "1.5000"},
	{"SELECT x / 3 AS a FROM (SELECT CAST(10 AS money) AS x UNION ALL SELECT 2) u", "3.3333 ; 0.6666"},
	{"SELECT m, s FROM M WHERE id < 4 UNION ALL SELECT s, m FROM M WHERE id = 4", "19.9900|-2.5000 ; 5.0001|NULL ; 0.5000|7.1250 ; 1000.5000|NULL"},
	{"SELECT a.id, a.m + b.m AS t, a.s * b.s AS u FROM M AS a JOIN M AS b ON a.id = b.id - 1 ORDER BY a.id", "1|24.9901|NULL ; 2|5.5001|NULL ; 3|NULL|7128.5625"},
	{"SELECT a.id, b.id AS bid FROM M AS a JOIN M AS b ON a.m = b.m ORDER BY a.id", "1|1 ; 2|2 ; 3|3"},
	{"SELECT x FROM (SELECT CAST(1 AS smallmoney) AS x UNION ALL SELECT CAST(300000 AS int)) u", "ERROR Arithmetic overflow error for data type smallmoney, value = 300000."},
	{"SELECT x FROM (SELECT CAST(1 AS smallmoney) AS x UNION ALL SELECT CAST(200000 AS int)) u", "1.0000 ; 200000.0000"},
	{"SELECT x FROM (SELECT CAST(1 AS smallmoney) AS x UNION ALL SELECT '300000') u", "ERROR The conversion from char data type to smallmoney data type resulted in a smallmoney overflow error."},
	{"SELECT x FROM (SELECT CAST(1 AS smallmoney) AS x UNION ALL SELECT 'abc') u", "ERROR Cannot convert char value to smallmoney. The char value has incorrect syntax."},
	{"SELECT x FROM (SELECT CAST(1 AS money) AS x UNION ALL SELECT '$3,000.567') u", "1.0000 ; 3000.5670"},
	{"SELECT x FROM (SELECT '3' AS x UNION ALL SELECT CAST(1 AS money)) u", "3.0000 ; 1.0000"},
	{"SELECT x / 3 AS a FROM (SELECT CAST(1 AS smallmoney) AS x UNION ALL SELECT CAST(2 AS tinyint)) u", "0.3333 ; 0.6666"},
	{"SELECT x / 3 AS a FROM (SELECT CAST(1 AS smallmoney) AS x UNION ALL SELECT CAST(2 AS money)) u", "0.3333 ; 0.6666"},
	{"SELECT id, CASE WHEN id = 1 THEN s ELSE 300000 END AS a FROM M WHERE id < 2", "1|-2.5000"},
	{"SELECT id, CASE WHEN id = 1 THEN s ELSE 300000 END AS a FROM M ORDER BY id", "ERROR Arithmetic overflow error for data type smallmoney, value = 300000."},
	{"SELECT id, CASE WHEN id = 1 THEN s ELSE CAST(300000 AS bigint) END AS a FROM M ORDER BY id", "ERROR Arithmetic overflow error converting expression to data type smallmoney."},
	{"SELECT id, COALESCE(s, 300000) AS a FROM M ORDER BY id", "ERROR Arithmetic overflow error for data type smallmoney, value = 300000."},
	{"SELECT id, COALESCE(s, CAST(300000 AS bigint)) AS a FROM M ORDER BY id", "ERROR Arithmetic overflow error converting expression to data type smallmoney."},
	{"SELECT id, ISNULL(s, 'abc') AS a FROM M ORDER BY id", "ERROR Cannot convert char value to smallmoney. The char value has incorrect syntax."},
	{"SELECT id, CHOOSE(2, m, 7, s) AS a FROM M ORDER BY id", "1|7.0000 ; 2|7.0000 ; 3|7.0000 ; 4|7.0000"},
	{"SELECT a.id, v.x / 3 AS q FROM (VALUES (1)) AS a(id) CROSS JOIN (VALUES (CAST(10 AS money)), (2)) AS v(x) ORDER BY v.x", "1|0.6666 ; 1|3.3333"},
	{"SELECT a.id, v.x / 3 AS q FROM (VALUES (1)) AS a(id) CROSS JOIN (VALUES (CAST(10 AS smallmoney)), (2), (3.5)) AS v(x) ORDER BY v.x", "1|0.666666 ; 1|1.166666 ; 1|3.333333"},
	{"SELECT a.id, v.x / 3 AS q FROM (VALUES (1)) AS a(id) CROSS JOIN (VALUES (CAST(10 AS money)), (2.5e0)) AS v(x) ORDER BY v.x", "1|0.8333333333333334 ; 1|3.3333333333333335"},
	{"SELECT a.id, v.x FROM (VALUES (1)) AS a(id) CROSS JOIN (VALUES (CAST(1 AS smallmoney)), (300000)) AS v(x)", "ERROR Arithmetic overflow error for data type smallmoney, value = 300000."},
	{"SELECT q.id, q.t * 2 AS d FROM (SELECT id, m + 1 AS t FROM M) q ORDER BY q.id", "1|41.9800 ; 2|12.0002 ; 3|3.0000 ; 4|NULL"},
	{"SELECT id, m + (SELECT MAX(s) FROM M) AS a FROM M WHERE id < 3 ORDER BY id", "1|1020.4900 ; 2|1005.5001"},
}

// A sum that does not fit a money is Msg 8115.
var moneyOverflowCases = []struct{ sql, want string }{
	{"SELECT SUM(m) AS a FROM M", "ERROR Arithmetic overflow error converting expression to data type money."},
	{"SELECT AVG(m) AS a FROM M", "ERROR Arithmetic overflow error converting expression to data type money."},
	{"SELECT SUM(m) AS a FROM M WHERE id <> 2", "ERROR Arithmetic overflow error converting expression to data type money."},
	{"SELECT m + m AS a FROM M WHERE id = 1", "ERROR Arithmetic overflow error converting expression to data type money."},
	{"SELECT MIN(m) AS a, MAX(m) AS b FROM M", "1.0000|922337203685477.0000"},
}

func TestAMoneyKeepsItsFourDecimalsAsSQLServerKeepsThem(t *testing.T) {
	for _, c := range moneyColumnCases {
		rs, err := queryText(moneySQL(c.sql, moneyColumnValues))
		got := ""
		if err != nil {
			got = "ERROR " + err.Error()
		} else {
			got = rowText(collect(t, rs))
		}
		if got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAMoneySumPastTheTypeIsMsg8115(t *testing.T) {
	for _, c := range moneyOverflowCases {
		rs, err := queryText(moneySQL(c.sql, moneyBigValues))
		got := ""
		if err != nil {
			got = "ERROR " + err.Error()
		} else {
			got = rowText(collect(t, rs))
		}
		if got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
