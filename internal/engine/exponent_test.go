// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// An exponent literal is a float, named when an alias or an AS follows it, and a name that starts with e after a number is that name.
func TestAnExponentLiteralIsAFloatColumnAndAFollowingNameIsAnAlias(t *testing.T) {
	cases := []struct {
		sql, name, want string
		kind            types.Kind
	}{
		{"SELECT 1.5e0", "", "1.5", types.Float64},
		{"SELECT 1e3 AS a", "a", "1000", types.Float64},
		{"SELECT 1E-2 b", "b", "0.01", types.Float64},
		{"SELECT 1 e", "e", "1", types.Int32},
		{"SELECT 1e", "e", "1", types.Int32},
		{"SELECT 1 AS e3, 2 e4", "e3", "1|2", types.Int32},
		{"SELECT 1e3e", "e", "1000", types.Float64},
		{"SELECT x FROM (VALUES (1e3), (2.5e0)) v(x)", "x", "1000 ; 2.5", types.Float64},
		{"SELECT CASE WHEN 1 = 1 THEN 5 ELSE 6 END", "", "5", types.Int32},
		{"SELECT 3e2+1", "", "301", types.Float64},
		{"SELECT 0x1e3 + 0", "", "483", types.Int32},
		{"SELECT 0X1E + 0, 0x1E + 0", "", "30|30", types.Int32},
		{"SELECT 1e3 + 1 AS s, 1e3 * 2 AS m", "s", "1001|2000", types.Float64},
	}
	for _, c := range cases {
		rs, err := queryText(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		col := rs.Columns()[0]
		if got := rowText(collect(t, rs)); got != c.want || col.Type.Kind != c.kind || (c.name != "" && !strings.EqualFold(col.Name, c.name)) {
			t.Errorf("%s: column %q kind %v = %s, want %q kind %v = %s", c.sql, col.Name, col.Type.Kind, got, c.name, c.kind, c.want)
		}
	}
}

func TestAnExponentLiteralPastADoubleStopsWithError168(t *testing.T) {
	for _, sql := range []string{"SELECT 1e309", "SELECT -9e999", "SELECT 1 + 1.5E400"} {
		_, err := runToError(sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 168 {
			t.Errorf("%s: error %v, want Msg 168", sql, err)
		}
	}
}
