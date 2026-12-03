// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// Each answer is SQL Server 2022's for the same statement: a date, time, datetime2 or datetimeoffset beside a number is error 206 and beside a NULL that has no type error 402, found from the types of the operands, so a NULL operand, a NULL row and a statement over no row stop too; a datetime and a smalldatetime take a number or a NULL and answer NULL for a NULL. A number of 0 is a statement that answers.
var dateClashCases = []struct {
	sql    string
	number int
	text   string
}{
	{"SELECT CAST(NULL AS date) + 1", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT CAST('2026-01-01' AS date) + NULL", 402, "The data types date and NULL are incompatible in the add operator."},
	{"SELECT CAST(NULL AS date) + NULL", 402, "The data types date and NULL are incompatible in the add operator."},
	{"SELECT CAST('2026-01-01' AS date) + CAST(NULL AS int)", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT CAST(NULL AS date) + CAST(NULL AS int)", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT CAST(NULL AS date) - 1", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT CAST('2026-01-01' AS date) - NULL", 402, "The data types date and NULL are incompatible in the subtract operator."},
	{"SELECT NULL + CAST('2026-01-01' AS date)", 402, "The data types NULL and date are incompatible in the add operator."},
	{"SELECT 1 + CAST(NULL AS date)", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT CAST(NULL AS date) + 1.5", 206, "Operand type clash: date is incompatible with numeric"},
	{"SELECT CAST(NULL AS date) + CAST(1.5 AS float)", 206, "Operand type clash: date is incompatible with float"},
	{"SELECT CAST(NULL AS datetime2) + 1", 206, "Operand type clash: datetime2 is incompatible with int"},
	{"SELECT CAST(NULL AS time) + 1", 206, "Operand type clash: time is incompatible with int"},
	{"SELECT CAST(NULL AS datetimeoffset) + 1", 206, "Operand type clash: datetimeoffset is incompatible with int"},
	{"SELECT CAST(NULL AS date) + CAST(1 AS bigint)", 206, "Operand type clash: date is incompatible with bigint"},
	{"SELECT CAST(NULL AS date) + CAST(1 AS tinyint)", 206, "Operand type clash: date is incompatible with tinyint"},
	{"SELECT CAST(NULL AS date) + CAST(1 AS money)", 206, "Operand type clash: date is incompatible with money"},
	{"SELECT CAST(NULL AS date) + CAST(1 AS decimal(5,2))", 206, "Operand type clash: date is incompatible with decimal"},
	{"SELECT CAST('2026-01-01' AS date) + CAST(NULL AS decimal(5,2))", 206, "Operand type clash: date is incompatible with decimal"},
	{"SELECT CAST('2026-01-01' AS date) + CAST(NULL AS bigint)", 206, "Operand type clash: date is incompatible with bigint"},
	{"SELECT CAST('2026-01-01' AS date) + CAST(NULL AS float)", 206, "Operand type clash: date is incompatible with float"},
	{"SELECT CAST(NULL AS datetime2) - NULL", 402, "The data types datetime2 and NULL are incompatible in the subtract operator."},
	{"SELECT CAST(NULL AS time) + NULL", 402, "The data types time and NULL are incompatible in the add operator."},
	{"SELECT CAST(NULL AS datetimeoffset) - CAST(NULL AS smallint)", 206, "Operand type clash: datetimeoffset is incompatible with smallint"},
	{"SELECT CAST('2026-01-01' AS date) + 5000000000", 206, "Operand type clash: date is incompatible with numeric"},
	{"SELECT CAST(NULL AS date) + CAST(CAST(NULL AS int) AS bigint)", 206, "Operand type clash: date is incompatible with bigint"},
	{"SELECT CAST(NULL AS datetime) + 1", 0, "NULL"},
	{"SELECT CAST('2026-01-01' AS datetime) + NULL", 0, "NULL"},
	{"SELECT CAST(NULL AS datetime) + NULL", 0, "NULL"},
	{"SELECT CAST(NULL AS smalldatetime) + 1", 0, "NULL"},
	{"SELECT CAST('2026-01-01' AS datetime) - NULL", 0, "NULL"},
	{"SELECT CAST(NULL AS datetime) - 1", 0, "NULL"},
	{"SELECT 1 - CAST(NULL AS date)", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT 1 - CAST('2026-01-01' AS date)", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT NULL - CAST('2026-01-01' AS date)", 402, "The data types NULL and date are incompatible in the subtract operator."},
	{"SELECT CAST(NULL AS date) + 1 + 1", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT ISNULL(CAST(NULL AS date), CAST('2026-01-01' AS date)) + 1", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT DATEADD(day, 1, CAST(NULL AS date)) + 1", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT CAST(NULL AS date) + 1 + CAST(NULL AS int)", 206, "Operand type clash: date is incompatible with int"},
	{"SELECT (CAST('2026-01-01' AS datetime) + 1) + NULL", 0, "NULL"},
	{"SELECT CAST(NULL AS int) + 1", 0, "NULL"},
	{"SELECT NULL + 1", 0, "NULL"},
}

func TestADateBesideANumberOrANullStopsFromTheOperandTypes(t *testing.T) {
	for _, c := range dateClashCases {
		if c.number == 0 {
			if got := rowText(qry(t, c.sql)); got != c.text {
				t.Errorf("%s = %s, want %s", c.sql, got, c.text)
			}
			continue
		}
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != c.number || err.Error() != c.text {
			t.Errorf("%s: error %v, want Msg %d %s", c.sql, err, c.number, c.text)
		}
	}
}

const dateRows = "(VALUES (1, CAST('2026-03-06' AS date), CAST(5 AS int), CAST('2026-03-06 10:00' AS datetime)), (2, CAST(NULL AS date), CAST(NULL AS int), CAST(NULL AS datetime))) AS v(id, d, n, dt)"

// Each answer is SQL Server 2022's over the same rows; a Msg is the statement stopping with that error before any row is read.
var dateClashRowCases = []struct{ sql, want string }{
	{"SELECT id, d + 1 AS a FROM T", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT id, d + n AS a FROM T", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT id, n + d AS a FROM T", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT id, d - n AS a FROM T", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT id, d + 1 AS a FROM T WHERE id = 2", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT id, d + 1 AS a FROM T WHERE 1 = 0", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT d + 1 AS a FROM T WHERE id > 99", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT COUNT(*) AS c FROM T WHERE d + 1 > 0", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT id FROM T ORDER BY d + 1", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT id FROM T WHERE id = 1 ORDER BY d - 1", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT x FROM (SELECT d + 1 AS x FROM T) q", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT x + 1 AS y FROM (SELECT d AS x FROM T WHERE 1 = 0) q", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT MAX(d + 1) AS m FROM T", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT id, CONVERT(varchar(23), dt + 1, 121) AS a, CONVERT(varchar(23), dt + n, 121) AS b, CONVERT(varchar(23), dt - n, 121) AS c FROM T ORDER BY id", "1|2026-03-07 10:00:00.000|2026-03-11 10:00:00.000|2026-03-01 10:00:00.000 ; 2|NULL|NULL|NULL"},
	{"SELECT id, dt + NULL AS a, NULL + dt AS b FROM T ORDER BY id", "1|NULL|NULL ; 2|NULL|NULL"},
	{"SELECT id, dt + 1 AS a FROM T WHERE 1 = 0", ""},
	{"SELECT id, d + NULL AS a FROM T", "Msg 402: The data types date and NULL are incompatible in the add operator."},
	{"SELECT id, CONVERT(varchar(23), CAST(d AS datetime) + 1, 121) AS a FROM T ORDER BY id", "1|2026-03-07 00:00:00.000 ; 2|NULL"},
	{"SELECT id, CONVERT(varchar(10), DATEADD(day, 1, d), 23) AS a FROM T ORDER BY id", "1|2026-03-07 ; 2|NULL"},
	{"SELECT id FROM T WHERE 1 = 0 ORDER BY d + 1", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT id FROM T WHERE id > 99 AND d + 1 > 0", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT COUNT(*) AS c FROM T WHERE 1 = 0 GROUP BY d + 1", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT id, d + (n + 1) AS a FROM T WHERE 1 = 0", "Msg 206: Operand type clash: date is incompatible with int"},
	{"SELECT id, d + (n * 2.5) AS a FROM T WHERE 1 = 0", "Msg 206: Operand type clash: date is incompatible with numeric"},
	{"SELECT id, d + CAST(n AS bigint) AS a FROM T WHERE 1 = 0", "Msg 206: Operand type clash: date is incompatible with bigint"},
	{"SELECT id, 1 - d AS a FROM T WHERE 1 = 0", "Msg 206: Operand type clash: date is incompatible with int"},
}

func TestADateClashStopsAStatementOverRowsAndOverNone(t *testing.T) {
	for _, c := range dateClashRowCases {
		sql := strings.ReplaceAll(c.sql, "FROM T", "FROM "+dateRows)
		if strings.HasPrefix(c.want, "Msg ") {
			number, text, _ := strings.Cut(strings.TrimPrefix(c.want, "Msg "), ": ")
			_, err := runToError(sql)
			var num interface{ SQLNumber() int }
			if err == nil || !errors.As(err, &num) || fmt.Sprint(num.SQLNumber()) != number || err.Error() != text {
				t.Errorf("%s: error %v, want %s", c.sql, err, c.want)
			}
			continue
		}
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
