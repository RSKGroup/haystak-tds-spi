// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

func parsedQuery(t *testing.T, sql string) *tds.Query {
	t.Helper()
	q, err := tsql.Parse(sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return q
}

func asSource(outer, sub *tds.Query, alias string) *tds.Query {
	outer.FromSub, outer.Table, outer.FromAlias = sub, "", alias
	return outer
}

func TestAFilterGoesIntoASourceOnlyWhereItKeepsTheRowsOfTheOuterStatement(t *testing.T) {
	const plain = "SELECT Id, 10/(Id-3) AS q FROM W"
	for _, c := range []struct {
		sub, where string
		pushed     bool
	}{
		{plain, "Id < 3", true},
		{plain, "x.Id < 3", true},
		{plain, "y.Id < 3", false},
		{plain, "NOT Id = 3", true},
		{plain, "Id < 2 OR Id > 6", true},
		{plain, "Id < 2 OR q > 6", false},
		{plain, "Id < 3 AND q > 6", true},
		{plain, "Id + 1 < 3", false},
		{plain, "Id < q", false},
		{plain, "Id < Id + 1", false},
		{plain, "q < 3", false},
		{plain, "nosuch < 3", false},
		{plain, "Id IN (SELECT Id FROM W)", false},
		{plain, "EXISTS (SELECT 1 FROM W)", false},
		{plain, "Id < ALL (SELECT Id FROM W)", false},
		{plain, "Id IN (1, 2)", true},
		{"SELECT Id, 10/(Id-3) AS q FROM W UNION ALL SELECT Id, 1 FROM W", "Id < 3", false},
		{"SELECT DISTINCT Id, 10/(Id-3) AS q FROM W", "Id < 3", false},
		{"SELECT Id, COUNT(*) AS q FROM W GROUP BY Id", "Id < 3", false},
		{"SELECT Id, COUNT(*) AS q FROM W GROUP BY Id HAVING COUNT(*) > 0", "Id < 3", false},
		{"SELECT Id, SUM(Id) AS q FROM W", "Id < 3", false},
		{"SELECT W.Id, 10/(W.Id-3) AS q FROM W JOIN V ON V.Id = W.Id", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id", "Id < 3", false},
		{"SELECT TOP (1 + 1) Id, 10/(Id-3) AS q FROM W ORDER BY Id", "Id < 3", false},
		{"SELECT TOP 0 Id, 10/(Id-3) AS q FROM W", "Id < 3", false},
		{"SELECT Id, 10/(Id-3) AS q FROM W ORDER BY Id OFFSET 2 ROWS", "Id < 3", false},
		{"SELECT Id, ROW_NUMBER() OVER (ORDER BY Id) AS q FROM W", "Id < 3", false},
		{"SELECT Id, 1.0 * Id / SUM(Id) OVER () AS q FROM W", "Id < 3", false},
		{"SELECT Id AS a, Id AS a, 10/(Id-3) AS q FROM W", "a < 3", false},
		{"SELECT Id AS a, 10/(Id-3) AS q FROM W", "a < 3", true},
		{"SELECT Id, [10] AS q FROM (SELECT Id, t FROM W) w PIVOT (MAX(t) FOR Id IN ([10])) p", "Id < 3", false},
		{"SELECT Id, v AS q FROM (SELECT Id, t FROM W) w UNPIVOT (v FOR n IN (t)) u", "Id < 3", false},
		{"SELECT * FROM W", "Id < 3", false},
		{"SELECT Id, 10/(Id-3) FROM W", "Id < 3", false},
		{"SELECT Id, 10/(Id-3) AS q FROM W ORDER BY Id OFFSET 0 ROWS FETCH NEXT 5 ROWS ONLY", "Id < 3", false},
		{"SELECT TOP (@n) Id, 10/(Id-3) AS q FROM W ORDER BY Id", "Id < 3", false},
		{plain, "Id < CASE WHEN Id > 1 THEN 1 ELSE 2 END", false},
		{plain, "Id < (SELECT MAX(Id) FROM W)", false},
		{plain, "Id < CASE 2 WHEN 2 THEN 1 ELSE 3 END", true},
		{plain, "Id < ABS(-2)", true},
	} {
		sub := parsedQuery(t, c.sub)
		if c.sub == "SELECT Id, 10/(Id-3) FROM W" {
			sub.ColNames = []string{"Id"}
		}
		outer := asSource(parsedQuery(t, "SELECT Id, q FROM s WHERE "+c.where), sub, "x")
		got := pushedSource(outer, sub)
		if (got != nil) != c.pushed {
			t.Errorf("%s | WHERE %s: pushed %v, want %v", c.sub, c.where, got != nil, c.pushed)
		}
	}
}

func TestAFilterDoesNotGoIntoASourceOfAJoinOrAPivot(t *testing.T) {
	for _, outer := range []string{
		"SELECT x.Id, q FROM s JOIN V ON V.Id = x.Id WHERE x.Id < 3",
		"SELECT Id, q FROM s PIVOT (MAX(q) FOR Id IN ([1])) p WHERE Id < 3",
		"SELECT Id, q FROM s UNPIVOT (v FOR n IN (q)) u WHERE Id < 3",
	} {
		sub := parsedQuery(t, "SELECT Id, 10/(Id-3) AS q FROM W")
		q := asSource(parsedQuery(t, outer), sub, "x")
		if got := pushedSource(q, sub); got != nil {
			t.Errorf("%s: pushed", outer)
		}
	}
	sub := parsedQuery(t, "SELECT Id, 10/(Id-3) AS q FROM W")
	q := asSource(parsedQuery(t, "SELECT Id, q FROM s"), sub, "x")
	q.Where = &tds.Expr{Pred: &tds.Predicate{Column: "Id", Op: tds.OpLt, Value: tds.ColRef{Name: "Id"}}}
	if got := pushedSource(q, sub); got != nil {
		t.Errorf("a column compared with a column was pushed")
	}
	q.Where = &tds.Expr{Pred: &tds.Predicate{Column: "Id", Op: tds.OpLt, Value: &tds.ColRef{Name: "Id"}}}
	if got := pushedSource(q, sub); got != nil {
		t.Errorf("a column compared with a column (pointer) was pushed")
	}
}

func TestOnlyTheFilterOfTheOuterStatementThatReadsPlainColumnsGoesIntoASource(t *testing.T) {
	sub := parsedQuery(t, "SELECT Id AS a, 10/(Id-3) AS q FROM W WHERE Id > 0")
	outer := asSource(parsedQuery(t, "SELECT a, q FROM s WHERE a < 3 AND q > 6 AND a <> 1"), sub, "x")
	got := pushedSource(outer, sub)
	if got == nil || got.Where == nil || len(got.Where.And) != 3 || got.Where.And[0] != sub.Where {
		t.Fatalf("where = %+v", got)
	}
	for i, col := range []string{"", "Id", "Id"} {
		if i > 0 && (got.Where.And[i].Pred == nil || got.Where.And[i].Pred.Column != col) {
			t.Errorf("conjunct %d reads %+v, want %s", i, got.Where.And[i].Pred, col)
		}
	}
	if sub.Where.Pred == nil || outer.Where.And[0].Pred.Column != "a" {
		t.Errorf("the statement and its source were changed")
	}
}

func TestAColumnTheOuterStatementDoesNotNameIsLeftOutOfASource(t *testing.T) {
	for _, c := range []struct {
		sub, outer string
		colNames   []string
		pruned     bool
	}{
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT Id FROM s", nil, true},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT Id, q FROM s", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT Id FROM s WHERE q > 1", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT Id FROM s ORDER BY Q", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT Id FROM s GROUP BY Id HAVING MAX(x.q) > 1", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT Id FROM s WHERE EXISTS (SELECT 1 FROM V WHERE V.k = x.q)", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT Id, SUM(1) OVER (PARTITION BY q) FROM s", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT * FROM s", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT x.* FROM s", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT COUNT(*) FROM s", nil, true},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT Id AS q FROM s", nil, true},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT Id FROM s CROSS APPLY (SELECT x.q AS z) y", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W ORDER BY q", "SELECT Id FROM s", nil, false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY 2", "SELECT Id FROM s", nil, false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY 2", "SELECT a FROM s", []string{"a", "b"}, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT Id FROM s PIVOT (MAX(Id) FOR q IN ([1])) p", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W", "SELECT Id FROM s UNPIVOT (v FOR n IN (z)) u", nil, false},
		{"SELECT DISTINCT Id, 10/(Id-3) AS q FROM W", "SELECT Id FROM s", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W UNION ALL SELECT Id, 1 FROM W", "SELECT Id FROM s", nil, true},
		{"SELECT Id, 10/(Id-3) AS q FROM W UNION SELECT Id, 1 FROM W", "SELECT Id FROM s", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W UNION ALL SELECT Id FROM W", "SELECT Id FROM s", nil, false},
		{"SELECT Id, 10/(Id-3) AS q FROM W UNION ALL SELECT Id, 1 FROM W UNION SELECT Id, 2 FROM W", "SELECT Id FROM s", nil, false},
		{"SELECT SUM(10/(Id-3)) AS q FROM W", "SELECT COUNT(*) FROM s", nil, true},
		{"SELECT SUM(10/(Id-3)) AS q, COUNT(*) AS n FROM W", "SELECT n FROM s", nil, true},
		{"SELECT Id, 10/(Id-3), Id FROM W", "SELECT a FROM s", []string{"a", "b", "c"}, true},
		{"SELECT Id, 10/(Id-3), Id FROM W", "SELECT b FROM s", []string{"a", "b", "c"}, true},
		{"SELECT Id, 10/(Id-3), Id FROM W", "SELECT a FROM s", []string{"a", "b"}, false},
		{"SELECT Id, 10/(Id-3) FROM W", "SELECT Id FROM s", nil, false},
		{"SELECT *, 10/(Id-3) AS q FROM W", "SELECT Id FROM s", nil, false},
		{"SELECT W.*, 10/(Id-3) AS q FROM W", "SELECT Id FROM s", nil, false},
	} {
		sub := parsedQuery(t, c.sub)
		sub.ColNames = c.colNames
		outer := asSource(parsedQuery(t, c.outer), sub, "x")
		got, changed := prunedSource(outer, sub)
		if changed != c.pruned || (got != sub) != c.pruned {
			t.Errorf("%s | %s: pruned %v, want %v", c.sub, c.outer, changed, c.pruned)
		}
	}
}

func TestAnAggregateSourceStaysAnAggregateWhenItsColumnsAreLeftOut(t *testing.T) {
	for _, sql := range []string{"SELECT SUM(10/(Id-3)) AS q FROM W", "SELECT SUM(10/(Id-3)) + 1 AS q FROM W", "SELECT SUM(10/(Id-3)) AS q, MAX(Id) AS m FROM W"} {
		sub := parsedQuery(t, sql)
		outer := asSource(parsedQuery(t, "SELECT COUNT(*) FROM s"), sub, "x")
		got, changed := prunedSource(outer, sub)
		if !changed || !exec.IsAggregate(got) || got.Select[0].Agg != tds.AggCount || got.Select[0].Alias != "q" {
			t.Errorf("%s: %+v", sql, got.Select)
		}
	}
}

func TestOnlyAnErrorOfOneRowIsReadAgain(t *testing.T) {
	for number, want := range map[int]bool{220: true, 232: true, 241: true, 242: true, 245: true, 295: true, 512: true, 517: true, 535: true, 3623: true, 8114: true, 8115: true, 8134: true, 9819: true, 207: false, 208: false, 209: false, 8155: false, 102: false, 0: false} {
		err := error(numbered(number))
		if got := isRowError(err); got != want {
			t.Errorf("Msg %d: %v, want %v", number, got, want)
		}
	}
}

type numbered int

func (n numbered) Error() string  { return "numbered" }
func (n numbered) SQLNumber() int { return int(n) }

func TestAnExistsSubSelectLosesItsSelectListAndItsOrder(t *testing.T) {
	for _, c := range []struct {
		sql       string
		lean      bool
		aggregate bool
	}{
		{"SELECT 10/(Id-3) FROM W", true, false},
		{"SELECT 10/(Id-3), 5 FROM W WHERE Id > 1", true, false},
		{"SELECT DISTINCT 10/(Id-3) FROM W", true, false},
		{"SELECT 10/(Id-3) FROM W ORDER BY Id", true, false},
		{"SELECT TOP 1 10/(Id-3) FROM W ORDER BY Id", true, false},
		{"SELECT TOP 1 WITH TIES 10/(Id-3) FROM W ORDER BY Id", true, false},
		{"SELECT 10/(Id-3) FROM W ORDER BY Id OFFSET 1 ROWS", true, false},
		{"SELECT 10/(Id-3) FROM W ORDER BY Id OFFSET 0 ROWS FETCH NEXT 1 ROWS ONLY", true, false},
		{"SELECT COUNT(*), 10/COUNT(*) FROM W", true, true},
		{"SELECT Id, 10/COUNT(*) FROM W GROUP BY Id", true, true},
		{"SELECT 10/(Id-3) FROM W GROUP BY Id HAVING COUNT(*) > 0", true, true},
		{"SELECT 10/(Id-3) FROM W UNION ALL SELECT 1 FROM W", false, false},
		{"SELECT 10/(Id-3) FROM (SELECT Id, t FROM W) w PIVOT (MAX(t) FOR Id IN ([1])) p", false, false},
		{"SELECT 10/(v-3) FROM (SELECT Id, t FROM W) w UNPIVOT (v FOR n IN (Id)) u", false, false},
		{"SELECT * FROM W", false, false},
	} {
		sub := parsedQuery(t, c.sql)
		got := existsQuery(sub)
		if (got != nil) != c.lean {
			t.Errorf("%s: lean %v, want %v", c.sql, got != nil, c.lean)
			continue
		}
		if got == nil {
			continue
		}
		if len(got.Select) != 1 || got.Distinct || got.WithTies || len(got.OrderBy) > 0 || (got.Select[0].Agg == tds.AggCount) != c.aggregate || (got.Select[0].Expr != nil) == c.aggregate {
			t.Errorf("%s: select %+v distinct %v ties %v order %v", c.sql, got.Select, got.Distinct, got.WithTies, got.OrderBy)
		}
		if strings.Contains(c.sql, "ORDER BY") != (len(sub.OrderBy) > 0) || strings.Contains(c.sql, "DISTINCT") != sub.Distinct || sub.Select[0].Expr != nil && sub.Select[0].Expr == got.Select[0].Expr {
			t.Errorf("%s: the statement was changed", c.sql)
		}
	}
}

func TestAnExistsSubSelectThatCannotBeReadWithoutItsSelectListKeepsItsError(t *testing.T) {
	ctx := context.Background()
	b := inmem.New()
	for _, sql := range []string{"CREATE TABLE W (Id INT)", "INSERT INTO W VALUES (3)"} {
		if _, _, err := Exec(ctx, b, sql); err != nil {
			t.Fatal(err)
		}
	}
	sub := parsedQuery(t, "SELECT 10/(Id-3) FROM W UNION ALL SELECT 1 FROM W WHERE 1 = 0")
	if _, err := existsRows(ctx, b, sub); !isRowError(err) {
		t.Errorf("err = %v", err)
	}
}
