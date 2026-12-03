// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// An integer literal past an int64 is the numeric(p,0) SQL Server reads it as: its digits are kept, its type is decimal, and a filter or a sum over it is exact.
func TestAnIntegerLiteralPastAnInt64IsAnExactNumeric(t *testing.T) {
	cases := []struct {
		sql         string
		prec, scale int
		want        string
	}{
		{"SELECT 99999999999999999999999999999999999999", 38, 0, "99999999999999999999999999999999999999"},
		{"SELECT -99999999999999999999999999999999999999", 38, 0, "-99999999999999999999999999999999999999"},
		{"SELECT 9223372036854775808", 19, 0, "9223372036854775808"},
		{"SELECT -9223372036854775809", 19, 0, "-9223372036854775809"},
		{"SELECT 12345678901234567890", 20, 0, "12345678901234567890"},
		{"SELECT 12345678901234567890 + 1", 21, 0, "12345678901234567891"},
		{"SELECT 12345678901234567890 * 10", 23, 0, "123456789012345678900"},
		{"SELECT 12345678901234567890 / 10", 26, 6, "1234567890123456789.000000"},
		{"SELECT 12345678901234567890 + CAST(9223372036854775807 AS bigint)", 21, 0, "21569050938089343697"},
		{"SELECT 99999999999999999999999999999999999999 % 7", 1, 0, "1"},
		{"SELECT CAST(9999999999999999999999 AS decimal(38,0))", 38, 0, "9999999999999999999999"},
		{"SELECT ABS(-12345678901234567890)", 20, 0, "12345678901234567890"},
		{"SELECT CASE WHEN 1 = 1 THEN 12345678901234567890 ELSE 1 END", 20, 0, "12345678901234567890"},
	}
	for _, c := range cases {
		rs, err := queryText(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		got := rs.Columns()[0].Type
		text := rowText(collect(t, rs))
		if got.Kind != types.Decimal || got.Precision != c.prec || got.Scale != c.scale || text != c.want {
			t.Errorf("%s: kind %v (%d,%d) %s, want decimal (%d,%d) %s", c.sql, got.Kind, got.Precision, got.Scale, text, c.prec, c.scale, c.want)
		}
	}
}

func TestAnIntegerLiteralPastAnInt64MeetsAColumnAndAFilter(t *testing.T) {
	for sql, want := range map[string]string{
		"SELECT x FROM (VALUES (CAST(1 AS bigint)), (CAST(9223372036854775807 AS bigint))) v(x) WHERE x < 12345678901234567890 ORDER BY x": "1 ; 9223372036854775807",
		"SELECT x FROM (VALUES (CAST(1 AS bigint)), (CAST(9223372036854775807 AS bigint))) v(x) WHERE x > 12345678901234567890":            "",
		"SELECT x FROM (VALUES (CAST(1 AS bigint)), (CAST(9223372036854775807 AS bigint))) v(x) WHERE x = 12345678901234567890":            "",
		"SELECT x FROM (VALUES (CAST(1 AS bigint)), (CAST(2 AS bigint))) v(x) WHERE x IN (12345678901234567890, 2)":                        "2",
		"SELECT x FROM (VALUES (CAST(1 AS bigint)), (CAST(2 AS bigint))) v(x) WHERE x NOT IN (12345678901234567890, 2)":                    "1",
		"SELECT x FROM (VALUES (CAST(1 AS bigint)), (CAST(2 AS bigint))) v(x) WHERE x BETWEEN 0 AND 12345678901234567890 ORDER BY x":       "1 ; 2",
		"SELECT x + 12345678901234567890 AS y FROM (VALUES (CAST(1 AS bigint))) v(x)":                                                      "12345678901234567891",
		"SELECT SUM(x) AS s FROM (VALUES (12345678901234567890), (1)) v(x)":                                                                "12345678901234567891",
	} {
		rs, err := queryText(sql)
		if err != nil {
			t.Errorf("%s: %v", sql, err)
			continue
		}
		if got := rowText(collect(t, rs)); got != want {
			t.Errorf("%s = %q, want %q", sql, got, want)
		}
	}
}

// More than 38 digits is SQL Server's compile error 1007; the number reaches the client.
func TestAnIntegerLiteralOfMoreThanThirtyEightDigitsStopsWithError1007(t *testing.T) {
	for _, sql := range []string{
		"SELECT 999999999999999999999999999999999999999",
		"SELECT -999999999999999999999999999999999999999",
		"SELECT 99999999999999999999999999999999999999999999 + 1",
	} {
		_, err := runToError(sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 1007 {
			t.Errorf("%s: error %v, want Msg 1007", sql, err)
		}
	}
}
