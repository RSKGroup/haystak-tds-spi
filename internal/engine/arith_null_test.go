// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// With ARITHABORT OFF and ANSI_WARNINGS OFF a divide by zero and an arithmetic overflow are NULL, not an error (1507). Each answer is SQL Server 2022's for the rows of W and A7.
var arithNullSetup = []string{
	"CREATE TABLE W (Id INT, t VARCHAR(10))",
	"INSERT INTO W (Id, t) VALUES (1, '10'), (2, '20'), (3, 'x'), (4, '40'), (5, '50'), (6, '60'), (7, '70'), (8, '80')",
	"CREATE VIEW vArith AS SELECT Id, 10/(Id-3) AS q FROM W",
	"CREATE TABLE A7 (Id INT, i INT, ti TINYINT, si SMALLINT, bg BIGINT, d DECIMAL(9,2), f FLOAT, s VARCHAR(20))",
	"INSERT INTO A7 (Id, i, ti, si, bg, d, f, s) VALUES (1, 10, 0, 0, 0, 0.00, 0.0, '0')",
	"INSERT INTO A7 (Id, i, ti, si, bg, d, f, s) VALUES (2, 2147483647, 255, 32767, 9223372036854775807, 9999999.99, 1e300, '2147483648')",
	"INSERT INTO A7 (Id, i, ti, si, bg, d, f, s) VALUES (3, 5, 5, 5, 5, 5.00, 5.0, '5')",
	"INSERT INTO A7 (Id, i, ti, si, bg, d, f, s) VALUES (4, -2147483648, 1, -32768, -9223372036854775807, -9999999.99, -1e300, 'x')",
	"INSERT INTO A7 (Id, i, ti, si, bg, d, f, s) VALUES (5, NULL, NULL, NULL, NULL, NULL, NULL, NULL)",
}

const arithOff = "SET ARITHABORT OFF; SET ANSI_WARNINGS OFF; "

var arithNullCases = []struct{ sql, want string }{
	{`SELECT Id, q FROM vArith ORDER BY Id`, "1|-5 ; 2|-10 ; 3|NULL ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2"},
	{`SELECT Id FROM vArith WHERE q IS NULL`, "3"},
	{`SELECT Id, 10/(Id-3) FROM W`, "1|-5 ; 2|-10 ; 3|NULL ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2"},
	{`SELECT 1/0`, "NULL"},
	{`SELECT 1.0/0`, "NULL"},
	{`SELECT 1e0/0`, "NULL"},
	{`SELECT 5 % 0`, "NULL"},
	{`SELECT CAST(5 AS bigint)/0`, "NULL"},
	{`SELECT CAST(5 AS tinyint)/0`, "NULL"},
	{`SELECT CAST(5 AS decimal(9,2))/0`, "NULL"},
	{`SELECT CAST(5 AS money)/0`, "NULL"},
	{`SELECT 5 % CAST(0 AS bigint)`, "NULL"},
	{`SELECT i / ti FROM A7`, "NULL ; 8421504 ; 1 ; -2147483648 ; NULL"},
	{`SELECT Id, i / ti FROM A7`, "1|NULL ; 2|8421504 ; 3|1 ; 4|-2147483648 ; 5|NULL"},
	{`SELECT Id, bg / bg FROM A7`, "1|NULL ; 2|1 ; 3|1 ; 4|1 ; 5|NULL"},
	{`SELECT Id, f / f FROM A7`, "1|NULL ; 2|1 ; 3|1 ; 4|1 ; 5|NULL"},
	{`SELECT Id, i % ti FROM A7`, "1|NULL ; 2|127 ; 3|0 ; 4|0 ; 5|NULL"},
	{`SELECT 2147483647 + 1`, "NULL"},
	{`SELECT CAST(2147483647 AS int) * 2`, "NULL"},
	{`SELECT CAST(255 AS tinyint) + 1`, "256"},
	{`SELECT CAST(32767 AS smallint) + 1`, "32768"},
	{`SELECT CAST(9223372036854775807 AS bigint) + 1`, "NULL"},
	{`SELECT -(-2147483647 - 1)`, "NULL"},
	{`SELECT ABS(-2147483647 - 1)`, "NULL"},
	{`SELECT Id, i + 1 FROM A7`, "1|11 ; 2|NULL ; 3|6 ; 4|-2147483647 ; 5|NULL"},
	{`SELECT Id, i * 2 FROM A7`, "1|20 ; 2|NULL ; 3|10 ; 4|NULL ; 5|NULL"},
	{`SELECT Id, ti + 1 FROM A7`, "1|1 ; 2|256 ; 3|6 ; 4|2 ; 5|NULL"},
	{`SELECT Id, si + 1 FROM A7`, "1|1 ; 2|32768 ; 3|6 ; 4|-32767 ; 5|NULL"},
	{`SELECT Id, bg + 1 FROM A7`, "1|1 ; 2|NULL ; 3|6 ; 4|-9223372036854775806 ; 5|NULL"},
	{`SELECT Id, d * d FROM A7`, "1|0.0000 ; 2|99999999800000.0001 ; 3|25.0000 ; 4|99999999800000.0001 ; 5|NULL"},
	{`SELECT Id, d * 1000 FROM A7`, "1|0.00 ; 2|9999999990.00 ; 3|5000.00 ; 4|-9999999990.00 ; 5|NULL"},
	{`SELECT Id, f * f FROM A7`, "1|0 ; 2|NULL ; 3|25 ; 4|NULL ; 5|NULL"},
	{`SELECT Id, ti * 2 FROM A7`, "1|0 ; 2|510 ; 3|10 ; 4|2 ; 5|NULL"},
	{`SELECT Id, -i FROM A7`, "1|-10 ; 2|-2147483647 ; 3|-5 ; 4|NULL ; 5|NULL"},
	{`SELECT Id, ABS(i) FROM A7`, "1|10 ; 2|2147483647 ; 3|5 ; 4|NULL ; 5|NULL"},
	{`SELECT Id, -bg FROM A7`, "1|0 ; 2|-9223372036854775807 ; 3|-5 ; 4|9223372036854775807 ; 5|NULL"},
	{`SELECT CAST(300 AS tinyint)`, "NULL"},
	{`SELECT CAST(100000 AS smallint)`, "NULL"},
	{`SELECT CAST(1e10 AS int)`, "NULL"},
	{`SELECT CAST(1e30 AS bigint)`, "NULL"},
	{`SELECT CAST(123456 AS decimal(5,2))`, "NULL"},
	{`SELECT CAST(99999999999 AS int)`, "NULL"},
	{`SELECT CAST('99999999999' AS int)`, "NULL"},
	{`SELECT CAST(1000 AS varchar(2))`, "*"},
	{`SELECT CONVERT(tinyint, -1)`, "NULL"},
	{`SELECT Id, CAST(i AS smallint) FROM A7`, "1|10 ; 2|NULL ; 3|5 ; 4|NULL ; 5|NULL"},
	{`SELECT Id, CAST(bg AS int) FROM A7`, "1|0 ; 2|NULL ; 3|5 ; 4|NULL ; 5|NULL"},
	{`SELECT Id, CAST(d AS decimal(4,2)) FROM A7`, "1|0.00 ; 2|NULL ; 3|5.00 ; 4|NULL ; 5|NULL"},
	{`SELECT Id, CAST(f AS int) FROM A7`, "1|0 ; 2|NULL ; 3|5 ; 4|NULL ; 5|NULL"},
	{`SELECT Id, CAST(s AS int) FROM A7`, "1|0 ; 2|NULL ; 3|5 !! 245 Conversion failed when converting the varchar value 'x' to data type int."},
	{`SELECT Id, CAST(i AS tinyint) FROM A7`, "1|10 ; 2|NULL ; 3|5 ; 4|NULL ; 5|NULL"},
	{`SELECT Id, CAST(i AS varchar(3)) FROM A7`, "1|10 ; 2|* ; 3|5 ; 4|* ; 5|NULL"},
	{`SELECT Id, CONVERT(int, f) FROM A7`, "1|0 ; 2|NULL ; 3|5 ; 4|NULL ; 5|NULL"},
	{`SELECT POWER(CAST(10 AS int), 20)`, "NULL"},
	{`SELECT POWER(2, 100)`, "NULL"},
	{`SELECT SQRT(-1)`, "NULL"},
	{`SELECT LOG(-1)`, "NULL"},
	{`SELECT LOG(0)`, "NULL"},
	{`SELECT ASIN(2)`, "NULL"},
	{`SELECT EXP(1000)`, "NULL"},
	{`SELECT ACOS(2)`, "NULL"},
	{`SELECT Id, SQRT(i) FROM A7`, "1|3.1622776601683795 ; 2|46340.950001051984 ; 3|2.23606797749979 ; 4|NULL ; 5|NULL"},
	{`SELECT Id, LOG(i) FROM A7`, "1|2.302585092994046 ; 2|21.487562596892644 ; 3|1.6094379124341003 ; 4|NULL ; 5|NULL"},
	{`SELECT SUM(i) FROM A7`, "NULL"},
	{`SELECT SUM(CAST(i AS int)) FROM A7 WHERE Id IN (2, 3)`, "NULL"},
	{`SELECT AVG(i) FROM A7 WHERE Id IN (2, 3)`, "NULL"},
	{`SELECT SUM(ti) FROM A7`, "261"},
	{`SELECT SUM(si) FROM A7`, "4"},
	{`SELECT SUM(si) FROM A7 WHERE Id IN (2, 2)`, "32767"},
	{`SELECT SUM(bg) FROM A7`, "NULL"},
	{`SELECT SUM(bg) FROM A7 WHERE Id IN (2, 3)`, "NULL"},
	{`SELECT AVG(bg) FROM A7 WHERE Id IN (2, 3)`, "NULL"},
	{`SELECT SUM(d) FROM A7`, "5.00"},
	{`SELECT SUM(d * d) FROM A7`, "199999999600025.0002"},
	{`SELECT SUM(i * 2) FROM A7`, "30"},
	{`SELECT SUM(i) OVER () FROM A7 WHERE Id IN (2, 3)`, "NULL ; NULL"},
	{`SELECT Id, SUM(i) OVER (ORDER BY Id) FROM A7`, "1|10 ; 2|NULL ; 3|NULL ; 4|NULL ; 5|NULL"},
	{`SELECT COUNT(*) FROM A7 WHERE 10/(Id-3) > 1`, "2"},
	{`SELECT Id FROM W WHERE 10/(Id-3) > 1`, "4 ; 5 ; 6 ; 7 ; 8"},
	{`SELECT Id FROM W WHERE 10/(Id-3) IS NULL`, "3"},
	{`SELECT Id FROM W ORDER BY 10/(Id-3), Id`, "3 ; 2 ; 1 ; 7 ; 8 ; 6 ; 5 ; 4"},
	{`SELECT Id FROM W ORDER BY 10/(Id-3) DESC, Id`, "4 ; 5 ; 6 ; 7 ; 8 ; 1 ; 2 ; 3"},
	{`SELECT 10/(Id-3) AS q, COUNT(*) FROM W GROUP BY 10/(Id-3) ORDER BY q`, "NULL|1 ; -10|1 ; -5|1 ; 2|2 ; 3|1 ; 5|1 ; 10|1"},
	{`SELECT Id, ISNULL(10/(Id-3), -1) FROM W`, "1|-5 ; 2|-10 ; 3|-1 ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2"},
	{`SELECT Id, COALESCE(10/(Id-3), -1) FROM W`, "1|-5 ; 2|-10 ; 3|-1 ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2"},
	{`SELECT Id, CASE WHEN 10/(Id-3) > 1 THEN 'y' ELSE 'n' END FROM W`, "1|n ; 2|n ; 3|n ; 4|y ; 5|y ; 6|y ; 7|y ; 8|y"},
	{`SELECT Id, CASE 10/(Id-3) WHEN 10 THEN 'y' ELSE 'n' END FROM W`, "1|n ; 2|n ; 3|n ; 4|y ; 5|n ; 6|n ; 7|n ; 8|n"},
	{`SELECT Id, IIF(10/(Id-3) IS NULL, 'null', 'val') FROM W`, "1|val ; 2|val ; 3|null ; 4|val ; 5|val ; 6|val ; 7|val ; 8|val"},
	{`SELECT Id, NULLIF(10/(Id-3), 1) FROM W`, "1|-5 ; 2|-10 ; 3|NULL ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2"},
	{`SELECT Id, 10/(Id-3) + 5 FROM W`, "1|0 ; 2|-5 ; 3|NULL ; 4|15 ; 5|10 ; 6|8 ; 7|7 ; 8|7"},
	{`SELECT Id, (10/(Id-3)) * (10/(Id-3)) FROM W`, "1|25 ; 2|100 ; 3|NULL ; 4|100 ; 5|25 ; 6|9 ; 7|4 ; 8|4"},
	{`SELECT Id, CAST(10/(Id-3) AS varchar(5)) FROM W`, "1|-5 ; 2|-10 ; 3|NULL ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2"},
	{`SELECT Id, ABS(10/(Id-3)) FROM W`, "1|5 ; 2|10 ; 3|NULL ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2"},
	{`SELECT Id, 10/(Id-3) FROM W WHERE Id IN (2, 3, 4)`, "2|-10 ; 3|NULL ; 4|10"},
	{`SELECT TOP 2 Id, 10/(Id-3) FROM W ORDER BY Id`, "1|-5 ; 2|-10"},
	{`SELECT Id, (SELECT 10/(Id-3)) FROM W`, "1|-5 ; 2|-10 ; 3|NULL ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2"},
	{`SELECT Id, x FROM (SELECT Id, 10/(Id-3) AS x FROM W) v`, "1|-5 ; 2|-10 ; 3|NULL ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2"},
	{`SELECT Id, x FROM (SELECT Id, 10/(Id-3) AS x FROM W) v WHERE x IS NULL`, "3|NULL"},
	{`SELECT SUM(10/(Id-3)) FROM W`, "7"},
	{`SELECT AVG(10/(Id-3)) FROM W`, "1"},
	{`SELECT MAX(10/(Id-3)), MIN(10/(Id-3)), COUNT(10/(Id-3)) FROM W`, "10|-10|7"},
	{`SELECT COUNT(*) FROM W GROUP BY Id HAVING 10/(Id-3) > 1`, "1 ; 1 ; 1 ; 1 ; 1"},
	{`SELECT Id, ROW_NUMBER() OVER (ORDER BY 10/(Id-3), Id) FROM W ORDER BY Id`, "1|3 ; 2|2 ; 3|1 ; 4|8 ; 5|7 ; 6|6 ; 7|4 ; 8|5"},
	{`WITH c AS (SELECT Id, 10/(Id-3) AS x FROM W) SELECT Id, x FROM c`, "1|-5 ; 2|-10 ; 3|NULL ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2"},
	{`SELECT Id, 10/(Id-3) FROM W UNION ALL SELECT Id, 5 FROM W WHERE Id = 1`, "1|-5 ; 2|-10 ; 3|NULL ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2 ; 1|5"},
	{`SELECT a.Id, b.Id FROM W a JOIN W b ON 10/(a.Id-3) = b.Id WHERE a.Id < 5`, ""},
	{`SELECT 5 / 0 + 1`, "NULL"},
	{`SELECT ISNULL(1/0, 7)`, "7"},
	{`SELECT COALESCE(1/0, 7)`, "7"},
	{`SELECT CASE WHEN 1/0 > 1 THEN 'y' ELSE 'n' END`, "n"},
	{`SELECT CHOOSE(2, 1/0, 5)`, "5"},
	{`SELECT 1/0, 2/0, 3`, "NULL|NULL|3"},
	{`SELECT DATEDIFF(day, '1900-01-01', '2020-01-01') + CAST(2147483647 AS int)`, "NULL"},
	{`SELECT Id, i / CAST(0 AS int) FROM A7`, "1|NULL ; 2|NULL ; 3|NULL ; 4|NULL ; 5|NULL"},
	{`SELECT Id, CAST(s AS int) + 1 FROM A7 WHERE Id IN (1, 3)`, "1|1 ; 3|6"},
	{`SELECT Id, s + 1 FROM A7 WHERE Id = 4`, "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{`SELECT Id, s * 2 FROM A7 WHERE Id = 2`, "2|NULL"},
	{`SELECT -CAST(-9223372036854775807 - 1 AS bigint)`, "NULL"},
	{`SELECT CAST('500' AS tinyint)`, "NULL"},
	{`SELECT CAST('99999' AS smallint)`, "NULL"},
	{`SELECT CAST('5' AS tinyint), CAST('500' AS tinyint)`, "5|NULL"},
	{`SELECT Id, CAST(s AS smallint) FROM A7 WHERE Id IN (1, 2, 3)`, "1|0 ; 2|NULL ; 3|5"},
	{`SELECT Id, CAST(s AS tinyint) FROM A7 WHERE Id IN (1, 2, 3)`, "1|0 ; 2|NULL ; 3|5"},
	{`SELECT CAST('999999999999999999999' AS decimal(5,2))`, "NULL"},
	{`SELECT CAST(1e30 AS money)`, "NULL"},
	{`SELECT CAST('9999999999999' AS smallmoney)`, "294 The conversion from char data type to smallmoney data type resulted in a smallmoney overflow error."},
	{`SELECT SUM(i) + 1 FROM A7`, "NULL"},
	{`SELECT COUNT(*) FROM A7 HAVING SUM(i) IS NULL`, "5"},
	{`SELECT COUNT(*) FROM A7 HAVING SUM(i) > 1`, ""},
	{`SELECT SUM(x) FROM (VALUES (1.5e308), (1.5e308)) v(x)`, "NULL"},
	{`SELECT SUM(x) OVER () FROM (VALUES (1.5e308), (1.5e308)) v(x)`, "NULL ; NULL"},
	{`SELECT AVG(x) FROM (VALUES (1.5e308), (1.5e308)) v(x)`, "NULL"},
	{`SELECT SUM(x) FROM (VALUES (CAST(9e37 AS decimal(38,0))), (CAST(9e37 AS decimal(38,0)))) v(x)`, "NULL"},
	{`SELECT SUM(x) OVER () FROM (VALUES (CAST(9e37 AS decimal(38,0))), (CAST(9e37 AS decimal(38,0)))) v(x)`, "NULL ; NULL"},
	{`SELECT Id, SUM(i) OVER (ORDER BY Id ROWS BETWEEN UNBOUNDED PRECEDING AND UNBOUNDED FOLLOWING) FROM A7 ORDER BY Id`, "1|NULL ; 2|NULL ; 3|NULL ; 4|NULL ; 5|NULL"},
	{`SELECT Id, SUM(i) OVER (ORDER BY Id ROWS BETWEEN 1 PRECEDING AND 1 FOLLOWING) FROM A7 ORDER BY Id`, "1|NULL ; 2|NULL ; 3|NULL ; 4|-2147483643 ; 5|-2147483648"},
	{`SELECT Id, SUM(i) OVER (ORDER BY Id RANGE BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) FROM A7 ORDER BY Id`, "1|10 ; 2|NULL ; 3|NULL ; 4|NULL ; 5|NULL"},
	{`SELECT Id, SUM(CAST(i AS bigint)) OVER (ORDER BY Id) FROM A7 ORDER BY Id`, "1|10 ; 2|2147483657 ; 3|2147483662 ; 4|14 ; 5|14"},
	{`SELECT Id, SUM(bg) OVER (ORDER BY Id) FROM A7 ORDER BY Id`, "1|0 ; 2|9223372036854775807 ; 3|NULL ; 4|NULL ; 5|NULL"},
	{`SELECT Id, SUM(bg) OVER (ORDER BY Id ROWS BETWEEN 1 PRECEDING AND CURRENT ROW) FROM A7 ORDER BY Id`, "1|0 ; 2|9223372036854775807 ; 3|NULL ; 4|-9223372036854775802 ; 5|-9223372036854775807"},
	{`SELECT Id, SUM(i) OVER (PARTITION BY Id % 2) FROM A7 ORDER BY Id`, "1|15 ; 2|-1 ; 3|15 ; 4|-1 ; 5|15"},
	{`SELECT Id, SUM(i) OVER (PARTITION BY CASE WHEN Id IN (2, 3) THEN 0 ELSE Id END) FROM A7 ORDER BY Id`, "1|10 ; 2|NULL ; 3|NULL ; 4|-2147483648 ; 5|NULL"},
	{`SELECT Id, COUNT(*) OVER (ORDER BY Id), SUM(i) OVER (ORDER BY Id) FROM A7 ORDER BY Id`, "1|1|10 ; 2|2|NULL ; 3|3|NULL ; 4|4|NULL ; 5|5|NULL"},
	{`SELECT x, SUM(x) OVER (ORDER BY x ROWS BETWEEN CURRENT ROW AND UNBOUNDED FOLLOWING) FROM (VALUES (1.5e308),(1e308),(1)) v(x) ORDER BY x`, "1|NULL ; 1e+308|NULL ; 1.5e+308|1.5e+308"},
	{`SELECT x, AVG(x) OVER (ORDER BY x ROWS BETWEEN CURRENT ROW AND UNBOUNDED FOLLOWING) FROM (VALUES (1.5e308),(1e308),(1)) v(x) ORDER BY x`, "1|NULL ; 1e+308|NULL ; 1.5e+308|1.5e+308"},
	{`SELECT x, SUM(x) OVER (ORDER BY x ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) FROM (VALUES (1.5e308),(1e308),(1)) v(x) ORDER BY x`, "1|1 ; 1e+308|1e+308 ; 1.5e+308|NULL"},
	{`SET ARITHABORT ON; SELECT 1/0`, "8134 Divide by zero error encountered."},
	{`SET ANSI_WARNINGS ON; SELECT 1/0`, "8134 Divide by zero error encountered."},
	{`SET ARITHABORT ON; SET ARITHABORT OFF; SELECT 1/0`, "NULL"},
	{`SET ARITHABORT, ANSI_WARNINGS ON; SELECT 1/0`, "8134 Divide by zero error encountered."},
	{`SELECT CAST('x' AS int)`, "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{`SELECT CAST('x' AS float)`, "8114 Error converting data type varchar to float."},
	{`SELECT CAST('2020-13-45' AS datetime)`, "NULL"},
	{`SELECT (SELECT Id FROM W)`, "512 Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."},
	{`SELECT 1 + 'x'`, "245 Conversion failed when converting the varchar value 'x' to data type int."},
	{`SELECT CAST('1e999' AS float)`, "NULL"},
	{`SELECT CAST('9999999999999999999999' AS bigint)`, "NULL"},
	{`SELECT CAST(CAST(300 AS int) AS tinyint)`, "NULL"},
	{`SELECT TRY_CAST(300 AS tinyint), TRY_CONVERT(int, 1e10)`, "NULL|NULL"},
	{`DECLARE @x int = 0; SELECT 10/@x`, "NULL"},
	{`DECLARE @r int; SET @r = 10/0; SELECT @r`, "NULL"},
	{`DECLARE @r int = 2147483647; SET @r = @r + 1; SELECT @r`, "NULL"},
	{`DECLARE @r int = 5; SET @r = @r / 0; SELECT @r`, "NULL"},
	{`IF 1/0 IS NULL SELECT 'null' ELSE SELECT 'val'`, "null"},
	{`IF 1 = 1 BEGIN SELECT 10/0 END`, "NULL"},
	{`IF 1 = 1 BEGIN SET ARITHABORT ON END; SELECT 1/0`, "8134 Divide by zero error encountered."},
	{`DECLARE @i int = 0; WHILE @i < 1 BEGIN SET @i = @i + 1 END; SELECT 10/(@i - 1)`, "NULL"},
	{`CREATE TABLE #t (a int); INSERT INTO #t SELECT 1/0; INSERT INTO #t VALUES (1/0); INSERT INTO #t VALUES (5); SELECT a FROM #t ORDER BY a`, "NULL ; NULL ; 5"},
	{`SELECT x FROM (VALUES (1), (0)) v(x) WHERE 10/x > 1`, "1"},
	{`SELECT 10/x FROM (VALUES (1), (0)) v(x)`, "10 ; NULL"},
	{`SELECT Id, 10/(Id-3) FROM W WHERE Id IN (1,2)`, "1|-5 ; 2|-10"},
	{`SELECT Id, 1/0 FROM W WHERE Id IN (1,2)`, "1|NULL ; 2|NULL"},
	{`SELECT Id FROM W WHERE Id = 1/0`, ""},
	{`SELECT Id FROM W WHERE Id IN (1/0, 2)`, "2"},
	{`SELECT Id FROM W WHERE Id BETWEEN 1/0 AND 3`, ""},
	{`SELECT Id FROM W WHERE 1/0 IS NULL`, "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 8"},
	{`SELECT Id FROM W WHERE NOT (10/(Id-3) > 1)`, "1 ; 2"},
	{`SELECT Id FROM W WHERE 10/(Id-3) > 1 OR Id = 3`, "3 ; 4 ; 5 ; 6 ; 7 ; 8"},
	{`SELECT Id FROM W WHERE EXISTS (SELECT 1 WHERE 1/0 IS NULL)`, "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 8"},
	{`SELECT Id FROM W WHERE Id IN (SELECT 10/(Id-3) FROM W)`, "2 ; 3 ; 5"},
	{`SELECT Id, STRING_AGG(CAST(10/(Id-3) AS varchar(5)), ',') FROM W GROUP BY Id`, "1|-5 ; 2|-10 ; 3|NULL ; 4|10 ; 5|5 ; 6|3 ; 7|2 ; 8|2"},
	{`SELECT Id, LAG(10/(Id-3)) OVER (ORDER BY Id) FROM W`, "1|NULL ; 2|-5 ; 3|-10 ; 4|NULL ; 5|10 ; 6|5 ; 7|3 ; 8|2"},
	{`SELECT Id, SUM(10/(Id-3)) OVER (ORDER BY Id) FROM W`, "1|-5 ; 2|-15 ; 3|-15 ; 4|-5 ; 5|0 ; 6|3 ; 7|5 ; 8|7"},
	{`SELECT Id, i + 1 FROM A7 ORDER BY Id`, "1|11 ; 2|NULL ; 3|6 ; 4|-2147483647 ; 5|NULL"},
	{`SELECT SUM(CAST(i AS bigint)) FROM A7`, "14"},
	{`SELECT SUM(i) FROM A7 WHERE Id IN (1, 3, 4)`, "-2147483633"},
	{`SELECT Id % 2, SUM(i) FROM A7 GROUP BY Id % 2 ORDER BY 1`, "0|-1 ; 1|15"},
	{`SELECT Id % 2, SUM(i) FROM A7 GROUP BY Id % 2 HAVING SUM(i) IS NULL`, ""},
	{`SELECT COUNT(*), SUM(i), AVG(bg) FROM A7`, "5|NULL|NULL"},
	{`SELECT Id, SUM(i) OVER (PARTITION BY Id % 2 ORDER BY Id) FROM A7 ORDER BY Id`, "1|10 ; 2|2147483647 ; 3|15 ; 4|-1 ; 5|15"},
	{`SELECT Id, SUM(i) OVER (ORDER BY Id ROWS BETWEEN 1 PRECEDING AND CURRENT ROW) FROM A7`, "1|10 ; 2|NULL ; 3|NULL ; 4|-2147483643 ; 5|-2147483648"},
	{`SELECT Id, AVG(i) OVER (ORDER BY Id) FROM A7`, "1|10 ; 2|NULL ; 3|NULL ; 4|NULL ; 5|NULL"},
	{`SELECT Id, SUM(i) OVER (ORDER BY Id DESC) FROM A7 ORDER BY Id`, "1|14 ; 2|4 ; 3|-2147483643 ; 4|-2147483648 ; 5|NULL"},
	{`SELECT CAST('abc' AS datetime)`, "241 Conversion failed when converting date and/or time from character string."},
	{`SELECT CAST('2020-02-30' AS date)`, "241 Conversion failed when converting date and/or time from character string."},
	{`SELECT CAST('2020-13-45' AS datetime2)`, "241 Conversion failed when converting date and/or time from character string."},
	{`SELECT CAST('12345678901234567890' AS money)`, "NULL"},
	{`SELECT CAST(1e20 AS smallmoney)`, "NULL"},
	{`SELECT CAST(1e20 AS money)`, "NULL"},
	{`SELECT CAST(10 AS decimal(2,0)) * CAST(10 AS decimal(2,0)) * CAST(1e20 AS decimal(38,0)) * CAST(1e20 AS decimal(38,0))`, "NULL"},
	{`SELECT REPLICATE('a', -1), REPLICATE('a', 3)`, "NULL|aaa"},
	{`SELECT CAST(5 AS int) / CAST(0 AS decimal(5,2))`, "NULL"},
	{`SELECT CAST(5 AS float) / 0.0`, "NULL"},
	{`SELECT 5 / NULLIF(0, 0)`, "NULL"},
	{`SELECT CAST(-2147483648 AS int) / -1`, "NULL"},
	{`SELECT Id FROM W WHERE Id < 3 UNION ALL SELECT 1/0`, "1 ; 2 ; NULL"},
	{`SELECT Id FROM W WHERE Id < 3 EXCEPT SELECT 1/0`, "1 ; 2"},
	{`SELECT DATEADD(day, 1/0, '2020-01-01')`, "NULL"},
	{`SELECT DATEDIFF(day, '2020-01-01', 1/0)`, "NULL"},
	{`SELECT 'a' + CAST(1/0 AS varchar(3))`, "NULL"},
	{`SELECT CONCAT('a', 1/0, 'b')`, "ab"},
	{`SELECT CAST(1/0 AS varchar(3)) + 'a'`, "NULL"},
	{`SELECT Id FROM W GROUP BY Id HAVING 10/(Id-3) IS NULL`, "3"},
	{`SELECT Id FROM W WHERE Id > 1 AND 10/(Id-3) > 1`, "4 ; 5 ; 6 ; 7 ; 8"},
	{`SELECT Id FROM W WHERE 10/(Id-3) > 1 AND Id > 1`, "4 ; 5 ; 6 ; 7 ; 8"},
	{`SELECT Id FROM W WHERE Id LIKE CAST(10/(Id-3) AS varchar(5)) + '%'`, "5"},
}

var arithGuardCases = []struct{ sql, want string }{
	{"SELECT COUNT(*) FROM vArith WHERE q IS NULL", "8134 Divide by zero error encountered."},
	{"SELECT 1/0", "8134 Divide by zero error encountered."},
	{"SELECT Id, 10/(Id-3) FROM W", "1|-5 ; 2|-10 !! 8134 Divide by zero error encountered."},
	{"SELECT 2147483647 + 1", "8115 Arithmetic overflow error converting expression to data type int."},
	{"SELECT SUM(i) FROM A7", "8115 Arithmetic overflow error converting expression to data type int."},
	{`SET ARITHABORT OFF; SELECT 1/0`, "8134 Divide by zero error encountered."},
	{`SET ANSI_WARNINGS OFF; SELECT 1/0`, "NULL"},
	{`SET ARITHABORT ON; SET ANSI_WARNINGS OFF; SELECT 1/0`, "8134 Divide by zero error encountered."},
	{`SET ARITHABORT OFF; SET ANSI_WARNINGS ON; SELECT 1/0`, "8134 Divide by zero error encountered."},
	{`SET ANSI_WARNINGS OFF; SET ARITHABORT OFF; SELECT 1/0`, "NULL"},
	{`set arithabort off; set ansi_warnings off; select 1/0`, "NULL"},
	{`SET ARITHABORT OFF;SET ANSI_WARNINGS OFF;SELECT 1/0`, "NULL"},
	{`SET ARITHABORT, ANSI_WARNINGS OFF; SELECT 1/0`, "NULL"},
	{`SET ANSI_WARNINGS ON; SET ARITHABORT OFF; SELECT 1/0`, "8134 Divide by zero error encountered."},
	{`SET ANSI_WARNINGS OFF; SET ARITHABORT OFF; SET ANSI_WARNINGS ON; SELECT 1/0`, "8134 Divide by zero error encountered."},
	{`IF 1 = 1 BEGIN SET ARITHABORT OFF; SET ANSI_WARNINGS OFF END; SELECT 1/0`, "NULL"},
	{`CREATE TABLE #t (a int); INSERT INTO #t VALUES (1), (2), (3); SET ARITHABORT OFF; SET ANSI_WARNINGS OFF; INSERT INTO #t SELECT 10/(a-2) FROM #t; SELECT a FROM #t ORDER BY a`, "NULL ; -10 ; 1 ; 2 ; 3 ; 10"},
}

func TestADivideByZeroAndAnOverflowAreNullWithArithabortAndAnsiWarningsOff(t *testing.T) {
	b := storedFixture(t, arithNullSetup...)
	for _, c := range arithNullCases {
		if got := answerText(t, b, arithOff+c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestADivideByZeroIsAnErrorUnlessBothSessionFlagsAreOff(t *testing.T) {
	b := storedFixture(t, arithNullSetup...)
	for _, c := range arithGuardCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestTheArithmeticSessionFlagsLastUntilSetAgain(t *testing.T) {
	b := storedFixture(t, arithNullSetup...)
	sess := engine.NewSession(b, "")
	answer := func(sql string) string {
		t.Helper()
		res, _, err := sess.ExecBatch(context.Background(), sql)
		if err != nil {
			return "error " + sqlErrorText(err)
		}
		if len(res) == 0 {
			return ""
		}
		var out [][]any
		last := res[len(res)-1]
		defer last.Rows.Close()
		for last.Rows.Next() {
			v, verr := last.Rows.Values()
			if verr != nil {
				return "error " + sqlErrorText(verr)
			}
			out = append(out, v)
		}
		if e := last.Rows.Err(); e != nil {
			return "error " + sqlErrorText(e)
		}
		return rowText(out)
	}
	steps := []struct{ sql, want string }{
		{"SELECT 1/0", "error 8134 Divide by zero error encountered."},
		{"SET ANSI_WARNINGS OFF", ""},
		{"SELECT 1/0", "NULL"},
		{"SET ARITHABORT ON", ""},
		{"SELECT 1/0", "error 8134 Divide by zero error encountered."},
		{"SET ARITHABORT OFF", ""},
		{"SELECT 1/0", "NULL"},
		{"SET ANSI_WARNINGS ON", ""},
		{"SELECT 1/0", "error 8134 Divide by zero error encountered."},
	}
	for _, s := range steps {
		if got := answer(s.sql); got != s.want {
			t.Errorf("%s\n got %s\nwant %s", s.sql, got, s.want)
		}
	}
}
