// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// A COLLATE clause is taken on a text operand only, wherever an expression stands: Msg 447 names the type of any other operand, and Msg 448 refuses a collation SQL Server does not list. Each answer is SQL Server 2022's for the same statement over the same rows.

type collateCase struct{ sql, want, err string }

var collateCases = []collateCase{
	{`SELECT x COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT 20 COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT 20 COLLATE Latin1_General_CS_AS AS c`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT 5.5 COLLATE Latin1_General_CS_AS`, "", "447 Expression type numeric is invalid for COLLATE clause."},
	{`SELECT 1e0 COLLATE Latin1_General_CS_AS`, "", "447 Expression type float is invalid for COLLATE clause."},
	{`SELECT 5000000000 COLLATE Latin1_General_CS_AS`, "", "447 Expression type numeric is invalid for COLLATE clause."},
	{`SELECT 0x01 COLLATE Latin1_General_CS_AS`, "", "447 Expression type varbinary is invalid for COLLATE clause."},
	{`SELECT NULL COLLATE Latin1_General_CS_AS`, "", "447 Expression type NULL is invalid for COLLATE clause."},
	{`SELECT CAST(NULL AS int) COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT CAST(x AS int) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT CAST(x AS float) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type float is invalid for COLLATE clause."},
	{`SELECT CAST(x AS decimal(9,2)) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type decimal is invalid for COLLATE clause."},
	{`SELECT CAST(x AS bit) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type bit is invalid for COLLATE clause."},
	{`SELECT CAST(x AS bigint) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type bigint is invalid for COLLATE clause."},
	{`SELECT CAST(x AS smallint) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type smallint is invalid for COLLATE clause."},
	{`SELECT CAST(x AS tinyint) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type tinyint is invalid for COLLATE clause."},
	{`SELECT CAST(x AS real) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type real is invalid for COLLATE clause."},
	{`SELECT CAST(x AS money) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type money is invalid for COLLATE clause."},
	{`SELECT CAST('2020-01-01' AS date) COLLATE Latin1_General_CS_AS`, "", "447 Expression type date is invalid for COLLATE clause."},
	{`SELECT CAST('2020-01-01' AS datetime) COLLATE Latin1_General_CS_AS`, "", "447 Expression type datetime is invalid for COLLATE clause."},
	{`SELECT CAST('2020-01-01' AS datetime2) COLLATE Latin1_General_CS_AS`, "", "447 Expression type datetime2 is invalid for COLLATE clause."},
	{`SELECT CAST('10:00' AS time) COLLATE Latin1_General_CS_AS`, "", "447 Expression type time is invalid for COLLATE clause."},
	{`SELECT CAST(NEWID() AS uniqueidentifier) COLLATE Latin1_General_CS_AS`, "", "447 Expression type uniqueidentifier is invalid for COLLATE clause."},
	{`SELECT CAST(1 AS varbinary(2)) COLLATE Latin1_General_CS_AS`, "", "447 Expression type varbinary is invalid for COLLATE clause."},
	{`SELECT d COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type decimal is invalid for COLLATE clause."},
	{`SELECT dt COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type date is invalid for COLLATE clause."},
	{`SELECT GETDATE() COLLATE Latin1_General_CS_AS`, "", "447 Expression type datetime is invalid for COLLATE clause."},
	{`SELECT @@ROWCOUNT COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT COUNT(*) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT MAX(x) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT ABS(x) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT LEN(g) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT CASE WHEN x > 1 THEN 1 ELSE 2 END COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT COALESCE(x, 0) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT x + 1 COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT (x + 1) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT (SELECT 5) COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id, x COLLATE Latin1_General_CS_AS AS c FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT x COLLATE Nosuch FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT 20 COLLATE Nosuch`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE x COLLATE Latin1_General_CS_AS = 20`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE 20 COLLATE Latin1_General_CS_AS = x`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE x = 20 COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE x > 10 COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE x IN (20 COLLATE Latin1_General_CS_AS)`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE x IN (10, 20 COLLATE Latin1_General_CS_AS)`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE x BETWEEN 10 COLLATE Latin1_General_CS_AS AND 20`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE x BETWEEN 10 AND 20 COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE x COLLATE Latin1_General_CS_AS LIKE '1%'`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE x COLLATE Latin1_General_CS_AS IS NULL`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE x COLLATE Nosuch = 20`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT 1 WHERE 20 COLLATE Latin1_General_CS_AS = 20`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT 1 WHERE 20 = 20 COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W ORDER BY x COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W ORDER BY 1 COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W GROUP BY id, x COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT x, COUNT(*) FROM W GROUP BY x COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT x FROM W GROUP BY ROLLUP(x COLLATE Latin1_General_CS_AS)`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT x FROM W GROUP BY GROUPING SETS ((x COLLATE Latin1_General_CS_AS))`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT g FROM W GROUP BY g HAVING MAX(x) COLLATE Latin1_General_CS_AS = 20`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT a.id FROM (SELECT * FROM W) a JOIN (SELECT * FROM W) b ON a.x COLLATE Latin1_General_CS_AS = b.x`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE id IN (SELECT 5 COLLATE Latin1_General_CS_AS)`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE id IN (SELECT id FROM W WHERE x COLLATE Latin1_General_CS_AS = 10)`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE EXISTS (SELECT 1 WHERE x COLLATE Latin1_General_CS_AS = 10)`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT a FROM (SELECT 5 COLLATE Latin1_General_CS_AS AS a) q`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT * FROM (SELECT x COLLATE Latin1_General_CS_AS AS c FROM W) q`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT x FROM W UNION ALL SELECT x COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id, RANK() OVER (ORDER BY x COLLATE Latin1_General_CS_AS) FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT CASE WHEN x COLLATE Latin1_General_CS_AS = 1 THEN 1 ELSE 0 END FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT UPPER(x COLLATE Latin1_General_CS_AS) FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT CAST(x COLLATE Latin1_General_CS_AS AS varchar(5)) FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT g COLLATE Nosuch FROM W`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT g COLLATE nosuch FROM W`, "", "448 Invalid collation 'nosuch'."},
	{`SELECT 'a' COLLATE Nosuch`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT 'a' COLLATE Latin1_General_CS_AS_Foo`, "", "448 Invalid collation 'Latin1_General_CS_AS_Foo'."},
	{`SELECT CAST(NULL AS varchar(5)) COLLATE Nosuch`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT NULL COLLATE Nosuch`, "", "447 Expression type NULL is invalid for COLLATE clause."},
	{`SELECT g COLLATE Nosuch, x COLLATE Latin1_General_CS_AS FROM W`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT x COLLATE Latin1_General_CS_AS, g COLLATE Nosuch FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT g COLLATE Nosuch FROM W WHERE 1 = 0`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT x COLLATE Latin1_General_CS_AS FROM W WHERE 1 = 0`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT ('a' COLLATE Latin1_General_CS_AS) COLLATE Nosuch`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT ('a' COLLATE Nosuch) COLLATE Latin1_General_CS_AS`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT 'a' COLLATE Latin1_General_CS_AS + 'b' COLLATE Nosuch`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT g FROM W GROUP BY ROLLUP(g COLLATE Nosuch)`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT id FROM W WHERE g COLLATE Nosuch = 'a'`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT id FROM W WHERE g IN ('a' COLLATE Nosuch)`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT id FROM W ORDER BY g COLLATE Nosuch`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT g COLLATE Latin1_General_CS_AS COLLATE Latin1_General_CI_AS FROM W`, "", "156 Incorrect syntax near the keyword 'COLLATE'."},
	{`SELECT g COLLATE FROM W`, "", "156 Incorrect syntax near the keyword 'FROM'."},
	{`SELECT 'a' COLLATE`, "", "102 Incorrect syntax near 'COLLATE'."},
	{`SELECT 'a' COLLATE 'Latin1_General_CS_AS'`, "", "102 Incorrect syntax near 'Latin1_General_CS_AS'."},
	{`SELECT 'a' COLLATE [Latin1_General_CS_AS]`, "", "102 Incorrect syntax near 'Latin1_General_CS_AS'."},
	{`SELECT 'a' COLLATE Latin1_General_CS_AS`, "a", ""},
	{`SELECT 'a' COLLATE latin1_general_ci_as`, "a", ""},
	{`SELECT 'a' COLLATE database_default`, "a", ""},
	{`SELECT 'a' COLLATE CATALOG_DEFAULT`, "a", ""},
	{`SELECT 'a' COLLATE Latin1_General_100_CI_AS_SC_UTF8`, "a", ""},
	{`SELECT 'a' COLLATE SQL_Latin1_General_CP1_CI_AS`, "a", ""},
	{`SELECT 'a' COLLATE Japanese_Bushu_Kakusu_140_CI_AS_KS_WS`, "a", ""},
	{`SELECT 'a' COLLATE Latin1_General_100_BIN2_UTF8`, "a", ""},
	{`SELECT 'a' COLLATE Turkish_100_CS_AI`, "a", ""},
	{`SELECT N'a' COLLATE Latin1_General_CS_AS`, "a", ""},
	{`SELECT 'a' + 'b' COLLATE Latin1_General_CS_AS`, "ab", ""},
	{`SELECT g COLLATE Latin1_General_CS_AS FROM W ORDER BY id`, "a ; a ; a ; a ; b ; b ; b", ""},
	{`SELECT g COLLATE Latin1_General_CS_AS AS c FROM W ORDER BY id`, "a ; a ; a ; a ; b ; b ; b", ""},
	{`SELECT g COLLATE Latin1_General_CS_AS c FROM W ORDER BY id`, "a ; a ; a ; a ; b ; b ; b", ""},
	{`SELECT UPPER(g) COLLATE Latin1_General_CS_AS FROM W ORDER BY id`, "A ; A ; A ; A ; B ; B ; B", ""},
	{`SELECT UPPER(g COLLATE Latin1_General_CS_AS) FROM W ORDER BY id`, "A ; A ; A ; A ; B ; B ; B", ""},
	{`SELECT CAST(g COLLATE Latin1_General_CS_AS AS varchar(5)) FROM W ORDER BY id`, "a ; a ; a ; a ; b ; b ; b", ""},
	{`SELECT CAST(x AS varchar(5)) COLLATE Latin1_General_CS_AS FROM W ORDER BY id`, "10 ; 20 ; 20 ; 40 ; 5 ; NULL ; 15", ""},
	{`SELECT CAST(x AS nvarchar(5)) COLLATE Latin1_General_CS_AS FROM W ORDER BY id`, "10 ; 20 ; 20 ; 40 ; 5 ; NULL ; 15", ""},
	{`SELECT CAST(NULL AS varchar(5)) COLLATE Latin1_General_CS_AS`, "NULL", ""},
	{`SELECT CASE WHEN x > 10 THEN 'a' ELSE 'b' END COLLATE Latin1_General_CS_AS FROM W ORDER BY id`, "b ; a ; a ; a ; b ; b ; a", ""},
	{`SELECT MAX(g) COLLATE Latin1_General_CS_AS FROM W`, "b", ""},
	{`SELECT MIN(g) COLLATE Latin1_General_CS_AS FROM W`, "a", ""},
	{`SELECT STRING_AGG(g, ',') COLLATE Latin1_General_CS_AS FROM W`, "a,a,a,a,b,b,b", ""},
	{`SELECT ISNULL(g, 'z') COLLATE Latin1_General_CS_AS FROM W ORDER BY id`, "a ; a ; a ; a ; b ; b ; b", ""},
	{`SELECT CONCAT(x, 'a') COLLATE Latin1_General_CS_AS FROM W ORDER BY id`, "10a ; 20a ; 20a ; 40a ; 5a ; a ; 15a", ""},
	{`SELECT CAST(NULLIF(g, 'a') AS varchar(5)) COLLATE Latin1_General_CS_AS FROM W ORDER BY id`, "NULL ; NULL ; NULL ; NULL ; b ; b ; b", ""},
	{`SELECT CONVERT(varchar(5), x) COLLATE Latin1_General_CS_AS FROM W ORDER BY id`, "10 ; 20 ; 20 ; 40 ; 5 ; NULL ; 15", ""},
	{`SELECT DB_NAME() COLLATE Latin1_General_CS_AS`, "master", ""},
	{`SELECT DATENAME(year, GETDATE()) COLLATE Latin1_General_CS_AS`, "2026", ""},
	{`SELECT IIF(1 = 1, 'a', 'b') COLLATE Latin1_General_CS_AS`, "a", ""},
	{`SELECT (SELECT 'a') COLLATE Latin1_General_CS_AS`, "a", ""},
	{`SELECT id FROM W WHERE g COLLATE Latin1_General_CS_AS = 'a' ORDER BY id`, "1 ; 2 ; 3 ; 4", ""},
	{`SELECT id FROM W WHERE g = 'A' COLLATE Latin1_General_CS_AS ORDER BY id`, "", ""},
	{`SELECT id FROM W WHERE g IN ('a' COLLATE Latin1_General_CS_AS) ORDER BY id`, "1 ; 2 ; 3 ; 4", ""},
	{`SELECT id FROM W WHERE g COLLATE Latin1_General_CS_AS LIKE 'a%' ORDER BY id`, "1 ; 2 ; 3 ; 4", ""},
	{`SELECT id FROM W WHERE g COLLATE Latin1_General_CS_AS IS NULL ORDER BY id`, "", ""},
	{`SELECT id FROM W WHERE g BETWEEN 'b' COLLATE Latin1_General_CS_AS AND 'b' ORDER BY id`, "5 ; 6 ; 7", ""},
	{`SELECT id FROM W WHERE 'A' COLLATE Latin1_General_CS_AS = g ORDER BY id`, "", ""},
	{`SELECT id FROM W ORDER BY g COLLATE Latin1_General_CS_AS DESC, id`, "5 ; 6 ; 7 ; 1 ; 2 ; 3 ; 4", ""},
	{`SELECT id FROM W ORDER BY UPPER(g) COLLATE Latin1_General_CS_AS, id`, "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", ""},
	{`SELECT id, RANK() OVER (ORDER BY g COLLATE Latin1_General_CS_AS) FROM W ORDER BY id`, "1|1 ; 2|1 ; 3|1 ; 4|1 ; 5|5 ; 6|5 ; 7|5", ""},
	{`SELECT g COLLATE Latin1_General_CS_AS, COUNT(*) FROM W GROUP BY g COLLATE Latin1_General_CS_AS ORDER BY 1`, "a|4 ; b|3", ""},
	{`SELECT x + 1 COLLATE Latin1_General_CS_AS + 1 FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT 'a' COLLATE Latin1_General_CS_AS WHERE 1 = 1`, "a", ""},
	{`SELECT g FROM W UNION ALL SELECT g COLLATE Latin1_General_CS_AS FROM W ORDER BY 1`, "a ; a ; a ; a ; a ; a ; a ; a ; b ; b ; b ; b ; b ; b", ""},
	{`SELECT * FROM (SELECT g COLLATE Latin1_General_CS_AS AS c FROM W) q ORDER BY c`, "a ; a ; a ; a ; b ; b ; b", ""},
	{`SELECT id FROM W WHERE id IN (SELECT id FROM W WHERE g COLLATE Latin1_General_CS_AS = 'a') ORDER BY id`, "1 ; 2 ; 3 ; 4", ""},
	{`SELECT id FROM W WHERE EXISTS (SELECT 1 WHERE g COLLATE Latin1_General_CS_AS = 'a') ORDER BY id`, "1 ; 2 ; 3 ; 4", ""},
	{`SELECT a.id FROM (SELECT * FROM W) a JOIN (SELECT * FROM W) b ON a.g COLLATE Latin1_General_CS_AS = b.g AND a.id = b.id ORDER BY a.id`, "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", ""},
	{`SELECT g FROM W GROUP BY g HAVING g COLLATE Latin1_General_CS_AS = 'a' ORDER BY g`, "a", ""},
	{`SELECT id FROM W WHERE g COLLATE Latin1_General_CS_AS = 'A' OR x COLLATE Latin1_General_CS_AS = 10`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`DECLARE @i int = 5; SELECT @i COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`DECLARE @s varchar(5) = 'a'; SELECT @s COLLATE Latin1_General_CS_AS`, "a", ""},
	{`DECLARE @s varchar(5) = 'a'; SELECT id FROM W WHERE g = @s COLLATE Latin1_General_CS_AS ORDER BY id`, "1 ; 2 ; 3 ; 4", ""},
	{`DECLARE @i int = 5; SELECT id FROM W WHERE x = @i COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`DECLARE @v varchar(5); SET @v = 20 COLLATE Latin1_General_CS_AS; SELECT @v`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`DECLARE @v varchar(5); SET @v = 'a' COLLATE Latin1_General_CS_AS; SELECT @v`, "a", ""},
	{`DECLARE @v varchar(5); SELECT @v = 20 COLLATE Latin1_General_CS_AS; SELECT @v`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`DECLARE @v varchar(5) = 20 COLLATE Latin1_General_CS_AS; SELECT @v`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`IF 20 COLLATE Latin1_General_CS_AS = 20 SELECT 1`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`IF 'a' COLLATE Latin1_General_CS_AS = 'A' SELECT 1 ELSE SELECT 2`, "2", ""},
	{`PRINT 20 COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT 2147483647 COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT 2147483648 COLLATE Latin1_General_CS_AS`, "", "447 Expression type numeric is invalid for COLLATE clause."},
	{`SELECT -2147483648 COLLATE Latin1_General_CS_AS`, "", "447 Expression type numeric is invalid for COLLATE clause."},
	{`SELECT -2147483649 COLLATE Latin1_General_CS_AS`, "", "447 Expression type numeric is invalid for COLLATE clause."},
	{`SELECT 5.0 COLLATE Latin1_General_CS_AS`, "", "447 Expression type numeric is invalid for COLLATE clause."},
	{`SELECT CAST('a' AS char(5)) COLLATE Latin1_General_CS_AS + '|'`, "a    |", ""},
	{`SELECT CAST('a' AS nchar(5)) COLLATE Latin1_General_CS_AS + '|'`, "a    |", ""},
	{`SELECT CAST('a' AS sysname) COLLATE Latin1_General_CS_AS`, "a", ""},
	{`SELECT CAST('a' AS text) COLLATE Latin1_General_CS_AS`, "a", ""},
	{`SELECT CAST('a' AS ntext) COLLATE Latin1_General_CS_AS`, "a", ""},
	{`SELECT ISNULL(CAST(x AS bit), 0) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type bit is invalid for COLLATE clause."},
	{`SELECT NEWID() COLLATE Latin1_General_CS_AS`, "", "447 Expression type uniqueidentifier is invalid for COLLATE clause."},
	{`SELECT HASHBYTES('MD5', 'a') COLLATE Latin1_General_CS_AS`, "", "447 Expression type varbinary is invalid for COLLATE clause."},
	{`SELECT DATEADD(day, 1, dt) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type date is invalid for COLLATE clause."},
	{`SELECT SYSDATETIME() COLLATE Latin1_General_CS_AS`, "", "447 Expression type datetime2 is invalid for COLLATE clause."},
	{`SELECT CAST(x AS smalldatetime) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type smalldatetime is invalid for COLLATE clause."},
	{`SELECT CAST(x AS decimal(9,2)) * 2 COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT (CAST(x AS decimal(9,2)) * 2) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type decimal is invalid for COLLATE clause."},
	{`SELECT SUM(x) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT AVG(x) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT COUNT_BIG(*) COLLATE Latin1_General_CS_AS FROM W`, "", "447 Expression type bigint is invalid for COLLATE clause."},
	{`SELECT ISNULL(NULL, NULL) COLLATE Latin1_General_CS_AS`, "", "447 Expression type NULL is invalid for COLLATE clause."},
	{`SELECT 000000000005 COLLATE Latin1_General_CS_AS`, "", "447 Expression type numeric is invalid for COLLATE clause."},
	{`SELECT 00000000005 COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`DECLARE @i int = -2147483648; SELECT @i COLLATE Latin1_General_CS_AS`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE EXISTS (SELECT 1 WHERE ABS(x) COLLATE Latin1_General_CS_AS = 10)`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE EXISTS (SELECT UPPER(x COLLATE Latin1_General_CS_AS))`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE EXISTS (SELECT 1 WHERE UPPER(g) COLLATE Latin1_General_CS_AS = 'A') ORDER BY id`, "1 ; 2 ; 3 ; 4", ""},
	{`SELECT id FROM W WHERE EXISTS (SELECT 1 WHERE g COLLATE Latin1_General_CS_AS = 'a') ORDER BY id`, "1 ; 2 ; 3 ; 4", ""},
	{`SELECT id FROM W WHERE EXISTS (SELECT 1 WHERE g COLLATE Nosuch = 'a')`, "", "448 Invalid collation 'Nosuch'."},
	{`SELECT id, (SELECT x COLLATE Latin1_General_CS_AS) FROM W`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE (SELECT 5) COLLATE Latin1_General_CS_AS = 5`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE EXISTS (SELECT 1 WHERE (SELECT x) COLLATE Latin1_General_CS_AS = 10)`, "", "447 Expression type int is invalid for COLLATE clause."},
	{`SELECT id FROM W WHERE (SELECT 'a') COLLATE Latin1_General_CS_AS = g ORDER BY id`, "1 ; 2 ; 3 ; 4", ""},
	{`SELECT id FROM W WHERE EXISTS (SELECT 1 WHERE (SELECT g) COLLATE Latin1_General_CS_AS = 'a') ORDER BY id`, "1 ; 2 ; 3 ; 4", ""},
}

func runCollateCase(c collateCase) string {
	rows, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
	if err != nil {
		var num interface{ SQLNumber() int }
		if !errors.As(err, &num) {
			return "error " + err.Error()
		}
		return strconv.Itoa(num.SQLNumber()) + " " + err.Error()
	}
	return rowText(rows)
}

func TestACollateOnANonTextOperandOrAnUnknownCollationIsRefusedAsSQLServerRefusesIt(t *testing.T) {
	for _, c := range collateCases {
		want := c.want
		if c.err != "" {
			want = c.err
		}
		if got := runCollateCase(c); got != want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, want)
		}
	}
}

func TestCollateClausesAreCheckedTheSameFromManyGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				c := collateCases[(g*40+i)%len(collateCases)]
				want := c.want
				if c.err != "" {
					want = c.err
				}
				if got := runCollateCase(c); got != want {
					t.Errorf("%s\n got  %s\n want %s", c.sql, got, want)
					return
				}
			}
		}()
	}
	wg.Wait()
}
