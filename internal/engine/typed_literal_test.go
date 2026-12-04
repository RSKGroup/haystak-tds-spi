// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const (
	bigRows   = "(VALUES (CAST(100 AS bigint)),(CAST(200 AS bigint))) o(amount)"
	bigMax    = "(SELECT MAX(a) FROM (VALUES (CAST(100 AS bigint)),(CAST(200 AS bigint))) t(a))"
	oneToThr  = "(VALUES (1),(2),(3))"
	dateMax   = "(SELECT MAX(a) FROM (VALUES (CAST('2026-01-01' AS date)),(CAST('2025-01-01' AS date))) t(a))"
	dt2Max    = "(SELECT MAX(a) FROM (VALUES (CAST('2026-01-01 04:25:13.50' AS datetime2(2)))) t(a))"
	timeMax   = "(SELECT MAX(a) FROM (VALUES (CAST('04:25:13.12' AS time(2)))) t(a))"
	offsetMax = "(SELECT MAX(a) FROM (VALUES (CAST('2026-01-01 04:25:13.50 +05:00' AS datetimeoffset(2)))) t(a))"
	nullBig   = "(SELECT MAX(a) FROM (VALUES (CAST(NULL AS bigint))) t(a))"
	datetMax  = "(SELECT MAX(a) FROM (VALUES (CAST('2026-01-01 04:25:13' AS datetime))) t(a))"
)

// Each answer is SQL Server 2022's for the same statement: a bigint or a date bound from an outer column or a sub-select keeps its type.
func TestAValueBoundFromAnOuterColumnOrASubSelectKeepsItsType(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT (SELECT o.amount * 20000000) FROM " + bigRows, "2000000000 ; 4000000000"},
		{"SELECT " + bigMax + " * 20000000", "4000000000"},
		{"SELECT x FROM (VALUES (CAST(5 AS bigint))) o(n) CROSS APPLY (SELECT o.n * 1000000000 x) q", "5000000000"},
		{"SELECT x FROM (VALUES (CAST(5 AS bigint))) o(n) OUTER APPLY (SELECT o.n * 1000000000 x) q", "5000000000"},
		{"SELECT (SELECT MAX(a) FROM (VALUES (CAST(NULL AS bigint))) t(a)) * 1000", "NULL"},
		{"SELECT CAST(" + dateMax + " AS varchar(30))", "2026-01-01"},
		{"SELECT CAST(" + dt2Max + " AS varchar(30))", "2026-01-01 04:25:13.50"},
		{"SELECT CAST(" + timeMax + " AS varchar(30))", "04:25:13.12"},
		{"SELECT CAST(" + offsetMax + " AS varchar(40))", "2026-01-01 04:25:13.50 +05:00"},
		{"SELECT CAST(" + datetMax + " AS varchar(30))", "Jan  1 2026  4:25AM"},
		{"SELECT x FROM (VALUES (CAST('2026-03-06' AS date))) o(d) CROSS APPLY (SELECT CAST(o.d AS varchar(30)) x) q", "2026-03-06"},
		{"SELECT i * 100.0 / (SELECT SUM(i) FROM " + oneToThr + " r(i)) FROM " + oneToThr + " s(i)", "16.666666666666 ; 33.333333333333 ; 50.000000000000"},
		{"SELECT x FROM (VALUES (CAST(3 AS decimal(10,2)))) o(n) CROSS APPLY (SELECT o.n / 3 x) q", "1.000000"},
		{"SELECT 100.0 / (SELECT MAX(a) FROM (VALUES (CAST(3 AS decimal(5,2)))) t(a))", "33.3333333"},
		{"SELECT " + bigMax + " - 6000000000", "-5999999800"},
		{"SELECT (SELECT p.amount * 20000000) FROM (VALUES (1)) o(a) JOIN (VALUES (CAST(100 AS bigint))) p(amount) ON 1 = 1", "2000000000"},
		{"SELECT ISNULL(CAST(NULL AS bigint), (SELECT MAX(a) FROM (VALUES (CAST(5000000000 AS bigint))) t(a)))", "5000000000"},
		{"SELECT CASE WHEN 1 = 1 THEN " + bigMax + " ELSE 1 END * 20000000", "4000000000"},
		{"SELECT o.n FROM (VALUES (CAST(5 AS bigint))) o(n) WHERE EXISTS (SELECT 1 WHERE o.n * 1000000000 > 0)", "5"},
		{"SELECT o.n FROM (VALUES (CAST(5 AS bigint))) o(n) WHERE o.n IN (SELECT o.n * 1000000000 / 1000000000)", "5"},
		{"SELECT CAST((SELECT MAX(born) FROM typed) AS varchar(30))", "2026-01-01"},
		{"SELECT (SELECT MAX(price) FROM items) % 2", "1.99"},
		{"SELECT (SELECT MAX(id) FROM typed) * 3000000000", "3000000000"},
	}
	for _, c := range cases {
		rs, err := engine.Query(context.Background(), inmem.New(), c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n  = %s, want %s", c.sql, got, c.want)
		}
	}
}

// Each statement stops with the number and text SQL Server 2022 gives it: a value bound from an int stays an int, and a bound value names its own type in a clash.
func TestABoundValueStopsWhereSQLServerStopsIt(t *testing.T) {
	const date = "CAST('2026-01-01' AS date)"
	cases := []struct {
		sql    string
		number int
		text   string
	}{
		{"SELECT (SELECT MAX(a) FROM (VALUES (CAST(5 AS int))) t(a)) * 1000000000", 8115, "Arithmetic overflow error converting expression to data type int."},
		{"SELECT x FROM (VALUES (CAST(5 AS int))) o(n) CROSS APPLY (SELECT o.n * 1000000000 x) q", 8115, "Arithmetic overflow error converting expression to data type int."},
		{"SELECT (SELECT o.n * 1000000000) FROM (VALUES (CAST(5 AS int))) o(n)", 8115, "Arithmetic overflow error converting expression to data type int."},
		{"SELECT ISNULL(CAST(NULL AS int), (SELECT MAX(a) FROM (VALUES (CAST(5000000000 AS bigint))) t(a)))", 8115, "Arithmetic overflow error converting expression to data type int."},
		{"SELECT ISNULL(CAST(NULL AS decimal(8,2)), (SELECT MAX(a) FROM (VALUES (CAST(5000000000 AS bigint))) t(a)))", 8115, "Arithmetic overflow error converting bigint to data type numeric."},
		{"SELECT x FROM (VALUES (NULL)) o(n) CROSS APPLY (SELECT " + date + " + o.n x) q", 402, "The data types date and NULL are incompatible in the add operator."},
		{"SELECT x FROM (VALUES (NULL)) o(n) CROSS APPLY (SELECT o.n % 2.5e0 x) q", 402, "The data types NULL and float are incompatible in the modulo operator."},
		{"SELECT (SELECT o.b * 1e308) FROM (VALUES (CAST(1e308 AS float))) o(b)", 8115, "Arithmetic overflow error converting expression to data type float."},
		{"SELECT " + date + " + " + bigMax, 206, "Operand type clash: date is incompatible with bigint"},
		{"SELECT (SELECT " + date + " + o.b) FROM (VALUES (CAST(5 AS int))) o(b)", 206, "Operand type clash: date is incompatible with int"},
		{"SELECT (SELECT " + date + " + o.b) FROM (VALUES (CAST(5 AS decimal(5,2)))) o(b)", 206, "Operand type clash: date is incompatible with decimal"},
		{"SELECT (SELECT " + date + " + o.b) FROM (VALUES (CAST(NULL AS bigint))) o(b)", 206, "Operand type clash: date is incompatible with bigint"},
		{"SELECT " + date + " + (SELECT MAX(a) FROM (VALUES (CAST(NULL AS bigint))) t(a))", 206, "Operand type clash: date is incompatible with bigint"},
		{"SELECT (SELECT " + date + " + o.b) FROM (VALUES (CAST(1 AS bit))) o(b)", 402, "The data types date and bit are incompatible in the add operator."},
		{"SELECT (SELECT " + date + " + o.b) FROM (VALUES (CAST('x' AS varchar(5)))) o(b)", 402, "The data types date and varchar are incompatible in the add operator."},
		{"SELECT (SELECT o.d + CAST(1 AS bit)) FROM (VALUES (" + date + ")) o(d)", 402, "The data types date and bit are incompatible in the add operator."},
		{"SELECT (SELECT CAST(2.5 AS float) % o.b) FROM (VALUES (CAST(1 AS bit))) o(b)", 402, "The data types float and bit are incompatible in the modulo operator."},
		{"SELECT (SELECT CAST(2.5 AS float) % o.b) FROM (VALUES (CAST(NULL AS bigint))) o(b)", 402, "The data types float and bigint are incompatible in the modulo operator."},
		{"SELECT (SELECT o.b % 2) FROM (VALUES (CAST(2.5 AS float))) o(b)", 402, "The data types float and int are incompatible in the modulo operator."},
	}
	for _, c := range cases {
		rs, err := engine.Query(context.Background(), inmem.New(), c.sql)
		if err == nil {
			collect(t, rs)
			t.Errorf("%s: no error, want Msg %d", c.sql, c.number)
			continue
		}
		var num interface{ SQLNumber() int }
		if !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s\n  %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

// The type of the answer column is the one SQL Server 2022 gives the statement.
func TestTheColumnOfAnExpressionOverABoundValueHasTheTypeOfSQLServer(t *testing.T) {
	cases := []struct {
		sql  string
		want types.Type
	}{
		{"SELECT " + bigMax + " * 20000000", types.Type{Kind: types.Int64}},
		{"SELECT (SELECT MAX(a) FROM (VALUES (CAST(5 AS smallint))) t(a)) * 20000", types.Type{Kind: types.Int32}},
		{"SELECT i * 100.0 / (SELECT SUM(i) FROM " + oneToThr + " r(i)) FROM " + oneToThr + " s(i)", types.Type{Kind: types.Decimal, Precision: 26, Scale: 12}},
		{"SELECT (SELECT SUM(i) FROM " + oneToThr + " r(i)) * 100.0", types.Type{Kind: types.Decimal, Precision: 15, Scale: 1}},
		{"SELECT 100.0 / (SELECT MAX(a) FROM (VALUES (CAST(3 AS decimal(5,2)))) t(a))", types.Type{Kind: types.Decimal, Precision: 12, Scale: 7}},
		{"SELECT " + bigMax + " - 6000000000", types.Type{Kind: types.Decimal, Precision: 20, Scale: 0}},
		{"SELECT x FROM (VALUES (CAST(3 AS decimal(10,2)))) o(n) CROSS APPLY (SELECT o.n / 3 x) q", types.Type{Kind: types.Decimal, Precision: 14, Scale: 6}},
		{"SELECT (SELECT MAX(price) FROM items) % 2", types.Type{Kind: types.Decimal, Precision: 3, Scale: 2}},
		{"SELECT (SELECT MAX(id) FROM typed) * 3000000000", types.Type{Kind: types.Decimal, Precision: 30, Scale: 0}},
		{"SELECT " + dateMax, types.Type{Kind: types.Time, Name: "date"}},
		{"SELECT " + dt2Max, types.Type{Kind: types.Time, Name: "datetime2", Scale: 2}},
		{"SELECT CASE WHEN 1 = 1 THEN 1.5 ELSE (SELECT MAX(a) FROM (VALUES (CAST(5 AS bigint))) t(a)) END", types.Type{Kind: types.Decimal, Precision: 20, Scale: 1}},
		{"SELECT COALESCE(" + bigMax + ", 1)", types.Type{Kind: types.Int64}},
		{"SELECT COALESCE(" + nullBig + ", 1)", types.Type{Kind: types.Int64}},
		{"SELECT ISNULL(" + nullBig + ", 1)", types.Type{Kind: types.Int64}},
		{"SELECT ISNULL(CAST(NULL AS bigint), (SELECT MAX(a) FROM (VALUES (CAST(5000000000 AS bigint))) t(a)))", types.Type{Kind: types.Int64}},
		{"SELECT (SELECT MAX(a) FROM (VALUES (CAST(5 AS decimal(10,2)))) t(a)) * (SELECT MAX(a) FROM (VALUES (CAST(5 AS bigint))) t(a))", types.Type{Kind: types.Decimal, Precision: 30, Scale: 2}},
		{"SELECT (SELECT MAX(a) FROM (VALUES (CAST(5 AS float))) t(a)) * " + bigMax, types.Type{Kind: types.Float64}},
	}
	for _, c := range cases {
		rs, err := engine.Query(context.Background(), inmem.New(), c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		got := rs.Columns()[0].Type
		collect(t, rs)
		if got.Kind != c.want.Kind || got.Name != c.want.Name || got.Precision != c.want.Precision || got.Scale != c.want.Scale {
			t.Errorf("%s\n  type %v %q (%d,%d), want %v %q (%d,%d)", c.sql, got.Kind, got.Name, got.Precision, got.Scale, c.want.Kind, c.want.Name, c.want.Precision, c.want.Scale)
		}
	}
}

// A literal the engine binds from a sub-select still reaches the backend as the value of a filter, whatever type it carries.
func TestABoundValueStillReachesTheBackendAsAFilter(t *testing.T) {
	cases := []struct {
		sql  string
		want any
	}{
		{"SELECT id FROM orders WHERE amount = (SELECT MAX(amount) FROM orders)", int64(200)},
		{"SELECT id FROM typed WHERE born = (SELECT MAX(born) FROM typed)", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		{"SELECT id FROM orders WHERE amount >= (SELECT MIN(amount) FROM orders)", int64(50)},
	}
	for _, c := range cases {
		b := &recordingBackend{Backend: inmem.New()}
		rs, err := engine.Query(context.Background(), b, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		collect(t, rs)
		var pushed *tds.ValueExpr
		for _, w := range b.wheres {
			if w != nil && w.Pred != nil {
				pushed, _ = w.Pred.Value.(*tds.ValueExpr)
			}
		}
		if pushed == nil || pushed.Kind != tds.ValLit || pushed.Lit != c.want {
			t.Errorf("%s\n  the backend was asked for %#v, want the literal %#v", c.sql, pushed, c.want)
		}
	}
}
