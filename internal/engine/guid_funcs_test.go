// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func guidFuncBackend(t *testing.T, rows bool) tds.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "tg", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int32}},
		{Name: "g", Type: types.Type{Kind: types.UUID}},
		{Name: "s", Type: types.Type{Kind: types.String, MaxLen: 40}},
	}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	if rows {
		if _, err := b.Insert(ctx, &tds.Insert{Table: "tg", Rows: [][]any{{int64(1), "6F9619FF-8B86-D011-B42D-00C04FC964FF", "abc"}}}); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func TestAUniqueidentifierGivenToAFunctionThatTakesNoneIsRefusedBeforeAnyRow(t *testing.T) {
	const (
		argClash = "Argument data type uniqueidentifier is invalid for argument "
		toInt    = "Operand type clash: uniqueidentifier is incompatible with int"
		toDate   = "Operand type clash: uniqueidentifier is incompatible with datetime"
	)
	cases := []struct{ sql, want string }{
		{"SELECT SUBSTRING(g, 1, 2) FROM tg", argClash + "1 of substring function."},
		{"SELECT SUBSTRING(s, g, 2) FROM tg", argClash + "2 of substring function."},
		{"SELECT TRIM(g) FROM tg", argClash + "1 of Trim function."},
		{"SELECT COMPRESS(g) FROM tg", argClash + "1 of Compress function."},
		{"SELECT DECOMPRESS(g) FROM tg", argClash + "1 of Decompress function."},
		{"SELECT HASHBYTES('MD5', g) FROM tg", argClash + "2 of hashbytes function."},
		{"SELECT CHAR(g) FROM tg", toInt},
		{"SELECT LEFT(s, g) FROM tg", toInt},
		{"SELECT YEAR(g) FROM tg", toDate},
		{"SELECT DATEADD(day, 1, g) FROM tg", toDate},
		{"SELECT DATEADD(day, g, GETDATE()) FROM tg", argClash + "2 of dateadd function."},
		{"SELECT CHOOSE(g, 1, 2) FROM tg", toInt},
		{"SELECT STR(g) FROM tg", "Operand type clash: uniqueidentifier is incompatible with float"},
		{"SELECT STR(g, g, g) FROM tg", argClash + "2 of str function."},
		{"SELECT DATEADD(day, g, g) FROM tg", argClash + "2 of dateadd function."},
		{"SELECT EOMONTH(g, g) FROM tg", argClash + "1 of eomonth function."},
		{"SELECT SWITCHOFFSET(g, '+01:00') FROM tg", "Operand type clash: uniqueidentifier is incompatible with datetimeoffset"},
		{"SELECT TODATETIMEOFFSET(GETDATE(), g) FROM tg", "Operand type clash: uniqueidentifier is incompatible with smallint"},
		{"SELECT TIMEFROMPARTS(1, 2, 3, 4, g) FROM tg", toInt},
		{"SELECT TIMEFROMPARTS(g, 2, 3, 4) FROM tg", "The timefromparts function requires 5 argument(s)."},
		{"SELECT DATEPART(foo, g) FROM tg", "'foo' is not a recognized datepart option."},
		{"SELECT ROUND(g, g) FROM tg", argClash + "2 of round function."},
		{"SELECT ROUND(CAST('2026-03-06' AS date), 'a') FROM tg", "Argument data type varchar is invalid for argument 2 of round function."},
		{"SELECT SPACE(CAST(NULL AS uniqueidentifier)) FROM tg", toInt},
	}
	for _, rows := range []bool{false, true} {
		b := guidFuncBackend(t, rows)
		for _, c := range cases {
			_, _, err := runAllRows(b, c.sql)
			if err == nil || err.Error() != c.want {
				t.Errorf("rows %v, %s: got %v, want %q", rows, c.sql, err, c.want)
			}
		}
	}
}

func TestAUniqueidentifierGivenToAFunctionThatTakesOneIsAnswered(t *testing.T) {
	b := guidFuncBackend(t, true)
	cases := []struct{ sql, want string }{
		{"SELECT UPPER(g) FROM tg", "6F9619FF-8B86-D011-B42D-00C04FC964FF"},
		{"SELECT LOWER(g) FROM tg", "6f9619ff-8b86-d011-b42d-00c04fc964ff"},
		{"SELECT LEFT(g, 8) FROM tg", "6F9619FF"},
		{"SELECT LEN(g) FROM tg", "36"},
		{"SELECT CONCAT(s, g) FROM tg", "abc6F9619FF-8B86-D011-B42D-00C04FC964FF"},
		{"SELECT CHARINDEX('8B86', g) FROM tg", "10"},
		{"SELECT SUBSTRING(s, 1, 2) FROM tg", "ab"},
	}
	for _, c := range cases {
		rows, _, err := runAllRows(b, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := fmt.Sprint(rows[0][0]); got != c.want {
			t.Errorf("%s: got %q, want %q", c.sql, got, c.want)
		}
	}
}
