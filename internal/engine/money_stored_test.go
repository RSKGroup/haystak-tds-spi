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
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// ledgerBackend holds ledger(id, amount money, tip smallmoney) the way a store hands a money over, as a float64.
type ledgerBackend struct{ *inmem.Backend }

var ledgerCols = []catalog.Column{
	{Name: "id", Type: types.Type{Kind: types.Int32}},
	{Name: "amount", Type: types.Type{Kind: types.Decimal, Precision: 19, Scale: 4, Name: "money"}},
	{Name: "tip", Type: types.Type{Kind: types.Decimal, Precision: 10, Scale: 4, Name: "smallmoney"}},
}

var ledgerRows = [][]any{{int64(1), 19.99, 2.5}, {int64(2), 5.0001, 7.125}, {int64(3), 0.5, nil}}

func (b ledgerBackend) Describe(ctx context.Context) (catalog.Schema, error) {
	s, err := b.Backend.Describe(ctx)
	s.Tables = append(s.Tables, catalog.Table{Name: "ledger", Columns: ledgerCols})
	return s, err
}

func (b ledgerBackend) Scan(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	if q.Table != "ledger" {
		return b.Backend.Scan(ctx, q)
	}
	return &ledgerRowSet{pos: -1}, nil
}

type ledgerRowSet struct{ pos int }

func (r *ledgerRowSet) Columns() []catalog.Column { return ledgerCols }
func (r *ledgerRowSet) Next() bool                { r.pos++; return r.pos < len(ledgerRows) }
func (r *ledgerRowSet) Values() ([]any, error)    { return ledgerRows[r.pos], nil }
func (r *ledgerRowSet) Err() error                { return nil }
func (r *ledgerRowSet) Close() error              { return nil }

func ledgerQuery(sql string) (tds.Rows, error) {
	return engine.Query(context.Background(), ledgerBackend{inmem.New()}, sql)
}

func ledgerText(sql string) string {
	rs, err := ledgerQuery(sql)
	if err != nil {
		return "ERROR " + err.Error()
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		v, err := rs.Values()
		if err != nil {
			return "ERROR " + err.Error()
		}
		cells := make([]string, len(v))
		for i, c := range v {
			cells[i] = cell(c)
			if c == nil {
				cells[i] = "NULL"
			}
		}
		out = append(out, strings.Join(cells, "|"))
	}
	if err := rs.Err(); err != nil {
		return "ERROR " + err.Error()
	}
	return strings.Join(out, " ; ")
}

// Each answer is SQL Server 2022's over the same three rows held as money and smallmoney.
func TestAStoredMoneyColumnAnswersAsSQLServerDoes(t *testing.T) {
	for _, c := range []struct{ sql, want string }{
		{"SELECT id, amount, tip FROM ledger ORDER BY id", "1|19.9900|2.5000 ; 2|5.0001|7.1250 ; 3|0.5000|NULL"},
		{"SELECT id, amount * 2 AS a, amount / 3 AS b, amount + tip AS c, tip * tip AS d, -amount AS e, amount % 4 AS f FROM ledger ORDER BY id", "1|39.9800|6.6633|22.4900|6.2500|-19.9900|3.9900 ; 2|10.0002|1.6667|12.1251|50.7656|-5.0001|1.0001 ; 3|1.0000|0.1666|NULL|NULL|-0.5000|0.5000"},
		{"SELECT SUM(amount) AS a, AVG(amount) AS b, MIN(tip) AS c, MAX(tip) AS d, SUM(tip) AS e, COUNT(tip) AS f FROM ledger", "25.4901|8.4967|2.5000|7.1250|9.6250|2"},
		{"SELECT SUM(amount) / 3 AS a, AVG(tip) * 2 AS b FROM ledger", "8.4967|9.6250"},
		{"SELECT id FROM ledger WHERE amount > 5 ORDER BY id", "1 ; 2"},
		{"SELECT id FROM ledger WHERE amount = 19.99 ORDER BY id", "1"},
		{"SELECT id FROM ledger WHERE amount = '5.0001' ORDER BY id", "2"},
		{"SELECT id FROM ledger WHERE tip IS NULL ORDER BY id", "3"},
		{"SELECT id FROM ledger WHERE amount BETWEEN 1 AND 20 ORDER BY id", "1 ; 2"},
		{"SELECT id FROM ledger WHERE amount > tip ORDER BY id", "1"},
		{"SELECT id, CAST(amount AS varchar(20)) AS a, CONVERT(varchar(20), amount, 1) AS b, CONVERT(varchar(20), tip, 2) AS c, CAST(amount AS int) AS d, CAST(amount AS decimal(10,2)) AS e FROM ledger ORDER BY id", "1|19.99|19.99|2.5000|20|19.99 ; 2|5.00|5.00|7.1250|5|5.00 ; 3|0.50|0.50|NULL|1|0.50"},
		{"SELECT id, CASE WHEN id = 1 THEN amount ELSE tip END AS a, COALESCE(tip, amount) / 3 AS b, ISNULL(tip, 0) AS c, IIF(id = 1, amount, 7) / 3 AS d FROM ledger ORDER BY id", "1|19.9900|0.8333|2.5000|6.6633 ; 2|7.1250|2.3750|7.1250|2.3333 ; 3|NULL|0.1666|0.0000|2.3333"},
		{"SELECT amount, COUNT(*) AS c FROM ledger GROUP BY amount ORDER BY amount", "0.5000|1 ; 5.0001|1 ; 19.9900|1"},
		{"SELECT id, SUM(amount) OVER (ORDER BY id) AS a, AVG(tip) OVER () AS b FROM ledger ORDER BY id", "1|19.9900|4.8125 ; 2|24.9901|4.8125 ; 3|25.4901|4.8125"},
		{"SELECT amount FROM ledger UNION ALL SELECT 2 ORDER BY amount", "0.5000 ; 2.0000 ; 5.0001 ; 19.9900"},
		{"SELECT x.amount / 3 AS q FROM (SELECT amount FROM ledger WHERE id = 1) x", "6.6633"},
		{"SELECT a.id, a.amount * b.tip AS p FROM ledger a JOIN ledger b ON a.id = b.id - 1 ORDER BY a.id", "1|142.4288 ; 2|NULL"},
	} {
		if got := ledgerText(c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAStoredMoneyColumnIsTypedAsOne(t *testing.T) {
	rs, err := ledgerQuery("SELECT amount, tip, amount * 2, tip * 2, SUM(tip) OVER () FROM ledger")
	if err != nil {
		t.Fatal(err)
	}
	cols := rs.Columns()
	collect(t, rs)
	for i, want := range []types.Type{
		{Kind: types.Decimal, Precision: 19, Scale: 4, Name: "money"},
		{Kind: types.Decimal, Precision: 10, Scale: 4, Name: "smallmoney"},
		{Kind: types.Decimal, Precision: 19, Scale: 4, Name: "money"},
		{Kind: types.Decimal, Precision: 10, Scale: 4, Name: "smallmoney"},
		{Kind: types.Decimal, Precision: 19, Scale: 4, Name: "money"},
	} {
		if got := cols[i].Type; got.Kind != want.Kind || got.Precision != want.Precision || got.Scale != want.Scale || got.Name != want.Name {
			t.Errorf("column %d is %+v, want %+v", i, got, want)
		}
	}
}

func TestAStoredMoneyCellIsAMoneyOfFourDecimals(t *testing.T) {
	rs, err := ledgerQuery("SELECT amount, tip FROM ledger WHERE id = 1")
	if err != nil {
		t.Fatal(err)
	}
	row := collect(t, rs)[0]
	if d, ok := row[0].(sqlvalue.Decimal); !ok || d.Precision() != 19 || d.Scale() != 4 || d.String() != "19.9900" {
		t.Errorf("amount is %#v, want a money 19.9900", row[0])
	}
	if d, ok := row[1].(sqlvalue.Decimal); !ok || d.Precision() != 10 || d.Scale() != 4 || d.String() != "2.5000" {
		t.Errorf("tip is %#v, want a smallmoney 2.5000", row[1])
	}
}

func TestAMoneyColumnIsDescribedByTheCatalogue(t *testing.T) {
	rows := map[string]string{
		"SELECT COLUMN_NAME, DATA_TYPE, NUMERIC_PRECISION, NUMERIC_SCALE FROM INFORMATION_SCHEMA.COLUMNS WHERE TABLE_NAME = 'ledger' AND DATA_TYPE <> 'int' ORDER BY ORDINAL_POSITION": "amount|money|19|4 ; tip|smallmoney|10|4",
		"SELECT name, system_type_id, user_type_id, max_length, precision, scale FROM sys.columns WHERE object_id = OBJECT_ID('ledger') AND system_type_id <> 56 ORDER BY column_id":   "amount|60|60|8|19|4 ; tip|122|122|4|10|4",
	}
	for sql, want := range rows {
		if got := ledgerText(sql); got != want {
			t.Errorf("%s\n got %s\nwant %s", sql, got, want)
		}
	}
}
