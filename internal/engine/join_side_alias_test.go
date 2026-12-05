// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// A WHERE that names a joined source by its alias reads each side of a join of system views, temporary tables and stored tables, and a qualifier no source carries is still Msg 4104; each answer is SQL Server 2022's over the same tables.
func TestAWhereNamesAJoinedSideByItsAlias(t *testing.T) {
	b := inmem.New()
	for _, sql := range []string{
		"CREATE TABLE tg (id INT, g VARCHAR(5), x INT)",
		"CREATE TABLE tj (id INT, tid INT, tag VARCHAR(5))",
		"INSERT INTO tg (id, g, x) VALUES (1, 'a', 10), (2, 'a', 20), (3, 'a', 20), (4, 'a', 40), (5, 'b', 5), (6, 'b', NULL), (7, 'b', 15)",
		"INSERT INTO tj (id, tid, tag) VALUES (1, 1, 'p'), (2, 2, 'q'), (3, 2, 'r'), (4, 9, 's')",
	} {
		if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, c := range []struct{ sql, rows, err string }{
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' ORDER BY c.column_id`, "id ; g ; x", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.types t ON c.user_type_id = t.user_type_id WHERE c.column_id = 1 AND c.object_id = OBJECT_ID('tg')`, "id", ""},
		{`SELECT c.name, ty.name FROM sys.columns c JOIN sys.types ty ON c.user_type_id = ty.user_type_id JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' AND c.column_id <> 2 ORDER BY c.column_id`, "id|int ; x|int", ""},
		{`SELECT t.name, c.name FROM sys.tables t LEFT JOIN sys.columns c ON c.object_id = t.object_id WHERE t.name = 'tg' ORDER BY c.column_id`, "tg|id ; tg|g ; tg|x", ""},
		{`SELECT t.name, c.name FROM sys.tables t LEFT JOIN sys.columns c ON c.object_id = t.object_id AND c.column_id > 1 WHERE t.name = 'tg' ORDER BY c.column_id`, "tg|g ; tg|x", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' AND c.column_id > 1 ORDER BY c.column_id`, "g ; x", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE c.column_id = 2 AND t.name = 'tg'`, "g", ""},
		{`SELECT t.name, s.name FROM sys.tables t JOIN sys.schemas s ON t.schema_id = s.schema_id WHERE s.name = 'dbo' AND t.name = 'tg'`, "tg|dbo", ""},
		{`SELECT o.name, o.type_desc FROM sys.objects o JOIN sys.schemas s ON o.schema_id = s.schema_id WHERE s.name = 'dbo' AND o.name = 'tg'`, "tg|USER_TABLE", ""},
		{`SELECT t.name, COUNT(*) FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' GROUP BY t.name`, "tg|3", ""},
		{`SELECT t.name, COUNT(*) AS n FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' AND c.column_id < 3 GROUP BY t.name HAVING COUNT(*) > 1`, "tg|2", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' ORDER BY t.name, c.name DESC`, "x ; id ; g", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id JOIN sys.schemas s ON t.schema_id = s.schema_id WHERE s.name = 'dbo' AND t.name = 'tg' AND c.column_id <> 2 ORDER BY c.column_id`, "id ; x", ""},
		{`SELECT columns.name FROM sys.columns JOIN sys.tables ON columns.object_id = tables.object_id WHERE tables.name = 'tg' ORDER BY columns.column_id`, "id ; g ; x", ""},
		{`SELECT c.name FROM sys.columns AS c INNER JOIN sys.tables AS t ON c.object_id = t.object_id WHERE (t.name = 'tg' OR t.name = 'tj') AND c.column_id = 1 ORDER BY c.name`, "id ; id", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name IN ('tg', 'tj') AND c.name LIKE 't%' ORDER BY c.name`, "tag ; tid", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' AND NOT c.column_id = 1 ORDER BY c.column_id`, "g ; x", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE T.NAME = 'tg' ORDER BY C.COLUMN_ID`, "id ; g ; x", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE z.name = 'tg'`, "", "4104 The multi-part identifier \"z.name\" could not be bound."},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.nosuch = 'tg'`, "", "207 Invalid column name 'nosuch'."},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE c.name = 'x' AND z.name = 'tg'`, "", "4104 The multi-part identifier \"z.name\" could not be bound."},
		{`SELECT t.name, d.n FROM sys.tables t JOIN (SELECT 1 AS n) d ON 1 = 1 WHERE t.name = 'tg' AND d.n = 1`, "tg|1", ""},
		{`SELECT d.n, t.name FROM (SELECT 1 AS n) d JOIN sys.tables t ON 1 = 1 WHERE t.name = 'tg' AND d.n = 1`, "1|tg", ""},
		{`SELECT t.name, g.id FROM sys.tables t JOIN tg g ON g.id = 1 WHERE t.name = 'tg' AND g.x = 10`, "tg|1", ""},
		{`SELECT g.id, t.name FROM tg g JOIN sys.tables t ON t.name = 'tg' WHERE g.id = 2 AND t.name = 'tg'`, "2|tg", ""},
		{`SELECT g.id, j.tag FROM tg g JOIN tj j ON j.tid = g.id WHERE g.g = 'a' AND j.tag = 'q'`, "2|q", ""},
		{`SELECT g.id, j.tag FROM tg g LEFT JOIN tj j ON j.tid = g.id WHERE g.id < 4 AND j.tag IS NULL`, "3|NULL", ""},
		{`SELECT g.id, j.tag FROM tg g LEFT JOIN tj j ON j.tid = g.id WHERE g.id < 4 ORDER BY g.id, j.tag`, "1|p ; 2|q ; 2|r ; 3|NULL", ""},
		{`SELECT g.id, j.tag FROM tg g RIGHT JOIN tj j ON j.tid = g.id WHERE j.tag = 's'`, "NULL|s", ""},
		{`SELECT g.id, j.tag FROM tg g FULL JOIN tj j ON j.tid = g.id WHERE j.tag = 'r' OR g.id = 7 ORDER BY g.id`, "2|r ; 7|NULL", ""},
		{`SELECT g.id, j.tag FROM tg g JOIN tj j ON j.tid = g.id WHERE z.id = 1`, "", "4104 The multi-part identifier \"z.id\" could not be bound."},
		{`SELECT g.id FROM tg g JOIN tj j ON j.tid = g.id WHERE j.nosuch = 1`, "", "207 Invalid column name 'nosuch'."},
		{`SELECT tg.id, tj.tag FROM tg JOIN tj ON tj.tid = tg.id WHERE tg.g = 'a' AND tj.tag = 'r'`, "2|r", ""},
		{`SELECT g.id, d.m FROM tg g JOIN (SELECT tid, MAX(id) AS m FROM tj GROUP BY tid) d ON d.tid = g.id WHERE d.m = 3 AND g.g = 'a'`, "2|3", ""},
		{`SELECT g.id, d.tag FROM tg g JOIN (SELECT tid, tag FROM tj WHERE id > 1) d ON d.tid = g.id WHERE d.tag = 'r'`, "2|r", ""},
		{`SELECT g.id FROM tg g JOIN tj j ON j.tid = g.id WHERE g.id IN (SELECT tid FROM tj WHERE tag = 'q') AND j.tag = 'q'`, "2", ""},
		{`SELECT g.id FROM tg g JOIN tj j ON j.tid = g.id WHERE EXISTS (SELECT 1 FROM tj k WHERE k.tid = g.id AND k.tag = 'r') AND j.tag = 'r'`, "2", ""},
		{`WITH c AS (SELECT id, g FROM tg) SELECT c.id, j.tag FROM c JOIN tj j ON j.tid = c.id WHERE c.g = 'a' AND j.tag = 'r'`, "2|r", ""},
		{`SELECT g.id, v.n FROM tg g CROSS APPLY (SELECT COUNT(*) AS n FROM tj j WHERE j.tid = g.id) v WHERE g.id < 3 AND v.n > 0 ORDER BY g.id`, "1|1 ; 2|2", ""},
		{`SELECT g.id FROM tg g, tj j WHERE j.tid = g.id AND j.tag = 'q' AND g.g = 'a'`, "2", ""},
		{`CREATE TABLE #a (id INT, v INT); CREATE TABLE #b (id INT, w INT); INSERT INTO #a VALUES (1, 10), (2, 20); INSERT INTO #b VALUES (1, 100), (2, 200); SELECT a.id, b.w FROM #a a JOIN #b b ON a.id = b.id WHERE b.w = 200`, "2|200", ""},
		{`CREATE TABLE #a (id INT, v INT); CREATE TABLE #b (id INT, w INT); INSERT INTO #a VALUES (1, 10), (2, 20); INSERT INTO #b VALUES (1, 100), (2, 200); SELECT a.id, b.w FROM #a a JOIN #b b ON a.id = b.id WHERE a.v = 10 AND b.w = 100`, "1|100", ""},
		{`CREATE TABLE #a (id INT, v INT); CREATE TABLE #b (id INT, w INT); INSERT INTO #a VALUES (1, 10), (2, 20); INSERT INTO #b VALUES (1, 100), (2, 200); SELECT a.id, b.w FROM #a a LEFT JOIN #b b ON a.id = b.id WHERE a.v = 20 ORDER BY a.id`, "2|200", ""},
		{`CREATE TABLE #a (id INT, v INT); CREATE TABLE #b (id INT, w INT); INSERT INTO #a VALUES (1, 10), (2, 20); INSERT INTO #b VALUES (1, 100), (2, 200); SELECT a.id, b.w FROM #a a JOIN #b b ON a.id = b.id WHERE z.w = 200`, "", "4104 The multi-part identifier \"z.w\" could not be bound."},
		{`CREATE TABLE #a (id INT, v INT); INSERT INTO #a VALUES (1, 10), (2, 20); SELECT a.id, t.name FROM #a a JOIN sys.tables t ON t.name = 'tg' WHERE a.v = 20 AND t.name = 'tg'`, "2|tg", ""},
		{`CREATE TABLE #a (id INT, v INT); INSERT INTO #a VALUES (1, 10), (2, 20); SELECT a.id, g.x FROM #a a JOIN tg g ON g.id = a.id WHERE a.v = 20 AND g.x = 20`, "2|20", ""},
		{`SELECT a.id, b.id FROM tg a JOIN tg b ON a.id = b.id - 1 WHERE a.g = 'a' AND b.x = 40`, "3|4", ""},
		{`SELECT a.id, b.id FROM sys.tables a JOIN sys.tables b ON a.object_id = b.object_id WHERE a.name = 'tg' AND b.name = 'tg'`, "", "207 Invalid column name 'id'."},
		{`SELECT a.name, b.name FROM sys.columns a JOIN sys.columns b ON a.object_id = b.object_id WHERE a.column_id = 1 AND b.column_id = 2 AND a.object_id = OBJECT_ID('tg')`, "id|g", ""},
		{`SELECT s.name, t.name FROM sys.schemas s JOIN sys.tables t ON t.schema_id = s.schema_id WHERE s.name = 'dbo' AND t.name = 'tj'`, "dbo|tj", ""},
		{`SELECT t.name FROM sys.tables t JOIN sys.schemas s ON t.schema_id = s.schema_id WHERE s.name = 'dbo' AND t.name LIKE 't_' ORDER BY t.name`, "tg ; tj", ""},
		{`SELECT t.name, c.name FROM sys.tables t JOIN sys.columns c ON c.object_id = t.object_id WHERE t.name = 'tj' AND c.name <> 'id' ORDER BY c.column_id`, "tj|tid ; tj|tag", ""},
		{`SELECT TOP 1 c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' ORDER BY c.column_id DESC`, "x", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' AND c.name IN ('id', 'x') ORDER BY c.column_id`, "id ; x", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' AND c.column_id BETWEEN 2 AND 3 ORDER BY c.column_id`, "g ; x", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' AND c.column_id + 1 = 2`, "id", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE EXISTS (SELECT 1 FROM sys.tables u WHERE u.object_id = t.object_id AND u.name = 'tg') AND c.column_id = 1`, "id", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.name = 'tg' AND t.name = c.name`, "", ""},
		{`SELECT c.name FROM sys.columns c JOIN sys.tables t ON c.object_id = t.object_id WHERE t.object_id = c.object_id AND t.name = 'tj' AND c.column_id = 3`, "tag", ""},
	} {
		rs, err := engine.Query(context.Background(), b, c.sql)
		var rows [][]any
		if err == nil {
			for rs.Next() {
				v, verr := rs.Values()
				if verr != nil {
					err = verr
					break
				}
				rows = append(rows, v)
			}
			if err == nil {
				err = rs.Err()
			}
			rs.Close()
		}
		got := ""
		if err != nil {
			got = sqlErrorText(err)
		}
		if rowText(rows) != c.rows || got != c.err {
			t.Errorf("%s\n got rows %q error %q\nwant rows %q error %q", c.sql, rowText(rows), got, c.rows, c.err)
		}
	}
}
