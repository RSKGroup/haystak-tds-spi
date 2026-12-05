// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// A sub-select (IN, NOT IN, EXISTS, ANY, ALL, scalar; correlated or not) in a statement over a system view, an INFORMATION_SCHEMA view or a temporary table is run; each answer is SQL Server 2022's over the same two tables (1453).
func TestASubSelectOverASystemViewOrATempTableIsRun(t *testing.T) {
	b := inmem.New()
	for _, sql := range []string{
		"DROP TABLE categories", "DROP TABLE depts", "DROP TABLE emps", "DROP TABLE items", "DROP TABLE orders", "DROP TABLE product_tags",
		"DROP TABLE products", "DROP TABLE readings", "DROP TABLE sales", "DROP TABLE typed", "DROP TABLE users",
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
		{`SELECT major_id FROM sys.extended_properties`, "", ""},
		{`SELECT tbl.name AS [Name], SCHEMA_NAME(tbl.schema_id) AS [Schema], CAST(CASE WHEN tbl.is_ms_shipped = 1 THEN 1 WHEN (SELECT major_id FROM sys.extended_properties WHERE major_id = tbl.object_id AND minor_id = 0 AND class = 1 AND name = N'microsoft_database_tools_support') IS NOT NULL THEN 1 ELSE 0 END AS int) AS [IsSystemObject] FROM sys.tables AS tbl WHERE (CAST(CASE WHEN tbl.is_ms_shipped = 1 THEN 1 WHEN (SELECT major_id FROM sys.extended_properties WHERE major_id = tbl.object_id AND minor_id = 0 AND class = 1 AND name = N'microsoft_database_tools_support') IS NOT NULL THEN 1 ELSE 0 END AS bit)=0) ORDER BY [Schema] ASC, [Name] ASC`, "tg|dbo|0 ; tj|dbo|0", ""},
		{`SELECT clmns.name AS [Name], (SELECT COUNT(*) FROM sys.index_columns ic WHERE ic.object_id = clmns.object_id AND ic.column_id = clmns.column_id) AS [IndexCount] FROM sys.tables AS tbl INNER JOIN sys.all_columns AS clmns ON clmns.object_id = tbl.object_id WHERE tbl.name = N'tg' ORDER BY clmns.column_id`, "id|0 ; g|0 ; x|0", ""},
		{`SELECT i.name AS [Name], i.index_id AS [ID], CAST(CASE WHEN EXISTS (SELECT 1 FROM sys.index_columns ic WHERE ic.object_id = i.object_id AND ic.index_id = i.index_id) THEN 1 ELSE 0 END AS int) AS [HasColumns] FROM sys.tables AS tbl INNER JOIN sys.indexes AS i ON i.object_id = tbl.object_id WHERE tbl.name = N'tg' ORDER BY i.index_id`, "NULL|0|0", ""},
		{`SELECT t.name FROM sys.tables t WHERE t.object_id IN (SELECT c.object_id FROM sys.columns c WHERE c.name = 'g') ORDER BY t.name`, "tg", ""},
		{`SELECT t.name FROM sys.tables t WHERE t.object_id NOT IN (SELECT c.object_id FROM sys.columns c WHERE c.name = 'g') ORDER BY t.name`, "tj", ""},
		{`SELECT t.name FROM sys.tables t WHERE EXISTS (SELECT 1 FROM sys.columns c WHERE c.object_id = t.object_id AND c.name = 'g') ORDER BY t.name`, "tg", ""},
		{`SELECT t.name FROM sys.tables t WHERE NOT EXISTS (SELECT 1 FROM sys.columns c WHERE c.object_id = t.object_id AND c.name = 'zzz') ORDER BY t.name`, "tg ; tj", ""},
		{`SELECT t.name FROM sys.tables t WHERE NOT EXISTS (SELECT 1 FROM sys.columns c WHERE c.object_id = t.object_id AND c.name = 'g') ORDER BY t.name`, "tj", ""},
		{`SELECT name FROM sys.tables WHERE name IN (SELECT name FROM sys.tables) ORDER BY name`, "tg ; tj", ""},
		{`SELECT name FROM sys.tables WHERE object_id IN (SELECT object_id FROM sys.columns) ORDER BY name`, "tg ; tj", ""},
		{`SELECT name FROM sys.tables WHERE object_id = (SELECT object_id FROM sys.tables WHERE name = 'tg')`, "tg", ""},
		{`SELECT (SELECT COUNT(*) FROM sys.columns c WHERE c.object_id = t.object_id) AS n, t.name FROM sys.tables t ORDER BY t.name`, "3|tg ; 3|tj", ""},
		{`SELECT t.name, (SELECT MAX(c.column_id) FROM sys.columns c WHERE c.object_id = t.object_id) AS m FROM sys.tables t ORDER BY t.name`, "tg|3 ; tj|3", ""},
		{`SELECT t.name FROM sys.tables t WHERE t.name IN (SELECT o.name FROM sys.objects o WHERE o.type = 'U') ORDER BY t.name`, "tg ; tj", ""},
		{`SELECT c.name, c.column_id FROM sys.columns c WHERE c.column_id > (SELECT MIN(c2.column_id) FROM sys.columns c2 WHERE c2.object_id = c.object_id) AND c.object_id = OBJECT_ID('tg') ORDER BY c.column_id`, "g|2 ; x|3", ""},
		{`SELECT c.name FROM sys.columns c WHERE c.object_id = OBJECT_ID('tg') AND c.column_id >= ALL (SELECT c2.column_id FROM sys.columns c2 WHERE c2.object_id = c.object_id)`, "x", ""},
		{`SELECT c.name FROM sys.columns c WHERE c.object_id = OBJECT_ID('tg') AND c.column_id = ANY (SELECT c2.column_id FROM sys.columns c2 WHERE c2.object_id = c.object_id AND c2.column_id > 1) ORDER BY c.column_id`, "g ; x", ""},
		{`SELECT t.name FROM sys.tables t WHERE t.name = 'tg' AND EXISTS (SELECT 1 FROM sys.schemas s WHERE s.schema_id = t.schema_id AND s.name = 'dbo')`, "tg", ""},
		{`SELECT t.name, (SELECT s.name FROM sys.schemas s WHERE s.schema_id = t.schema_id) AS sn FROM sys.tables t ORDER BY t.name`, "tg|dbo ; tj|dbo", ""},
		{`SELECT s.name FROM sys.schemas s WHERE s.schema_id IN (SELECT t.schema_id FROM sys.tables t) ORDER BY s.name`, "dbo", ""},
		{`SELECT s.name FROM sys.schemas s WHERE EXISTS (SELECT 1 FROM sys.tables t WHERE t.schema_id = s.schema_id) ORDER BY s.name`, "dbo", ""},
		{`SELECT o.name FROM sys.objects o WHERE o.type = 'U' AND o.object_id IN (SELECT c.object_id FROM sys.columns c WHERE c.name = 'x') ORDER BY o.name`, "tg", ""},
		{`SELECT ty.name FROM sys.types ty WHERE ty.user_type_id IN (SELECT c.user_type_id FROM sys.columns c WHERE c.object_id = OBJECT_ID('tg') AND c.column_id = 1) ORDER BY ty.name`, "int", ""},
		{`SELECT c.COLUMN_NAME FROM INFORMATION_SCHEMA.COLUMNS c WHERE c.TABLE_NAME IN (SELECT t.TABLE_NAME FROM INFORMATION_SCHEMA.TABLES t WHERE t.TABLE_NAME = 'tg') ORDER BY c.ORDINAL_POSITION`, "id ; g ; x", ""},
		{`SELECT t.TABLE_NAME FROM INFORMATION_SCHEMA.TABLES t WHERE EXISTS (SELECT 1 FROM INFORMATION_SCHEMA.COLUMNS c WHERE c.TABLE_NAME = t.TABLE_NAME AND c.COLUMN_NAME = 'g') ORDER BY t.TABLE_NAME`, "tg", ""},
		{`SELECT t.TABLE_NAME, (SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS c WHERE c.TABLE_NAME = t.TABLE_NAME) AS n FROM INFORMATION_SCHEMA.TABLES t WHERE t.TABLE_TYPE = 'BASE TABLE' ORDER BY t.TABLE_NAME`, "tg|3 ; tj|3", ""},
		{`SELECT t.TABLE_NAME FROM INFORMATION_SCHEMA.TABLES t WHERE t.TABLE_TYPE = 'BASE TABLE' AND t.TABLE_NAME NOT IN (SELECT c.TABLE_NAME FROM INFORMATION_SCHEMA.COLUMNS c WHERE c.COLUMN_NAME = 'g') ORDER BY t.TABLE_NAME`, "tj", ""},
		{`SELECT t.TABLE_NAME FROM INFORMATION_SCHEMA.TABLES t WHERE t.TABLE_NAME IN (SELECT o.name FROM sys.tables o) ORDER BY t.TABLE_NAME`, "tg ; tj", ""},
		{`SELECT t.name FROM sys.tables t WHERE t.name IN (SELECT TABLE_NAME FROM INFORMATION_SCHEMA.TABLES) ORDER BY t.name`, "tg ; tj", ""},
		{`SELECT t.name FROM sys.tables t WHERE t.name = (SELECT TOP 1 name FROM sys.tables ORDER BY name)`, "tg", ""},
		{`SELECT t.name FROM sys.tables t WHERE t.name IN (SELECT 'tg' UNION SELECT 'zz') ORDER BY t.name`, "tg", ""},
		{`SELECT t.name FROM sys.tables t WHERE t.name = (SELECT 'tg')`, "tg", ""},
		{`SELECT t.name FROM sys.tables t WHERE t.name IN (SELECT name FROM sys.tables WHERE name = 'nosuchtable')`, "", ""},
		{`SELECT t.name FROM sys.tables t WHERE EXISTS (SELECT 1 FROM sys.columns c WHERE c.object_id = t.object_id AND c.nosuch = 1)`, "", "207 Invalid column name 'nosuch'."},
		{`SELECT t.name FROM sys.tables t WHERE t.name IN (SELECT nosuch FROM sys.tables)`, "", "207 Invalid column name 'nosuch'."},
		{`SELECT t.name FROM sys.tables t WHERE t.name IN (SELECT name, object_id FROM sys.tables)`, "", "116 Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."},
		{`SELECT t.name FROM sys.tables t WHERE t.name = N'tg' AND (SELECT COUNT(*) FROM sys.columns c WHERE c.object_id = t.object_id) = 3`, "tg", ""},
		{`SELECT t.name FROM sys.tables t GROUP BY t.name, t.object_id HAVING (SELECT COUNT(*) FROM sys.columns c WHERE c.object_id = t.object_id) > 3 ORDER BY t.name`, "", ""},
		{`SELECT t.name FROM sys.tables t ORDER BY (SELECT COUNT(*) FROM sys.columns c WHERE c.object_id = t.object_id) DESC, t.name`, "tg ; tj", ""},
		{`SELECT TOP (1) t.name FROM sys.tables t WHERE EXISTS (SELECT 1 FROM sys.columns c WHERE c.object_id = t.object_id) ORDER BY t.name`, "tg", ""},
		{`SELECT DISTINCT t.name FROM sys.tables t WHERE t.object_id IN (SELECT c.object_id FROM sys.columns c) ORDER BY t.name`, "tg ; tj", ""},
		{`SELECT t.name FROM sys.tables t JOIN sys.schemas s ON s.schema_id = t.schema_id WHERE EXISTS (SELECT 1 FROM sys.columns c WHERE c.object_id = t.object_id AND c.name = 'g') ORDER BY t.name`, "tg", ""},
		{`SELECT t.name FROM sys.tables t JOIN sys.schemas s ON s.schema_id = t.schema_id WHERE t.object_id IN (SELECT c.object_id FROM sys.columns c WHERE c.name = 'g') AND s.name = 'dbo' ORDER BY t.name`, "tg", ""},
		{`SELECT t.name, (SELECT COUNT(*) FROM sys.columns c WHERE c.object_id = t.object_id) AS n FROM sys.tables t JOIN sys.schemas s ON s.schema_id = t.schema_id WHERE s.name = 'dbo' ORDER BY t.name`, "tg|3 ; tj|3", ""},
		{`SELECT t.name FROM sys.tables t WHERE t.name = 'tg' OR EXISTS (SELECT 1 FROM sys.columns c WHERE c.object_id = t.object_id AND c.name = 'tid') ORDER BY t.name`, "tg ; tj", ""},
		{`SELECT t.name FROM sys.tables t WHERE NOT (t.name = 'tg' AND EXISTS (SELECT 1 FROM sys.columns c WHERE c.object_id = t.object_id AND c.name = 'x')) ORDER BY t.name`, "tj", ""},
		{`SELECT t.name FROM sys.tables t WHERE CASE WHEN EXISTS (SELECT 1 FROM sys.columns c WHERE c.object_id = t.object_id AND c.name = 'x') THEN 1 ELSE 0 END = 1`, "tg", ""},
		{`CREATE TABLE #a (id INT, v INT); INSERT INTO #a VALUES (1, 10), (2, 20), (3, 20); SELECT id FROM #a WHERE id IN (SELECT id FROM #a WHERE v = 20) ORDER BY id`, "2 ; 3", ""},
		{`CREATE TABLE #a (id INT, v INT); INSERT INTO #a VALUES (1, 10), (2, 20), (3, 20); SELECT a.id FROM #a a WHERE EXISTS (SELECT 1 FROM #a b WHERE b.v = a.v AND b.id <> a.id) ORDER BY a.id`, "2 ; 3", ""},
		{`CREATE TABLE #a (id INT, v INT); INSERT INTO #a VALUES (1, 10), (2, 20), (3, 20); SELECT a.id, (SELECT COUNT(*) FROM #a b WHERE b.v = a.v) AS n FROM #a a ORDER BY a.id`, "1|1 ; 2|2 ; 3|2", ""},
		{`CREATE TABLE #a (id INT, v INT); INSERT INTO #a VALUES (1, 10), (2, 20), (3, 20); SELECT a.id FROM #a a WHERE a.v = (SELECT MAX(v) FROM #a) ORDER BY a.id`, "2 ; 3", ""},
		{`CREATE TABLE #a (id INT, v INT); INSERT INTO #a VALUES (1, 10), (2, 20), (3, 20); SELECT a.id FROM #a a WHERE a.v > ALL (SELECT v FROM #a WHERE id = 1) ORDER BY a.id`, "2 ; 3", ""},
		{`CREATE TABLE #a (id INT, v INT); INSERT INTO #a VALUES (1, 10), (2, 20), (3, 20); SELECT a.id FROM #a a WHERE a.id NOT IN (SELECT id FROM #a WHERE v = 10) ORDER BY a.id`, "2 ; 3", ""},
		{`CREATE TABLE #a (id INT, v INT); INSERT INTO #a VALUES (1, 10), (2, 20), (3, 20); SELECT a.id FROM #a a WHERE a.v IN (SELECT t.id FROM sys.tables t WHERE t.name = 'zz')`, "", "207 Invalid column name 'id'."},
		{`CREATE TABLE #a (id INT, v INT); INSERT INTO #a VALUES (1, 10), (2, 20), (3, 20); SELECT a.id, (SELECT COUNT(*) FROM sys.columns c WHERE c.name = 'tid') AS n FROM #a a WHERE a.id = 1`, "1|1", ""},
		{`SELECT g.id FROM tg g WHERE g.id IN (SELECT t.tid FROM tj t) ORDER BY g.id`, "1 ; 2", ""},
		{`SELECT g.id FROM tg g WHERE EXISTS (SELECT 1 FROM tj t WHERE t.tid = g.id) ORDER BY g.id`, "1 ; 2", ""},
		{`SELECT g.id, (SELECT COUNT(*) FROM tj t WHERE t.tid = g.id) AS n FROM tg g WHERE g.id < 4 ORDER BY g.id`, "1|1 ; 2|2 ; 3|0", ""},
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

type scanCounter struct {
	*inmem.Backend
	scans map[string]int
}

func (c *scanCounter) Scan(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	c.scans[q.Table]++
	return c.Backend.Scan(ctx, q)
}

// A sub-select that reads nothing of the outer statement is run once, however many rows the system view has.
func TestANonCorrelatedSubSelectOverASystemViewIsRunOnce(t *testing.T) {
	b := &scanCounter{Backend: inmem.New(), scans: map[string]int{}}
	rs, err := engine.Query(context.Background(), b, "SELECT name FROM sys.tables WHERE name IN (SELECT name FROM users)")
	if err != nil {
		t.Fatal(err)
	}
	rs.Close()
	if b.scans["users"] != 1 {
		t.Errorf("users was scanned %d times, want 1", b.scans["users"])
	}
}
