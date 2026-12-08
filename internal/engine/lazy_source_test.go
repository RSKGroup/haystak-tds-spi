// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/tsql"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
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
		{plain, "Id + 1 < 3", true},
		{plain, "3 > ABS(Id) + 1", true},
		{plain, "CAST(Id AS varchar(5)) = '1'", true},
		{plain, "Id + q < 3", false},
		{plain, "Id + 1 < q", false},
		{plain, "Id + (SELECT MAX(Id) FROM W) < 3", false},
		{plain, "Id + 1 < 3 OR q > 1", false},
		{plain, "NOT (Id < 3 AND q > 1)", false},
		{plain, "NOT (Id < 3 AND Id > 1)", true},
		{plain, "Id < 2 OR (Id > 5 AND q > 1)", false},
		{plain, "Id < 2 OR (Id > 5 AND Id < 7)", true},
		{plain, "ABS(Id) < 3", true},
		{plain, "ABS(q) < 3", false},
		{plain, "Id < CASE Id WHEN 1 THEN 1 ELSE 2 END", true},
		{plain, "Id < CASE q WHEN 1 THEN 1 ELSE 2 END", false},
		{plain, "Id < CASE Id WHEN q THEN 1 ELSE 2 END", false},
		{plain, "Id < CASE WHEN Id > 1 THEN q ELSE 1 END", false},
		{plain, "Id < CASE WHEN Id > 1 THEN 1 ELSE q END", false},
		{plain, "Id < (SELECT 1)", false},
		{plain, "Id < SUM(Id) OVER ()", false},
		{plain, "Id + 1 = ANY (SELECT Id FROM W)", false},
		{plain, "Id < q", false},
		{plain, "Id < Id + 1", true},
		{plain, "q < 3", false},
		{plain, "nosuch < 3", false},
		{plain, "Id IN (SELECT Id FROM W)", false},
		{plain, "EXISTS (SELECT 1 FROM W)", false},
		{plain, "Id < ALL (SELECT Id FROM W)", false},
		{plain, "Id IN (1, 2)", true},
		{"SELECT Id, 10/(Id-3) AS q FROM W UNION ALL SELECT Id, 1 FROM W", "Id < 3", true},
		{"SELECT Id, 10/(Id-3) AS q FROM W UNION SELECT Id, 1 FROM W", "Id < 3", true},
		{"SELECT Id, 10/(Id-3) AS q FROM W UNION ALL SELECT Id, 1 FROM W", "q < 3", false},
		{"SELECT Id, 10/(Id-3) AS q FROM W EXCEPT SELECT Id, 1 FROM W", "Id < 3", false},
		{"SELECT Id, 10/(Id-3) AS q FROM W UNION ALL SELECT DISTINCT Id, 1 FROM W", "Id < 3", true},
		{"SELECT Id, 10/(Id-3) AS q FROM W UNION ALL SELECT TOP 2 Id, 1 FROM W ORDER BY Id", "Id < 3", true},
		{"SELECT DISTINCT Id, 10/(Id-3) AS q FROM W", "Id < 3", true},
		{"SELECT Id, COUNT(*) AS q FROM W GROUP BY Id", "Id < 3", false},
		{"SELECT Id, COUNT(*) AS q FROM W GROUP BY Id HAVING COUNT(*) > 0", "Id < 3", false},
		{"SELECT Id, SUM(Id) AS q FROM W", "Id < 3", false},
		{"SELECT W.Id, 10/(W.Id-3) AS q FROM W JOIN V ON V.Id = W.Id", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id", "Id < 3", true},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY q", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY 2", "Id < 3", false},
		{"SELECT TOP 5 Id AS q, 10/(Id-3) AS n FROM W ORDER BY q", "q < 3", true},
		{"SELECT TOP 5 Id AS k, 10/(Id-3) AS q FROM W ORDER BY k DESC", "k < 3", true},
		{"SELECT TOP 5 Id AS k, 10/(Id-3) AS q FROM W ORDER BY 1", "k < 3", true},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY 1", "Id < 3", true},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id + 0", "Id < 3", true},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY 0 + Id", "Id < 3", true},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id * 1", "Id < 3", true},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id - 0", "Id < 3", true},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id / 1", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id * 2", "Id < 3", true},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY 2 * Id", "Id < 3", true},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id + 5", "Id < 3", true},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id * -1", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id * 0", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY 5 - Id", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id * 2 + 1", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id + Id", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id + 0.0", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY -Id", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id % 4, Id", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id + 1", "Id < 3", true},
		{"SELECT TOP 5 Id, Id + 0 AS k, 10/(Id-3) AS q FROM W ORDER BY k", "Id < 3", true},
		{"SELECT TOP 5 Id, Id + 1 AS k, 10/(Id-3) AS q FROM W ORDER BY k", "Id < 3", true},
		{"SELECT TOP 5 Id, -Id AS k, 10/(Id-3) AS q FROM W ORDER BY k", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY 3", "Id < 3", false},
		{"SELECT TOP 5 Id AS q, 10/(Id-3) AS n FROM W ORDER BY Id", "q < 3", true},
		{"SELECT TOP 5 PERCENT Id, 10/(Id-3) AS q FROM W ORDER BY Id", "Id < 3", true},
		{"SELECT TOP 5 WITH TIES Id, 10/(Id-3) AS q FROM W ORDER BY Id", "Id < 3", true},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id + 1", "Id < 3", true},
		{"SELECT TOP 5 Id, COUNT(*) AS q FROM W GROUP BY Id ORDER BY Id", "Id < 3", false},
		{"SELECT TOP 5 Id, 1 AS q FROM W GROUP BY Id ORDER BY Id", "Id < 3", false},
		{"SELECT DISTINCT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id", "Id < 3", false},
		{"SELECT TOP 5 Id, 10/(Id-3) AS q FROM W ORDER BY Id DESC, 2", "Id < 3", false},
		{"SELECT Id, 10/(Id-3) AS q FROM W ORDER BY Id OFFSET 1 ROWS", "Id < 3", true},
		{"SELECT TOP (1 + 1) Id, 10/(Id-3) AS q FROM W ORDER BY Id", "Id < 3", true},
		{"SELECT TOP 0 Id, 10/(Id-3) AS q FROM W", "Id < 3", false},
		{"SELECT Id, 10/(Id-3) AS q FROM W ORDER BY Id OFFSET 2 ROWS", "Id < 3", true},
		{"SELECT Id, ROW_NUMBER() OVER (ORDER BY Id) AS q FROM W", "Id < 3", false},
		{"SELECT Id, 1.0 * Id / SUM(Id) OVER () AS q FROM W", "Id < 3", false},
		{"SELECT Id AS a, Id AS a, 10/(Id-3) AS q FROM W", "a < 3", false},
		{"SELECT Id AS a, 10/(Id-3) AS q FROM W", "a < 3", true},
		{"SELECT Id, [10] AS q FROM (SELECT Id, t FROM W) w PIVOT (MAX(t) FOR Id IN ([10])) p", "Id < 3", false},
		{"SELECT Id, v AS q FROM (SELECT Id, t FROM W) w UNPIVOT (v FOR n IN (t)) u", "Id < 3", false},
		{"SELECT * FROM W", "Id < 3", false},
		{"SELECT Id, 10/(Id-3) FROM W", "Id < 3", false},
		{"SELECT Id, 10/(Id-3) AS q FROM W ORDER BY Id OFFSET 0 ROWS FETCH NEXT 5 ROWS ONLY", "Id < 3", true},
		{"SELECT TOP (@n) Id, 10/(Id-3) AS q FROM W ORDER BY Id", "Id < 3", true},
		{plain, "Id < CASE WHEN Id > 1 THEN 1 ELSE 2 END", true},
		{plain, "Id < CASE WHEN q > 1 THEN 1 ELSE 2 END", false},
		{plain, "Id < (SELECT MAX(Id) FROM W)", false},
		{plain, "Id < CASE 2 WHEN 2 THEN 1 ELSE 3 END", true},
		{plain, "Id < ABS(-2)", true},
	} {
		sub := parsedQuery(t, c.sub)
		if c.sub == "SELECT Id, 10/(Id-3) FROM W" {
			sub.ColNames = []string{"Id"}
		}
		outer := asSource(parsedQuery(t, "SELECT Id, q FROM s WHERE "+c.where), sub, "x")
		got := pushedSource(sub, whereFilter(outer))
		if (got != nil) != c.pushed {
			t.Errorf("%s | WHERE %s: pushed %v, want %v", c.sub, c.where, got != nil, c.pushed)
		}
	}
}

func TestAFilterOfAColumnComparedWithAColumnGoesInOnlyWhereTheSourceAnswersBoth(t *testing.T) {
	sub := parsedQuery(t, "SELECT Id, 10/(Id-3) AS q FROM W")
	q := asSource(parsedQuery(t, "SELECT Id, q FROM s"), sub, "x")
	for _, c := range []struct {
		value  any
		pushed bool
	}{
		{tds.ColRef{Name: "Id"}, true},
		{&tds.ColRef{Name: "x.Id"}, true},
		{tds.ColRef{Name: "q"}, false},
		{&tds.ColRef{Name: "q"}, false},
		{tds.ColRef{Name: "y.Id"}, false},
		{tds.ColRef{Name: "nosuch"}, false},
	} {
		q.Where = &tds.Expr{Pred: &tds.Predicate{Column: "Id", Op: tds.OpLt, Value: c.value}}
		if got := pushedSource(sub, whereFilter(q)); (got != nil) != c.pushed {
			t.Errorf("Id < %+v: pushed %v, want %v", c.value, got != nil, c.pushed)
		}
	}
}

func TestAJoinGivesASourceTheFiltersThatReadItAloneAndKeepTheRowsOfTheStatement(t *testing.T) {
	cols := []catalog.Column{{Name: "y.Id"}}
	rows := [][]any{{int64(1)}, {int64(2)}, {nil}, {int64(2)}}
	for _, c := range []struct {
		sql  string
		pos  int
		want int
	}{
		{"SELECT 1 FROM s x JOIN W y ON y.Id = x.Id WHERE x.Id < 3", -1, 1},
		{"SELECT 1 FROM s x JOIN W y ON y.Id = x.Id WHERE y.Id < 3", -1, 0},
		{"SELECT 1 FROM s x JOIN W y ON y.Id = x.Id AND x.Id < 3", -1, 1},
		{"SELECT 1 FROM s x JOIN W y ON y.Id = x.Id AND y.Id < 3", -1, 0},
		{"SELECT 1 FROM s x LEFT JOIN W y ON y.Id = x.Id AND x.Id < 3", -1, 0},
		{"SELECT 1 FROM s x LEFT JOIN W y ON y.Id = x.Id WHERE x.Id < 3", -1, 1},
		{"SELECT 1 FROM s x RIGHT JOIN W y ON y.Id = x.Id WHERE x.Id < 3", -1, 1},
		{"SELECT 1 FROM s x RIGHT JOIN W y ON y.Id = x.Id WHERE x.Id IS NULL", -1, 0},
		{"SELECT 1 FROM s x FULL JOIN W y ON y.Id = x.Id WHERE x.Id < 3 AND x.Id IS NOT NULL", -1, 2},
		{"SELECT 1 FROM s x FULL JOIN W y ON y.Id = x.Id WHERE x.Id IS NULL", -1, 0},
		{"SELECT 1 FROM s x JOIN W y ON y.Id = x.Id WHERE x.Id < 3 OR y.Id > 6", -1, 0},
		{"SELECT 1 FROM s x JOIN W y ON y.Id = x.Id WHERE x.Id + 1 < 3 AND x.Id > 0", -1, 2},
		{"SELECT 1 FROM W y JOIN s x ON y.Id = x.Id WHERE x.Id < 3", 0, 2},
		{"SELECT 1 FROM W y JOIN s x ON y.Id = x.Id AND x.Id < 3", 0, 2},
		{"SELECT 1 FROM W y LEFT JOIN s x ON y.Id = x.Id AND x.Id < 3", 0, 2},
		{"SELECT 1 FROM W y LEFT JOIN s x ON y.Id = x.Id AND y.Id < 3", 0, 1},
		{"SELECT 1 FROM W y LEFT JOIN s x ON y.Id = x.Id WHERE x.Id < 3", 0, 2},
		{"SELECT 1 FROM W y LEFT JOIN s x ON y.Id = x.Id WHERE x.Id IS NULL", 0, 1},
		{"SELECT 1 FROM W y LEFT JOIN s x ON y.Id = x.Id WHERE x.Id < 3 OR x.Id IS NULL", 0, 1},
		{"SELECT 1 FROM W y RIGHT JOIN s x ON y.Id = x.Id WHERE x.Id IS NULL", 0, 1},
		{"SELECT 1 FROM W y RIGHT JOIN s x ON y.Id = x.Id AND x.Id < 3", 0, 0},
		{"SELECT 1 FROM W y FULL JOIN s x ON y.Id = x.Id AND x.Id < 3", 0, 0},
		{"SELECT 1 FROM W y JOIN s x ON y.Id = x.Id + 1 WHERE x.Id < 3", 0, 1},
		{"SELECT 1 FROM W y JOIN s x ON y.Id = x.Id WHERE x.Id IN (SELECT Id FROM W)", 0, 1},
		{"SELECT 1 FROM W y JOIN s x ON y.Id = x.Id WHERE EXISTS (SELECT 1 FROM W)", 0, 1},
		{"SELECT 1 FROM W y JOIN s z ON z.Id = y.Id JOIN s x ON x.Id = y.Id WHERE x.Id < 3 AND z.Id < 4", 1, 2},
		{"SELECT 1 FROM W y CROSS JOIN s x WHERE x.Id < 3", 0, 1},
		{"SELECT 1 FROM W y LEFT JOIN s x ON y.Id = x.Id AND x.Id IS NULL", 0, 2},
		{"SELECT 1 FROM W y LEFT JOIN s x ON y.Id = x.Id JOIN W z ON z.Id = y.Id AND x.Id IS NULL", 0, 1},
		{"SELECT 1 FROM W y LEFT JOIN s x ON y.Id = x.Id JOIN W z ON z.Id = y.Id AND x.Id < 3", 0, 2},
		{"SELECT 1 FROM W y JOIN s x ON x.Id = x.k", 0, 1},
		{"SELECT 1 FROM W y OUTER APPLY (SELECT Id FROM W) x WHERE x.Id IS NULL", 0, 0},
		{"SELECT 1 FROM W y OUTER APPLY (SELECT Id FROM W) x WHERE x.Id < 3", 0, 1},
		{"SELECT 1 FROM W y CROSS APPLY (SELECT Id FROM W) x WHERE x.Id IS NULL", 0, 1},
		{"SELECT 1 FROM W y JOIN s x ON x.Id = y.Id WHERE 1 = 1", 0, 1},
	} {
		q := parsedQuery(t, c.sql)
		alias := "x"
		f := joinFilter(q, withCrossOn(q), c.pos, []string{alias}, cols, rows, nil, nil)
		if len(f.conj) != c.want {
			t.Errorf("%s: %d conjuncts, want %d", c.sql, len(f.conj), c.want)
		}
	}
}

func TestAJoinKeyFilterListsTheDistinctKeysOfTheRowsToTheLeft(t *testing.T) {
	cols := []catalog.Column{{Name: "y.Id"}, {Name: "y.k"}}
	rows := [][]any{{int64(1), "a"}, {int64(2), "a"}, {nil, "b"}, {int64(2), nil}}
	q := parsedQuery(t, "SELECT 1 FROM W y JOIN s x ON x.Id = y.Id AND x.k = y.k")
	f := joinFilter(q, q.Joins, 0, []string{"x"}, cols, rows, nil, nil)
	if len(f.conj) != 2 {
		t.Fatalf("%d filters", len(f.conj))
	}
	for i, want := range []struct {
		col  string
		vals []any
	}{{"x.Id", []any{int64(1), int64(2)}}, {"x.k", []any{"a", "b"}}} {
		p := f.conj[i].Pred
		if p == nil || p.Column != want.col || p.Op != tds.OpIn || fmt.Sprint(p.Value) != fmt.Sprint(want.vals) {
			t.Errorf("filter %d = %+v", i, p)
		}
	}
	q = parsedQuery(t, "SELECT 1 FROM W y JOIN s x ON x.Id = x.k")
	if f := joinFilter(q, q.Joins, 0, []string{"x"}, append(cols, catalog.Column{Name: "x.k"}), rows, nil, nil); len(f.conj) != 1 || f.conj[0].Pred.Op == tds.OpIn {
		t.Errorf("an equality of two columns of the source made a key filter: %+v", f.conj)
	}
	q = parsedQuery(t, "SELECT 1 FROM W y JOIN s x ON x.Id = y.nosuch")
	if f := joinFilter(q, q.Joins, 0, []string{"x"}, cols, rows, nil, nil); len(f.conj) != 0 {
		t.Errorf("a key that is no column of the left rows made a filter")
	}
	q = parsedQuery(t, "SELECT 1 FROM W y JOIN s x ON x.Id = y.Id")
	if f := joinFilter(q, q.Joins, 0, []string{"x"}, cols, nil, nil, nil); len(f.conj) != 1 || f.conj[0].Pred.Value == nil {
		t.Errorf("no left row made no filter: %+v", f.conj)
	}
	many := make([][]any, semiJoinCap+1)
	for i := range many {
		many[i] = []any{int64(i), "a"}
	}
	if f := joinFilter(q, q.Joins, 0, []string{"x"}, cols, many, nil, nil); len(f.conj) != 0 {
		t.Errorf("more keys than the semi-join cap made a filter")
	}
}

func TestOnlyTheFilterOfTheOuterStatementThatReadsPlainColumnsGoesIntoASource(t *testing.T) {
	sub := parsedQuery(t, "SELECT Id AS a, 10/(Id-3) AS q FROM W WHERE Id > 0")
	outer := asSource(parsedQuery(t, "SELECT a, q FROM s WHERE a < 3 AND q > 6 AND a <> 1"), sub, "x")
	got := pushedSource(sub, whereFilter(outer))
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

func TestAStarSourceIsListedOnlyWhereItsColumnsCanBeTold(t *testing.T) {
	b := inmem.New()
	for _, sql := range []string{
		"CREATE TABLE W (Id INT, t VARCHAR(10))",
		"INSERT INTO W VALUES (1, '10'), (2, 'x')",
		"CREATE VIEW vFail AS SELECT Id, 10/(Id-2) AS q FROM W",
	} {
		if _, _, err := Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for _, c := range []struct {
		sub  string
		want string
	}{
		{"SELECT * FROM vFail", "Id,q"},
		{"SELECT * FROM W", "Id,t"},
		{"SELECT * FROM (SELECT t, Id FROM W) d", "t,Id"},
		{"SELECT DISTINCT * FROM W", "Id,t"},
		{"SELECT TOP 1 * FROM vFail ORDER BY Id", "Id,q"},
		{"SELECT Id FROM W", ""},
		{"SELECT * FROM W UNION ALL SELECT * FROM W", "Id,t"},
		{"SELECT * FROM W UNION SELECT Id, t FROM W", "Id,t"},
		{"SELECT Id, t FROM W UNION ALL SELECT * FROM W", "Id,t"},
		{"SELECT Id, t FROM W UNION ALL SELECT Id, t FROM W", ""},
		{"SELECT * FROM W a JOIN W b ON a.Id = b.Id", ""},
		{"SELECT * FROM (SELECT Id, Id FROM W) d", ""},
		{"SELECT * FROM (SELECT 1 FROM W) d(x)", "x"},
		{"SELECT * FROM nosuch", ""},
		{"SELECT * FROM (SELECT Id, t FROM W) w PIVOT (MAX(t) FOR Id IN ([1])) p", ""},
		{"SELECT * FROM (SELECT Id, t FROM W) w UNPIVOT (v FOR n IN (t)) u", ""},
	} {
		sub := parsedQuery(t, c.sub)
		before := len(sub.Select)
		got := listedSource(context.Background(), b, sub)
		var names []string
		if got != sub {
			for _, it := range got.Select {
				names = append(names, it.Column)
			}
		}
		if strings.Join(names, ",") != c.want {
			t.Errorf("%s: listed %q, want %q", c.sub, strings.Join(names, ","), c.want)
		}
		if len(sub.Select) != before {
			t.Errorf("%s: the source itself was changed", c.sub)
		}
		if c.want == "" && got != sub {
			t.Errorf("%s: a source that cannot be listed is read as it was written", c.sub)
		}
	}
}

func TestATopSourceWithNothingToFilterKeepsNoFilter(t *testing.T) {
	sub := parsedQuery(t, "SELECT TOP 2 Id, 10/(Id-3) AS q FROM W ORDER BY Id")
	lean := topSource(sub, nil)
	if lean == nil || lean.Where != nil || lean.FromSub == nil || lean.FromSub.Limit != 2 || len(lean.FromSub.Select) != 0 || len(lean.Select) != 2 {
		t.Fatalf("lean = %+v", lean)
	}
	if lean.FromAlias != "W" || lean.FromSub.Table != "W" || len(lean.FromSub.OrderBy) != 1 {
		t.Errorf("alias %q, inner %+v", lean.FromAlias, lean.FromSub)
	}
	if len(sub.Select) != 2 || sub.Limit != 2 {
		t.Errorf("the source was changed")
	}
	for _, plain := range []string{"SELECT TOP 2 Id, t FROM W ORDER BY Id", "SELECT TOP 2 * FROM W ORDER BY Id", "SELECT TOP 2 Id, t AS u FROM W ORDER BY Id"} {
		if lean := topSource(parsedQuery(t, plain), nil); lean != nil {
			t.Errorf("%s: nothing is computed after the limit, yet %+v", plain, lean)
		}
	}
	if lean := topSource(parsedQuery(t, "SELECT TOP 2 10/(Id-3) AS q, Id FROM W ORDER BY Id"), nil); lean == nil {
		t.Errorf("the select list that computes a column before a plain one is read after the limit")
	}
	for _, ordered := range []string{"SELECT TOP 2 Id AS a, 10/(Id-3) AS q FROM W ORDER BY 2", "SELECT TOP 2 Id, 10/(Id-3) AS q FROM W ORDER BY 2", "SELECT TOP 2 Id, 10/(Id-3) AS q FROM W ORDER BY q", "SELECT TOP 2 Id, 10/(Id-3) AS q FROM W ORDER BY 10/(Id-3)"} {
		if lean := topSource(parsedQuery(t, ordered), nil); lean != nil {
			t.Errorf("%s: the order reads the select list, yet %+v", ordered, lean)
		}
	}
	listed := parsedQuery(t, "SELECT TOP 2 Id, 10/(Id-3) FROM W ORDER BY Id")
	listed.ColNames, listed.AsName = []string{"a", "b"}, "x"
	lean = topSource(listed, nil)
	if lean == nil || len(lean.ColNames) != 2 || lean.AsName != "x" || len(lean.FromSub.ColNames) != 0 {
		t.Errorf("column names: %+v", lean)
	}
}

func TestASourceIsReadAgainOnlyToAnEndedDepth(t *testing.T) {
	b := inmem.New()
	for _, sql := range []string{
		"CREATE TABLE W (Id INT)",
		"INSERT INTO W VALUES (1), (2), (3)",
	} {
		if _, _, err := Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	sub := parsedQuery(t, "SELECT Id, 10/(Id-3) AS q FROM W")
	outer := asSource(parsedQuery(t, "SELECT Id FROM s"), sub, "x")
	f := func() sourceFilter { return whereFilter(outer) }
	ctx := context.Background()
	if _, data, err := sourceRows(ctx, b, outer, sub, f); err != nil || len(data) != 3 {
		t.Errorf("at depth 0: %d rows, %v", len(data), err)
	}
	if _, data, err := sourceRows(context.WithValue(ctx, leanKey{}, maxLeanDepth-1), b, outer, sub, f); err != nil || len(data) != 3 {
		t.Errorf("one before the end: %d rows, %v", len(data), err)
	}
	if _, _, err := sourceRows(context.WithValue(ctx, leanKey{}, maxLeanDepth), b, outer, sub, f); err == nil {
		t.Errorf("at the end of the depth the source was read again")
	}
	if leanDepth(deeper(deeper(ctx))) != 2 || leanDepth(ctx) != 0 {
		t.Errorf("depth %d, %d", leanDepth(deeper(deeper(ctx))), leanDepth(ctx))
	}
}

func TestAFilterIsMadeOfConjunctsThatReadTheSourceAlone(t *testing.T) {
	own := map[string]bool{"x": true}
	for _, c := range []struct {
		where string
		reads bool
	}{
		{"x.Id < 3", true},
		{"X.Id < 3", true},
		{"[x].Id < 3", true},
		{"x.Id + x.k < 3", true},
		{"x.Id < 3 OR x.k > 1", true},
		{"y.Id < 3", false},
		{"x.Id < y.Id", false},
		{"Id < 3", false},
		{"1 = 1", false},
		{"x.Id IN (SELECT Id FROM W)", false},
		{"x.Id + (SELECT 1) < 3", false},
		{"(SELECT 1) + x.Id < 3", false},
		{"x.Id < (SELECT 1)", false},
		{"x.Id = ANY (SELECT Id FROM W)", false},
		{"x.Id < 1 OR (x.Id > 5 AND x.Id IN (SELECT 1))", false},
		{"x.Id < 1 OR (x.Id > 5 AND x.Id > (SELECT 1))", false},
		{"x.Id < 1 OR (x.Id > 5 AND x.k + 1 > (SELECT 1))", false},
		{"NOT x.Id IN (SELECT Id FROM W)", false},
		{"NOT (x.Id < 3 AND x.k > (SELECT 1))", false},
		{"ABS((SELECT 1)) + x.Id < 3", false},
		{"x.Id < ABS((SELECT 1))", false},
		{"x.Id + (SELECT 1) * 2 < 3", false},
		{"x.Id * 2 + (SELECT 1) < 3", false},
		{"CASE (SELECT 1) WHEN 1 THEN x.Id ELSE 2 END < 3", false},
		{"CASE x.Id WHEN (SELECT 1) THEN 1 ELSE 2 END < 3", false},
		{"CASE x.Id WHEN 1 THEN (SELECT 1) ELSE 2 END < 3", false},
		{"CASE x.Id WHEN 1 THEN 1 ELSE (SELECT 1) END < 3", false},
		{"CASE WHEN x.Id > (SELECT 1) THEN 1 ELSE 2 END < 3", false},
		{"CASE WHEN x.Id > 1 THEN 1 ELSE 2 END < 3", true},
		{"SUM(x.Id) OVER () < 3", false},
	} {
		q := parsedQuery(t, "SELECT 1 FROM W x WHERE "+c.where)
		if got := readsOnly(q.Where, own); got != c.reads {
			t.Errorf("%s: reads only %v, want %v", c.where, got, c.reads)
		}
	}
}

func TestAFilterWhoseValueIsAQueryReadsMoreThanTheSource(t *testing.T) {
	own := map[string]bool{"x": true}
	valued := &tds.Expr{Pred: &tds.Predicate{Column: "x.Id", Op: tds.OpEq, Value: &tds.Query{Table: "W"}}}
	if readsOnly(valued, own) {
		t.Errorf("a predicate whose value is a query reads the source alone")
	}
	plain := &tds.Expr{Pred: &tds.Predicate{Column: "x.Id", Op: tds.OpEq, Value: &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(1)}}}
	if !readsOnly(plain, own) {
		t.Errorf("a predicate of a column and a literal reads more than the source")
	}
}

func TestOnlyTheConjunctsToTheLeftOfAJoinAreKeptForItsLeftRows(t *testing.T) {
	for _, c := range []struct {
		sql  string
		pos  int
		want int
	}{
		{"SELECT 1 FROM W a JOIN W b ON b.Id = a.Id JOIN W c ON c.Id = b.Id WHERE a.Id < 3 AND b.Id < 3 AND c.Id < 3", 0, 1},
		{"SELECT 1 FROM W a JOIN W b ON b.Id = a.Id JOIN W c ON c.Id = b.Id WHERE a.Id < 3 AND b.Id < 3 AND c.Id < 3", 1, 2},
		{"SELECT 1 FROM W a JOIN W b ON b.Id = a.Id JOIN W c ON c.Id = b.Id WHERE a.Id < b.Id", 1, 1},
		{"SELECT 1 FROM W a JOIN W b ON b.Id = a.Id JOIN W c ON c.Id = b.Id WHERE a.Id < c.Id", 1, 0},
		{"SELECT 1 FROM W a JOIN W b ON b.Id = a.Id JOIN W c ON c.Id = b.Id WHERE a.Id IN (SELECT 1)", 1, 0},
		{"SELECT 1 FROM W a RIGHT JOIN W b ON b.Id = a.Id WHERE a.Id < 3", 0, 0},
		{"SELECT 1 FROM W a FULL JOIN W b ON b.Id = a.Id WHERE a.Id < 3", 0, 0},
		{"SELECT 1 FROM W a JOIN W b ON b.Id = a.Id RIGHT JOIN W c ON c.Id = a.Id WHERE a.Id < 3", 0, 0},
		{"SELECT 1 FROM W a LEFT JOIN W b ON b.Id = a.Id WHERE a.Id < 3", 0, 1},
		{"SELECT 1 FROM W JOIN W b ON b.Id = W.Id WHERE W.Id < 3", 0, 1},
	} {
		q := parsedQuery(t, c.sql)
		if got := leftConj(q, c.pos); len(got) != c.want {
			t.Errorf("%s at %d: %d conjuncts, want %d", c.sql, c.pos, len(got), c.want)
		}
	}
}

func TestJoinFilterTakesTheKeysOfTheTablesAfterItOnlyWhereNoRightOrFullJoinCouldNullThem(t *testing.T) {
	later := func(map[string]bool) []*tds.Expr {
		return []*tds.Expr{{Pred: &tds.Predicate{Column: "x.Id", Op: tds.OpIn, Value: []any{int64(1)}}}}
	}
	for _, c := range []struct {
		sql  string
		want int
	}{
		{"SELECT 1 FROM s x JOIN W y ON y.Id = x.Id", 1},
		{"SELECT 1 FROM s x JOIN W y ON y.Id = x.Id RIGHT JOIN W z ON z.Id = x.Id", 0},
		{"SELECT 1 FROM s x JOIN W y ON y.Id = x.Id FULL JOIN W z ON z.Id = x.Id", 0},
		{"SELECT 1 FROM s x LEFT JOIN W y ON y.Id = x.Id LEFT JOIN W z ON z.Id = x.Id", 1},
	} {
		q := parsedQuery(t, c.sql)
		if got := joinFilter(q, withCrossOn(q), -1, []string{"x"}, nil, nil, nil, later); len(got.conj) != c.want {
			t.Errorf("%s: %d filters, want %d", c.sql, len(got.conj), c.want)
		}
		if got := joinFilter(q, withCrossOn(q), -1, []string{"x"}, nil, nil, nil, nil); len(got.conj) != 0 {
			t.Errorf("%s: %d filters without a reader of the later tables", c.sql, len(got.conj))
		}
	}
}

func TestRowsAreKeptWhereTheConjunctsCannotBeTold(t *testing.T) {
	b := inmem.New()
	env := subEnv(context.Background(), b, &tds.Query{}, true)
	cols := []catalog.Column{{Name: "y.Id"}}
	rows := [][]any{{int64(1)}, {int64(2)}, {int64(3)}}
	for _, c := range []struct {
		where string
		want  int
	}{
		{"y.Id < 3", 2},
		{"y.Id > 5", 0},
		{"y.Id < 3 AND y.Id > 1", 1},
		{"y.nosuch < 3", 3},
	} {
		q := parsedQuery(t, "SELECT 1 FROM W y WHERE "+c.where)
		if got := keptRows(cols, rows, flattenAnd(q.Where), env); len(got) != c.want {
			t.Errorf("%s: %d rows kept, want %d", c.where, len(got), c.want)
		}
	}
	if got := keptRows(cols, rows, nil, env); len(got) != 3 {
		t.Errorf("no conjuncts kept %d rows", len(got))
	}
}

func TestAPredicateOfASubQueryValueIsNotPushed(t *testing.T) {
	column := func(s string) (string, bool) { return s, true }
	e := &tds.Expr{Pred: &tds.Predicate{Column: "Id", Op: tds.OpEq, Value: &tds.Query{}}}
	if got := pushable(e, column); got != nil {
		t.Errorf("pushed %+v", got.Pred)
	}
	e.Pred.Value = int64(1)
	if got := pushable(e, column); got == nil || got.Pred.Value != int64(1) {
		t.Errorf("a number was not pushed: %+v", got)
	}
}

// render writes a conjunct as text: a column, an operator and its value, an AND as (a & b) and an OR as (a | b).
func render(e *tds.Expr) string {
	switch {
	case e == nil:
		return "nil"
	case e.Pred != nil && e.Pred.Op == tds.OpIsNull:
		return e.Pred.Column + " IS NULL"
	case e.Pred != nil && e.Pred.Op == tds.OpIn:
		return fmt.Sprintf("%s IN %v", e.Pred.Column, e.Pred.Value)
	case e.Pred != nil:
		return fmt.Sprintf("%s = %v", e.Pred.Column, e.Pred.Value)
	}
	var parts []string
	sep := " & "
	for _, c := range e.And {
		parts = append(parts, render(c))
	}
	if len(e.Or) > 0 {
		sep = " | "
		for _, c := range e.Or {
			parts = append(parts, render(c))
		}
	}
	return "(" + strings.Join(parts, sep) + ")"
}

func renderAll(es []*tds.Expr) string {
	var out []string
	for _, e := range es {
		out = append(out, render(e))
	}
	return strings.Join(out, " ; ")
}

func TestTheRowsAStatementKeepsAreWrittenAsTheFewestFiltersThatKeepThem(t *testing.T) {
	pairs := func(n int, second func(i int) any) [][]any {
		var rows [][]any
		for i := 0; i < n; i++ {
			rows = append(rows, []any{int64(i), second(i)})
		}
		return rows
	}
	many := pairs(65, func(i int) any { return int64(i % 2) })
	var firsts []string
	for i := 0; i < 65; i++ {
		firsts = append(firsts, fmt.Sprint(i))
	}
	for _, c := range []struct {
		name string
		cols []string
		data [][]any
		want string
	}{
		{"one column, repeats once", []string{"a"}, [][]any{{int64(1)}, {int64(1)}, {int64(2)}}, "a IN [1 2]"},
		{"one column and a NULL", []string{"a"}, [][]any{{nil}, {int64(1)}}, "(a IN [1] | a IS NULL)"},
		{"one column, only NULL", []string{"a"}, [][]any{{nil}, {nil}}, "a IS NULL"},
		{"no row keeps no row", []string{"a", "b"}, nil, "a IN []"},
		{"two columns are tuples", []string{"a", "b"}, [][]any{{int64(1), "x"}, {int64(2), nil}, {int64(1), "x"}}, "((a = 1 & b = x) | (a = 2 & b IS NULL))"},
		{"a tuple of NULL", []string{"a", "b"}, [][]any{{nil, int64(1)}}, "((a IS NULL & b = 1))"},
		{"64 tuples are still tuples", []string{"a", "b"}, many[:64], "tuples"},
		{"65 tuples are a list for each column", []string{"a", "b"}, many, "a IN [" + strings.Join(firsts, " ") + "] ; b IN [0 1]"},
		{"a row with fewer columns", []string{"a", "b"}, [][]any{{int64(1), int64(2)}, {int64(1)}}, ""},
		{"a row with more columns", []string{"a"}, [][]any{{int64(1), int64(2)}}, "a IN [1]"},
		{"two columns, a NULL in a list", []string{"a", "b"}, append(append([][]any{}, many...), []any{nil, nil}), "(a IN [" + strings.Join(firsts, " ") + "] | a IS NULL) ; (b IN [0 1] | b IS NULL)"},
	} {
		got := renderAll(tupleConj(c.cols, c.data))
		if c.want == "tuples" {
			if !strings.HasPrefix(got, "((a = 0 & b = 0) | (a = 1 & b = 1) |") || strings.Count(got, " | ") != 63 {
				t.Errorf("%s: %s", c.name, got)
			}
			continue
		}
		if got != c.want && (c.want != "" || tupleConj(c.cols, c.data) != nil) {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	var past [][]any
	for i := 0; i <= semiJoinCap; i++ {
		past = append(past, []any{int64(i)})
	}
	if got := tupleConj([]string{"a"}, past); got != nil {
		t.Errorf("%d distinct rows were written out", len(past))
	}
	if got := tupleConj([]string{"a"}, past[:semiJoinCap]); len(got) != 1 {
		t.Errorf("%d distinct rows were not written out", semiJoinCap)
	}
}

func TestAStatementIsNarrowedOnlyWhereItsRowsCanBeToldAndKeptTheSameTwice(t *testing.T) {
	b := inmem.New()
	for _, sql := range []string{"CREATE TABLE W (Id INT)", "INSERT INTO W VALUES (1), (2), (3), (4)"} {
		if _, _, err := Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	const sub = "SELECT Id, 10/(Id-3) AS q FROM W"
	const exists = "EXISTS (SELECT 1 FROM W w2 WHERE w2.Id = x.Id AND w2.Id < 3)"
	ctx := context.Background()
	for _, c := range []struct {
		name, sub, sql string
		ctx            context.Context
		narrowed       bool
		guard          bool
	}{
		{"a correlated filter", sub, "SELECT x.Id, x.q FROM s x WHERE " + exists, ctx, true, false},
		{"a row limit with no filter", sub, "SELECT TOP 2 x.Id, x.q FROM s x", ctx, true, false},
		{"a row limit of none", sub, "SELECT TOP 0 x.Id, x.q FROM s x", ctx, true, false},
		{"an offset", sub, "SELECT x.Id, x.q FROM s x WHERE " + exists + " ORDER BY x.Id OFFSET 1 ROWS", ctx, true, true},
		{"a random number in the filter", sub, "SELECT x.Id, x.q FROM s x WHERE " + exists + " AND RAND() < 2", ctx, false, false},
		{"a new id in the filter", sub, "SELECT x.Id, x.q FROM s x WHERE " + exists + " AND CHECKSUM(NEWID()) IS NOT NULL", ctx, false, false},
		{"a row limit written as an expression", sub, "SELECT TOP (1 + 1) x.Id, x.q FROM s x", ctx, true, false},
		{"a percent", sub, "SELECT TOP 50 PERCENT x.Id, x.q FROM s x ORDER BY x.Id", ctx, false, false},
		{"a source with no plain column", "SELECT 10/(Id-3) AS q FROM W", "SELECT TOP 2 x.q FROM s x", ctx, false, false},
		{"a source with no plain column and no rows", "SELECT 10/(Id-3) AS q FROM W", "SELECT TOP 0 x.q FROM s x", ctx, false, false},
		{"narrowed already", sub, "SELECT x.Id, x.q FROM s x WHERE " + exists, context.WithValue(ctx, narrowKey{}, true), false, false},
		{"deep enough", sub, "SELECT x.Id, x.q FROM s x WHERE " + exists, context.WithValue(ctx, leanKey{}, maxNarrowDepth), false, false},
		{"one level less", sub, "SELECT x.Id, x.q FROM s x WHERE " + exists, context.WithValue(ctx, leanKey{}, maxNarrowDepth-1), true, false},
	} {
		src := parsedQuery(t, c.sub)
		q := asSource(parsedQuery(t, c.sql), src, "x")
		conj, guard := narrowConj(c.ctx, b, whereFilter(q), src)
		if (conj != nil) != c.narrowed || guard != c.guard {
			t.Errorf("%s: %s, guard %v; want narrowed %v, guard %v", c.name, renderAll(conj), guard, c.narrowed, c.guard)
		}
	}

	// A row limit written as an expression is no limit the narrowed statement can take: it keeps every row.
	src := parsedQuery(t, sub)
	q := asSource(parsedQuery(t, "SELECT TOP (1 + 1) x.Id, x.q FROM s x"), src, "x")
	if conj, _ := narrowConj(ctx, b, whereFilter(q), src); renderAll(conj) != "Id IN [1 2 3 4]" {
		t.Errorf("a limit written as an expression: %s", renderAll(conj))
	}
	q = asSource(parsedQuery(t, "SELECT x.Id, x.q FROM s x WHERE "+exists), src, "x")
	f := whereFilter(q)
	f.alias = ""
	if conj, _ := narrowConj(ctx, b, f, src); conj != nil {
		t.Errorf("a source with no name was narrowed: %s", renderAll(conj))
	}
	f = whereFilter(q)
	f.stmt = nil
	if conj, _ := narrowConj(ctx, b, f, src); conj != nil {
		t.Errorf("a source of no statement was narrowed: %s", renderAll(conj))
	}

	// A join: the source at its position, and the statement as it was.
	join := parsedQuery(t, "SELECT 1 FROM W y JOIN s x ON x.Id = y.Id WHERE EXISTS (SELECT 1 FROM W w2 WHERE w2.Id = x.Id AND w2.Id < 3)")
	join.Joins[0].FromSub, join.Joins[0].Table, join.Joins[0].Alias = src, "", "x"
	f = sourceFilter{stmt: join, pos: 0, alias: "x", own: ownNames("x")}
	conj, guard := narrowConj(ctx, b, f, src)
	if conj == nil || guard {
		t.Errorf("the source of a join: %s, guard %v", renderAll(conj), guard)
	}
	if join.Joins[0].FromSub != src {
		t.Errorf("the statement was given the narrowed source")
	}
	for _, pos := range []int{1, 7} {
		f.pos = pos
		if conj, _ := narrowConj(ctx, b, f, src); conj != nil {
			t.Errorf("a position %d past the joins was narrowed", pos)
		}
	}
	tbl := parsedQuery(t, "SELECT 1 FROM W x JOIN W y ON y.Id = x.Id WHERE EXISTS (SELECT 1 FROM W w2 WHERE w2.Id = y.Id AND w2.Id < 3)")
	if conj, _ := narrowConj(ctx, b, sourceFilter{stmt: tbl, pos: 0, alias: "y"}, src); conj != nil {
		t.Errorf("a join of a table was narrowed: %s", renderAll(conj))
	}
	left := parsedQuery(t, "SELECT 1 FROM W y LEFT JOIN s x ON y.Id = x.Id WHERE x.Id IS NULL OR x.Id < 3")
	left.Joins[0].FromSub, left.Joins[0].Table, left.Joins[0].Alias = src, "", "x"
	if conj, guard := narrowConj(ctx, b, sourceFilter{stmt: left, pos: 0, alias: "x", own: ownNames("x")}, src); conj == nil || !guard {
		t.Errorf("the NULL side of a join: %s, guard %v", renderAll(conj), guard)
	}
}

func TestAnOrderIsWrittenBelowTheSelectListOnlyWhereItNamesPlainColumns(t *testing.T) {
	const items = "10/(Id-3) AS q FROM W "
	for _, c := range []struct{ sql, want string }{
		{"SELECT Id, " + items + "ORDER BY Id", "Id"},
		{"SELECT Id, " + items + "ORDER BY Id DESC", "Id DESC"},
		{"SELECT Id, " + items + "ORDER BY 1", "Id"},
		{"SELECT Id, " + items + "ORDER BY 2", "-"},
		{"SELECT Id, " + items + "ORDER BY 3", "-"},
		{"SELECT Id, " + items + "ORDER BY q", "-"},
		{"SELECT Id, " + items + "ORDER BY Id + 5", "Id"},
		{"SELECT Id, " + items + "ORDER BY 5 + Id DESC", "Id DESC"},
		{"SELECT Id, " + items + "ORDER BY Id - 1", "Id"},
		{"SELECT Id, " + items + "ORDER BY Id * 2", "Id"},
		{"SELECT Id, " + items + "ORDER BY 2 * Id", "Id"},
		{"SELECT Id, " + items + "ORDER BY -Id", "-"},
		{"SELECT Id, " + items + "ORDER BY 5 - Id", "-"},
		{"SELECT Id, " + items + "ORDER BY Id * -1", "-"},
		{"SELECT Id, " + items + "ORDER BY Id * 0", "-"},
		{"SELECT Id, " + items + "ORDER BY 0 * Id", "-"},
		{"SELECT Id, " + items + "ORDER BY -1 * Id", "-"},
		{"SELECT Id, " + items + "ORDER BY 3 * Id", "Id"},
		{"SELECT Id, c FROM W ORDER BY 2", "c"},
		{"SELECT COUNT(*) AS n FROM W ORDER BY 1", "-"},
		{"SELECT ROW_NUMBER() OVER (ORDER BY Id) AS n FROM W ORDER BY 1", "-"},
		{"SELECT * FROM W ORDER BY 1", "-"},
		{"SELECT W.*, Id FROM W ORDER BY 1", "-"},
		{"SELECT Id, " + items + "ORDER BY Id % 4", "-"},
		{"SELECT Id, " + items + "ORDER BY Id + 0.5", "-"},
		{"SELECT Id, " + items + "ORDER BY Id + 5.0", "-"},
		{"SELECT Id, " + items + "ORDER BY 5.0 + Id", "-"},
		{"SELECT MAX(Id) AS m FROM W ORDER BY 1", "-"},
		{"SELECT SUM(Id) OVER () AS m FROM W ORDER BY 1", "-"},
		{"SELECT Id, " + items + "ORDER BY Id + c", "-"},
		{"SELECT Id, " + items + "ORDER BY Id, c DESC, Id", "Id, c DESC"},
		{"SELECT Id, " + items + "ORDER BY Id, 1, id + 1", "Id"},
		{"SELECT Id AS k, " + items + "ORDER BY k", "Id"},
		{"SELECT Id AS Kk, " + items + "ORDER BY kK", "Id"},
		{"SELECT Id + 5 AS k, " + items + "ORDER BY k DESC", "Id DESC"},
		{"SELECT -Id AS k, " + items + "ORDER BY k", "-"},
		{"SELECT q AS Id, Id AS k FROM W ORDER BY Id + 0", "Id"},
		{"SELECT W.Id AS k, " + items + "ORDER BY k", "W.Id"},
		{"SELECT Id, " + items, ""},
	} {
		q := parsedQuery(t, c.sql)
		order, ok := orderBelow(q.Select, q.OrderBy)
		var got []string
		for _, o := range order {
			got = append(got, strings.TrimSpace(o.Column+map[bool]string{true: " DESC"}[o.Desc]))
		}
		text := strings.Join(got, ", ")
		if !ok {
			text = "-"
		}
		if text != c.want {
			t.Errorf("%s: %s, want %s", c.sql, text, c.want)
		}
	}
}

func TestAFilterGoesIntoTheArmsOfAUnionOnlyWhereItKeepsTheirRows(t *testing.T) {
	const w = "Id, 10/(Id-3) AS q FROM W"
	for _, c := range []struct{ sql, want string }{
		{"SELECT " + w + " UNION ALL SELECT " + w, "11"},
		{"SELECT " + w + " UNION SELECT " + w, "11"},
		{"SELECT " + w + " UNION ALL SELECT " + w + " UNION ALL SELECT " + w, "111"},
		{"SELECT " + w + " EXCEPT SELECT " + w, ""},
		{"SELECT " + w + " INTERSECT SELECT " + w, ""},
		{"SELECT " + w + " UNION ALL SELECT " + w + " EXCEPT SELECT " + w, ""},
		{"SELECT DISTINCT " + w + " UNION ALL SELECT " + w, "01"},
		{"SELECT " + w + " UNION ALL SELECT DISTINCT " + w, "10"},
		{"(SELECT TOP 2 " + w + " ORDER BY Id) UNION ALL (SELECT " + w + ")", ""},
		{"(SELECT " + w + ") UNION ALL (SELECT TOP 0 " + w + ")", "10"},
		{"(SELECT " + w + " ORDER BY Id OFFSET 1 ROWS) UNION ALL (SELECT " + w + ")", ""},
		{"(SELECT " + w + ") UNION ALL (SELECT TOP 2 " + w + " ORDER BY Id DESC)", "10"},
		{"SELECT Id, COUNT(*) FROM W GROUP BY Id UNION ALL SELECT " + w, "01"},
		{"SELECT Id, ROW_NUMBER() OVER (ORDER BY Id) AS q FROM W UNION ALL SELECT " + w, "01"},
		{"SELECT W.Id, q FROM W JOIN W z ON z.Id = W.Id UNION ALL SELECT " + w, "01"},
		{"SELECT Id, q FROM W UNION ALL SELECT Id AS k, q FROM W", "11"},
		{"SELECT Id, Id FROM W UNION ALL SELECT Id, Id FROM W", ""},
		{"SELECT * FROM W UNION ALL SELECT * FROM W", ""},
		{"SELECT " + w + " UNION ALL SELECT Id FROM W", ""},
	} {
		outer := parsedQuery(t, "SELECT x.Id FROM ("+c.sql+") x WHERE x.Id < 3")
		sub := outer.FromSub
		got := pushedArms(sub, whereFilter(outer))
		wheres := ""
		for a := got; a != nil; a = a.Union {
			wheres += map[bool]string{true: "1", false: "0"}[a.Where != nil]
		}
		if (got == nil) != (c.want == "") || got != nil && wheres != c.want {
			t.Errorf("%s: arms filtered %q, want %q", c.sql, wheres, c.want)
		}
	}

	outer := parsedQuery(t, "SELECT x.Id FROM (SELECT Id, q FROM W WHERE Id > 1 UNION ALL SELECT Id, q FROM W) x WHERE x.Id < 3")
	sub := outer.FromSub
	got := pushedArms(sub, whereFilter(outer))
	if got == nil || got.Where == nil || len(got.Where.And) != 2 || got.Union == nil || got.Union.Where == nil || len(got.Union.Where.And) != 1 {
		t.Errorf("the own filter of an arm is kept: %+v", got)
	}
	if sub.Where == nil || len(sub.Where.And) != 0 || sub.Union.Where != nil {
		t.Errorf("the source was changed")
	}

	// A guard wraps what an arm computes and leaves what it only names, in each arm and in no other part of the statement.
	outer = parsedQuery(t, "SELECT x.Id FROM (SELECT Id, 10/(Id-3) AS q, 1 AS one FROM W UNION ALL SELECT Id, 10/(Id-3) AS q, 1 AS one FROM W) x")
	sub = outer.FromSub
	f := whereFilter(outer)
	f.guard = tupleConj([]string{"Id"}, [][]any{{int64(1)}, {int64(2)}})
	got = pushedArms(sub, f)
	for a := got; a != nil; a = a.Union {
		if a.Where != nil || a.Select[0].Expr != nil || a.Select[1].Expr == nil || a.Select[1].Expr.Kind != tds.ValCase || a.Select[2].Expr.Kind != tds.ValLit {
			t.Errorf("a guarded arm: %+v", a.Select)
		}
	}
	if got == nil || got.Union == nil {
		t.Fatalf("the guard went into no arm")
	}
}

func TestASelectOfAViewIsWrittenOverTheViewsSourceOnlyWhereTheTwoAreAPlainSelectEach(t *testing.T) {
	const v = "(SELECT Id, 10/(Id-3) AS q, c FROM W) x"
	for _, c := range []struct{ sql, want string }{
		{"SELECT TOP 2 x.Id, x.q FROM " + v + " ORDER BY x.Id", "top 2: Id, 10/(Id-3) AS q; order Id"},
		{"SELECT TOP 2 * FROM " + v, "top 2: Id, 10/(Id-3) AS q, c; order"},
		{"SELECT TOP 2 x.* FROM " + v, ""},
		{"SELECT x.Id AS k, x.q FROM " + v, "top 0: Id AS k, 10/(Id-3) AS q; order"},
		{"SELECT x.Id, x.q AS r FROM " + v, "top 0: Id, 10/(Id-3) AS r; order"},
		{"SELECT x.Id, NULL AS z FROM " + v, "top 0: Id, NULL AS z; order"},
		{"SELECT x.Id, 1 AS z FROM " + v, ""},
		{"SELECT x.Id, x.Id + 1 FROM " + v, ""},
		{"SELECT TOP 2 WITH TIES x.Id FROM " + v + " ORDER BY x.Id DESC", "top 2 ties: Id; order Id DESC"},
		{"SELECT TOP 2 x.Id, x.c FROM " + v + " ORDER BY 2 DESC", "top 2: Id, c; order c DESC"},
		{"SELECT TOP 2 x.Id, x.c FROM " + v + " ORDER BY x.c, x.Id, 1", "top 2: Id, c; order c, Id"},
		{"SELECT TOP 2 x.Id, x.q FROM " + v + " ORDER BY 3", ""},
		{"SELECT TOP 2 x.Id, x.q FROM " + v + " ORDER BY x.q", ""},
		{"SELECT TOP 2 x.Id, x.q FROM " + v + " ORDER BY 2", ""},
		{"SELECT TOP 2 x.Id, x.q FROM " + v + " ORDER BY x.Id + 1", ""},
		{"SELECT TOP 2 x.Id, x.q FROM " + v + " ORDER BY x.nosuch", ""},
		{"SELECT x.Id FROM " + v + " JOIN W y ON y.Id = x.Id", ""},
		{"SELECT x.Id FROM " + v + " WHERE x.Id < 3", ""},
		{"SELECT DISTINCT x.Id FROM " + v, ""},
		{"SELECT x.Id FROM " + v + " UNION ALL SELECT Id FROM W", ""},
		{"SELECT x.Id FROM " + v + " GROUP BY x.Id", ""},
		{"SELECT x.Id FROM " + v + " GROUP BY x.Id HAVING COUNT(*) > 1", ""},
		{"SELECT x.Id FROM " + v + " GROUP BY ROLLUP (x.Id)", ""},
		{"SELECT x.Id FROM " + v + " GROUP BY GROUPING SETS ((x.Id))", ""},
		{"SELECT x.Id FROM " + v + " GROUP BY CUBE (x.Id)", ""},
		{"SELECT COUNT(*) FROM " + v, ""},
		{"WITH w AS (SELECT Id FROM W) SELECT x.Id FROM " + v, ""},
		{"SELECT x.Id FROM (SELECT Id FROM W UNION ALL SELECT Id FROM W) x", ""},
		{"SELECT x.Id FROM (SELECT DISTINCT Id FROM W) x", ""},
		{"SELECT x.Id FROM (SELECT TOP 2 Id FROM W) x", ""},
		{"SELECT x.Id FROM (SELECT TOP 0 Id FROM W) x", ""},
		{"SELECT x.Id FROM (SELECT Id FROM W ORDER BY Id OFFSET 1 ROWS) x", ""},
		{"SELECT x.Id FROM (SELECT Id FROM W GROUP BY Id) x", ""},
		{"SELECT x.Id FROM (SELECT Id FROM W GROUP BY Id HAVING COUNT(*) > 1) x", ""},
		{"SELECT x.Id FROM (SELECT Id, COUNT(*) AS n FROM W) x", ""},
		{"SELECT x.Id FROM (SELECT Id, MAX(Id) OVER () AS m FROM W) x", ""},
		{"SELECT x.Id FROM (SELECT Id, Id FROM W) x", ""},
		{"SELECT x.Id FROM (SELECT Id, COUNT(*) OVER () AS n FROM W) x", ""},
		{"SELECT x.Id FROM (SELECT Id FROM W) x (k)", ""},
		{"SELECT x.a FROM (SELECT Id FROM W) x (a)", ""},
	} {
		sub := parsedQuery(t, c.sql)
		flat := flattenedSource(sub)
		got := ""
		if flat != nil {
			got = fmt.Sprintf("top %d", flat.Limit)
			if flat.WithTies {
				got += " ties"
			}
			var items, order []string
			for _, it := range flat.Select {
				text := it.Column
				switch {
				case it.Expr != nil && it.Expr.Kind == tds.ValLit:
					text = "NULL"
				case it.Expr != nil:
					text = "10/(Id-3)"
				}
				if it.Alias != "" {
					text += " AS " + it.Alias
				}
				items = append(items, text)
			}
			for _, o := range flat.OrderBy {
				order = append(order, strings.TrimSpace(o.Column+map[bool]string{true: " DESC"}[o.Desc]))
			}
			got += ": " + strings.Join(items, ", ") + "; " + strings.TrimSpace("order "+strings.Join(order, ", "))
		}
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.sql, got, c.want)
		}
	}
	// A select of a table or of a function is no select of a view, whatever else it holds.
	table := parsedQuery(t, "SELECT x.Id FROM (SELECT Id FROM W) x")
	table.Table = "W"
	if flat := flattenedSource(table); flat != nil {
		t.Errorf("a table: %+v", flat)
	}
	fn := parsedQuery(t, "SELECT x.Id FROM (SELECT Id FROM W) x")
	fn.FromFunc = &tds.TableFunc{}
	if flat := flattenedSource(fn); flat != nil {
		t.Errorf("a function: %+v", flat)
	}
	named := parsedQuery(t, "SELECT x.Id FROM (SELECT Id FROM W) x")
	named.AsName, named.ColNames = "z", []string{"k"}
	if flat := flattenedSource(named); flat == nil || flat.AsName != "z" || len(flat.ColNames) != 1 || flat.ColNames[0] != "k" {
		t.Errorf("the names of the columns: %+v", flat)
	}
}

func TestAnOrderTermThatNamesNothingIsNotWrittenBelowTheSelectList(t *testing.T) {
	bound := parsedQuery(t, "SELECT Id, 10/(Id-3) AS q FROM W ORDER BY Id + 5")
	bound.OrderBy[0].Expr.Right.Bound = true
	if order, ok := orderBelow(bound.Select, bound.OrderBy); ok {
		t.Errorf("a number whose type is not known: %+v", order)
	}
	q := parsedQuery(t, "SELECT Id FROM W")
	if order, ok := orderBelow(q.Select, []tds.OrderItem{{Column: "Id"}, {}}); ok {
		t.Errorf("a term of no column: %+v", order)
	}
}

func TestAnOrderTermIsDroppedAsARepeatOnlyWhereItIsTheSameColumnAgain(t *testing.T) {
	n := &tds.ValueExpr{Kind: tds.ValLit, Lit: int64(1)}
	got := withoutRepeats([]tds.OrderItem{{Column: "a"}, {Column: "A", Desc: true}, {Column: "a", Expr: n}, {Column: "a", Ordinal: 1}, {Column: "b"}, {Column: "B"}})
	var text []string
	for _, o := range got {
		text = append(text, fmt.Sprintf("%s/%v/%d", o.Column, o.Expr != nil, o.Ordinal))
	}
	if want := "a/false/0 a/true/0 a/false/1 b/false/0"; strings.Join(text, " ") != want {
		t.Errorf("got %s, want %s", strings.Join(text, " "), want)
	}
}

func TestASourceIsWrittenOverItsViewsOnlyWhereItLimitsItsRows(t *testing.T) {
	b := inmem.New()
	for _, sql := range []string{"CREATE TABLE W (Id INT)", "INSERT INTO W VALUES (1), (2), (3), (4)"} {
		if _, _, err := Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	const over = "FROM (SELECT Id, 10/(Id-3) AS q FROM W) x"
	arms := func(q *tds.Query) string {
		out := ""
		for a := q; a != nil; a = a.Union {
			out += map[bool]string{true: "f", false: "k"}[a.FromSub == nil]
		}
		return out
	}
	for _, c := range []struct{ sql, want string }{
		{"SELECT x.Id, x.q " + over, "k"},
		{"SELECT TOP 2 x.Id, x.q " + over, "f"},
		{"SELECT TOP 0 x.Id, x.q " + over, "f"},
		{"SELECT x.Id, x.q " + over + " ORDER BY x.Id OFFSET 1 ROWS", "f"},
		{"SELECT x.Id, x.q " + over + " ORDER BY x.Id OFFSET 0 ROWS FETCH NEXT 2 ROWS ONLY", "f"},
		// The arms of a union are written over their views where an arm has no limit and no order of its own.
		{"SELECT x.Id " + over + " UNION ALL SELECT x.Id " + over, "ff"},
		{"SELECT TOP 2 x.Id " + over + " UNION ALL SELECT x.Id " + over, "kf"},
		{"SELECT TOP 0 x.Id " + over + " UNION ALL SELECT x.Id " + over, "kf"},
		{"SELECT x.Id " + over + " UNION ALL SELECT x.Id " + over + " ORDER BY Id", "fk"},
		{"SELECT x.Id " + over + " UNION ALL SELECT x.Id " + over + " ORDER BY Id OFFSET 1 ROWS", "fk"},
		{"SELECT x.Id " + over + " UNION SELECT x.Id " + over, "ff"},
	} {
		got := arms(readySource(context.Background(), b, parsedQuery(t, c.sql)))
		if got != c.want {
			t.Errorf("%s: arms %q, want %q", c.sql, got, c.want)
		}
	}
}
