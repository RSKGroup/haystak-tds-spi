// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A column written with its schema (dbo.D.Id) is the column of the table D in a join, in every clause, as SQL Server reads it (1456); so is the star of a table written with its schema. Each answer is SQL Server 2022's for the rows of outerBareSetup.
var schemaQualifiedColumnCases = []struct{ sql, want string }{
	{"SELECT dbo.D.n FROM dbo.D ORDER BY dbo.D.Id", "10 ; 20 ; 20 ; NULL ; 5"},
	{"SELECT dbo.D.n, dbo.R.n FROM dbo.D JOIN dbo.R ON dbo.D.Id = dbo.R.Id ORDER BY dbo.D.Id", "10|10 ; 20|20 ; 5|5"},
	{"SELECT D.n, R.n FROM dbo.D JOIN dbo.R ON dbo.D.Id = R.Id ORDER BY D.Id", "10|10 ; 20|20 ; 5|5"},
	{"SELECT D.n, R.n FROM dbo.D JOIN dbo.R ON D.Id = dbo.R.Id ORDER BY dbo.D.Id", "10|10 ; 20|20 ; 5|5"},
	{"SELECT D.n, R.n FROM dbo.D JOIN dbo.R ON D.Id = R.Id WHERE dbo.D.n > 5 ORDER BY D.Id", "10|10 ; 20|20"},
	{"SELECT D.n, R.n FROM dbo.D JOIN dbo.R ON D.Id = R.Id ORDER BY dbo.R.n DESC, D.Id", "20|20 ; 10|10 ; 5|5"},
	{"SELECT dbo.D.s, COUNT(*) FROM dbo.D JOIN dbo.R ON D.Id = R.Id GROUP BY dbo.D.s ORDER BY dbo.D.s", "a|2 ; b|1"},
	{"SELECT D.s, SUM(dbo.R.n) FROM dbo.D JOIN dbo.R ON D.Id = R.Id GROUP BY D.s HAVING SUM(dbo.R.n) > 5 ORDER BY D.s", "a|15 ; b|20"},
	{"SELECT dbo.D.Id, dbo.R.n FROM D JOIN R ON dbo.D.Id = dbo.R.Id ORDER BY dbo.D.Id", "1|10 ; 2|20 ; 5|5"},
	{"SELECT dbo.D.Id FROM dbo.D LEFT JOIN dbo.R ON dbo.D.Id = dbo.R.Id WHERE dbo.R.Id IS NULL", "3 ; 4"},
	{"SELECT dbo.D.Id FROM dbo.D WHERE EXISTS (SELECT 1 FROM dbo.R WHERE dbo.R.Id = dbo.D.Id) ORDER BY dbo.D.Id", "1 ; 2 ; 5"},
	{"SELECT dbo.D.Id, (SELECT MAX(dbo.R.n) FROM dbo.R WHERE dbo.R.Id = dbo.D.Id) FROM dbo.D ORDER BY dbo.D.Id", "1|10 ; 2|20 ; 3|NULL ; 4|NULL ; 5|5"},
	{"SELECT x.Id FROM dbo.D x JOIN dbo.R y ON x.Id = y.Id ORDER BY x.Id", "1 ; 2 ; 5"},
	{"SELECT dbo.D.Id FROM dbo.D x JOIN dbo.R y ON x.Id = y.Id ORDER BY x.Id", "4104 The multi-part identifier \"dbo.D.Id\" could not be bound."},
	{"SELECT x.Id FROM dbo.D x JOIN dbo.R y ON dbo.D.Id = y.Id ORDER BY x.Id", "4104 The multi-part identifier \"dbo.D.Id\" could not be bound."},
	{"SELECT dbo.D.* FROM dbo.D JOIN dbo.R ON D.Id = R.Id ORDER BY dbo.D.Id", "1|10|a ; 2|20|b ; 5|5|a"},
	{"SELECT dbo.D.Id, dbo.D.n FROM dbo.D CROSS JOIN dbo.R WHERE dbo.D.Id = dbo.R.Id ORDER BY dbo.D.Id", "1|10 ; 2|20 ; 5|5"},
	{"SELECT dbo.D.* FROM dbo.D ORDER BY Id", "1|10|a ; 2|20|b ; 3|20|c ; 4|NULL|d ; 5|5|a"},
	{"SELECT D.* FROM dbo.D ORDER BY Id", "1|10|a ; 2|20|b ; 3|20|c ; 4|NULL|d ; 5|5|a"},
	{"SELECT dbo.D.*, dbo.R.n FROM dbo.D JOIN dbo.R ON D.Id = R.Id ORDER BY D.Id", "1|10|a|10 ; 2|20|b|20 ; 5|5|a|5"},
	{"SELECT dbo.R.* FROM dbo.D JOIN dbo.R ON D.Id = R.Id ORDER BY D.Id", "1|10 ; 2|20 ; 5|5"},
	{"SELECT x.* FROM dbo.D x ORDER BY x.Id", "1|10|a ; 2|20|b ; 3|20|c ; 4|NULL|d ; 5|5|a"},
	{"SELECT dbo.D.* FROM D ORDER BY Id", "1|10|a ; 2|20|b ; 3|20|c ; 4|NULL|d ; 5|5|a"},
	{"SELECT TOP 2 dbo.D.* FROM dbo.D ORDER BY dbo.D.Id DESC", "5|5|a ; 4|NULL|d"},
	{"SELECT * FROM (SELECT dbo.D.* FROM dbo.D WHERE dbo.D.n > 5) q ORDER BY Id", "1|10|a ; 2|20|b ; 3|20|c"},
	{"SELECT D.Id FROM dbo.D JOIN dbo.R ON D.Id = R.Id WHERE EXISTS (SELECT 1 FROM dbo.E WHERE dbo.E.Id = dbo.D.Id) ORDER BY D.Id", "1 ; 2 ; 5"},
	{"SELECT D.Id, (SELECT MAX(dbo.E.k) FROM dbo.E WHERE dbo.E.Id = dbo.R.Id) FROM dbo.D JOIN dbo.R ON D.Id = R.Id ORDER BY D.Id", "1|100 ; 2|200 ; 5|500"},
	{"SELECT dbo.D.Id FROM dbo.D JOIN dbo.R ON dbo.D.Id = dbo.R.Id WHERE dbo.R.n IN (5, 10) ORDER BY dbo.D.Id", "1 ; 5"},
	{"SELECT dbo.D.Id FROM dbo.D JOIN dbo.R ON dbo.D.Id = dbo.R.Id WHERE dbo.R.n BETWEEN 6 AND 30 AND dbo.D.s LIKE 'a%' ORDER BY dbo.D.Id", "1"},
	{"SELECT dbo.D.Id, CASE WHEN dbo.R.n > 6 THEN 'big' ELSE 'small' END FROM dbo.D JOIN dbo.R ON dbo.D.Id = dbo.R.Id ORDER BY dbo.D.Id", "1|big ; 2|big ; 5|small"},
	{"SELECT dbo.D.Id, dbo.R.n + dbo.D.n FROM dbo.D JOIN dbo.R ON dbo.D.Id = dbo.R.Id ORDER BY dbo.D.Id", "1|20 ; 2|40 ; 5|10"},
	{"SELECT dbo.D.Id, UPPER(dbo.D.s), SUM(dbo.R.n) OVER (PARTITION BY dbo.D.s) FROM dbo.D JOIN dbo.R ON dbo.D.Id = dbo.R.Id ORDER BY dbo.D.Id", "1|A|15 ; 2|B|20 ; 5|A|15"},
	{"SELECT dbo.D.s, SUM(dbo.R.n) FROM dbo.D JOIN dbo.R ON D.Id = R.Id GROUP BY dbo.D.s HAVING SUM(dbo.R.n) > 5 ORDER BY dbo.D.s", "a|15 ; b|20"},
	{"SELECT D.s, SUM(dbo.R.n) FROM dbo.D JOIN dbo.R ON D.Id = R.Id GROUP BY D.s ORDER BY D.s", "a|15 ; b|20"},
	{"SELECT dbo.D.s, SUM(R.n) FROM dbo.D JOIN dbo.R ON D.Id = R.Id GROUP BY D.s ORDER BY D.s", "a|15 ; b|20"},
	{"SELECT DISTINCT dbo.D.s FROM dbo.D JOIN dbo.R ON D.Id = R.Id ORDER BY dbo.D.s", "a ; b"},
	{"SELECT dbo.D.Id FROM dbo.D JOIN dbo.R ON D.Id = R.Id WHERE dbo.D.n IS NOT NULL ORDER BY dbo.R.n, dbo.D.Id", "5 ; 1 ; 2"},
	{"SELECT dbo.D.Id FROM dbo.D JOIN dbo.R ON dbo.D.Id = dbo.R.Id JOIN dbo.E ON dbo.E.Id = dbo.D.Id ORDER BY dbo.E.k DESC", "5 ; 2 ; 1"},
	{"SELECT dbo.D.Id, dbo.E0.k FROM dbo.D LEFT JOIN dbo.E0 ON dbo.E0.Id = dbo.D.Id ORDER BY dbo.D.Id", "1|NULL ; 2|NULL ; 3|NULL ; 4|NULL ; 5|NULL"},
	{"SELECT dbo.D.Id FROM dbo.D JOIN dbo.R ON dbo.D.Id = dbo.R.Id UNION ALL SELECT dbo.E.Id FROM dbo.E JOIN dbo.R ON dbo.E.Id = dbo.R.Id ORDER BY 1", "1 ; 1 ; 2 ; 2 ; 5 ; 5"},
	{"SELECT x.Id, dbo.R.n FROM dbo.D x JOIN dbo.R ON x.Id = dbo.R.Id ORDER BY x.Id", "1|10 ; 2|20 ; 5|5"},
	{"SELECT dbo.D.Id FROM dbo.D, dbo.R WHERE dbo.D.Id = dbo.R.Id ORDER BY dbo.D.Id", "1 ; 2 ; 5"},
	{"SELECT sys.tables.name, sys.columns.name FROM sys.tables JOIN sys.columns ON sys.columns.object_id = sys.tables.object_id WHERE sys.tables.name IN ('D', 'R') ORDER BY sys.tables.name, sys.columns.column_id", "D|Id ; D|n ; D|s ; R|Id ; R|n"},
	{"SELECT COUNT(*) FROM sys.tables JOIN sys.columns ON sys.columns.object_id = sys.tables.object_id WHERE sys.tables.name = 'D'", "3"},
	{"SELECT sys.tables.name FROM sys.tables JOIN sys.columns ON sys.columns.object_id = sys.tables.object_id WHERE sys.columns.name = 'k' ORDER BY sys.tables.name", "E ; E0"},
	{"SELECT t.name FROM sys.tables t JOIN sys.columns ON sys.columns.object_id = t.object_id WHERE sys.columns.name = 'k' ORDER BY t.name", "E ; E0"},
	{"SELECT sys.schemas.name, sys.tables.name FROM sys.tables JOIN sys.schemas ON sys.schemas.schema_id = sys.tables.schema_id WHERE sys.tables.name = 'R'", "dbo|R"},
	{"SELECT INFORMATION_SCHEMA.TABLES.TABLE_NAME, INFORMATION_SCHEMA.COLUMNS.COLUMN_NAME FROM INFORMATION_SCHEMA.TABLES JOIN INFORMATION_SCHEMA.COLUMNS ON INFORMATION_SCHEMA.COLUMNS.TABLE_NAME = INFORMATION_SCHEMA.TABLES.TABLE_NAME WHERE INFORMATION_SCHEMA.TABLES.TABLE_NAME = 'R' ORDER BY 1, 2", "R|Id ; R|n"},
	{"SELECT DBO.d.ID, dbo.R.N FROM dbo.D JOIN dbo.R ON dbo.d.Id = dbo.r.id ORDER BY dbo.D.ID", "1|10 ; 2|20 ; 5|5"},
	{"SELECT dbo.d.S, SUM(dbo.r.N) FROM dbo.D JOIN dbo.R ON D.Id = R.Id GROUP BY DBO.D.s ORDER BY dbo.d.s", "a|15 ; b|20"},
	{"SELECT D.Id FROM dbo.D JOIN dbo.R ON D.Id = R.Id WHERE EXISTS (SELECT 1 FROM dbo.E WHERE DBO.e.Id = dbo.d.Id) ORDER BY D.Id", "1 ; 2 ; 5"},
	{"SELECT dbo.D.Id FROM dbo.D JOIN dbo.R ON dbo.D.Id = dbo.R.Id WHERE dbo.D.n > (SELECT MIN(dbo.R.n) FROM dbo.R) ORDER BY dbo.D.Id", "1 ; 2"},
	{"SELECT [dbo].[D].[Id], [dbo].[R].[n] FROM [dbo].[D] JOIN [dbo].[R] ON [dbo].[D].[Id] = [dbo].[R].[Id] ORDER BY [dbo].[D].[Id]", "1|10 ; 2|20 ; 5|5"},
	{"SELECT [dbo].[D].* FROM [dbo].[D] JOIN [dbo].[R] ON [dbo].[D].[Id] = [dbo].[R].[Id] ORDER BY [dbo].[D].[Id]", "1|10|a ; 2|20|b ; 5|5|a"},
}

func TestAColumnWrittenWithItsSchemaIsTheColumnOfItsTable(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range schemaQualifiedColumnCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
