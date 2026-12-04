// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"testing"
)

// x op ANY, SOME and ALL over a sub-select; every answer and every error below is SQL Server 2022's for the same statement over the same rows.
var quantifiedAnswers = []struct{ sql, want string }{
	{"SELECT id FROM W WHERE x = ANY (SELECT x FROM T WHERE id > 4)", "5 ; 7"},
	{"SELECT id FROM W WHERE x = SOME (SELECT x FROM T WHERE id > 4)", "5 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x > SOME (SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x >= ANY (SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x < ANY (SELECT x FROM T WHERE id > 4)", "1 ; 5"},
	{"SELECT id FROM W WHERE x <= ANY (SELECT x FROM T WHERE id > 4)", "1 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x <> ANY (SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x != ANY (SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x !< ANY (SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x !> ANY (SELECT x FROM T WHERE id > 4)", "1 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x = ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x > ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x >= ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x < ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x <= ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x <> ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x != ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x !< ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x !> ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id < 4)", "2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x > ALL (SELECT x FROM T WHERE id < 4)", "4"},
	{"SELECT id FROM W WHERE x = ANY (SELECT x FROM T WHERE id < 4)", "1 ; 2 ; 3"},
	{"SELECT id FROM W WHERE x = ALL (SELECT x FROM T WHERE id = 2 OR id = 3)", "2 ; 3"},
	{"SELECT id FROM W WHERE x <> ALL (SELECT x FROM T WHERE id < 4)", "4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x <> ANY (SELECT x FROM T WHERE id = 2 OR id = 3)", "1 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE 1 = 0)", ""},
	{"SELECT id FROM W WHERE x > ALL (SELECT x FROM T WHERE 1 = 0)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE x = ANY (SELECT x FROM T WHERE 1 = 0)", ""},
	{"SELECT id FROM W WHERE x <> ALL (SELECT x FROM T WHERE 1 = 0)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE NOT (x > ANY (SELECT x FROM T WHERE id > 4))", ""},
	{"SELECT id FROM W WHERE NOT (x > ALL (SELECT x FROM T WHERE id > 4))", "1 ; 5 ; 7"},
	{"SELECT id FROM W WHERE NOT (x > ALL (SELECT x FROM T WHERE id < 4))", "1 ; 2 ; 3 ; 5 ; 7"},
	{"SELECT id FROM W WHERE NOT (x > ANY (SELECT x FROM T WHERE id < 4))", "1 ; 5"},
	{"SELECT id FROM W WHERE NOT (x = ANY (SELECT x FROM T WHERE id > 4))", ""},
	{"SELECT id FROM W WHERE NOT (x <> ALL (SELECT x FROM T WHERE id > 4))", "5 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x > ALL (SELECT x FROM T)", ""},
	{"SELECT id FROM W WHERE x > ALL (SELECT x FROM T WHERE x IS NOT NULL AND id < 4)", "4"},
	{"SELECT id FROM W WHERE x < ALL (SELECT x FROM T WHERE x IS NOT NULL AND id > 4)", ""},
	{"SELECT id FROM W WHERE x + 1 > ANY (SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE (x) > ANY (SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE 17 > ANY (SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE 17 > ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE NULL > ANY (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE NULL > ALL (SELECT x FROM T WHERE 1 = 0)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE g = ANY (SELECT 'A')", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE g = ALL (SELECT 'a')", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE g > ANY (SELECT 'a')", "5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE g COLLATE Latin1_General_CS_AS = ANY (SELECT 'A')", ""},
	{"SELECT id FROM W WHERE dt > ANY (SELECT dt FROM W WHERE id = 5)", ""},
	{"SELECT id FROM W WHERE d > ALL (SELECT d FROM W WHERE id < 3)", "4 ; 6 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE T.g = W.g AND T.id <> W.id)", "2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x > ALL (SELECT x FROM T WHERE T.g = W.g AND T.id <> W.id)", "4"},
	{"SELECT id FROM W WHERE x = ANY (SELECT x FROM T WHERE T.g = W.g AND T.id <> W.id)", "2 ; 3"},
	{"SELECT id FROM W WHERE x <> ALL (SELECT x FROM T WHERE T.g = W.g AND T.id <> W.id)", "1 ; 4"},
	{"SELECT id FROM W WHERE x >= ALL (SELECT x FROM T WHERE T.g = W.g)", "4"},
	{"SELECT id FROM W WHERE x < ANY (SELECT x FROM T WHERE T.g = W.g)", "1 ; 2 ; 3 ; 5"},
	{"SELECT g FROM W GROUP BY g HAVING SUM(x) > ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT g FROM W GROUP BY g HAVING SUM(x) > ANY (SELECT x FROM T WHERE id > 4 AND x IS NOT NULL)", "a ; b"},
	{"SELECT g FROM W GROUP BY g HAVING MAX(x) = ANY (SELECT x FROM T WHERE id < 3)", ""},
	{"SELECT g FROM W GROUP BY g HAVING MAX(x) > ALL (SELECT MIN(x) FROM T WHERE T.g = W.g)", "a ; b"},
	{"SELECT id, CASE WHEN x > ANY (SELECT x FROM T WHERE id > 4) THEN 'y' ELSE 'n' END AS r FROM W", "1|y ; 2|y ; 3|y ; 4|y ; 5|n ; 6|n ; 7|y"},
	{"SELECT id, CASE WHEN x > ALL (SELECT x FROM T WHERE id > 4) THEN 'y' ELSE 'n' END AS r FROM W", "1|n ; 2|n ; 3|n ; 4|n ; 5|n ; 6|n ; 7|n"},
	{"SELECT id, IIF(x > ANY (SELECT x FROM T WHERE id > 4), 1, 0) AS r FROM W", "1|1 ; 2|1 ; 3|1 ; 4|1 ; 5|0 ; 6|0 ; 7|1"},
	{"SELECT W.id, T.id FROM W JOIN T ON W.x > ANY (SELECT x FROM T WHERE id = 5) AND T.id = 1", "1|1 ; 2|1 ; 3|1 ; 4|1 ; 7|1"},
	{"SELECT W.id, T.id FROM W JOIN T ON W.id = T.id AND W.x > ALL (SELECT x FROM T WHERE id > 4 AND x IS NOT NULL)", "2|2 ; 3|3 ; 4|4"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4) OR id = 1", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x > ALL (SELECT x FROM T WHERE id > 4) AND g = 'a'", ""},
	{"SELECT id FROM W WHERE x > ANY (SELECT TOP 2 x FROM T ORDER BY x DESC)", "4"},
	{"SELECT id FROM W WHERE x > ANY (SELECT MAX(x) FROM T)", ""},
	{"SELECT id FROM W WHERE x > ANY (SELECT SUM(x) FROM T GROUP BY g)", "4"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T UNION SELECT 99)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT DISTINCT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT 1 FROM T WHERE 1 = 0)", ""},
	{"SELECT id FROM W WHERE x > ANY ((SELECT x FROM T WHERE id > 4))", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T) > ANY (SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > ANY (SELECT id FROM T WHERE id = 3))", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE EXISTS (SELECT 1 FROM T WHERE T.x > ALL (SELECT x FROM T WHERE id = 5) AND T.id = W.id)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE T.x < ALL (SELECT W.x))", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT 5 UNION ALL SELECT 15)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x = ANY (SELECT 5 UNION ALL SELECT 15)", "5 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT v FROM (VALUES (5), (15)) AS q (v))", "1 ; 2 ; 3 ; 4 ; 7"},
	{"WITH c (v) AS (SELECT 5 UNION ALL SELECT 15) SELECT id FROM W WHERE x > ANY (SELECT v FROM c)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"WITH c (v) AS (SELECT 5 UNION ALL SELECT 15) SELECT id FROM W WHERE x > ALL (SELECT v FROM c)", "2 ; 3 ; 4"},
	{"WITH c (v) AS (SELECT 5 UNION ALL SELECT 15) SELECT id FROM W WHERE x = ANY (SELECT v FROM c)", "5 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4) ORDER BY id DESC", "7 ; 4 ; 3 ; 2 ; 1"},
	{"SELECT COUNT(*) AS n FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4)", "5"},
	{"SELECT g, COUNT(*) AS n FROM W WHERE x > ALL (SELECT x FROM T WHERE id = 5) GROUP BY g", "a|4 ; b|1"},
	{"SELECT TOP 2 id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4) ORDER BY id", "1 ; 2"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4) AND x < ALL (SELECT x FROM T WHERE id = 4)", "1 ; 2 ; 3 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT CAST(x AS decimal(10,2)) / 4 FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT d FROM W WHERE id < 3)", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x = ALL (SELECT 1.5)", ""},
	{"SELECT id FROM W WHERE 1.5 < ANY (SELECT x FROM T WHERE id = 1)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE g = ANY (SELECT CAST('a' AS char(5)))", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE g = ANY (SELECT CAST('a ' AS varchar(5)))", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE CAST(g AS varbinary(2)) = ANY (SELECT CAST('a' AS varbinary(2)))", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T) AND id > 100", ""},
	{"SELECT id FROM W WHERE NOT x > ANY (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x > ANY(SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x>ANY(SELECT x FROM T WHERE id>4)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x >ALL (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x > All (SELECT x FROM T WHERE id > 4)", ""},
	{"SELECT id FROM W WHERE x > ANY (((SELECT x FROM T WHERE id > 4)))", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x IN ((SELECT x FROM T WHERE id > 4))", "5 ; 7"},
	{"SELECT id FROM W WHERE x = ANY (SELECT TOP 1 x FROM T ORDER BY x)", ""},
	{"SELECT id FROM W WHERE x = ANY (SELECT x FROM T WHERE id > 4 UNION SELECT x FROM T) AND x > 4", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x = ANY (SELECT NULL)", ""},
	{"SELECT id FROM W WHERE x <> ALL (SELECT NULL)", ""},
	{"SELECT id FROM W WHERE x > ALL (SELECT NULL)", ""},
	{"SELECT id FROM W WHERE x <> ANY (SELECT NULL)", ""},
	{"SELECT id FROM W WHERE x = ANY (SELECT NULL WHERE 1 = 0)", ""},
	{"SELECT id FROM W WHERE NOT (x = ALL (SELECT 20))", "1 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE NOT (x = ANY (SELECT 20 UNION ALL SELECT NULL))", ""},
	{"SELECT id FROM W WHERE NOT (x <> ALL (SELECT 20 UNION ALL SELECT NULL))", "2 ; 3"},
	{"SELECT id FROM W WHERE x <> ALL (SELECT 20 UNION ALL SELECT NULL)", ""},
	{"SELECT id FROM W WHERE x = ANY (SELECT 20 UNION ALL SELECT NULL)", "2 ; 3"},
	{"SELECT id FROM W WHERE x > ALL (SELECT 5 UNION ALL SELECT 15)", "2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE x < ANY (SELECT 5 UNION ALL SELECT NULL)", ""},
	{"SELECT id FROM W WHERE NOT x < ANY (SELECT 5 UNION ALL SELECT NULL)", ""},
	{"SELECT id FROM W WHERE NOT x < ALL (SELECT 50 UNION ALL SELECT NULL)", ""},
	{"SELECT id FROM W WHERE x < ALL (SELECT 50 UNION ALL SELECT NULL)", ""},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4) AND x > ANY (SELECT x FROM T WHERE id < 3)", "2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE (x > ANY (SELECT x FROM T WHERE id > 4))", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE ((x > ANY (SELECT x FROM T WHERE id > 4)) OR id = 5) AND g = 'a'", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM (SELECT id, x FROM W) q WHERE q.x > ANY (SELECT x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE W.x > ANY (SELECT T.x FROM T WHERE id > 4)", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE T.id = W.id + 1)", "4"},
	{"SELECT id FROM W WHERE x < ALL (SELECT x FROM T WHERE T.id = W.id + 1)", "1 ; 3 ; 7"},
	{"SELECT id FROM W WHERE x < ALL (SELECT x FROM T WHERE T.id > W.id)", "7"},
	{"SELECT id FROM W WHERE x < ANY (SELECT x FROM T WHERE T.id > W.id)", "1 ; 2 ; 3 ; 5"},
	{"SELECT id FROM W WHERE x = ALL (SELECT x FROM T WHERE T.id > W.id)", "7"},
	{"SELECT id FROM W WHERE x <> ANY (SELECT x FROM T WHERE T.id > W.id)", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT id FROM W WHERE x <> ALL (SELECT x FROM T WHERE T.id > W.id)", "7"},
	{"SELECT id FROM W WHERE x = ANY (SELECT x FROM T WHERE T.id > W.id)", "2"},
	{"SELECT id, (SELECT COUNT(*) FROM T WHERE T.x > ANY (SELECT x FROM W WHERE W.id < 3)) AS n FROM W WHERE id < 3", "1|4 ; 2|4"},
	{"SELECT id FROM W CROSS APPLY (SELECT 1 AS one WHERE W.x > ANY (SELECT x FROM T WHERE id > 4)) a", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4) GROUP BY id", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT x FROM W GROUP BY x HAVING x > ANY (SELECT x FROM T WHERE id > 4) ORDER BY x", "10 ; 15 ; 20 ; 40"},
	{"SELECT x FROM W GROUP BY x HAVING x > ALL (SELECT x FROM T WHERE id = 5) ORDER BY x", "10 ; 15 ; 20 ; 40"},
	{"SELECT x, COUNT(*) AS n FROM W GROUP BY x HAVING COUNT(*) > ANY (SELECT COUNT(*) FROM T GROUP BY g)", ""},
	{"SELECT g FROM W GROUP BY g HAVING g = ANY (SELECT g FROM T WHERE id = 1)", "a"},
	{"SELECT g FROM W GROUP BY g HAVING SUM(x) = ANY (SELECT SUM(x) FROM T GROUP BY g)", "a ; b"},
	{"SELECT g, SUM(x) AS s FROM W GROUP BY g HAVING SUM(x) >= ALL (SELECT SUM(x) FROM T GROUP BY g)", "a|90"},
	{"SELECT g, SUM(x) AS s FROM W GROUP BY g HAVING NOT SUM(x) >= ALL (SELECT SUM(x) FROM T GROUP BY g)", "b|20"},
	{"SELECT g, SUM(x) AS s FROM W GROUP BY g HAVING SUM(x) > ANY (SELECT SUM(x) FROM T WHERE T.g = W.g GROUP BY g)", ""},
	{"SELECT id FROM W GROUP BY id HAVING id > ANY (SELECT id FROM T WHERE id < 3) ORDER BY id", "2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE id > ANY (SELECT id FROM W WHERE id < 3) UNION SELECT id FROM W WHERE id > ALL (SELECT id FROM W WHERE id < 6)", "2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE id > ANY (SELECT id FROM W WHERE id < 3) EXCEPT SELECT id FROM W WHERE id > ALL (SELECT id FROM W WHERE id < 6)", "2 ; 3 ; 4 ; 5"},
	{"SELECT id, SUM(x) OVER (PARTITION BY g) AS s FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4)", "1|90 ; 2|90 ; 3|90 ; 4|90 ; 7|15"},
}

var quantifiedErrors = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT id FROM W WHERE x > ANY SELECT x FROM T", 156, "Incorrect syntax near the keyword 'SELECT'."},
	{"SELECT id FROM W WHERE x > SOME SELECT", 156, "Incorrect syntax near the keyword 'SELECT'."},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T ORDER BY x)", 1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."},
	{"SELECT id FROM W WHERE x > ANY (SELECT id, x FROM T)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE x > ANY (SELECT * FROM T)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE x = ANY (SELECT id, x FROM T)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE x = ALL (SELECT id, x FROM T)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE x IN (SELECT id, x FROM T)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE x > ANY (1, 2)", 102, "Incorrect syntax near '1'."},
	{"SELECT id FROM W WHERE x > ANY ()", 102, "Incorrect syntax near ')'."},
	{"SELECT id FROM W WHERE x > ANY (x)", 102, "Incorrect syntax near 'x'."},
	{"SELECT id FROM W WHERE x > ANY", 102, "Incorrect syntax near 'ANY'."},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T))", 102, "Incorrect syntax near ')'."},
	{"SELECT id FROM W WHERE x BETWEEN ANY (SELECT x FROM T) AND 5", 156, "Incorrect syntax near the keyword 'ANY'."},
	{"SELECT id FROM W WHERE x IN ANY (SELECT x FROM T)", 156, "Incorrect syntax near the keyword 'ANY'."},
	{"SELECT id FROM W WHERE g LIKE ANY (SELECT g FROM T)", 156, "Incorrect syntax near the keyword 'ANY'."},
	{"SELECT id FROM W WHERE x IS ANY (SELECT x FROM T)", 156, "Incorrect syntax near the keyword 'ANY'."},
	{"SELECT id FROM W WHERE x > ANY ALL (SELECT x FROM T)", 156, "Incorrect syntax near the keyword 'ALL'."},
	{"SELECT id FROM W WHERE x > ANY (ANY (SELECT x FROM T))", 156, "Incorrect syntax near the keyword 'ANY'."},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4) > 1", 102, "Incorrect syntax near '>'."},
	{"SELECT id FROM W WHERE x = ANY (VALUES (5), (15))", 156, "Incorrect syntax near the keyword 'VALUES'."},
	{"SELECT id FROM W WHERE x > ANY (WITH c AS (SELECT 1 AS a) SELECT a FROM c)", 156, "Incorrect syntax near the keyword 'WITH'."},
	{"SELECT id FROM W ANY WHERE x > 1", 156, "Incorrect syntax near the keyword 'ANY'."},
	{"SELECT any FROM W", 156, "Incorrect syntax near the keyword 'any'."},
	{"SELECT id FROM W WHERE some = 1", 156, "Incorrect syntax near the keyword 'some'."},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4) COLLATE Latin1_General_CS_AS", 156, "Incorrect syntax near the keyword 'COLLATE'."},
	{"SELECT id FROM W WHERE x > ANY ((SELECT 1), (SELECT 2))", 102, "Incorrect syntax near ','."},
	{"SELECT id FROM W WHERE x = (SELECT id, x FROM T WHERE id = 1)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE x = ANY (SELECT x FROM T ORDER BY x)", 1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."},
	{"SELECT id FROM W WHERE x IN (SELECT x FROM T ORDER BY x)", 1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4) AND", 102, "Incorrect syntax near 'AND'."},
	{"SELECT id FROM W WHERE x > ANY (SELECT x FROM T WHERE id > 4) x", 102, "Incorrect syntax near 'x'."},
	{"SELECT id FROM W WHERE x > ANY 5", 102, "Incorrect syntax near '5'."},
	{"SELECT id FROM W WHERE x > ANY x", 102, "Incorrect syntax near 'x'."},
	{"SELECT id FROM W WHERE x > ALL ()", 102, "Incorrect syntax near ')'."},
	{"SELECT id FROM W WHERE x > ALL (1)", 102, "Incorrect syntax near '1'."},
	{"SELECT id FROM W WHERE x > SOME (1, 2)", 102, "Incorrect syntax near '1'."},
	{"SELECT id FROM W WHERE x > SOME", 102, "Incorrect syntax near 'SOME'."},
	{"SELECT id FROM W WHERE x = ANY (SELECT x FROM T WHERE id > 4 UNION SELECT x, id FROM T)", 205, "All queries combined using a UNION, INTERSECT or EXCEPT operator must have an equal number of expressions in their target lists."},
}

func TestAnyAllAndSomeCompareAValueWithTheRowsOfASubSelect(t *testing.T) {
	for _, c := range quantifiedAnswers {
		rows, err := runToError(subSelectSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAnyAllAndSomeRaiseTheErrorsSQLServerRaises(t *testing.T) {
	for _, c := range quantifiedErrors {
		_, err := runToError(subSelectSQL(c.sql))
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s\n error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

// A sub-select that answers a value or a list has one column, and no nested query has an ORDER BY without a TOP or an OFFSET; a HAVING reads its IN list.
var subSelectShapeAnswers = []struct{ sql, want string }{
	{"SELECT id FROM W WHERE x IN ((SELECT x FROM T WHERE id = 5), 15)", "5 ; 7"},
	{"SELECT id FROM W WHERE x IN (1, (SELECT x FROM T WHERE id = 5))", "5"},
	{"SELECT id FROM W WHERE x IN (SELECT q.* FROM (SELECT x FROM T) q WHERE q.x > W.x - 100)", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE x > ANY (SELECT * FROM (SELECT x FROM T) q WHERE q.x > W.x)", ""},
	{"SELECT g FROM W GROUP BY g HAVING g IN (SELECT g FROM T WHERE T.g = W.g) ORDER BY g", "a ; b"},
	{"SELECT g FROM W GROUP BY g HAVING SUM(x) IN (SELECT SUM(x) FROM T GROUP BY g) ORDER BY g", "a ; b"},
	{"SELECT g FROM W GROUP BY g HAVING SUM(x) > (SELECT MAX(x) FROM T WHERE T.g = W.g) ORDER BY g", "a ; b"},
	{"SELECT g FROM W GROUP BY g HAVING SUM(x) > (SELECT SUM(x) FROM T WHERE id < 3) ORDER BY g", "a"},
	{"SELECT id FROM W WHERE x IN ((SELECT x FROM T WHERE id > 4))", "5 ; 7"},
	{"SELECT id FROM W WHERE x IN (((SELECT x FROM T WHERE id = 5)))", "5"},
	{"SELECT * FROM (SELECT TOP 2 id FROM W ORDER BY id DESC) q", "7 ; 6"},
	{"SELECT * FROM (SELECT id FROM W ORDER BY id OFFSET 5 ROWS) q", "6 ; 7"},
	{"WITH c AS (SELECT TOP 2 id FROM W ORDER BY id) SELECT * FROM c", "1 ; 2"},
	{"SELECT id FROM W WHERE EXISTS (SELECT x, id FROM T)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT (SELECT TOP 1 x FROM T ORDER BY x) AS q", "NULL"},
	{"SELECT id FROM W CROSS APPLY (SELECT TOP 1 x FROM T WHERE T.id = W.id ORDER BY x) a", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE id IN (SELECT id FROM T WHERE T.g = W.g AND id > 6)", "7"},
}

var subSelectShapeErrors = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT id FROM W WHERE id > 100 AND x = (SELECT id, x FROM T WHERE T.g = W.g)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT W.id FROM W JOIN T ON W.id = T.id AND W.x IN (SELECT * FROM T)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT W.id FROM W JOIN T ON W.id = T.id AND W.x > ANY (SELECT * FROM T)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT W.id FROM W JOIN T ON W.id = T.id AND W.id > 100 AND W.x > ANY (SELECT * FROM T WHERE T.g = W.g)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE id > 100 AND x IN (SELECT id, x FROM T WHERE T.g = W.g)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE id > 100 AND x > ANY (SELECT id, x FROM T WHERE T.g = W.g)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE id > 100 AND x > ALL (SELECT * FROM T WHERE T.g = W.g)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE id > 100 AND x = (SELECT T.* FROM T WHERE T.g = W.g)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE x IN (SELECT id, x FROM T)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE x IN (SELECT x FROM T ORDER BY x)", 1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."},
	{"SELECT id FROM W WHERE x = (SELECT id, x FROM T WHERE id = 1)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE EXISTS (SELECT x FROM T ORDER BY x)", 1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."},
	{"SELECT (SELECT x FROM T ORDER BY x) AS q", 1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."},
	{"SELECT (SELECT x, id FROM T) AS q", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT * FROM (SELECT id FROM W ORDER BY id) q", 1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."},
	{"WITH c AS (SELECT id FROM W ORDER BY id) SELECT * FROM c", 1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."},
	{"SELECT id FROM W WHERE x IN (SELECT id, x FROM T ORDER BY x)", 1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."},
	{"SELECT id FROM W WHERE x = (SELECT * FROM T WHERE id = 1)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE x IN (SELECT * FROM T)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE 1 = 0 AND x IN (SELECT id, x FROM T)", 116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
	{"SELECT id FROM W WHERE x IN (SELECT x FROM T UNION SELECT 1 ORDER BY 1)", 1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."},
	{"SELECT id FROM W CROSS APPLY (SELECT x FROM T WHERE T.id = W.id ORDER BY x) a", 1033, "The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."},
}

func TestASubSelectOfAnInListOrAHavingIsReadAsSQLServerReadsIt(t *testing.T) {
	for _, c := range subSelectShapeAnswers {
		rows, err := runToError(subSelectSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestASubSelectWithTheWrongColumnsOrAnOrderByIsRefusedAsSQLServerRefusesIt(t *testing.T) {
	for _, c := range subSelectShapeErrors {
		_, err := runToError(subSelectSQL(c.sql))
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s\n error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}
