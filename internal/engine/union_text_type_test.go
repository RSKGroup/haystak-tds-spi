// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
)

// The column of a set operation over texts is as wide as the widest of its arms, a text literal counting by its own length and a bare NULL by nothing, in a statement and in a scalar sub-select alike; every type below is SQL Server 2022's for the same statement.

var unionTextTypes = []struct{ sql, want string }{
	{"SELECT CAST(W.g AS varchar(3)) AS u FROM W UNION SELECT 'abcdefg'", "varchar(7)"},
	{"SELECT 'abcdefg' AS u UNION SELECT CAST(W.g AS varchar(3)) FROM W", "varchar(7)"},
	{"SELECT 'ab' AS u UNION SELECT 'abc'", "varchar(3)"},
	{"SELECT CAST('a' AS varchar(3)) AS u UNION ALL SELECT 'abcdefgh'", "varchar(8)"},
	{"SELECT 'a' AS u UNION SELECT 'bbb' UNION SELECT 'cc'", "varchar(3)"},
	{"SELECT 'a' AS u UNION ALL SELECT 'bbbbb' UNION ALL SELECT 'cc'", "varchar(5)"},
	{"SELECT 'abc' AS u EXCEPT SELECT 'a'", "varchar(3)"},
	{"SELECT 'a' AS u INTERSECT SELECT 'bbb'", "varchar(3)"},
	{"SELECT CAST('a' AS varchar(3)) AS u UNION SELECT NULL", "varchar(3)"},
	{"SELECT NULL AS u UNION SELECT 'abc'", "varchar(3)"},
	{"SELECT NULL AS u UNION SELECT NULL UNION SELECT 'abc'", "varchar(3)"},
	{"SELECT CAST('a' AS varchar(3)) AS u, 1 AS n UNION SELECT 'abcdefg', 2", "varchar(7) int"},
	{"SELECT CAST('abcdefg' AS varchar(9)) AS u UNION SELECT 'ab'", "varchar(9)"},
	{"SELECT '' AS u UNION SELECT 'a'", "varchar(1)"},
	{"SELECT 'it''s' AS u UNION SELECT 'a'", "varchar(4)"},
	{"SELECT 'a' AS u UNION SELECT CAST('abcdefg' AS varchar(9)) UNION SELECT 'abcd'", "varchar(9)"},
	{"SELECT 1 AS u UNION SELECT 2.5", "decimal(2,1)"},
	{"SELECT W.id, (SELECT CAST(W.g AS varchar(3)) UNION SELECT 'abcdefg') AS u FROM W", "int varchar(7)"},
	{"SELECT W.id, (SELECT 'abcdefg' UNION SELECT CAST(W.g AS varchar(3))) AS u FROM W", "int varchar(7)"},
	{"SELECT W.id, (SELECT CAST(W.g AS varchar(3)) UNION ALL SELECT 'abcdefg') AS u FROM W", "int varchar(7)"},
	{"SELECT W.id, (SELECT CAST(W.g AS varchar(3)) UNION SELECT 'abcdefg' UNION SELECT 'xy') AS u FROM W", "int varchar(7)"},
	{"SELECT W.id, (SELECT 'ab' UNION SELECT 'abc') AS u FROM W", "int varchar(3)"},
	{"SELECT W.id, (SELECT CAST(W.g AS varchar(3)) UNION SELECT NULL) AS u FROM W", "int varchar(3)"},
	{"SELECT W.id, (SELECT NULL UNION SELECT CAST(W.g AS varchar(5))) AS u FROM W", "int varchar(5)"},
	{"SELECT W.id, (SELECT (SELECT CAST(W.g AS varchar(3)) UNION SELECT 'abcdefg')) AS u FROM W", "int varchar(7)"},
	{"SELECT W.id, (SELECT TOP 1 CAST(T.g AS varchar(3)) FROM T WHERE T.id = W.id UNION SELECT 'abcdefg') AS u FROM W", "int varchar(7)"},
	{"SELECT W.id, (SELECT CAST(W.g AS varchar(3)) EXCEPT SELECT 'abcdefg') AS u FROM W", "int varchar(7)"},
	{"SELECT W.id, (SELECT CAST(W.g AS varchar(3)) INTERSECT SELECT 'abcdefg') AS u FROM W", "int varchar(7)"},
	{"SELECT W.id, (SELECT W.id UNION SELECT 1.5) AS u FROM W", "int decimal(11,1)"},
}

func TestTheColumnOfASetOperationOverTextsIsAsWideAsItsWidestArm(t *testing.T) {
	for _, c := range unionTextTypes {
		cols, err := runTyped(subSelectSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		var got []string
		for _, col := range cols {
			got = append(got, sqlTypeText(col.Type))
		}
		if text := strings.Join(got, " "); text != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, text, c.want)
		}
	}
}
