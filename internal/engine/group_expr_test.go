// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

const groupDates = "(VALUES (CAST('2026-01-01' AS date),1),(CAST('2026-01-03' AS date),2),(CAST('2026-01-04' AS date),3),(CAST('2026-01-05' AS date),4),(CAST('2026-01-10' AS date),5),(CAST('2026-01-11' AS date),6),(CAST('2026-01-12' AS date),7),(NULL,8)) AS v(d, n)"
const groupSales = "(VALUES ('E','A',10),('E','B',20),('W','A',30),('W','A',5)) AS s(region, product, amount)"

func rowText(rows [][]any) string {
	var out []string
	for _, r := range rows {
		var cells []string
		for _, v := range r {
			switch x := v.(type) {
			case nil:
				cells = append(cells, "NULL")
			case time.Time:
				cells = append(cells, x.Format("2006-01-02"))
			default:
				cells = append(cells, fmt.Sprint(x))
			}
		}
		out = append(out, strings.Join(cells, "|"))
	}
	return strings.Join(out, " ; ")
}

// Each answer is SQL Server 2022's for the same statement over the same VALUES.
var groupByExpressionCases = []struct{ sql, want string }{
	{"SELECT DATEPART(week, d) AS w, COUNT(*) AS c FROM D GROUP BY DATEPART(week, d) ORDER BY w", "NULL|1 ; 1|2 ; 2|3 ; 3|2"},
	{"SELECT DATEPART(iso_week, d) AS w, SUM(n) AS t FROM D GROUP BY DATEPART(iso_week, d) ORDER BY w", "NULL|8 ; 1|6 ; 2|15 ; 3|7"},
	{"SELECT COUNT(*) AS c FROM D GROUP BY DATEPART(week, d) ORDER BY c", "1 ; 2 ; 2 ; 3"},
	{"SELECT YEAR(d) AS y, MONTH(d) AS m, COUNT(*) AS c FROM D GROUP BY YEAR(d), MONTH(d) ORDER BY y, m", "NULL|NULL|1 ; 2026|1|7"},
	{"SELECT n % 2 AS odd, COUNT(*) AS c FROM D GROUP BY n % 2 ORDER BY odd", "0|4 ; 1|4"},
	{"SELECT CASE WHEN n > 4 THEN 'hi' ELSE 'lo' END AS b, SUM(n) AS t FROM D GROUP BY CASE WHEN n > 4 THEN 'hi' ELSE 'lo' END ORDER BY b", "hi|26 ; lo|10"},
	{"SELECT DATEPART(week, d) AS w, COUNT(*) AS c FROM D GROUP BY DATEPART(week, d) HAVING COUNT(*) > 2 ORDER BY w", "2|3"},
	{"SELECT DATEPART(week, d) AS w, COUNT(*) AS c FROM D WHERE n > 1 GROUP BY DATEPART(week, d) ORDER BY DATEPART(week, d)", "NULL|1 ; 1|1 ; 2|3 ; 3|2"},
	{"SELECT n % 2 AS odd, DATEPART(week, d) AS w, COUNT(*) AS c FROM D GROUP BY n % 2, DATEPART(week, d) ORDER BY odd, w", "0|NULL|1 ; 0|1|1 ; 0|2|1 ; 0|3|1 ; 1|1|1 ; 1|2|2 ; 1|3|1"},
	{"SELECT d, DATEPART(week, d) AS w, COUNT(*) AS c FROM D GROUP BY d, DATEPART(week, d) ORDER BY d", "NULL|NULL|1 ; 2026-01-01|1|1 ; 2026-01-03|1|1 ; 2026-01-04|2|1 ; 2026-01-05|2|1 ; 2026-01-10|2|1 ; 2026-01-11|3|1 ; 2026-01-12|3|1"},
	{"SELECT DATEPART(week, d) + 1 AS w1, MIN(n) AS lo, MAX(n) AS hi FROM D GROUP BY DATEPART(week, d) ORDER BY w1", "NULL|8|8 ; 2|1|2 ; 3|3|5 ; 4|6|7"},
	{"SELECT LOWER(region) AS r, SUM(amount) AS t FROM S GROUP BY LOWER(region) ORDER BY r", "e|30 ; w|35"},
	{"SELECT LEN(region + product) AS l, COUNT(*) AS c FROM S GROUP BY LEN(region + product) ORDER BY l", "2|4"},
	{"SELECT amount / 10 AS bucket, COUNT(*) AS c FROM S GROUP BY amount / 10 ORDER BY bucket", "0|1 ; 1|1 ; 2|1 ; 3|1"},
	{"SELECT DATEPART(week, d) AS w, COUNT(*) AS c FROM D GROUP BY DATEPART(week, d) ORDER BY COUNT(*) DESC, w", "2|3 ; 1|2 ; 3|2 ; NULL|1"},
	{"SELECT DATEPART(week, d) AS w, COUNT(*) AS c FROM D GROUP BY (DATEPART(week, d)) ORDER BY w", "NULL|1 ; 1|2 ; 2|3 ; 3|2"},
	{"SELECT COUNT(*) AS c FROM D GROUP BY CAST(n / 3 AS int) ORDER BY c", "2 ; 3 ; 3"},
}

func TestGroupByAnExpressionAnswersAsSQLServerDoes(t *testing.T) {
	for _, c := range groupByExpressionCases {
		sql := strings.ReplaceAll(strings.ReplaceAll(c.sql, "FROM D", "FROM "+groupDates), "FROM S", "FROM "+groupSales)
		rs, err := queryText(sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func queryText(sql string) (tds.Rows, error) {
	return engine.Query(context.Background(), inmem.New(), sql)
}

// pushing is the in-memory backend that also offers to aggregate, and counts the offers it is given.
type pushing struct {
	*inmem.Backend
	offered *[]*tds.Query
}

func (p pushing) Capabilities() tds.Caps {
	c := p.Backend.Capabilities()
	c.Aggregate = true
	return c
}

func (p pushing) Aggregate(_ context.Context, q *tds.Query) (tds.Rows, error) {
	*p.offered = append(*p.offered, q)
	return nil, tds.ErrAggregateUnsupported
}

func TestAGroupByExpressionIsNeverOfferedToABackendThatAggregates(t *testing.T) {
	cases := []struct {
		sql     string
		offered int
	}{
		{"SELECT region, COUNT(*) FROM sales GROUP BY region", 1},
		{"SELECT LOWER(region), COUNT(*) FROM sales GROUP BY LOWER(region)", 0},
		{"SELECT region, COUNT(*) FROM sales GROUP BY region, amount % 2", 0},
	}
	for _, c := range cases {
		var offered []*tds.Query
		rs, err := engine.Query(context.Background(), pushing{inmem.New(), &offered}, c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		collect(t, rs)
		if len(offered) != c.offered {
			t.Errorf("%s: the backend was offered %d aggregations, want %d", c.sql, len(offered), c.offered)
		}
	}
}

func TestAGroupByExpressionReadsAVariable(t *testing.T) {
	sql := "DECLARE @m int = 3; SELECT n % @m AS k, COUNT(*) AS c FROM (VALUES (1),(2),(3),(4),(5),(6),(7)) AS v(n) GROUP BY n % @m ORDER BY k"
	if got := rowText(qry(t, sql)); got != "0|2 ; 1|3 ; 2|2" {
		t.Errorf("%s = %s, want 0|2 ; 1|3 ; 2|2", sql, got)
	}
}

func TestAGroupByExpressionOfACorrelatedSubqueryReadsTheOuterRow(t *testing.T) {
	sql := "SELECT u.name FROM users u WHERE EXISTS (SELECT 1 FROM sales s GROUP BY s.amount % (u.id + 1) HAVING COUNT(*) > 2)"
	if got := rowText(qry(t, sql)); got != "ada" {
		t.Errorf("%s = %s, want ada", sql, got)
	}
}

// SQL Server reads a name inside an ORDER BY expression as a source column, so an output alias there is Msg 207.
func TestAnAliasInAnOrderByExpressionOfAGroupedQueryIsMsg207(t *testing.T) {
	for _, order := range []string{"w * -1", "-c", "w + 'a'"} {
		sql := "SELECT DATEPART(week, d) AS w, COUNT(*) AS c FROM " + groupDates + " WHERE d IS NOT NULL GROUP BY DATEPART(week, d) ORDER BY " + order
		_, err := runToError(sql)
		if err == nil || !strings.Contains(err.Error(), "Invalid column name") {
			t.Errorf("ORDER BY %s: %v, want Msg 207", order, err)
		}
	}
}
