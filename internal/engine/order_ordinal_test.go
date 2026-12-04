// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func ordinalRowsText(rows [][]any) string {
	out := make([]string, len(rows))
	for i, r := range rows {
		cells := make([]string, len(r))
		for j, v := range r {
			cells[j] = fmt.Sprint(v)
		}
		out[i] = strings.Join(cells, "|")
	}
	return strings.Join(out, " ; ")
}

// An ORDER BY position is the select list's item at that position, whatever the item is: an expression with no alias, a window, a constant or a star; each answer is SQL Server 2022's for the same statement.
var orderOrdinalCases = []struct{ sql, want string }{
	{"SELECT CAST(n AS varchar(10)) FROM (VALUES (10), (9), (100)) v(n) ORDER BY 1", "10 ; 100 ; 9"},
	{"SELECT DISTINCT CAST(n AS varchar(10)) FROM (VALUES (10), (9), (100), (9)) v(n) ORDER BY 1", "10 ; 100 ; 9"},
	{"SELECT UPPER(s) FROM (VALUES ('b'), ('a'), ('c')) v(s) ORDER BY 1 DESC", "C ; B ; A"},
	{"SELECT DISTINCT UPPER(s) FROM (VALUES ('b'), ('a'), ('b')) v(s) ORDER BY 1", "A ; B"},
	{"SELECT s + 'z', n FROM (VALUES ('b', 1), ('a', 2), ('a', 1)) v(s, n) ORDER BY 1, 2 DESC", "az|2 ; az|1 ; bz|1"},
	{"SELECT * FROM (VALUES ('b'), ('a')) v(s) ORDER BY 1 DESC", "b ; a"},
	{"SELECT * FROM (VALUES ('b', 1), ('a', 2)) v(s, n) ORDER BY 2 DESC", "a|2 ; b|1"},
	{"SELECT 'k', s FROM (VALUES ('b'), ('a')) v(s) ORDER BY 1, 2", "k|a ; k|b"},
	{"SELECT TOP 2 s + 'z' FROM (VALUES ('a'), ('b'), ('c')) v(s) ORDER BY 1 DESC", "cz ; bz"},
	{"SELECT n + 1 FROM (VALUES (3), (1), (2)) v(n) ORDER BY 1 OFFSET 1 ROWS", "3 ; 4"},
	{"SELECT v.s + 'z', w.y FROM (VALUES ('b'), ('a')) v(s) INNER JOIN (VALUES (2), (1)) w(y) ON 1 = 1 ORDER BY 1 DESC, 2", "bz|1 ; bz|2 ; az|1 ; az|2"},
	{"SELECT ROW_NUMBER() OVER (ORDER BY s DESC), s FROM (VALUES ('b'), ('a')) v(s) ORDER BY 1 DESC", "2|a ; 1|b"},
	{"SELECT UPPER(name) FROM users ORDER BY 1 DESC", "ALAN ; ADA"},
	{"SELECT id + 1, name FROM users ORDER BY 1 DESC", "3|alan ; 2|ada"},
	{"SELECT * FROM users ORDER BY 2 DESC", "2|alan ; 1|ada"},
	{"SELECT s, n FROM (VALUES ('b', 1), ('a', 2), ('a', 1)) v(s, n) ORDER BY 1, 2 DESC", "a|2 ; a|1 ; b|1"},
	{"SELECT n * 2 AS d, n FROM (VALUES (3), (1), (2)) v(n) ORDER BY 1 DESC", "6|3 ; 4|2 ; 2|1"},
	{"SELECT s, COUNT(*) + 1 FROM (VALUES ('a'), ('b'), ('a')) v(s) GROUP BY s ORDER BY 2 DESC, 1", "a|3 ; b|2"},
	{"SELECT UPPER(s), COUNT(*) FROM (VALUES ('a'), ('b'), ('a')) v(s) GROUP BY UPPER(s) ORDER BY 1 DESC", "B|1 ; A|2"},
	{"SELECT cash FROM (VALUES (3)) t(cash) UNION ALL SELECT petty FROM (VALUES (1)) u(petty) ORDER BY 1", "1 ; 3"},
	{"SELECT x + 1 FROM (VALUES (3)) v(x) UNION ALL SELECT x FROM (VALUES (1)) w(x) ORDER BY 1", "1 ; 4"},
	{"SELECT s, n FROM (VALUES ('a', 2)) v(s, n) UNION ALL SELECT t, m FROM (VALUES ('b', 1)) w(t, m) ORDER BY 2", "b|1 ; a|2"},
	{"SELECT 1 AS n UNION ALL SELECT 2 AS m ORDER BY 1 DESC", "2 ; 1"},
	{"SELECT 1 AS a, 2 AS b UNION ALL SELECT 4, 3 ORDER BY 2 DESC, 1", "4|3 ; 1|2"},
	{"SELECT x FROM (VALUES (3), (5)) v(x) UNION SELECT y FROM (VALUES (1), (5)) w(y) ORDER BY 1 DESC", "5 ; 3 ; 1"},
	{"SELECT x FROM (VALUES (3), (5)) v(x) EXCEPT SELECT y FROM (VALUES (1), (5)) w(y) ORDER BY 1", "3"},
	{"SELECT x FROM (VALUES (3), (5)) v(x) INTERSECT SELECT y FROM (VALUES (3), (5)) w(y) ORDER BY 1 DESC", "5 ; 3"},
	{"SELECT t.*, 'k' AS c FROM (VALUES ('b', 1), ('a', 2)) t(s, n) ORDER BY 2 DESC", "a|2|k ; b|1|k"},
	{"SELECT 'k' AS c, t.* FROM (VALUES ('b', 1), ('a', 2)) t(s, n) ORDER BY 3 DESC", "k|a|2 ; k|b|1"},
	{"SELECT 1 AS n UNION ALL SELECT 2 AS m ORDER BY n DESC", "2 ; 1"},
	{"SELECT n FROM (SELECT 1 AS n UNION ALL SELECT 2 AS m) d ORDER BY 1 DESC", "2 ; 1"},
	{"SELECT * FROM (SELECT 1 AS n UNION ALL SELECT 2 AS m) d ORDER BY 1 DESC", "2 ; 1"},
	{"SELECT x FROM (VALUES (3)) v(x) UNION ALL SELECT x FROM (VALUES (1)) w(x) ORDER BY 1", "1 ; 3"},
	{"SELECT TOP 1 x FROM (VALUES (3), (5)) v(x) UNION ALL SELECT y FROM (VALUES (1)) w(y) ORDER BY 1 DESC", "3 ; 1"},
	{"SELECT x FROM (VALUES (3), (5)) v(x) UNION ALL SELECT y FROM (VALUES (1)) w(y) ORDER BY 1 OFFSET 1 ROWS", "3 ; 5"},
}

func TestAnOrderByPositionNamesTheItemAtThatPosition(t *testing.T) {
	for _, c := range orderOrdinalCases {
		rs, err := queryText(c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := ordinalRowsText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAnOrderByPositionPastTheSelectListIsMsg108(t *testing.T) {
	cases := []struct {
		sql string
		pos int
	}{
		{"SELECT s FROM (VALUES ('b'), ('a')) v(s) ORDER BY 2", 2},
		{"SELECT s FROM (VALUES ('b'), ('a')) v(s) ORDER BY 5", 5},
		{"SELECT s FROM (VALUES ('b'), ('a')) v(s) ORDER BY 0", 0},
		{"SELECT s + 'z' FROM (VALUES ('b'), ('a')) v(s) ORDER BY 2", 2},
		{"SELECT * FROM (VALUES ('b'), ('a')) v(s) ORDER BY 2", 2},
		{"SELECT DISTINCT s FROM (VALUES ('b'), ('a')) v(s) ORDER BY 2", 2},
		{"SELECT 1 AS n UNION ALL SELECT 2 AS m ORDER BY 3", 3},
		{"SELECT s FROM (VALUES ('b'), ('a')) v(s) UNION ALL SELECT 'c' ORDER BY 2", 2},
		{"SELECT s, COUNT(*) FROM (VALUES ('b'), ('a'), ('a')) v(s) GROUP BY s ORDER BY 3", 3},
		{"SELECT COUNT(*) FROM (VALUES ('b'), ('a'), ('a')) v(s) ORDER BY 2", 2},
	}
	for _, c := range cases {
		_, err := runToError(c.sql)
		var num interface{ SQLNumber() int }
		if err == nil || !errors.As(err, &num) || num.SQLNumber() != 108 {
			t.Errorf("%s: error %v, want Msg 108", c.sql, err)
			continue
		}
		want := fmt.Sprintf("The ORDER BY position number %d is out of range of the number of items in the select list.", c.pos)
		if err.Error() != want {
			t.Errorf("%s: message %q, want %q", c.sql, err.Error(), want)
		}
	}
}
