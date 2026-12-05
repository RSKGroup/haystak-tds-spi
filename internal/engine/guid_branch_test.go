// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestAUniqueidentifierBesideANumberOrADateInABranchSetIsError206BeforeAnyRow(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT COALESCE(g, id) FROM tg", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT COALESCE(id, g) FROM tg", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT CASE WHEN id = 1 THEN g ELSE id END FROM tg", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT CASE WHEN id = 1 THEN g WHEN id = 2 THEN s ELSE CAST(1 AS bigint) END FROM tg", "Operand type clash: uniqueidentifier is incompatible with bigint"},
		{"SELECT IIF(id = 1, g, 1.5) FROM tg", "Operand type clash: uniqueidentifier is incompatible with numeric"},
		{"SELECT CHOOSE(id, g, CAST(1 AS float)) FROM tg", "Operand type clash: uniqueidentifier is incompatible with float"},
		{"SELECT COALESCE(g, CAST(1 AS bit)) FROM tg", "Operand type clash: uniqueidentifier is incompatible with bit"},
		{"SELECT COALESCE(g, CAST(1 AS money)) FROM tg", "Operand type clash: uniqueidentifier is incompatible with money"},
		{"SELECT COALESCE(g, CAST('2026-03-06' AS date)) FROM tg", "Operand type clash: uniqueidentifier is incompatible with date"},
		{"SELECT COALESCE(g, CAST('10:00' AS time)) FROM tg", "Operand type clash: uniqueidentifier is incompatible with time"},
		{"SELECT COALESCE(g, CAST('2026-03-06' AS datetime2)) FROM tg", "Operand type clash: uniqueidentifier is incompatible with datetime2"},
		{"SELECT COALESCE(g, CAST(NULL AS int)) FROM tg", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT ISNULL(g, id) FROM tg", "Operand type clash: int is incompatible with uniqueidentifier"},
		{"SELECT ISNULL(id, g) FROM tg", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT ISNULL(g, CAST('2026-03-06' AS date)) FROM tg", "Operand type clash: date is incompatible with uniqueidentifier"},
		{"SELECT g FROM tg UNION ALL SELECT id FROM tg", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT id FROM tg UNION ALL SELECT g FROM tg", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT g FROM tg UNION ALL SELECT 1.5", "Operand type clash: uniqueidentifier is incompatible with numeric"},
		{"SELECT g FROM tg UNION ALL SELECT CAST('2026-03-06' AS date)", "Operand type clash: uniqueidentifier is incompatible with date"},
		{"SELECT g FROM tg UNION SELECT CAST(1 AS bit)", "Operand type clash: uniqueidentifier is incompatible with bit"},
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

func TestATextBesideAUniqueidentifierInABranchSetIsReadAsOne(t *testing.T) {
	b := guidFuncBackend(t, true)
	cases := []struct {
		sql, want string
		uuid      bool
	}{
		{"SELECT COALESCE(CAST(NULL AS uniqueidentifier), '6f9619ff-8b86-d011-b42d-00c04fc964ff')", "6F9619FF-8B86-D011-B42D-00C04FC964FF", true},
		{"SELECT COALESCE('6f9619ff-8b86-d011-b42d-00c04fc964ff', CAST(NULL AS uniqueidentifier))", "6F9619FF-8B86-D011-B42D-00C04FC964FF", true},
		{"SELECT CASE WHEN id = 1 THEN s ELSE g END FROM tg", "Conversion failed when converting from a character string to uniqueidentifier.", false},
		{"SELECT CASE WHEN id = 2 THEN s ELSE g END FROM tg", "6F9619FF-8B86-D011-B42D-00C04FC964FF", true},
		{"SELECT COALESCE(CAST(NULL AS uniqueidentifier), 0x01)", "00000001-0000-0000-0000-000000000000", true},
		{"SELECT ISNULL(CAST(NULL AS uniqueidentifier), 'abc')", "Conversion failed when converting from a character string to uniqueidentifier.", false},
		{"SELECT ISNULL(CAST(NULL AS uniqueidentifier), '6f9619ff-8b86-d011-b42d-00c04fc964ff')", "6F9619FF-8B86-D011-B42D-00C04FC964FF", true},
		{"SELECT ISNULL('abc', CAST(NULL AS uniqueidentifier))", "abc", false},
		{"SELECT CHOOSE(1, 'abc', g) FROM tg", "Conversion failed when converting from a character string to uniqueidentifier.", false},
		{"SELECT CHOOSE(2, 'abc', g) FROM tg", "6F9619FF-8B86-D011-B42D-00C04FC964FF", true},
		{"SELECT COALESCE(NULL, g) FROM tg", "6F9619FF-8B86-D011-B42D-00C04FC964FF", true},
		{"SELECT CASE WHEN id = 1 THEN g ELSE NULL END FROM tg", "6F9619FF-8B86-D011-B42D-00C04FC964FF", true},
	}
	for _, c := range cases {
		rows, cols, err := runAllRows(b, c.sql)
		if err != nil {
			if err.Error() != c.want {
				t.Errorf("%s: %v, want %q", c.sql, err, c.want)
			}
			continue
		}
		if got := strings.ToUpper(fmt.Sprint(rows[0][0])); got != strings.ToUpper(c.want) {
			t.Errorf("%s: got %q, want %q", c.sql, got, c.want)
		}
		if isUUID := cols[0].Kind == types.UUID; isUUID != c.uuid {
			t.Errorf("%s: type %+v, want uniqueidentifier %v", c.sql, cols[0], c.uuid)
		}
	}
}

func TestATextOrABinaryArmBesideAUniqueidentifierInAUnionIsReadAsOne(t *testing.T) {
	b := guidFuncBackend(t, true)
	cases := []struct {
		sql  string
		want []string
		err  string
	}{
		{"SELECT g FROM tg UNION ALL SELECT '11111111-2222-3333-4444-555555555555'", []string{"6F9619FF-8B86-D011-B42D-00C04FC964FF", "11111111-2222-3333-4444-555555555555"}, ""},
		{"SELECT '11111111-2222-3333-4444-555555555555' UNION ALL SELECT g FROM tg", []string{"11111111-2222-3333-4444-555555555555", "6F9619FF-8B86-D011-B42D-00C04FC964FF"}, ""},
		{"SELECT NULL UNION ALL SELECT g FROM tg", []string{"", "6F9619FF-8B86-D011-B42D-00C04FC964FF"}, ""},
		{"SELECT g FROM tg UNION ALL SELECT 0x01", []string{"6F9619FF-8B86-D011-B42D-00C04FC964FF", "00000001-0000-0000-0000-000000000000"}, ""},
		{"SELECT 0x01 UNION ALL SELECT g FROM tg", []string{"00000001-0000-0000-0000-000000000000", "6F9619FF-8B86-D011-B42D-00C04FC964FF"}, ""},
		{"SELECT g FROM tg UNION ALL SELECT 'abc'", nil, "Conversion failed when converting from a character string to uniqueidentifier."},
		{"SELECT s FROM tg UNION ALL SELECT g FROM tg", nil, "Conversion failed when converting from a character string to uniqueidentifier."},
		{"SELECT g FROM tg UNION ALL SELECT 'abc' WHERE 1 = 2", []string{"6F9619FF-8B86-D011-B42D-00C04FC964FF"}, ""},
	}
	for _, c := range cases {
		rows, cols, err := runAllRows(b, c.sql)
		if c.err != "" {
			if err == nil || err.Error() != c.err {
				t.Errorf("%s: got %v, want %q", c.sql, err, c.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if cols[0].Kind != types.UUID {
			t.Errorf("%s: type %+v, want uniqueidentifier", c.sql, cols[0])
		}
		for i, w := range c.want {
			got := ""
			if rows[i][0] != nil {
				got = strings.ToUpper(fmt.Sprint(rows[i][0]))
			}
			if got != w {
				t.Errorf("%s row %d: got %q, want %q", c.sql, i, got, w)
			}
		}
	}
}

func TestAUnionOfNULLAndAUniqueidentifierIsNullable(t *testing.T) {
	b := guidFuncBackend(t, true)
	_, cols, err := runAllRows(b, "SELECT NULL UNION ALL SELECT g FROM tg")
	if err != nil {
		t.Fatal(err)
	}
	if cols[0].Kind != types.UUID || !cols[0].Nullable {
		t.Errorf("column %+v, want a nullable uniqueidentifier", cols[0])
	}
}
