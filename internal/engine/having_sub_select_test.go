// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A sub-select of a grouped query's HAVING reads the group's columns as a WHERE's reads its row (1494). Each answer is SQL Server 2022's for the rows of outerBareSetup.
var havingSubSelectCases = []struct{ sql, want string }{
	{"SELECT n FROM D GROUP BY n HAVING n > ANY (SELECT E.Id FROM E WHERE E.Id < D.n) ORDER BY n", "5 ; 10 ; 20"},
	{"SELECT n FROM D GROUP BY n HAVING n < ALL (SELECT E.Id * 10 FROM E WHERE E.Id > D.n / 10) ORDER BY n", "NULL ; 5 ; 10 ; 20"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = 5 AND s = 'a') ORDER BY s", "a"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E0 WHERE E0.Id = D.n) ORDER BY n", ""},
	{"SELECT n FROM D GROUP BY n HAVING NOT EXISTS (SELECT 1 FROM E0 WHERE E0.Id = D.n) ORDER BY n", "NULL ; 5 ; 10 ; 20"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM R WHERE R.Id = n) ORDER BY n", "NULL ; 5 ; 10 ; 20"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM R WHERE R.Id = D.n) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.k = n * 10) ORDER BY n", "10 ; 20"},
	{"SELECT s FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM E WHERE s = 'a') ORDER BY s", "a"},
	{"SELECT n, (SELECT COUNT(*) FROM E WHERE E.k > D.n * 10) FROM D GROUP BY n ORDER BY n", "NULL|0 ; 5|3 ; 10|2 ; 20|1"},
	{"SELECT n FROM D GROUP BY n HAVING NOT EXISTS (SELECT 1 FROM R WHERE R.n = D.n) ORDER BY n", "NULL"},
	{"SELECT n FROM D GROUP BY n HAVING n IN (SELECT n FROM R) ORDER BY n", "5 ; 10 ; 20"},
	{"SELECT n FROM D GROUP BY n HAVING n > (SELECT MIN(R.n) FROM R WHERE R.Id < D.n) ORDER BY n", "10 ; 20"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = n) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.n) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING NOT EXISTS (SELECT 1 FROM E WHERE E.Id = D.n) ORDER BY n", "NULL ; 10 ; 20"},
	{"SELECT n FROM D GROUP BY n HAVING n IN (SELECT E.Id FROM E WHERE E.k > D.n) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING n > (SELECT MIN(E.Id) FROM E WHERE E.Id < D.n) ORDER BY n", "5 ; 10 ; 20"},
	{"SELECT n FROM D GROUP BY n HAVING (SELECT COUNT(*) FROM E WHERE E.k > n * 10) = 2 ORDER BY n", "10"},
	{"SELECT s, COUNT(*) AS c FROM D GROUP BY s HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.s) ORDER BY s", "245 Conversion failed when converting the varchar value 'a' to data type int."},
	{"SELECT n, s FROM D GROUP BY n, s HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = n AND s = 'a') ORDER BY n, s", "5|a"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = n) AND COUNT(*) > 0 ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = x.n) ORDER BY n", "4104 The multi-part identifier \"x.n\" could not be bound."},
	{"SELECT d.n FROM D d GROUP BY d.n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = d.n) ORDER BY d.n", "5"},
	{"SELECT d.n FROM D d GROUP BY d.n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = n) ORDER BY d.n", "5"},
	{"SELECT d.n FROM D d JOIN R r ON r.Id = d.Id GROUP BY d.n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = d.n) ORDER BY d.n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = n) ORDER BY (SELECT COUNT(*) FROM E WHERE E.k > D.n), n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING COUNT(*) > 1 AND EXISTS (SELECT 1 FROM E WHERE E.k = D.n * 10) ORDER BY n", "20"},
	{"SELECT n, COUNT(*) FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.k = D.n * 10) OR COUNT(*) = 1 ORDER BY n", "NULL|1 ; 5|1 ; 10|1 ; 20|2"},
	{"SELECT COUNT(*) FROM D HAVING EXISTS (SELECT 1 FROM E WHERE E.k > 0)", "5"},
	{"SELECT COUNT(*) FROM D HAVING EXISTS (SELECT 1 FROM E0)", ""},
	{"SELECT n FROM D GROUP BY n HAVING CASE WHEN EXISTS (SELECT 1 FROM E WHERE E.Id = D.n) THEN 1 ELSE 0 END = 1 ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.n) ORDER BY n DESC", "5"},
	{"SELECT n FROM D GROUP BY ROLLUP(n) HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = n) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY ROLLUP(n) HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.n) ORDER BY n", "5"},
	{"SELECT n, s FROM D GROUP BY n, s HAVING NOT EXISTS (SELECT 1 FROM E WHERE E.Id = D.n AND s = 'a') ORDER BY n, s", "NULL|d ; 10|a ; 20|b ; 20|c"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.n) AND n > 0 ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE EXISTS (SELECT 1 FROM R WHERE R.Id = E.Id AND E.Id = D.n)) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM (SELECT Id FROM E WHERE E.Id = D.n) q) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.n UNION ALL SELECT 1 FROM R WHERE R.Id = D.n * 2) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.n) OR EXISTS (SELECT 1 FROM R WHERE R.n = D.n AND R.Id = 2) ORDER BY n", "5 ; 20"},
	{"SELECT TOP 1 n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.k = D.n * 10) ORDER BY n DESC", "20"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E CROSS APPLY (SELECT E.Id AS m) a WHERE a.m = D.n) ORDER BY n", "5"},
	{"SELECT d.n FROM D d GROUP BY d.n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.n) ORDER BY d.n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = N) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY N HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = d.N) ORDER BY n", "5"},
	{"SELECT D.n FROM D GROUP BY D.n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = n) ORDER BY D.n", "5"},
	{"SELECT n FROM D WHERE EXISTS (SELECT 1 FROM E WHERE E.Id = d.N) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = d.n) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.N) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY N HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.n) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY n HAVING n IN (SELECT E.Id FROM E WHERE E.Id = d.n) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY N HAVING n IN (SELECT E.Id FROM E WHERE E.Id = D.n) ORDER BY n", "5"},
	{"SELECT n FROM D GROUP BY N HAVING n IN (SELECT E.Id FROM E WHERE E.Id = D.N) ORDER BY n", "5"},
	{"SELECT Id, COUNT(*) FROM D GROUP BY ROLLUP(Id) HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.Id) ORDER BY Id", "1|1 ; 2|1 ; 5|1"},
	{"SELECT Id, COUNT(*) FROM D GROUP BY ROLLUP(Id) HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = Id) ORDER BY Id", "NULL|5 ; 1|1 ; 2|1 ; 3|1 ; 4|1 ; 5|1"},
	{"SELECT Id, COUNT(*) FROM D GROUP BY ROLLUP(Id) HAVING NOT EXISTS (SELECT 1 FROM E WHERE E.Id = D.Id) ORDER BY Id", "NULL|5 ; 3|1 ; 4|1"},
	{"SELECT Id, COUNT(*) FROM D GROUP BY ROLLUP(Id) HAVING Id IN (SELECT E.Id FROM E WHERE E.Id = D.Id) ORDER BY Id", "1|1 ; 2|1 ; 5|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY GROUPING SETS ((s), (n)) HAVING EXISTS (SELECT 1 FROM E WHERE E.Id = D.n) ORDER BY s, n", "NULL|5|1"},
	{"SELECT s, n, COUNT(*) FROM D GROUP BY GROUPING SETS ((s), (n)) HAVING NOT EXISTS (SELECT 1 FROM E WHERE E.Id = D.n) ORDER BY s, n", "NULL|NULL|1 ; NULL|10|1 ; NULL|20|2 ; a|NULL|2 ; b|NULL|1 ; c|NULL|1 ; d|NULL|1"},
}

func TestAHavingSubSelectReadsTheColumnsOfItsGroup(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range havingSubSelectCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAColumnOfTheEnclosingQueryWrittenInAnotherCaseIsTypedByItsColumn(t *testing.T) {
	b := storedFixture(t, outerBareSetup...)
	for _, c := range []struct {
		sql  string
		kind types.Kind
	}{
		{"SELECT (SELECT TOP 1 DX.DC FROM E) AS v FROM DX", types.Decimal},
		{"SELECT (SELECT TOP 1 dx.DC + k FROM E) AS v FROM DX", types.Decimal},
		{"SELECT (SELECT TOP 1 dx.ID FROM E) AS v FROM DX", types.Int32},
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
