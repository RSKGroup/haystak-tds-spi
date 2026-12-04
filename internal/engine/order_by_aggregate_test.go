// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// The ORDER BY of a grouped or aggregate query is checked the way SQL Server checks it, whichever way the statement is answered: a position outside the select list is Msg 108, a column that is neither in an aggregate nor in the GROUP BY is Msg 8127, an unknown name Msg 207, an ambiguous one Msg 209. A refusal carries the number and text of SQL Server 2022's first error (it sends a second one after some of them).

var orderByAggregateCases = []struct{ sql, want string }{
	{"SELECT COUNT(*) AS c FROM W ORDER BY 1", "7"},
	{"SELECT COUNT(*) AS c FROM W ORDER BY c", "7"},
	{"SELECT COUNT(*) AS c FROM W ORDER BY COUNT(*)", "7"},
	{"SELECT COUNT(*) AS c FROM W ORDER BY COUNT(*) DESC", "7"},
	{"SELECT COUNT(*) AS c FROM W ORDER BY COUNT(x)", "7"},
	{"SELECT COUNT(*) AS c FROM W ORDER BY MAX(x)", "7"},
	{"SELECT COUNT(*) AS c FROM W ORDER BY MAX(x) + 1", "7"},
	{"SELECT COUNT(*) AS c FROM W ORDER BY 1 DESC", "7"},
	{"SELECT COUNT(*) FROM W ORDER BY 1", "7"},
	{"SELECT COUNT(*) FROM W ORDER BY COUNT(*)", "7"},
	{"SELECT COUNT(*) AS c, 5 AS five FROM W ORDER BY 2", "7|5"},
	{"SELECT COUNT(*) AS c, 5 AS five FROM W ORDER BY five", "7|5"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY g", "a|4 ; b|3"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY c DESC", "a|4 ; b|3"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY COUNT(*) DESC, g", "a|4 ; b|3"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY MAX(x)", "b|3 ; a|4"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY W.g", "a|4 ; b|3"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY SUM(x)", "b|3 ; a|4"},
	{"SELECT g AS grp, COUNT(*) AS c FROM W GROUP BY g ORDER BY g", "a|4 ; b|3"},
	{"SELECT g AS grp, COUNT(*) AS c FROM W GROUP BY g ORDER BY grp", "a|4 ; b|3"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY g + 'x'", "a|4 ; b|3"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY UPPER(g)", "a|4 ; b|3"},
	{"SELECT g, x, COUNT(*) AS c FROM W GROUP BY g, x ORDER BY x", "b|NULL|1 ; b|5|1 ; a|10|1 ; b|15|1 ; a|20|2 ; a|40|1"},
	{"SELECT COUNT(*) AS c FROM W ORDER BY CASE WHEN COUNT(*) > 1 THEN 1 ELSE 0 END", "7"},
	{"SELECT COUNT(*) AS c FROM W ORDER BY MAX(id) - MIN(id)", "7"},
	{"SELECT SUM(x) AS s, MAX(id) AS m FROM W ORDER BY 2", "110|7"},
	{"SELECT SUM(x) AS s, MAX(id) AS m FROM W ORDER BY m", "110|7"},
	{"SELECT g FROM W GROUP BY g ORDER BY g", "a ; b"},
	{"SELECT 1 AS a FROM W GROUP BY g ORDER BY g", "1 ; 1"},
	{"SELECT COUNT(*) AS c FROM (SELECT * FROM W) q ORDER BY c", "7"},
	{"SELECT g, SUM(x) AS s FROM W GROUP BY g HAVING SUM(x) > 20 ORDER BY s DESC", "a|90"},
	{"SELECT g, SUM(x) AS s FROM W WHERE x > 5 GROUP BY g ORDER BY s, g", "b|15 ; a|90"},
	{"SELECT g, MAX(x) - MIN(x) AS spread FROM W GROUP BY g ORDER BY MAX(x) - MIN(x) DESC", "a|30 ; b|10"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY CASE WHEN g = 'a' THEN 1 ELSE 0 END, g", "b|3 ; a|4"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY CASE WHEN COUNT(*) > 3 THEN 1 ELSE 0 END, g", "b|3 ; a|4"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY COALESCE(SUM(x), 0) DESC", "a|4 ; b|3"},
	{"SELECT COUNT(*) AS c, g FROM W GROUP BY g ORDER BY 2 DESC, 1", "3|b ; 4|a"},
	{"SELECT COUNT(*) FROM W ORDER BY 1 DESC", "7"},
	{"SELECT MAX(x) AS m, MIN(x) AS n FROM W ORDER BY n", "40|5"},
	{"SELECT COUNT(DISTINCT g) AS c FROM W ORDER BY 1", "2"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY (SELECT MAX(id) FROM W)", "a|4 ; b|3"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY (SELECT MAX(id) FROM W) - COUNT(*), g", "a|4 ; b|3"},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY (SELECT COUNT(*)) DESC, g", "a|4 ; b|3"},
}

var orderByAggregateErrors = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT COUNT(*) AS c FROM W ORDER BY 2", 108, "The ORDER BY position number 2 is out of range of the number of items in the select list."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY 0", 108, "The ORDER BY position number 0 is out of range of the number of items in the select list."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY x", 8127, "Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY g", 8127, "Column \"W.g\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY nosuch", 207, "Invalid column name 'nosuch'."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY 1, 2", 108, "The ORDER BY position number 2 is out of range of the number of items in the select list."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY 1, id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY id, 1", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY 2, id", 108, "The ORDER BY position number 2 is out of range of the number of items in the select list."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY id + 1", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY UPPER(g)", 8127, "Column \"W.g\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) FROM W ORDER BY 2", 108, "The ORDER BY position number 2 is out of range of the number of items in the select list."},
	{"SELECT COUNT(*) FROM W ORDER BY id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c, 5 AS five FROM W ORDER BY 3", 108, "The ORDER BY position number 3 is out of range of the number of items in the select list."},
	{"SELECT SUM(x) AS s FROM W ORDER BY 2", 108, "The ORDER BY position number 2 is out of range of the number of items in the select list."},
	{"SELECT SUM(x) AS s FROM W ORDER BY id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM W WHERE x > 1 ORDER BY id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM W WHERE x > 1 ORDER BY 2", 108, "The ORDER BY position number 2 is out of range of the number of items in the select list."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY x", 8127, "Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY 3", 108, "The ORDER BY position number 3 is out of range of the number of items in the select list."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY W.nosuch", 207, "Invalid column name 'nosuch'."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY W.id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY ID", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM (SELECT * FROM W) q ORDER BY id", 8127, "Column \"q.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM (SELECT * FROM W) a JOIN (SELECT * FROM W) b ON a.id = b.id ORDER BY a.id", 8127, "Column \"a.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM (SELECT * FROM W) a JOIN (SELECT * FROM W) b ON a.id = b.id ORDER BY id", 209, "Ambiguous column name 'id'."},
	{"SELECT COUNT(*) AS c FROM (SELECT * FROM W) a JOIN (SELECT * FROM W) b ON a.id = b.id ORDER BY b.x", 8127, "Column \"b.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY x + 1", 8127, "Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY SUM(x) + x", 8127, "Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY c, id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY id, 5", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY 5, id", 108, "The ORDER BY position number 5 is out of range of the number of items in the select list."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY nosuch, id", 207, "Invalid column name 'nosuch'."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY id, nosuch", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g HAVING COUNT(*) > 1 ORDER BY id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, x, COUNT(*) AS c FROM W GROUP BY g, x ORDER BY d", 8127, "Column \"W.d\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY CASE WHEN id > 1 THEN 1 ELSE 0 END", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(DISTINCT g) AS c FROM W ORDER BY id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT SUM(x) AS s, MAX(id) AS m FROM W ORDER BY id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g FROM W GROUP BY g ORDER BY x", 8127, "Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT 1 AS a FROM W GROUP BY g ORDER BY x", 8127, "Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM (SELECT * FROM W) AS q ORDER BY q.id", 8127, "Column \"q.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM (SELECT * FROM W) q ORDER BY q.x", 8127, "Column \"q.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM (SELECT id, x FROM W) q WHERE q.x > 5 ORDER BY q.id", 8127, "Column \"q.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, SUM(x) AS s FROM W GROUP BY g HAVING SUM(x) > 20 ORDER BY id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, SUM(x) AS s FROM W GROUP BY g HAVING SUM(x) > 20 ORDER BY 5", 108, "The ORDER BY position number 5 is out of range of the number of items in the select list."},
	{"SELECT g, SUM(x) AS s FROM W WHERE x > 5 GROUP BY g ORDER BY d", 8127, "Column \"W.d\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY CASE WHEN x = 5 THEN 1 ELSE 0 END", 8127, "Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY LEN(g) + id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT TOP 1 COUNT(*) AS c FROM W ORDER BY id", 8127, "Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(*) AS c FROM W ORDER BY x DESC", 8127, "Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT MAX(x) AS m, MIN(x) AS n FROM W ORDER BY m, 3", 108, "The ORDER BY position number 3 is out of range of the number of items in the select list."},
	{"SELECT AVG(d) AS a FROM W ORDER BY dt", 8127, "Column \"W.dt\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT COUNT(DISTINCT g) AS c FROM W ORDER BY 2", 108, "The ORDER BY position number 2 is out of range of the number of items in the select list."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY 0", 108, "The ORDER BY position number 0 is out of range of the number of items in the select list."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY c DESC, 0", 108, "The ORDER BY position number 0 is out of range of the number of items in the select list."},
}

func TestAnAggregateOrderByAnswersAsSQLServerDoesIt(t *testing.T) {
	for _, c := range orderByAggregateCases {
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

func TestAnAggregateOrderBySQLServerRefusesIsRefusedWithItsNumberAndText(t *testing.T) {
	for _, c := range orderByAggregateErrors {
		_, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s\n error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

func TestAggregateOrderByAnswersTheSameFromManyGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 30; i++ {
				c := orderByAggregateErrors[(g*30+i)%len(orderByAggregateErrors)]
				_, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
				var num interface{ SQLNumber() int }
				if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number {
					t.Errorf("%s: error %v, want Msg %d", c.sql, err, c.number)
					return
				}
			}
		}()
	}
	wg.Wait()
}

type offering struct {
	*inmem.Backend
	offered *int
}

func (o offering) Capabilities() tds.Caps {
	c := o.Backend.Capabilities()
	c.Aggregate = true
	return c
}

func (o offering) Aggregate(context.Context, *tds.Query) (tds.Rows, error) {
	*o.offered++
	return nil, tds.ErrAggregateUnsupported
}

// A backend that answers a whole-table COUNT(*) itself is offered the statement only when its ORDER BY is one it need not check (nothing, a position, a select-list name or a GROUP BY column); a position outside the list is Msg 108 before the backend is asked, and any other term goes to the executor, which raises SQL Server's error.
func TestAnOrderByThePushedAggregateNeedNotCheckIsTheOnlyOneOfferedToTheBackend(t *testing.T) {
	cases := []struct {
		sql     string
		offered int
		number  int
	}{
		{"SELECT COUNT(*) AS n FROM users", 1, 0},
		{"SELECT COUNT(*) AS n FROM users ORDER BY 1", 1, 0},
		{"SELECT COUNT(*) AS n FROM users ORDER BY n DESC", 1, 0},
		{"SELECT region, COUNT(*) AS n FROM sales GROUP BY region ORDER BY region, n", 1, 0},
		{"SELECT region AS r, COUNT(*) AS n FROM sales GROUP BY region ORDER BY region", 1, 0},
		{"SELECT COUNT(*) AS n FROM users ORDER BY 2", 0, 108},
		{"SELECT COUNT(*) AS n FROM users ORDER BY 0", 0, 108},
		{"SELECT COUNT(*) AS n FROM users ORDER BY id", 0, 8127},
		{"SELECT COUNT(*) AS n FROM users ORDER BY id, 2", 0, 8127},
		{"SELECT COUNT(*) AS n FROM users ORDER BY nosuch", 0, 207},
		{"SELECT region, COUNT(*) AS n FROM sales GROUP BY region ORDER BY amount", 0, 8127},
		{"SELECT COUNT(*) AS n FROM users ORDER BY COUNT(*)", 0, 0},
	}
	for _, c := range cases {
		offered := 0
		rs, err := engine.Query(context.Background(), offering{inmem.New(), &offered}, c.sql)
		if err == nil {
			collect(t, rs)
		}
		var num interface{ SQLNumber() int }
		got := 0
		if err != nil && errors.As(err, &num) {
			got = num.SQLNumber()
		} else if err != nil {
			t.Errorf("%s: %v", c.sql, err)
		}
		if got != c.number || offered != c.offered {
			t.Errorf("%s: Msg %d with %d offers, want Msg %d with %d", c.sql, got, offered, c.number, c.offered)
		}
	}
}
