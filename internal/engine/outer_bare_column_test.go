// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A column of the enclosing query named bare in a sub-select whose own tables lack it is that outer column, as SQL Server reads it (1493); a column the sub-select's own tables carry stays its own. Each answer is SQL Server 2022's for the same rows.
var outerBareSetup = []string{
	"CREATE TABLE D (Id INT, n INT, s VARCHAR(20))",
	"INSERT INTO D (Id, n, s) VALUES (1, 10, 'a')",
	"INSERT INTO D (Id, n, s) VALUES (2, 20, 'b')",
	"INSERT INTO D (Id, n, s) VALUES (3, 20, 'c')",
	"INSERT INTO D (Id, n, s) VALUES (4, NULL, 'd')",
	"INSERT INTO D (Id, n, s) VALUES (5, 5, 'a')",
	"CREATE TABLE R (Id INT, n INT)",
	"INSERT INTO R (Id, n) VALUES (1, 10)",
	"INSERT INTO R (Id, n) VALUES (2, 20)",
	"INSERT INTO R (Id, n) VALUES (5, 5)",
	"CREATE TABLE E (Id INT, k INT)",
	"INSERT INTO E (Id, k) VALUES (1, 100)",
	"INSERT INTO E (Id, k) VALUES (2, 200)",
	"INSERT INTO E (Id, k) VALUES (5, 500)",
	"CREATE TABLE E0 (Id INT, k INT)",
	"CREATE TABLE DX (Id INT, dc DECIMAL(9,2))",
	"INSERT INTO DX (Id, dc) VALUES (1, 2.50)",
}

var outerBareCases = []struct{ sql, want string }{
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE n > 0) ORDER BY Id", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE k = n * 10) ORDER BY Id", "1 ; 2 ; 3"},
	{"SELECT Id, (SELECT COUNT(*) FROM E WHERE E.Id = Id) FROM D ORDER BY Id", "1|3 ; 2|3 ; 3|3 ; 4|3 ; 5|3"},
	{"SELECT Id, (SELECT COUNT(*) FROM E WHERE E.Id = D.Id AND k > n * 10) FROM D ORDER BY Id", "1|0 ; 2|0 ; 3|0 ; 4|0 ; 5|1"},
	{"SELECT Id, (SELECT MAX(k) + n FROM E) FROM D ORDER BY Id", "1|510 ; 2|520 ; 3|520 ; 4|NULL ; 5|505"},
	{"SELECT Id FROM D WHERE n IN (SELECT n FROM E) ORDER BY Id", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id, (SELECT TOP 1 k FROM E ORDER BY ABS(k - n * 10), k) FROM D ORDER BY Id", "1|100 ; 2|200 ; 3|200 ; 4|100 ; 5|100"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE EXISTS (SELECT 1 FROM E e2 WHERE e2.k > n * 10)) ORDER BY Id", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E JOIN E e2 ON e2.Id = E.Id WHERE n > 15) ORDER BY Id", "2 ; 3"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM (SELECT k FROM E) q WHERE n > 15) ORDER BY Id", "2 ; 3"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE n > 15) ORDER BY Id", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE nosuch > 0) ORDER BY Id", "207 Invalid column name 'nosuch'."},
	{"SELECT d.Id FROM D d WHERE EXISTS (SELECT 1 FROM E WHERE n > 15) ORDER BY d.Id", "2 ; 3"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE N > 15) ORDER BY Id", "2 ; 3"},
	{"SELECT D.Id FROM D JOIN R ON R.Id = D.Id WHERE EXISTS (SELECT 1 FROM E WHERE s = 'a') ORDER BY D.Id", "1 ; 5"},
	{"SELECT Id FROM D WHERE NOT EXISTS (SELECT 1 FROM E WHERE E.Id = D.Id AND k > n * 10) ORDER BY Id", "1 ; 2 ; 3 ; 4"},
	{"SELECT Id FROM D WHERE n > ANY (SELECT k / 10 - n FROM E) ORDER BY Id", "1 ; 2 ; 3"},
	{"SELECT Id FROM D WHERE (SELECT COUNT(*) FROM E WHERE k > n) = 3 ORDER BY Id", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D ORDER BY (SELECT TOP 1 k - n FROM E ORDER BY k), Id", "4 ; 2 ; 3 ; 1 ; 5"},
	{"SELECT s, (SELECT COUNT(*) FROM E WHERE k > 150 + n) AS c FROM D GROUP BY s, n ORDER BY s, n", "a|2 ; a|2 ; b|2 ; c|2 ; d|0"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E CROSS APPLY (SELECT n AS m) a WHERE a.m > 15) ORDER BY Id", "2 ; 3"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE Id > 1 AND n > 15) ORDER BY Id", "2 ; 3"},
	{"SELECT Id, (SELECT TOP 1 Id FROM E WHERE k > n * 10 ORDER BY Id) FROM D ORDER BY Id", "1|2 ; 2|5 ; 3|5 ; 4|NULL ; 5|1"},
	{"SELECT Id, (SELECT TOP 1 k AS n FROM E ORDER BY n DESC) FROM D ORDER BY Id", "1|500 ; 2|500 ; 3|500 ; 4|500 ; 5|500"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE EXISTS (SELECT 1 WHERE k > n * 10)) ORDER BY Id", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE n > 15 UNION ALL SELECT 1 FROM R WHERE R.n > 100) ORDER BY Id", "2 ; 3"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E0 WHERE n > 0) ORDER BY Id", ""},
	{"SELECT x.Id FROM (SELECT Id, n FROM D) x WHERE EXISTS (SELECT 1 FROM E WHERE n > 15) ORDER BY x.Id", "2 ; 3"},
	{"SELECT D.Id, a.k FROM D CROSS APPLY (SELECT k FROM E WHERE n > 15) a ORDER BY D.Id, a.k", "2|100 ; 2|200 ; 2|500 ; 3|100 ; 3|200 ; 3|500"},
	{"SELECT D.Id, a.m FROM D CROSS APPLY (SELECT n AS m) a ORDER BY D.Id", "1|10 ; 2|20 ; 3|20 ; 4|NULL ; 5|5"},
	{"SELECT D.Id, a.m FROM D CROSS APPLY (SELECT TOP 1 k + n AS m FROM E ORDER BY k) a ORDER BY D.Id", "1|110 ; 2|120 ; 3|120 ; 4|NULL ; 5|105"},
	{"SELECT D.Id, a.k FROM D CROSS APPLY (SELECT k FROM E WHERE E.Id = D.Id AND n > 15) a ORDER BY D.Id", "2|200"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE k > n * 10 AND EXISTS (SELECT 1 FROM R WHERE R.Id = E.Id AND s = 'a')) ORDER BY Id", "1 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E x JOIN R y ON y.Id = x.Id WHERE n > 15) ORDER BY Id", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT Id FROM D WHERE s IN (SELECT s FROM E) ORDER BY Id", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE k > ALL (SELECT n * 10 FROM R WHERE R.Id < 3)) ORDER BY Id", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT Id, (SELECT COUNT(*) FROM E WHERE Id > 1 AND k > n * 10) FROM D ORDER BY Id", "1|2 ; 2|1 ; 3|1 ; 4|0 ; 5|2"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE EXISTS (SELECT 1 WHERE Id = 5)) ORDER BY Id", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM (SELECT k FROM E WHERE n > 15) q) ORDER BY Id", "2 ; 3"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE EXISTS (SELECT 1 FROM R WHERE R.Id = E.Id AND k > n * 10)) ORDER BY Id", "1 ; 2 ; 3 ; 4 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE k = (SELECT MAX(k) FROM E e2 WHERE e2.Id <= n)) ORDER BY Id", "1 ; 2 ; 3 ; 5"},
	{"SELECT Id, (SELECT SUM(k) FROM E WHERE Id <= D.Id AND k > n) FROM D ORDER BY Id", "1|100 ; 2|300 ; 3|300 ; 4|NULL ; 5|800"},
	{"SELECT Id FROM D WHERE n = (SELECT MIN(n) FROM R WHERE R.n >= 10) OR EXISTS (SELECT 1 FROM E WHERE k = n * 10) ORDER BY Id", "1 ; 2 ; 3"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE Id = D.Id AND k / 10 = n) ORDER BY Id", "1 ; 2"},
	{"SELECT Id, (SELECT TOP 1 k AS n FROM E WHERE E.Id >= D.Id ORDER BY n DESC) FROM D ORDER BY Id", "1|500 ; 2|500 ; 3|500 ; 4|500 ; 5|500"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM (SELECT k AS s FROM E WHERE s = 'a') q) ORDER BY Id", "1 ; 5"},
	{"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM R WHERE R.n > 100 UNION ALL SELECT 1 FROM E WHERE n > 15) ORDER BY Id", "2 ; 3"},
	{"SELECT Id, (SELECT TOP 1 CAST(k AS varchar(10)) + CAST(n AS varchar(10)) FROM E ORDER BY k) FROM D ORDER BY Id", "1|10010 ; 2|10020 ; 3|10020 ; 4|NULL ; 5|1005"},
}

func TestABareNameOfTheEnclosingQueryIsItsColumnInASubSelect(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range outerBareCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

type tableScanCounter struct {
	*inmem.Backend
	scans map[string]int
}

func (c *tableScanCounter) Scan(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	c.scans[strings.ToLower(q.Table)]++
	return c.Backend.Scan(ctx, q)
}

// A sub-select that reads an enclosing column by a bare name reads the sources it names once for each outer row and a fixed number of times besides: the names of its own columns are read once, not for each row.
func TestABareNameOfTheEnclosingQueryCostsOneReadOfTheSourcesNotOnePerRow(t *testing.T) {
	scansOfE := func(outerRows int, sql string) int {
		c := &tableScanCounter{Backend: inmem.New(), scans: map[string]int{}}
		for _, s := range []string{"CREATE TABLE D (Id INT, n INT)", "CREATE TABLE E (Id INT, k INT)", "INSERT INTO E (Id, k) VALUES (1, 100)"} {
			if _, _, err := engine.Exec(context.Background(), c, s); err != nil {
				t.Fatal(err)
			}
		}
		for i := 1; i <= outerRows; i++ {
			if _, _, err := engine.Exec(context.Background(), c, fmt.Sprintf("INSERT INTO D (Id, n) VALUES (%d, %d)", i, i)); err != nil {
				t.Fatal(err)
			}
		}
		rs, err := engine.Query(context.Background(), c, sql)
		if err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		if got := collect(t, rs); len(got) != outerRows {
			t.Fatalf("%s: %d rows, want %d", sql, len(got), outerRows)
		}
		return c.scans["e"]
	}
	for _, sql := range []string{
		"SELECT Id FROM D WHERE EXISTS (SELECT 1 FROM E WHERE n > 0)",
		"SELECT Id, (SELECT MAX(k) + n FROM E) FROM D",
		"SELECT Id FROM D WHERE n IN (SELECT n FROM E)",
	} {
		if few, many := scansOfE(20, sql), scansOfE(80, sql); many-few != 60 {
			t.Errorf("%s: E was read %d times for 20 outer rows and %d for 80, want 60 more", sql, few, many)
		}
	}
}

// The column of a scalar sub-select that reads an enclosing column by a bare name has the type of its expression with that column's own type.
func TestABareNameOfTheEnclosingQueryIsTypedByItsColumn(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range []struct {
		sql  string
		kind types.Kind
	}{
		{"SELECT (SELECT MAX(k) + n FROM E) AS v FROM D", types.Int32},
		{"SELECT (SELECT MAX(CAST(k AS decimal(9,2))) + n FROM E) AS v FROM D", types.Decimal},
		{"SELECT (SELECT TOP 1 CAST(k AS varchar(10)) + CAST(n AS varchar(10)) FROM E) AS v FROM D", types.String},
		{"SELECT (SELECT TOP 1 s + 'x' FROM E) AS v FROM D", types.String},
		{"SELECT a.m FROM D CROSS APPLY (SELECT n AS m) a WHERE 1 = 0", types.Int32},
		{"SELECT a.m FROM D CROSS APPLY (SELECT s AS m) a WHERE 1 = 0", types.String},
		{"SELECT a.m FROM DX CROSS APPLY (SELECT dc AS m) a WHERE 1 = 0", types.Decimal},
	} {
		rs, err := engine.Query(context.Background(), b, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if cols := rs.Columns(); len(cols) != 1 || cols[0].Type.Kind != c.kind {
			t.Errorf("%s: described as %v, want kind %v", c.sql, cols, c.kind)
		}
		_ = rs.Close()
	}
}
