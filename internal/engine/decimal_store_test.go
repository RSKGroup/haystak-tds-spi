// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// items.price is a decimal(10,2) column whose backend answers a float64, as a store does; each answer is SQL Server 2022's for 19.99 held as decimal(10,2).
func TestADecimalColumnOfABackendReachesExpressionsAsADecimal(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT price FROM items", "19.99"},
		{"SELECT price * 2.00 FROM items", "39.9800"},
		{"SELECT price * 2 FROM items", "39.98"},
		{"SELECT price + 1 FROM items", "20.99"},
		{"SELECT price / 3 FROM items", "6.663333"},
		{"SELECT CAST(price AS varchar(10)) FROM items", "19.99"},
		{"SELECT CONVERT(varchar(20), price * 3) FROM items", "59.97"},
		{"SELECT ROUND(price, 1) FROM items", "20.00"},
		{"SELECT MIN(price) FROM items", "19.99"},
		{"SELECT MAX(price) FROM items", "19.99"},
		{"SELECT SUM(price) FROM items", "19.99"},
		{"SELECT AVG(price) FROM items", "19.990000"},
		{"SELECT SUM(price) FROM items WHERE price > 100", "<nil>"},
		{"SELECT price FROM items WHERE price = 19.99", "19.99"},
		{"SELECT price FROM items WHERE price > 19.985", "19.99"},
		{"SELECT price FROM items WHERE price > 19.99", ""},
		{"SELECT price FROM items WHERE price BETWEEN 19.99 AND 20", "19.99"},
		{"SELECT i.price FROM items i JOIN items j ON i.price = j.price", "19.99"},
	}
	for _, c := range cases {
		rows := qry(t, c.sql)
		got := ""
		if len(rows) > 0 {
			got = cell(rows[0][0])
		}
		if got != c.want {
			t.Errorf("%s = %q, want %q", c.sql, got, c.want)
		}
	}
	rows := qry(t, "SELECT price FROM items")
	if d, ok := rows[0][0].(sqlvalue.Decimal); !ok || d.Scale() != 2 || d.Precision() != 10 {
		t.Errorf("the price cell is %#v, want a decimal(10,2)", rows[0][0])
	}
}

func TestTheScanOfADecimalColumnLeavesTheBackendsRowsAlone(t *testing.T) {
	b := inmem.New()
	for i := 0; i < 3; i++ {
		rs, err := engine.Query(context.Background(), b, "SELECT price FROM items")
		if err != nil {
			t.Fatal(err)
		}
		collect(t, rs)
	}
	rs, err := b.Scan(context.Background(), &tds.Query{Table: "items"})
	if err != nil {
		t.Fatal(err)
	}
	row := collect(t, rs)[0]
	if _, ok := row[1].(float64); !ok {
		t.Errorf("the backend's own price cell is %#v after three queries, want the float64 it held", row[1])
	}
}

func TestTheTypesOfADecimalAggregateAndAUnionColumn(t *testing.T) {
	cases := []struct {
		sql         string
		kind        types.Kind
		prec, scale int
	}{
		{"SELECT SUM(price) FROM items", types.Decimal, 38, 2},
		{"SELECT AVG(price) FROM items", types.Decimal, 38, 6},
		{"SELECT AVG(x) FROM (VALUES (CAST(1 AS decimal(20,8)))) v(x)", types.Decimal, 38, 8},
		{"SELECT MIN(price) FROM items", types.Decimal, 10, 2},
		{"SELECT SUM(price * 2) FROM items", types.Decimal, 38, 2},
		{"SELECT SUM(price) * 2 FROM items", types.Decimal, 38, 2},
		{"SELECT SUM(margin) FROM products", types.Decimal, 38, 2},
		{"SELECT SUM(id) FROM items", types.Float64, 0, 0},
		{"SELECT x FROM (VALUES (2.5), (10.25)) v(x)", types.Decimal, 4, 2},
		{"SELECT x FROM (VALUES (1), (2.5)) v(x)", types.Decimal, 2, 1},
		{"SELECT 2.5 + '1'", types.Decimal, 3, 1},
		{"SELECT '1' + 2.5", types.Decimal, 3, 1},
		{"SELECT 10.00 / '3'", types.Decimal, 11, 7},
	}
	for _, c := range cases {
		rs, err := engine.Query(context.Background(), inmem.New(), c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		typ := rs.Columns()[0].Type
		collect(t, rs)
		if typ.Kind != c.kind || typ.Precision != c.prec || typ.Scale != c.scale {
			t.Errorf("%s: type %v(%d,%d), want %v(%d,%d)", c.sql, typ.Kind, typ.Precision, typ.Scale, c.kind, c.prec, c.scale)
		}
	}
}

// A text that is no number beside a decimal stops the statement as SQL Server does (8114), and one that does not fit the decimal's type is 8115.
func TestATextBesideADecimalIsConvertedToItsType(t *testing.T) {
	cases := []struct {
		sql    string
		number int
		text   string
	}{
		{"SELECT 2.5 + 'x'", 8114, "Error converting data type varchar to numeric."},
		{"SELECT CAST(2.5 AS decimal(5,1)) + ''", 8114, "Error converting data type varchar to numeric."},
		{"SELECT CAST(2.5 AS decimal(5,1)) + '1e2'", 8114, "Error converting data type varchar to numeric."},
		{"SELECT CAST(2.5 AS decimal(5,1)) + '1,000'", 8114, "Error converting data type varchar to numeric."},
		{"SELECT CAST(2.5 AS decimal(5,1)) + '0x10'", 8114, "Error converting data type varchar to numeric."},
		{"SELECT CAST(2.5 AS decimal(2,1)) + '100'", 8115, "Arithmetic overflow error converting varchar to data type numeric."},
		{"SELECT '100' + CAST(2.5 AS decimal(2,1))", 8115, "Arithmetic overflow error converting varchar to data type numeric."},
	}
	for _, c := range cases {
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || !strings.Contains(err.Error(), c.text) {
			t.Errorf("%s: error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}
