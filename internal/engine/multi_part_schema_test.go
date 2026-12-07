// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// bindAnswer is the rows of a statement, or each error of its batch as its number and text, joined by " | ".
func bindAnswer(t *testing.T, b tds.Backend, sql string) string {
	t.Helper()
	res, _, err := engine.NewSession(b, "q407db").ExecBatch(context.Background(), sql)
	if err != nil {
		var out []string
		for _, e := range exec.SplitErrors(err) {
			out = append(out, sqlErrorText(e))
		}
		return strings.Join(out, " | ")
	}
	var data [][]any
	last := res[len(res)-1]
	defer last.Rows.Close()
	for last.Rows.Next() {
		v, verr := last.Rows.Values()
		if verr != nil {
			return fmt.Sprint(rowText(data), " !! ", sqlErrorText(verr))
		}
		data = append(data, v)
	}
	if e := last.Rows.Err(); e != nil {
		return fmt.Sprint(rowText(data), " !! ", sqlErrorText(e))
	}
	return rowText(data)
}

// A column written with a schema that no source has is Msg 4104 (1528): the schema of a three-part name, and the database of a four-part one, must be those of the table or view it names, unaliased; each answer is SQL Server 2022's over D, R, W and vOK.
func TestAColumnWithASchemaNoSourceHasIsNotBound(t *testing.T) {
	b := storedFixture(t, append(append([]string{}, outerBareSetup...), lazyProjectionSetup...)...)
	for _, c := range []struct{ sql, want string }{
		{"SELECT nosuch.D.Id FROM D", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT dbo.D.Id FROM D", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT dbo.D.Id FROM dbo.D", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT D.Id FROM D", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT D.Id FROM dbo.D", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT x.Id FROM D x", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT dbo.D.Id, dbo.D.n FROM D WHERE dbo.D.n > 10 ORDER BY dbo.D.Id", "2|20 ; 3|20"},
		{"SELECT nosuch.D.Id FROM D WHERE Id > 99", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT TOP 0 nosuch.D.Id FROM D", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT nosuch.D.Id AS q FROM D", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT sys.D.Id FROM D", "4104 The multi-part identifier \"sys.D.Id\" could not be bound."},
		{"SELECT INFORMATION_SCHEMA.D.Id FROM D", "4104 The multi-part identifier \"INFORMATION_SCHEMA.D.Id\" could not be bound."},
		{"SELECT sys.D.Id FROM dbo.D", "4104 The multi-part identifier \"sys.D.Id\" could not be bound."},
		{"SELECT dbo.R.Id FROM D", "4104 The multi-part identifier \"dbo.R.Id\" could not be bound."},
		{"SELECT dbo.D.Id FROM D x", "4104 The multi-part identifier \"dbo.D.Id\" could not be bound."},
		{"SELECT dbo.D.Id FROM D AS x", "4104 The multi-part identifier \"dbo.D.Id\" could not be bound."},
		{"SELECT nosuch.dbo.D.Id FROM D", "4104 The multi-part identifier \"nosuch.dbo.D.Id\" could not be bound."},
		{"SELECT nosuch.dbo.D.Id FROM dbo.D", "4104 The multi-part identifier \"nosuch.dbo.D.Id\" could not be bound."},
		{"SELECT COUNT(nosuch.D.Id) FROM D", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT SUM(nosuch.D.Id) FROM D", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT MAX(dbo.D.Id) FROM D", "5"},
		{"SELECT CASE WHEN nosuch.D.Id > 1 THEN 1 ELSE 0 END FROM D", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT CASE WHEN dbo.D.Id > 1 THEN 1 ELSE 0 END FROM D ORDER BY dbo.D.Id", "0 ; 1 ; 1 ; 1 ; 1"},
		{"SELECT Id FROM D WHERE nosuch.D.Id = 1", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D WHERE dbo.D.Id = 1", "1"},
		{"SELECT Id FROM D WHERE nosuch.D.Id IN (1, 2)", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound. | 4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D WHERE dbo.D.Id IN (1, 2)", "1 ; 2"},
		{"SELECT Id FROM D WHERE nosuch.D.Id BETWEEN 1 AND 3", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound. | 4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D WHERE nosuch.D.Id IS NULL", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D WHERE dbo.D.n IS NULL", "4"},
		{"SELECT Id FROM D WHERE Id = 1 OR nosuch.D.Id = 2", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D WHERE Id > 99 AND nosuch.D.Id = 2", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D WHERE NOT nosuch.D.Id = 2", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D ORDER BY nosuch.D.Id", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D ORDER BY dbo.D.Id DESC", "5 ; 4 ; 3 ; 2 ; 1"},
		{"SELECT Id FROM D ORDER BY dbo.D.n, dbo.D.Id", "4 ; 5 ; 1 ; 2 ; 3"},
		{"SELECT Id FROM D ORDER BY nosuch.D.Id DESC, Id", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT DISTINCT Id FROM D ORDER BY nosuch.D.Id", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound. | 145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
		{"SELECT Id FROM D UNION SELECT Id FROM R ORDER BY nosuch.D.Id", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound. | 104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
		{"SELECT COUNT(*) FROM D GROUP BY nosuch.D.Id", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT COUNT(*) FROM D GROUP BY dbo.D.n ORDER BY COUNT(*)", "1 ; 1 ; 1 ; 2"},
		{"SELECT n, COUNT(*) FROM D GROUP BY dbo.D.n ORDER BY n", "NULL|1 ; 5|1 ; 10|1 ; 20|2"},
		{"SELECT dbo.D.n, COUNT(*) FROM D GROUP BY dbo.D.n ORDER BY dbo.D.n", "NULL|1 ; 5|1 ; 10|1 ; 20|2"},
		{"SELECT nosuch.D.n, COUNT(*) FROM D GROUP BY nosuch.D.n", "4104 The multi-part identifier \"nosuch.D.n\" could not be bound. | 4104 The multi-part identifier \"nosuch.D.n\" could not be bound."},
		{"SELECT s, COUNT(*) FROM D GROUP BY nosuch.D.s", "4104 The multi-part identifier \"nosuch.D.s\" could not be bound."},
		{"SELECT n, COUNT(*) FROM D GROUP BY n HAVING nosuch.D.n > 1", "4104 The multi-part identifier \"nosuch.D.n\" could not be bound."},
		{"SELECT n, COUNT(*) FROM D GROUP BY n HAVING dbo.D.n > 10", "20|2"},
		{"SELECT a.Id FROM D a JOIN R b ON nosuch.a.Id = b.Id", "4104 The multi-part identifier \"nosuch.a.Id\" could not be bound."},
		{"SELECT a.Id FROM D a JOIN R b ON dbo.a.Id = b.Id", "4104 The multi-part identifier \"dbo.a.Id\" could not be bound."},
		{"SELECT a.Id FROM D a JOIN R b ON a.Id = nosuch.b.Id", "4104 The multi-part identifier \"nosuch.b.Id\" could not be bound."},
		{"SELECT D.Id FROM D JOIN R ON dbo.D.Id = dbo.R.Id ORDER BY D.Id", "1 ; 2 ; 5"},
		{"SELECT D.Id FROM D JOIN R ON nosuch.D.Id = R.Id", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT D.Id FROM D JOIN R ON D.Id = nosuch.R.Id", "4104 The multi-part identifier \"nosuch.R.Id\" could not be bound."},
		{"SELECT D.Id FROM D JOIN R ON dbo.D.Id = R.Id AND nosuch.R.n = 1", "4104 The multi-part identifier \"nosuch.R.n\" could not be bound."},
		{"SELECT D.Id FROM D LEFT JOIN R ON dbo.D.Id = dbo.R.Id WHERE dbo.R.n = 20", "2"},
		{"SELECT D.Id FROM D LEFT JOIN R ON dbo.D.Id = dbo.R.Id WHERE nosuch.R.n = 20", "4104 The multi-part identifier \"nosuch.R.n\" could not be bound."},
		{"SELECT dbo.R.Id FROM D JOIN R ON D.Id = R.Id ORDER BY D.Id", "1 ; 2 ; 5"},
		{"SELECT nosuch.R.Id FROM D JOIN R ON D.Id = R.Id", "4104 The multi-part identifier \"nosuch.R.Id\" could not be bound."},
		{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE dbo.D.Id = R.Id)", "1 ; 2 ; 5"},
		{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE nosuch.D.Id = R.Id)", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE dbo.R.Id = D.Id) ORDER BY Id", "1 ; 2 ; 5"},
		{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE nosuch.R.Id = D.Id)", "4104 The multi-part identifier \"nosuch.R.Id\" could not be bound."},
		{"SELECT Id FROM D WHERE Id IN (SELECT dbo.R.Id FROM R)", "1 ; 2 ; 5"},
		{"SELECT Id FROM D WHERE Id IN (SELECT nosuch.R.Id FROM R)", "4104 The multi-part identifier \"nosuch.R.Id\" could not be bound."},
		{"SELECT (SELECT MAX(dbo.R.Id) FROM R) FROM D WHERE Id = 1", "5"},
		{"SELECT (SELECT MAX(nosuch.R.Id) FROM R) FROM D", "4104 The multi-part identifier \"nosuch.R.Id\" could not be bound."},
		{"SELECT Id FROM D WHERE Id = (SELECT MAX(Id) FROM R WHERE nosuch.R.Id > 0)", "4104 The multi-part identifier \"nosuch.R.Id\" could not be bound."},
		{"SELECT Id, ROW_NUMBER() OVER (ORDER BY nosuch.D.Id) FROM D", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id, ROW_NUMBER() OVER (ORDER BY dbo.D.Id) FROM D ORDER BY Id", "1|1 ; 2|2 ; 3|3 ; 4|4 ; 5|5"},
		{"SELECT Id, SUM(n) OVER (PARTITION BY nosuch.D.s) FROM D", "4104 The multi-part identifier \"nosuch.D.s\" could not be bound."},
		{"SELECT x.Id FROM (SELECT nosuch.D.Id FROM D) x", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT x.Id FROM (SELECT dbo.D.Id FROM D) x ORDER BY x.Id", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT dbo.x.Id FROM (SELECT Id FROM D) x", "4104 The multi-part identifier \"dbo.x.Id\" could not be bound."},
		{"SELECT x.Id FROM (SELECT Id FROM D) x", "1 ; 2 ; 3 ; 4 ; 5"},
		{"WITH c AS (SELECT Id FROM D) SELECT dbo.c.Id FROM c", "4104 The multi-part identifier \"dbo.c.Id\" could not be bound."},
		{"WITH c AS (SELECT Id FROM D) SELECT c.Id FROM c ORDER BY c.Id", "1 ; 2 ; 3 ; 4 ; 5"},
		{"WITH c AS (SELECT nosuch.D.Id FROM D) SELECT c.Id FROM c", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT dbo.vOK.Id FROM vOK ORDER BY dbo.vOK.Id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 8"},
		{"SELECT nosuch.vOK.Id FROM vOK", "4104 The multi-part identifier \"nosuch.vOK.Id\" could not be bound."},
		{"SELECT dbo.v.Id FROM vOK v", "4104 The multi-part identifier \"dbo.v.Id\" could not be bound."},
		{"SELECT dbo.vOK.Id FROM dbo.vOK ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 8"},
		{"SELECT dbo.W.Id FROM W JOIN vOK ON dbo.W.Id = dbo.vOK.Id ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 8"},
		{"SELECT dbo.W.Id FROM W JOIN vOK ON dbo.W.Id = nosuch.vOK.Id", "4104 The multi-part identifier \"nosuch.vOK.Id\" could not be bound."},
		{"CREATE TABLE #z (Id int); INSERT INTO #z VALUES (1); SELECT dbo.#z.Id FROM #z", "1"},
		{"CREATE TABLE #z (Id int); INSERT INTO #z VALUES (1); SELECT nosuch.#z.Id FROM #z", "1"},
		{"CREATE TABLE #z (Id int); INSERT INTO #z VALUES (1); SELECT dbo.z.Id FROM #z z", "4104 The multi-part identifier \"dbo.z.Id\" could not be bound."},
		{"DECLARE @t TABLE (Id int); INSERT INTO @t VALUES (1); SELECT dbo.t.Id FROM @t t", "4104 The multi-part identifier \"dbo.t.Id\" could not be bound."},
		{"DECLARE @t TABLE (Id int); INSERT INTO @t VALUES (1); SELECT t.Id FROM @t t", "1"},
		{"SELECT dbo.D.Id FROM D UNION ALL SELECT dbo.R.Id FROM R ORDER BY 1", "1 ; 1 ; 2 ; 2 ; 3 ; 4 ; 5 ; 5"},
		{"SELECT nosuch.D.Id FROM D UNION ALL SELECT Id FROM R", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D UNION ALL SELECT nosuch.R.Id FROM R", "4104 The multi-part identifier \"nosuch.R.Id\" could not be bound."},
		{"SELECT a.Id, x.q FROM D a CROSS APPLY (SELECT a.Id AS q) x ORDER BY a.Id", "1|1 ; 2|2 ; 3|3 ; 4|4 ; 5|5"},
		{"SELECT sys.tables.name FROM sys.tables WHERE 1 = 0", ""},
		{"SELECT dbo.tables.name FROM sys.tables", "4104 The multi-part identifier \"dbo.tables.name\" could not be bound."},
		{"SELECT tables.name FROM sys.tables WHERE 1 = 0", ""},
		{"SELECT INFORMATION_SCHEMA.TABLES.TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE 1 = 0", ""},
		{"SELECT nosuch.TABLES.TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE 1 = 0", "4104 The multi-part identifier \"nosuch.TABLES.TABLE_NAME\" could not be bound."},
		{"SELECT Id FROM D WHERE dbo.D.Id = (SELECT MIN(dbo.R.Id) FROM R)", "1"},
		{"SELECT n, COUNT(*) FROM D GROUP BY n ORDER BY nosuch.D.n", "4104 The multi-part identifier \"nosuch.D.n\" could not be bound."},
		{"SELECT n, COUNT(*) FROM D GROUP BY n ORDER BY dbo.D.n", "NULL|1 ; 5|1 ; 10|1 ; 20|2"},
		{"SELECT n, COUNT(*) FROM D GROUP BY n ORDER BY nosuch.D.n, n", "4104 The multi-part identifier \"nosuch.D.n\" could not be bound."},
		{"SELECT n, COUNT(*) FROM D GROUP BY n ORDER BY n, nosuch.D.n", "4104 The multi-part identifier \"nosuch.D.n\" could not be bound."},
		{"SELECT COUNT(*) FROM D ORDER BY nosuch.D.Id", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT s, COUNT(*) FROM D GROUP BY s HAVING COUNT(*) > 1 ORDER BY nosuch.D.s", "4104 The multi-part identifier \"nosuch.D.s\" could not be bound."},
		{"SELECT s, COUNT(*) FROM D GROUP BY s HAVING COUNT(*) > 1 ORDER BY dbo.D.s", "a|2"},
		{"SELECT Id FROM D ORDER BY nosuch.D.Id + 1", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D ORDER BY dbo.D.Id + 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT Id FROM D ORDER BY ABS(nosuch.D.Id)", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D ORDER BY CASE WHEN nosuch.D.Id > 1 THEN 1 ELSE 0 END, Id", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT n, COUNT(*) FROM D GROUP BY n ORDER BY n + nosuch.D.n", "4104 The multi-part identifier \"nosuch.D.n\" could not be bound."},
		{"SELECT Id FROM D ORDER BY nosuch.Id DESC, Id", "4104 The multi-part identifier \"nosuch.Id\" could not be bound."},
		{"SELECT Id FROM D ORDER BY Id, nosuch.Id", "4104 The multi-part identifier \"nosuch.Id\" could not be bound."},
		{"SELECT Id FROM D ORDER BY Id, nosuch.D.Id", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D ORDER BY nosuch.Id + 1", "4104 The multi-part identifier \"nosuch.Id\" could not be bound."},
		{"SELECT COUNT(*) FROM D GROUP BY nosuch.Id", "4104 The multi-part identifier \"nosuch.Id\" could not be bound."},
		{"SELECT Id, COUNT(*) FROM D GROUP BY nosuch.Id", "4104 The multi-part identifier \"nosuch.Id\" could not be bound."},
		{"SELECT nosuch.Id, COUNT(*) FROM D GROUP BY nosuch.Id", "4104 The multi-part identifier \"nosuch.Id\" could not be bound. | 4104 The multi-part identifier \"nosuch.Id\" could not be bound."},
		{"SELECT Id FROM D GROUP BY Id HAVING nosuch.D.Id > 1", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT Id FROM D GROUP BY Id ORDER BY nosuch.D.Id", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT q407db.dbo.D.Id FROM D ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT q407db.dbo.D.Id FROM dbo.D ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT q407db.dbo.D.Id FROM q407db.dbo.D ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT dbo.D.Id FROM q407db.dbo.D ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT D.Id FROM q407db..D ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT dbo.D.Id FROM q407db..D ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT q407db.dbo.D.Id FROM q407db..D ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT tempdb.dbo.D.Id FROM D", "4104 The multi-part identifier \"tempdb.dbo.D.Id\" could not be bound."},
		{"SELECT master.dbo.D.Id FROM D", "4104 The multi-part identifier \"master.dbo.D.Id\" could not be bound."},
		{"SELECT q407db.sys.D.Id FROM D", "4104 The multi-part identifier \"q407db.sys.D.Id\" could not be bound."},
		{"SELECT q407db.dbo.x.Id FROM D x", "4104 The multi-part identifier \"q407db.dbo.x.Id\" could not be bound."},
		{"SELECT Id FROM D WHERE q407db.dbo.D.Id = 1", "1"},
		{"SELECT D.Id FROM D JOIN R ON q407db.dbo.D.Id = q407db.dbo.R.Id ORDER BY 1", "1 ; 2 ; 5"},
		{"SELECT x.q407db.dbo.D.Id FROM D", "4104 The multi-part identifier \"x.q407db.dbo.D.Id\" could not be bound."},
		{"SELECT a.b.c.d.Id FROM D", "4104 The multi-part identifier \"a.b.c.d.Id\" could not be bound."},
		{"SELECT [dbo].[D].[Id] FROM [D] ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT [nosuch].[D].[Id] FROM [D]", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound."},
		{"SELECT DBO.D.Id FROM D ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT Dbo.d.ID FROM D ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT NOSUCH.d.id FROM D", "4104 The multi-part identifier \"NOSUCH.d.id\" could not be bound."},
		{"SELECT SYS.tables.name FROM sys.tables WHERE 1 = 0", ""},
		{"SELECT Sys.TABLES.name FROM SYS.tables WHERE 1 = 0", ""},
		{"SELECT q407db.dbo.vOK.Id FROM vOK ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 8"},
		{"SELECT q407db.dbo.v.Id FROM vOK v", "4104 The multi-part identifier \"q407db.dbo.v.Id\" could not be bound."},
		{"SELECT dbo.s.value FROM STRING_SPLIT('a,b', ',') s", "4104 The multi-part identifier \"dbo.s.value\" could not be bound."},
		{"SELECT s.value FROM STRING_SPLIT('a,b', ',') s ORDER BY 1", "a ; b"},
		{"SELECT dbo.STRING_SPLIT.value FROM STRING_SPLIT('a,b', ',')", "4104 The multi-part identifier \"dbo.STRING_SPLIT.value\" could not be bound."},
		{"SELECT D.Id FROM D CROSS APPLY STRING_SPLIT('a,b', ',') s WHERE dbo.s.value = 'a'", "4104 The multi-part identifier \"dbo.s.value\" could not be bound."},
		{"SELECT D.Id FROM D CROSS APPLY STRING_SPLIT('a,b', ',') s WHERE s.value = 'a' AND dbo.D.Id = 1", "1"},
		{"SELECT dbo.v.a FROM (VALUES (1)) v(a)", "4104 The multi-part identifier \"dbo.v.a\" could not be bound."},
		{"SELECT v.a FROM (VALUES (1)) v(a)", "1"},
		{"SELECT D.Id FROM D JOIN (VALUES (1)) v(a) ON dbo.v.a = D.Id", "4104 The multi-part identifier \"dbo.v.a\" could not be bound."},
		{"SELECT Id FROM D UNION SELECT Id FROM R ORDER BY nosuch.D.Id, Id", "4104 The multi-part identifier \"nosuch.D.Id\" could not be bound. | 104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
		{"SELECT Id FROM D UNION SELECT Id FROM R ORDER BY Id, nosuch.Id", "4104 The multi-part identifier \"nosuch.Id\" could not be bound. | 104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
		{"WITH C AS (SELECT Id FROM D) SELECT dbo.C.Id FROM C", "4104 The multi-part identifier \"dbo.C.Id\" could not be bound."},
		{"WITH C AS (SELECT Id FROM D) SELECT C.Id FROM C ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT Q407DB.dbo.D.Id FROM D ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT Q407DB.DBO.d.Id FROM d ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5"},
		{"SELECT dbo.VOK.Id FROM VOK ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 8"},
		{"SELECT NOSUCH.VOK.Id FROM VOK", "4104 The multi-part identifier \"NOSUCH.VOK.Id\" could not be bound."},
		{"SELECT DBO.vok.Id FROM dbo.VOK ORDER BY 1", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7 ; 8"},
		{"SELECT Id FROM vok WHERE dbo.VOK.Id = 1", "1"},
		{"SELECT DISTINCT s FROM D ORDER BY x.n + 1", "4104 The multi-part identifier \"x.n\" could not be bound. | 145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
		{"SELECT DISTINCT s FROM D ORDER BY nosuch.D.n + 1", "4104 The multi-part identifier \"nosuch.D.n\" could not be bound. | 145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
		{"SELECT DISTINCT s FROM D ORDER BY zz + 1", "207 Invalid column name 'zz'. | 145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
		{"SELECT DISTINCT s FROM D ORDER BY nosuch.D.n", "4104 The multi-part identifier \"nosuch.D.n\" could not be bound. | 145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
		{"SELECT DISTINCT s FROM D ORDER BY dbo.D.s", "a ; b ; c ; d"},
		{"SELECT D.Id, t.z FROM D CROSS APPLY (SELECT TOP 1 R.n AS z FROM R WHERE R.n = dbo.D.n) t ORDER BY 1", "1|10 ; 2|20 ; 3|20 ; 5|5"},
		{"SELECT D.Id, t.z FROM D OUTER APPLY (SELECT TOP 1 R.n AS z FROM R WHERE R.n = dbo.D.n ORDER BY R.n) t ORDER BY 1", "1|10 ; 2|20 ; 3|20 ; 4|NULL ; 5|5"},
		{"SELECT D.Id, t.z FROM D x CROSS APPLY (SELECT TOP 1 R.n AS z FROM R WHERE R.n = x.n) t ORDER BY 1", "4104 The multi-part identifier \"D.Id\" could not be bound."},
		{"SELECT Id, (SELECT COUNT(*) FROM R WHERE R.n = dbo.D.n) FROM D ORDER BY 1", "1|1 ; 2|1 ; 3|1 ; 4|0 ; 5|1"},
		{"SELECT Id FROM D WHERE n IN (SELECT R.n FROM R WHERE R.n = dbo.D.n) ORDER BY 1", "1 ; 2 ; 3 ; 5"},
		{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R JOIN E ON E.Id = R.Id WHERE R.n = dbo.D.n) ORDER BY 1", "1 ; 2 ; 3 ; 5"},
	} {
		if got := bindAnswer(t, b, c.sql); got != c.want {
			t.Errorf("%s:\n got  %q\n want %q", c.sql, got, c.want)
		}
	}
}
