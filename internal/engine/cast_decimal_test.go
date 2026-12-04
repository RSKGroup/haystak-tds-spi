// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const castRows = "(VALUES (1, CAST(1.5 AS decimal(10,2)), CAST(7 AS int), CAST(5000000000 AS bigint), '12.5', CAST(2.5 AS float)), (2, CAST(100.5 AS decimal(10,2)), CAST(2147483647 AS int), CAST(9 AS bigint), 'abc', CAST(999.5 AS float)), (3, NULL, NULL, NULL, NULL, NULL)) AS v(id, d, i, b, s, f)"

// Each answer is SQL Server 2022's over the same rows: a CAST or CONVERT to a decimal that does not fit is error 8115, named for the type of its source, a text that is no number 8114, a NULL stays NULL, and TRY_CAST and TRY_CONVERT answer NULL for what CAST raises. A Msg is the statement stopping with that error, in whatever row it reaches it.
var castDecimalRowCases = []struct{ sql, want string }{
	{"SELECT id, CAST(d AS decimal(5,2)) AS a, CAST(d AS decimal(3,2)) AS c FROM T WHERE id = 1", "1|1.50|1.50"},
	{"SELECT id, CAST(d AS decimal(3,2)) AS c FROM T", "Msg 8115: Arithmetic overflow error converting numeric to data type numeric."},
	{"SELECT id, CAST(i AS decimal(3,0)) AS c FROM T WHERE id = 1", "1|7"},
	{"SELECT id, CAST(i AS decimal(3,0)) AS c FROM T", "Msg 8115: Arithmetic overflow error converting int to data type numeric."},
	{"SELECT id, CAST(b AS decimal(3,0)) AS c FROM T", "Msg 8115: Arithmetic overflow error converting bigint to data type numeric."},
	{"SELECT id, CAST(f AS decimal(3,1)) AS c FROM T", "Msg 8115: Arithmetic overflow error converting float to data type numeric."},
	{"SELECT id, CAST(s AS decimal(5,1)) AS c FROM T WHERE id = 1", "1|12.5"},
	{"SELECT id, CAST(s AS decimal(5,1)) AS c FROM T", "Msg 8114: Error converting data type varchar to numeric."},
	{"SELECT id, TRY_CAST(d AS decimal(3,2)) AS c, TRY_CAST(i AS decimal(3,0)) AS e, TRY_CAST(s AS decimal(5,1)) AS g, TRY_CONVERT(decimal(3,0), b) AS h FROM T", "1|1.50|7|12.5|NULL ; 2|NULL|NULL|NULL|9 ; 3|NULL|NULL|NULL|NULL"},
	{"SELECT id, CAST(d AS decimal(3,2)) AS c, CAST(i AS decimal(3,0)) AS e, CAST(s AS decimal(3,0)) AS g FROM T WHERE id = 3", "3|NULL|NULL|NULL"},
	{"SELECT id FROM T WHERE CAST(d AS decimal(3,2)) > 1", "Msg 8115: Arithmetic overflow error converting numeric to data type numeric."},
	{"SELECT SUM(CAST(d AS decimal(3,2))) AS s FROM T", "Msg 8115: Arithmetic overflow error converting numeric to data type numeric."},
	{"SELECT x FROM (SELECT CAST(d AS decimal(3,2)) AS x FROM T) q", "Msg 8115: Arithmetic overflow error converting numeric to data type numeric."},
	{"SELECT CAST(d AS decimal(10,2)) AS a, CAST(d AS decimal(12,4)) AS b, CAST(i AS decimal(12,2)) AS c FROM T WHERE id = 2", "100.50|100.5000|2147483647.00"},
	{"SELECT CONVERT(decimal(3,2), d) AS c FROM T", "Msg 8115: Arithmetic overflow error converting numeric to data type numeric."},
	{"SELECT id, CAST(ISNULL(d, 0) AS decimal(3,2)) AS c FROM T WHERE id = 3", "3|0.00"},
}

func TestACastToADecimalThatDoesNotFitStopsAsSQLServerDoes(t *testing.T) {
	for _, c := range castDecimalRowCases {
		sql := strings.ReplaceAll(c.sql, "FROM T", "FROM "+castRows)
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

func TestParseToADecimalThatDoesNotFitIs9819AndTryParseIsNull(t *testing.T) {
	for _, sql := range []string{"SELECT PARSE('1000' AS decimal(3,2))", "SELECT PARSE('abc' AS decimal(3,2))"} {
		_, err := runToError(sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 9819 || !strings.Contains(err.Error(), "into data type numeric using culture ''.") {
			t.Errorf("%s: error %v, want Msg 9819", sql, err)
		}
	}
	for _, sql := range []string{"SELECT TRY_PARSE('1000' AS decimal(3,2))", "SELECT TRY_PARSE('abc' AS decimal(3,2))"} {
		if rows := qry(t, sql); rows[0][0] != nil {
			t.Errorf("%s = %#v, want NULL", sql, rows[0][0])
		}
	}
}
