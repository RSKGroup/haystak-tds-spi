// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"strings"
	"testing"
)

// An ORDER BY term is read as SQL Server reads it, before any row is sorted: a whole number written with a sign or in parentheses is a position (outside the select list it is Msg 108, with the signed number), an expression of constants is Msg 408 (with its place in the list), a name nothing carries is Msg 207, and the first term in the list that is wrong is the one named. A refusal carries the number and text of SQL Server 2022's first error (it sends a second one after some of them).

var orderTermCases = []struct{ sql, want string }{
	{"SELECT id FROM W ORDER BY +1", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY (1)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY ((1))", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY 1 ASC", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY 1 DESC", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1"},
	{"SELECT id FROM W ORDER BY +1 DESC", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1"},
	{"SELECT id FROM W ORDER BY (SELECT 1)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY 1 OFFSET 1 ROWS", "2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT * FROM W ORDER BY 1", "1|a|10|1.10|2026-03-01 ; 2|a|20|2.25|2026-03-05 ; 3|a|20|NULL|2026-03-03 ; 4|a|40|4.00|NULL ; 5|b|5|0.05|2026-03-09 ; 6|b|NULL|6.50|2026-03-02 ; 7|b|15|7.75|2026-03-04"},
	{"SELECT g, id FROM W ORDER BY 2 DESC, 1", "b|7 ; b|6 ; b|5 ; a|4 ; a|3 ; a|2 ; a|1"},
	{"SELECT 1 AS a ORDER BY 1", "1"},
	{"SELECT id FROM W ORDER BY - -1", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY UPPER('a')", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY ISNULL(NULL, 1)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY GETDATE()", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY 1 + id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY id + 1", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY -id", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1"},
	{"SELECT id FROM W ORDER BY -id DESC", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY (id)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY (id + 1) DESC", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1"},
	{"SELECT id FROM W ORDER BY ABS(id) DESC", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1"},
	{"SELECT id FROM W ORDER BY CASE WHEN id > 3 THEN 1 ELSE 0 END, id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 1 THEN id END", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY ISNULL(NULL, id)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id + 1 AS n FROM W ORDER BY n", "2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 8"},
	{"SELECT id + 1 AS n FROM W ORDER BY n DESC", "8 ; 7 ; 6 ; 5 ; 4 ; 3 ; 2"},
	{"SELECT id + 1 AS n FROM W ORDER BY id + 1", "2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 8"},
	{"SELECT id AS i FROM W ORDER BY i DESC", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1"},
	{"SELECT id AS i FROM W ORDER BY id DESC", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1"},
	{"SELECT id AS i FROM W ORDER BY W.id DESC", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY 2 DESC, 1", "a|4 ; b|3"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY +2 DESC", "a|4 ; b|3"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY (2) DESC", "a|4 ; b|3"},
	{"SELECT MAX(x) AS m, g FROM W GROUP BY g ORDER BY 1", "15|b ; 40|a"},
	{"SELECT COUNT(*) AS c FROM W ORDER BY 1", "7"},
	{"SELECT 1 AS x UNION ALL SELECT 2 ORDER BY 1 DESC", "2 ; 1"},
	{"SELECT 1 AS x UNION ALL SELECT 2 ORDER BY +1 DESC", "2 ; 1"},
	{"SELECT 1 AS x UNION ALL SELECT 2 ORDER BY x DESC", "2 ; 1"},
	{"SELECT 1 AS x UNION SELECT 2 AS y ORDER BY x", "1 ; 2"},
	{"SELECT 1 AS x, 2 AS y UNION SELECT 3 AS a, 4 AS b ORDER BY y DESC", "3|4 ; 1|2"},
	{"SELECT 1 AS x EXCEPT SELECT 2 AS y ORDER BY x", "1"},
	{"SELECT id FROM W ORDER BY CASE id WHEN 1 THEN 1 ELSE 2 END, id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN id = 1 THEN 1 ELSE 0 END, id", "2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 1"},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = id THEN 1 ELSE 0 END, id", "2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 1"},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 1 THEN id ELSE 2 END", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CAST(id AS int)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY ABS(id)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY COALESCE(id, 1)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY COALESCE(NULL, id)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 1 AND id = 2 THEN 1 ELSE 2 END, id", "2 ; 1 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 2 OR id = 3 THEN 1 ELSE 2 END, id", "3 ; 1 ; 2 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN id IN (1, 2) THEN 1 ELSE 2 END, id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN id IS NULL THEN 1 ELSE 2 END, id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN id BETWEEN 0 AND 2 THEN 1 ELSE 2 END, id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN EXISTS (SELECT 1) THEN 1 ELSE 2 END", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = (SELECT 1) THEN 1 ELSE 2 END", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CAST((SELECT 1) AS int)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY ABS((SELECT 1))", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY 1 + (SELECT 1)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY ISNULL(id, 1)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 2 THEN 1 ELSE id END", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 1 THEN UPPER('a') ELSE 'b' END", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 2 THEN 'b' ELSE UPPER('a') END", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 IN (SELECT 1) THEN 1 ELSE 2 END", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 2 THEN 1 WHEN id = 2 THEN 2 ELSE 3 END, id", "2 ; 1 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W ORDER BY CASE id WHEN 1 THEN 1 WHEN 2 THEN 5 END, id", "3 ; 4 ; 5 ; 6 ; 7 ; 1 ; 2"},
	{"SELECT id FROM W ORDER BY CASE 1 WHEN id THEN 1 ELSE 2 END, id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
}

var orderTermErrors = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT id FROM W ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY - 1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY -0", 108, "The ORDER BY position number 0 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY (-1)", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY -1 DESC", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 0", 108, "The ORDER BY position number 0 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 2", 108, "The ORDER BY position number 2 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 2147483647", 108, "The ORDER BY position number 2147483647 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY -2147483648", 108, "The ORDER BY position number -2147483648 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY id, -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 1, 0", 108, "The ORDER BY position number 0 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 5, 1 + 1", 108, "The ORDER BY position number 5 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 1 + 1, 5", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY -1, 1 + 1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 1 + 1, -1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT TOP 2 id FROM W ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT TOP 2 id FROM W ORDER BY 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY -1 OFFSET 1 ROWS", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT * FROM W ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT * FROM W ORDER BY 6", 108, "The ORDER BY position number 6 is out of range of the number of items in the select list."},
	{"SELECT * FROM W ORDER BY 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT g, id FROM W ORDER BY -2 DESC", 108, "The ORDER BY position number -2 is out of range of the number of items in the select list."},
	{"SELECT DISTINCT g FROM W ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT DISTINCT g FROM W ORDER BY 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT 1 AS a ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT 1 AS a ORDER BY 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W WHERE 1 = 0 ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT id FROM W WHERE 1 = 0 ORDER BY 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W WHERE 1 = 0 ORDER BY nosuch", 207, "Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY 2 - 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY 1 * 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY (1 + 1)", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY 1 + 1 DESC", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY +-1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 'a'", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY 'a' + 'b'", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY NULL", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY 1.5", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY 1.0", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CAST(1 AS int)", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CAST(NULL AS int)", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY ABS(-1)", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY LEN('a')", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY COALESCE(1, 2)", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY IIF(1 = 1, 1, 2)", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 1 THEN 1 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE 1 WHEN 1 THEN 1 ELSE 2 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 1 THEN 'a' ELSE 'b' END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY DATEADD(day, 1, '2026-01-01')", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY YEAR('2026-01-01')", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CONCAT('a', 'b')", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY SQRT(4)", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CHAR(65)", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY 1 COLLATE Latin1_General_CS_AS", 447, "Expression type int is invalid for COLLATE clause."},
	{"SELECT id FROM W ORDER BY nosuch", 207, "Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY W.nosuch", 207, "Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY nosuch DESC, id", 207, "Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY nosuch + 1", 207, "Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY nosuch, 0", 207, "Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY nosuch, 1 + 1", 207, "Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY 0, nosuch", 108, "The ORDER BY position number 0 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 1 + 1, nosuch", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id + 1 AS n FROM W ORDER BY n + 1", 207, "Invalid column name 'n'."},
	{"SELECT id AS i FROM W ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY 1 + 1, g", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY g, 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 2."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY nosuch", 207, "Invalid column name 'nosuch'."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY nosuch, -1", 207, "Invalid column name 'nosuch'."},
	{"SELECT MAX(x) AS m, g FROM W GROUP BY g ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT 1 AS x UNION ALL SELECT 2 ORDER BY -1", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT 1 AS x UNION ALL SELECT 2 ORDER BY 0", 108, "The ORDER BY position number 0 is out of range of the number of items in the select list."},
	{"SELECT 1 AS x UNION ALL SELECT 2 ORDER BY 2", 108, "The ORDER BY position number 2 is out of range of the number of items in the select list."},
	{"SELECT 1 AS x UNION ALL SELECT 2 ORDER BY 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT 1 AS x UNION ALL SELECT 2 ORDER BY nosuch", 207, "Invalid column name 'nosuch'."},
	{"SELECT 1 AS x UNION SELECT 2 AS y ORDER BY y", 207, "Invalid column name 'y'."},
	{"SELECT 1 AS x, 2 AS y UNION SELECT 3 AS a, 4 AS b ORDER BY b", 207, "Invalid column name 'b'."},
	{"SELECT 1 AS x, 2 AS y UNION SELECT 3 AS a, 4 AS b ORDER BY a", 207, "Invalid column name 'a'."},
	{"SELECT 1 AS x INTERSECT SELECT 1 AS y ORDER BY y", 207, "Invalid column name 'y'."},
	{"SELECT 1 AS x EXCEPT SELECT 2 AS y ORDER BY y", 207, "Invalid column name 'y'."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 1 THEN 1 ELSE id END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 1 AND 2 = 2 THEN 1 ELSE 2 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN NOT 1 = 2 THEN 1 ELSE 2 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 2 OR 3 = 3 THEN 1 ELSE 2 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 IN (1, 2) THEN 1 ELSE 2 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN 'a' LIKE 'a%' THEN 1 ELSE 2 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN NULL IS NULL THEN 1 ELSE 2 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 BETWEEN 0 AND 2 THEN 1 ELSE 2 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY LEFT('abc', 1)", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 1 THEN 1 ELSE id END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 2 THEN id ELSE 1 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE 1 WHEN 1 THEN 1 ELSE id END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY 1/0", 8134, "Divide by zero error encountered."},
	{"SELECT id FROM W ORDER BY CAST('x' AS int)", 245, "Conversion failed when converting the varchar value 'x' to data type int."},
	{"SELECT id FROM W ORDER BY 1 + 1, 1/0", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY 1/0, 1 + 1", 408, "A constant expression was encountered in the ORDER BY list, position 2."},
	{"SELECT id FROM W ORDER BY id, 1/0", 8134, "Divide by zero error encountered."},
	{"SELECT id FROM W ORDER BY 1/0, nosuch", 207, "Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY nosuch, 1/0", 207, "Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY -1, 1/0", 108, "The ORDER BY position number -1 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 2147483647 + 1", 8115, "Arithmetic overflow error converting expression to data type int."},
	{"SELECT id FROM W ORDER BY CAST('2026-13-45' AS date)", 241, "Conversion failed when converting date and/or time from character string."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 1 THEN 1 WHEN id = 2 THEN 2 ELSE 3 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN NULL = 1 THEN 1 ELSE 2 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE 2 WHEN 1 THEN 1 WHEN 2 THEN 5 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 1 THEN 1 / 0 ELSE 2 END", 8134, "Divide by zero error encountered."},
	{"SELECT id FROM W ORDER BY CASE WHEN 1 = 2 THEN 1 / 0 ELSE 2 END", 408, "A constant expression was encountered in the ORDER BY list, position 1."},
}

func TestAnOrderByTermIsReadAsSQLServerReadsIt(t *testing.T) {
	for _, c := range orderTermCases {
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

func TestAnOrderByTermSQLServerRefusesIsRefusedWithItsNumberAndText(t *testing.T) {
	for _, c := range orderTermErrors {
		_, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s\n error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}
