// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
)

const subSelectT = "(VALUES (1,'a',10),(2,'a',20),(3,'a',20),(4,'a',40),(5,'b',5),(6,'b',NULL),(7,'b',15)) AS T(id,g,x)"

func subSelectSQL(sql string) string {
	return strings.NewReplacer("FROM W", "FROM "+windowFrameRows, "JOIN W", "JOIN "+windowFrameRows, "FROM T", "FROM "+subSelectT, "JOIN T", "JOIN "+subSelectT).Replace(sql)
}

// A parenthesized value or a scalar sub-select may begin a comparison; every answer below is SQL Server 2022's.

var subSelectAnswers = []struct{ sql, want string }{
	{"SELECT id FROM W WHERE (x + 1) > 10", "1 ; 2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE (x) > 10", "2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE ((x)) > 10", "2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE (x + 1) * 2 > 40", "2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE (x) IN (10, 20)", "1 ; 2 ; 3"},
	{"SELECT id FROM W WHERE (x) BETWEEN 10 AND 20", "1 ; 2 ; 3 ; 7"},
	{"SELECT id FROM W WHERE (x) IS NULL", "6"},
	{"SELECT id FROM W WHERE (g) LIKE 'a%'", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM W) = 40", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE (SELECT MAX(T.x) FROM T) = 40", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE (SELECT MAX(dt) FROM W) = '2026-03-09'", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE 40 = (SELECT MAX(x) FROM W)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE (SELECT COUNT(*) FROM T WHERE T.g = W.g) > 3", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE (SELECT COUNT(*) FROM T WHERE T.g = W.g) + 1 > 4", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE (SELECT T.x FROM T WHERE T.id = W.id) = W.x", "1 ; 2 ; 3 ; 4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T WHERE T.g = W.g) = W.x", "4 ; 7"},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T) IN (40, 41)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T) BETWEEN 1 AND 50", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T) IS NULL", ""},
	{"SELECT id FROM W WHERE (SELECT MAX(g) FROM T) LIKE 'b%'", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T) + 1 = 41", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE ((SELECT MAX(x) FROM T) = 40)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE ((SELECT MAX(x) FROM T) = 40 OR id = 1)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE NOT (SELECT MAX(x) FROM T) = 40", ""},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T) = 40 AND id > 5", "6 ; 7"},
	{"SELECT id FROM W WHERE (SELECT 1) = 1", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T) NOT IN (40, 41)", ""},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T WHERE T.g = W.g) > 15", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE (SELECT x FROM T WHERE id = 99) IS NULL", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE (SELECT NULL) IS NULL", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE (SELECT NULL) = 1", ""},
	{"SELECT g FROM W GROUP BY g HAVING (SELECT COUNT(*) FROM T) = 7", "a ; b"},
	{"SELECT g, COUNT(*) FROM W GROUP BY g HAVING (COUNT(*)) > 3", "a|4"},
	{"SELECT g, COUNT(*) FROM W GROUP BY g HAVING (COUNT(*) + 1) > 4", "a|4"},
	{"SELECT g, COUNT(*) FROM W GROUP BY g HAVING (SELECT MAX(x) FROM T) = COUNT(*) + 36", "a|4"},
	{"SELECT id FROM W WHERE (g) COLLATE Latin1_General_CS_AS = 'a'", "1 ; 2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE (x) NOT IN (10, 20)", "4 ; 5 ; 7"},
	{"SELECT id FROM W WHERE (g) NOT LIKE 'a%'", "5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE (x) NOT BETWEEN 10 AND 20", "4 ; 5"},
	{"SELECT id FROM W WHERE (x) IS NOT NULL AND (x) > 10", "2 ; 3 ; 4 ; 7"},
	{"SELECT id FROM W WHERE (x) * 2 > 40", "4"},
	{"SELECT id FROM W WHERE (x) % 3 = 1", "1 ; 4"},
	{"SELECT id FROM W WHERE (x) = 10 OR (x) = 20", "1 ; 2 ; 3"},
	{"SELECT id FROM W WHERE NOT (x) > 10", "1 ; 5"},
	{"SELECT id FROM W WHERE NOT ((x) > 10)", "1 ; 5"},
	{"SELECT id FROM W WHERE (x > 10) AND (g = 'a')", "2 ; 3 ; 4"},
	{"SELECT id FROM W WHERE (x > 10 AND g = 'a') OR id = 5", "2 ; 3 ; 4 ; 5"},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T) = (SELECT MAX(x) FROM T)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
	{"SELECT id FROM W WHERE (x + 1) = (SELECT MAX(x) FROM T) - 1", ""},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T) = 40 OR (SELECT MIN(x) FROM T) = 5", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7"},
}

func TestAParenthesizedValueOrASubSelectBeginsAComparison(t *testing.T) {
	for _, c := range subSelectAnswers {
		rows, err := runToError(subSelectSQL(c.sql))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := sortedRows(rowText(rows)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestASubSelectInOrderByOrdersTheRows(t *testing.T) {
	rows, err := runToError(subSelectSQL("SELECT W.id FROM W ORDER BY (SELECT W.id * -1)"))
	if err != nil {
		t.Fatal(err)
	}
	if got := rowText(rows); got != "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1" {
		t.Errorf("got %s, want 7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1", got)
	}
}

var subSelectSyntaxErrors = []struct{ sql, want string }{
	{"SELECT id FROM W WHERE (x > 5", "102 Incorrect syntax near '5'."},
	{"SELECT id FROM W WHERE (x +) > 1", "102 Incorrect syntax near ')'."},
	{"SELECT id FROM W WHERE (x > ) AND id = 1", "102 Incorrect syntax near ')'."},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T > 1", "102 Incorrect syntax near '>'."},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T) >", "102 Incorrect syntax near '>'."},
	{"SELECT id FROM W WHERE (SELECT MAX(x) FROM T) 5", "102 Incorrect syntax near '5'."},
	{"SELECT id FROM W WHERE (x) >", "102 Incorrect syntax near '>'."},
	{"SELECT id FROM W WHERE ()", "102 Incorrect syntax near ')'."},
	{"SELECT id FROM W WHERE (x = 1) = 1", "102 Incorrect syntax near '='."},
	{"SELECT id FROM W WHERE (x > 5) > 1", "102 Incorrect syntax near '>'."},
	{"SELECT id FROM W WHERE (x = 1 OR id = 2) AND (x = 2", "102 Incorrect syntax near '2'."},
}

func TestASyntaxErrorAroundAParenthesizedValueStopsWhereSQLServerStops(t *testing.T) {
	for _, c := range subSelectSyntaxErrors {
		_, err := runToError(subSelectSQL(c.sql))
		if err == nil {
			t.Errorf("%s: no error, want %s", c.sql, c.want)
			continue
		}
		if got := errorSequence(err); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
