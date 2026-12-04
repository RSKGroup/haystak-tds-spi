// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// SQL Server answers a TOP 0 with no row, and a TOP or an OFFSET ... FETCH of a grouped query after its groups; every answer below is SQL Server 2022's.

var topAnswers = []struct{ sql, want string }{
	{"SELECT TOP 0 id FROM W", ""},
	{"SELECT TOP (0) id FROM W", ""},
	{"SELECT TOP 0 id FROM W ORDER BY id", ""},
	{"SELECT TOP 0 id FROM W ORDER BY id DESC", ""},
	{"SELECT TOP 0 PERCENT id FROM W", ""},
	{"SELECT TOP (0) PERCENT id FROM W", ""},
	{"SELECT TOP 0 * FROM W", ""},
	{"SELECT TOP 0 id, g FROM W WHERE x > 5", ""},
	{"SELECT DISTINCT TOP 0 g FROM W", ""},
	{"SELECT COUNT(*) FROM (SELECT TOP 0 id FROM W) d", "0"},
	{"SELECT COUNT(*) FROM (SELECT TOP 0 id, g, x FROM W ORDER BY x) d", "0"},
	{"SELECT id FROM W UNION ALL SELECT TOP 0 id FROM W ORDER BY id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT TOP 0 id FROM W UNION ALL SELECT id FROM W ORDER BY id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT TOP 0 id, SUM(x) OVER () FROM W", ""},
	{"SELECT TOP 0 g, SUM(x) FROM W GROUP BY g", ""},
	{"SELECT TOP 0 g, COUNT(*) FROM W GROUP BY g ORDER BY g", ""},
	{"SELECT TOP 0 COUNT(*) FROM W", ""},
	{"SELECT TOP 0 SUM(x) FROM W", ""},
	{"SELECT TOP 0 COUNT(*) FROM W HAVING COUNT(*) > 1", ""},
	{"SELECT TOP 0 g, COUNT(*) FROM W GROUP BY ROLLUP(g)", ""},
	{"SELECT TOP 1 g, COUNT(*) FROM W GROUP BY g ORDER BY g", "a|4"},
	{"SELECT TOP 1 g, COUNT(*) FROM W GROUP BY g ORDER BY g DESC", "b|3"},
	{"SELECT TOP 1 g, COUNT(*) AS n FROM W GROUP BY g ORDER BY n DESC", "a|4"},
	{"SELECT g, COUNT(*) FROM W GROUP BY g ORDER BY g OFFSET 1 ROWS FETCH NEXT 1 ROWS ONLY", "b|3"},
	{"SELECT g, COUNT(*) FROM W GROUP BY g ORDER BY g OFFSET 1 ROWS", "b|3"},
	{"SELECT g, COUNT(*) FROM W GROUP BY g ORDER BY g OFFSET 2 ROWS", ""},
	{"SELECT g, COUNT(*) FROM W GROUP BY g ORDER BY g OFFSET 0 ROWS FETCH FIRST 1 ROWS ONLY", "a|4"},
	{"SELECT TOP 50 PERCENT g, COUNT(*) FROM W GROUP BY g ORDER BY g", "a|4"},
	{"SELECT TOP 10 PERCENT g, COUNT(*) FROM W GROUP BY g ORDER BY g", "a|4"},
	{"SELECT TOP 1 COUNT(*) FROM W", "7"},
	{"SELECT TOP 2 g, COUNT(*) FROM W GROUP BY g, x ORDER BY g, x", "a|1 ; a|2"},
	{"SELECT TOP 2 id FROM W ORDER BY id", "1 ; 2"},
	{"SELECT TOP 100 PERCENT id FROM W ORDER BY id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT TOP 0 id FROM (SELECT id FROM W) d", ""},
	{"SELECT TOP 0 d.id FROM (SELECT id FROM W) d ORDER BY d.id", ""},
}

func TestATopOfZeroAnswersNoRowAndATopOverGroupsPagesThem(t *testing.T) {
	for _, c := range topAnswers {
		rows, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := sortedRows(rowText(rows)); got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.sql, got, c.want)
		}
	}
}

type countedRows struct {
	tds.Rows
	nexts *int
}

func (r countedRows) Next() bool {
	*r.nexts++
	return r.Rows.Next()
}

type countingScan struct {
	*inmem.Backend
	nexts *int
}

func (c countingScan) Scan(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	rs, err := c.Backend.Scan(ctx, q)
	if err != nil {
		return nil, err
	}
	return countedRows{rs, c.nexts}, nil
}

func TestATopOfZeroReadsNoRowOfTheBackendButNamesItsColumns(t *testing.T) {
	cases := []struct {
		sql   string
		reads bool
		names []string
	}{
		{"SELECT TOP 0 id, name FROM users", false, []string{"id", "name"}},
		{"SELECT TOP (0) * FROM users", false, nil},
		{"SELECT TOP 0 PERCENT id FROM users", false, []string{"id"}},
		{"SELECT TOP 2 id FROM users", true, []string{"id"}},
	}
	for _, c := range cases {
		nexts := 0
		rs, err := engine.Query(context.Background(), countingScan{inmem.New(), &nexts}, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		var names []string
		for _, col := range rs.Columns() {
			names = append(names, col.Name)
		}
		n := len(collect(t, rs))
		if c.reads != (nexts > 0) {
			t.Errorf("%s: %d reads of the backend, want reads: %v", c.sql, nexts, c.reads)
		}
		if !c.reads && n != 0 {
			t.Errorf("%s: %d rows, want none", c.sql, n)
		}
		if c.names != nil && strings.Join(names, ",") != strings.Join(c.names, ",") {
			t.Errorf("%s: columns %v, want %v", c.sql, names, c.names)
		}
	}
}

// A backend answers the whole grouped result and leaves the TOP and the OFFSET ... FETCH to the engine.
type topPusher struct {
	*inmem.Backend
	answer string
}

func (p topPusher) Capabilities() tds.Caps {
	c := p.Backend.Capabilities()
	c.Aggregate = true
	return c
}

func (p topPusher) Aggregate(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	return engine.Query(ctx, p.Backend, p.answer)
}

func TestATopOrAnOffsetOverAPushedAggregateIsAppliedToItsRows(t *testing.T) {
	const whole = "SELECT product, COUNT(*) AS n FROM sales GROUP BY product ORDER BY product"
	cases := []struct{ sql, want string }{
		{"SELECT TOP 1 product, COUNT(*) AS n FROM sales GROUP BY product ORDER BY product", "A|3"},
		{"SELECT TOP 5 product, COUNT(*) AS n FROM sales GROUP BY product ORDER BY product", "A|3 ; B|1"},
		{"SELECT TOP 0 product, COUNT(*) AS n FROM sales GROUP BY product ORDER BY product", ""},
		{"SELECT TOP 50 PERCENT product, COUNT(*) AS n FROM sales GROUP BY product ORDER BY product", "A|3"},
		{"SELECT product, COUNT(*) AS n FROM sales GROUP BY product ORDER BY product OFFSET 1 ROWS FETCH NEXT 1 ROWS ONLY", "B|1"},
		{"SELECT product, COUNT(*) AS n FROM sales GROUP BY product ORDER BY product OFFSET 2 ROWS", ""},
		{"SELECT product, COUNT(*) AS n FROM sales GROUP BY product ORDER BY product", "A|3 ; B|1"},
	}
	for _, c := range cases {
		rs, err := engine.Query(context.Background(), topPusher{inmem.New(), whole}, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.sql, got, c.want)
		}
	}
}
