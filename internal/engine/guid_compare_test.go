// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

func TestAUniqueidentifierComparedWithANumberOrADateIsError206BeforeAnyRow(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT id FROM tg WHERE g = 1", "Operand type clash: uniqueidentifier is incompatible with tinyint"},
		{"SELECT id FROM tg WHERE g = id", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT id FROM tg WHERE id = g", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT id FROM tg WHERE g <> 1.5", "Operand type clash: uniqueidentifier is incompatible with numeric"},
		{"SELECT id FROM tg WHERE g < CAST(1 AS bigint)", "Operand type clash: uniqueidentifier is incompatible with bigint"},
		{"SELECT id FROM tg WHERE g >= CAST(1 AS float)", "Operand type clash: uniqueidentifier is incompatible with float"},
		{"SELECT id FROM tg WHERE g = CAST(1 AS bit)", "Operand type clash: uniqueidentifier is incompatible with bit"},
		{"SELECT id FROM tg WHERE g = CAST(1 AS money)", "Operand type clash: uniqueidentifier is incompatible with money"},
		{"SELECT id FROM tg WHERE g = CAST('2026-03-06' AS date)", "Operand type clash: date is incompatible with uniqueidentifier"},
		{"SELECT id FROM tg WHERE g = CAST('10:00' AS time)", "Operand type clash: time is incompatible with uniqueidentifier"},
		{"SELECT id FROM tg WHERE g = CAST('2026-03-06' AS datetime)", "Operand type clash: uniqueidentifier is incompatible with datetime"},
		{"SELECT id FROM tg WHERE g = CAST('2026-03-06' AS datetime2)", "Operand type clash: datetime2 is incompatible with uniqueidentifier"},
		{"SELECT id FROM tg WHERE g = CAST('2026-03-06' AS datetimeoffset)", "Operand type clash: datetimeoffset is incompatible with uniqueidentifier"},
		{"SELECT id FROM tg WHERE g IN (g, 1)", "Operand type clash: uniqueidentifier is incompatible with tinyint"},
		{"SELECT id FROM tg WHERE g IN (1, 2)", "Operand type clash: uniqueidentifier is incompatible with tinyint"},
		{"SELECT id FROM tg WHERE g NOT IN (1, 2)", "Operand type clash: uniqueidentifier is incompatible with tinyint"},
		{"SELECT id FROM tg WHERE g IN (300, 2)", "Operand type clash: uniqueidentifier is incompatible with tinyint"},
		{"SELECT id FROM tg WHERE g IN (2, 300)", "Operand type clash: uniqueidentifier is incompatible with smallint"},
		{"SELECT id FROM tg WHERE g IN (2, 70000)", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT id FROM tg WHERE g IN (2, 3000000000)", "Operand type clash: uniqueidentifier is incompatible with numeric"},
		{"SELECT id FROM tg WHERE g IN ('6F9619FF-8B86-D011-B42D-00C04FC964FF', 2)", "Operand type clash: uniqueidentifier is incompatible with tinyint"},
		{"SELECT id FROM tg WHERE g IN (id, g)", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT id FROM tg WHERE id IN (1, g)", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT id FROM tg WHERE g BETWEEN id AND g", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT id FROM tg WHERE id BETWEEN g AND g", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT id FROM tg WHERE NOT (g = 1)", "Operand type clash: uniqueidentifier is incompatible with tinyint"},
		{"SELECT id FROM tg WHERE id = 99 AND g = id", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT id FROM tg WHERE id = 99 OR g = id", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT CASE WHEN g = id THEN 1 ELSE 0 END FROM tg", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT a.id FROM tg a JOIN tg b ON a.g = b.id", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT g FROM tg GROUP BY g HAVING g = 1", "Operand type clash: uniqueidentifier is incompatible with tinyint"},
		{"SELECT id FROM tg WHERE COALESCE(g, '6F9619FF-8B86-D011-B42D-00C04FC964FF') = id", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT NULLIF(g, 1) FROM tg", "Operand type clash: uniqueidentifier is incompatible with tinyint"},
		{"SELECT NULLIF(id, g) FROM tg", "Operand type clash: uniqueidentifier is incompatible with int"},
		{"SELECT NULLIF(g, CAST('2026-03-06' AS date)) FROM tg", "Operand type clash: date is incompatible with uniqueidentifier"},
		{"SELECT NULLIF(CAST('2026-03-06' AS datetime), g) FROM tg", "Operand type clash: uniqueidentifier is incompatible with datetime"},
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

func TestATextABinaryOrNULLBesideAUniqueidentifierInAComparisonIsNotAClash(t *testing.T) {
	cases := []string{
		"SELECT id FROM tg WHERE g = s",
		"SELECT id FROM tg WHERE g = 0x01",
		"SELECT id FROM tg WHERE g = NULL",
		"SELECT id FROM tg WHERE g = CAST(NULL AS varchar(10))",
		"SELECT id FROM tg WHERE g IN (g, '6F9619FF-8B86-D011-B42D-00C04FC964FF')",
		"SELECT id FROM tg WHERE id IN (1, 2)",
		"SELECT id FROM tg WHERE g IN (NULL, '6F9619FF-8B86-D011-B42D-00C04FC964FF')",
		"SELECT id FROM tg WHERE g = CAST('6F9619FF-8B86-D011-B42D-00C04FC964FF' AS uniqueidentifier)",
		"SELECT id FROM tg WHERE g IS NULL",
		"SELECT NULLIF(g, 0x01) FROM tg",
	}
	b := guidFuncBackend(t, false)
	for _, sql := range cases {
		if _, _, err := runAllRows(b, sql); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
	}
	b = guidFuncBackend(t, true)
	for _, c := range []struct{ sql, want string }{
		{"SELECT id FROM tg WHERE g = s", "Conversion failed when converting from a character string to uniqueidentifier."},
		{"SELECT id FROM tg WHERE g = 'abc'", "Conversion failed when converting from a character string to uniqueidentifier."},
		{"SELECT NULLIF(g, 'abc') FROM tg", "Conversion failed when converting from a character string to uniqueidentifier."},
		{"SELECT NULLIF('abc', g) FROM tg", "Conversion failed when converting from a character string to uniqueidentifier."},
	} {
		if _, _, err := runAllRows(b, c.sql); err == nil || err.Error() != c.want {
			t.Errorf("%s: got %v, want %q", c.sql, err, c.want)
		}
	}
	for _, c := range []struct {
		sql  string
		rows int
		want any
	}{
		{"SELECT id FROM tg WHERE g = '6f9619ff-8b86-d011-b42d-00c04fc964ff'", 1, int64(1)},
		{"SELECT id FROM tg WHERE id = 99 AND g = 'abc'", 0, nil},
		{"SELECT NULLIF(g, '6f9619ff-8b86-d011-b42d-00c04fc964ff') FROM tg", 1, nil},
		{"SELECT NULLIF(g, '11111111-2222-3333-4444-555555555555') FROM tg", 1, "6F9619FF-8B86-D011-B42D-00C04FC964FF"},
	} {
		rows, _, err := runAllRows(b, c.sql)
		if err != nil || len(rows) != c.rows {
			t.Errorf("%s: %d rows, %v, want %d", c.sql, len(rows), err, c.rows)
			continue
		}
		if len(rows) == 1 && rows[0][0] != c.want {
			t.Errorf("%s: %v, want %v", c.sql, rows[0][0], c.want)
		}
	}
}
