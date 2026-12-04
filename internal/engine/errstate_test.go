// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
)

// An error whose state SQL Server takes from the value (not the message) carries it: a money or a smallmoney past a smallint or a tinyint, a decimal text of a sign alone, and a decimal that passes 38 digits once it is read at the new scale.
func TestAnOverflowCarriesTheStateSQLServerSendsWithIt(t *testing.T) {
	b := inmem.New()
	for _, c := range []struct {
		sql   string
		state uint8
	}{
		{"SELECT CAST(CAST(40000 AS money) AS smallint)", 7},
		{"SELECT CAST(CAST(40000 AS smallmoney) AS smallint)", 5},
		{"SELECT CAST(CAST(300.5 AS money) AS tinyint)", 11},
		{"SELECT CAST('+' AS decimal(5,2))", 6},
		{"SELECT CAST('-' AS decimal(5,2))", 6},
		{"SELECT CAST(CAST(1e30 AS numeric(38,0)) AS decimal(38,10))", 6},
		{"SELECT CAST(CAST(99999999999999999999999999999 AS numeric(38,0)) AS decimal(38,10))", 6},
		{"SELECT CAST(CAST(99999999999999999999 AS numeric(38,0)) AS numeric(12,2))", 0},
		{"SELECT CAST(CAST(300000.5 AS numeric(10,1)) AS numeric(5,2))", 0},
	} {
		_, _, err := runAllRows(b, c.sql)
		if err == nil {
			t.Errorf("%s: no error", c.sql)
			continue
		}
		var s interface{ SQLState() uint8 }
		got := uint8(0)
		if errors.As(err, &s) {
			got = s.SQLState()
		}
		if got != c.state {
			t.Errorf("%s: state %d (%v), want %d", c.sql, got, err, c.state)
		}
	}
}

// A DATEADD result outside its type is error 517 whose state is the type's: 1 for a datetime and a smalldatetime that left years 1753 to 9999, 2 for a smalldatetime that left its own range, 3 for the rest.
func TestADateAddOverflowCarriesTheStateOfItsType(t *testing.T) {
	b := inmem.New()
	for _, c := range []struct {
		sql   string
		state uint8
	}{
		{"SELECT DATEADD(day, -1, CAST('1753-01-01' AS datetime))", 1},
		{"SELECT DATEADD(year, 8000, CAST('2026-03-06' AS datetime))", 1},
		{"SELECT DATEADD(year, 8000, CAST('2026-03-06' AS smalldatetime))", 1},
		{"SELECT DATEADD(year, -300, CAST('2026-03-06' AS datetime))", 1},
		{"SELECT DATEADD(year, -300, CAST('2026-03-06' AS smalldatetime))", 1},
		{"SELECT DATEADD(day, -50000, CAST('2026-03-06' AS smalldatetime))", 2},
		{"SELECT DATEADD(day, 1, CAST('2079-06-06' AS smalldatetime))", 2},
		{"SELECT DATEADD(minute, -1, CAST('1900-01-01' AS smalldatetime))", 2},
		{"SELECT DATEADD(day, 1, CAST('9999-12-31' AS date))", 3},
		{"SELECT DATEADD(day, -1, CAST('0001-01-01' AS datetime2))", 3},
		{"SELECT DATEADD(second, 1, CAST('9999-12-31 23:59:59.9999999' AS datetimeoffset))", 3},
	} {
		_, _, err := runAllRows(b, c.sql)
		var n interface{ SQLNumber() int }
		var s interface{ SQLState() uint8 }
		if !errors.As(err, &n) || n.SQLNumber() != 517 || !errors.As(err, &s) || s.SQLState() != c.state {
			t.Errorf("%s: %v, want error 517 state %d", c.sql, err, c.state)
		}
	}
}

// An argument of a date function that no int holds is error 8115 (232 for a float, 237 for a money), the amount of DATEADD is read first even beside a NULL date, and a text that is no int is error 245; a number given as the date of DATEPART is not the amount's int.
func TestADateFunctionArgumentPastAnIntCarriesItsNumber(t *testing.T) {
	b := inmem.New()
	for _, c := range []struct {
		sql    string
		number int
	}{
		{"SELECT DATEADD(day, 3000000000, CAST('2026-03-06' AS date))", 8115},
		{"SELECT DATEADD(day, -3000000000, CAST(NULL AS date))", 8115},
		{"SELECT DATEADD(day, CAST(3e9 AS float), CAST('2026-03-06' AS date))", 232},
		{"SELECT DATEADD(day, CAST(2147483647.5 AS money), CAST('2026-03-06' AS date))", 237},
		{"SELECT DATEFROMPARTS(2026, 3, 2147483648)", 8115},
		{"SELECT DATEFROMPARTS(2026, CAST(3e9 AS float), 1)", 232},
		{"SELECT DATEFROMPARTS(2026, 'x', 1)", 245},
		{"SELECT DATEFROMPARTS(2026, 2, 30)", 289},
	} {
		_, _, err := runAllRows(b, c.sql)
		var n interface{ SQLNumber() int }
		if !errors.As(err, &n) || n.SQLNumber() != c.number {
			t.Errorf("%s: %v, want error %d", c.sql, err, c.number)
		}
	}
	if _, _, err := runAllRows(b, "SELECT DATEPART(day, CAST(5000000000 AS bigint))"); err != nil && strings.Contains(err.Error(), "data type int.") {
		t.Errorf("a number given as a date is read as the amount's int: %v", err)
	}
	if _, _, err := runAllRows(b, "SELECT DATETRUNC(microsecond, 5)"); err != nil && strings.Contains(err.Error(), "datepart") {
		t.Errorf("a number given to DATETRUNC is read as a datetime: %v", err)
	}
}
