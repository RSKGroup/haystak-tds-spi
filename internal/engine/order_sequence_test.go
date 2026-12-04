// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

// SQL Server sends every error of an ORDER BY term it binds, in the order the terms are written, and a second kind of message after them: over a UNION, INTERSECT or EXCEPT each term that is not a select-list name or a position in range is followed by Msg 104, and under SELECT DISTINCT a term outside the select list adds Msg 145 at the end. A constant expression (Msg 408) is raised only when no term before it failed and then ends the list, and a column outside the GROUP BY (Msg 8127) is raised only while no term before it failed. Each sequence below is SQL Server 2022's, "number text" with "|" between the errors.

var orderSetCases = []struct{ sql, want string }{
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY W.g", "a ; b"},
	{"SELECT g AS a FROM W UNION SELECT g FROM W ORDER BY a", "a ; b"},
	{"SELECT DISTINCT UPPER(g) FROM W ORDER BY UPPER(g)", "A ; B"},
	{"SELECT DISTINCT UPPER(g) AS u FROM W ORDER BY u", "A ; B"},
	{"SELECT DISTINCT UPPER(g) AS u FROM W ORDER BY UPPER(g)", "A ; B"},
	{"SELECT DISTINCT g FROM W ORDER BY g", "a ; b"},
	{"SELECT DISTINCT g FROM W ORDER BY W.g", "a ; b"},
	{"SELECT DISTINCT g AS a FROM W ORDER BY g", "a ; b"},
	{"SELECT DISTINCT g AS a FROM W ORDER BY a", "a ; b"},
	{"SELECT DISTINCT g, x FROM W ORDER BY x", "b|NULL ; b|5 ; a|10 ; b|15 ; a|20 ; a|40"},
	{"SELECT DISTINCT g, x + 1 FROM W ORDER BY x + 1", "b|NULL ; b|6 ; a|11 ; b|16 ; a|21 ; a|41"},
	{"SELECT DISTINCT g, x + 1 FROM W ORDER BY 2", "b|NULL ; b|6 ; a|11 ; b|16 ; a|21 ; a|41"},
	{"SELECT DISTINCT * FROM W ORDER BY id", "1|a|10|1.10|2026-03-01 ; 2|a|20|2.25|2026-03-05 ; 3|a|20|NULL|2026-03-03 ; 4|a|40|4.00|NULL ; 5|b|5|0.05|2026-03-09 ; 6|b|NULL|6.50|2026-03-02 ; 7|b|15|7.75|2026-03-04"},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY g DESC", "b ; a"},
	{"SELECT g, x FROM W UNION SELECT g, x FROM W ORDER BY 2 DESC, 1", "a|40 ; a|20 ; b|15 ; a|10 ; b|5 ; b|NULL"},
	{"SELECT g AS a FROM W UNION SELECT g FROM W ORDER BY 1 DESC", "b ; a"},
	{"SELECT DISTINCT g, x FROM W ORDER BY 2 DESC, g", "a|40 ; a|20 ; b|15 ; a|10 ; b|5 ; b|NULL"},
	{"SELECT DISTINCT g FROM W ORDER BY 1 DESC", "b ; a"},
	{"SELECT DISTINCT * FROM W ORDER BY id", "1|a|10|1.10|2026-03-01 ; 2|a|20|2.25|2026-03-05 ; 3|a|20|NULL|2026-03-03 ; 4|a|40|4.00|NULL ; 5|b|5|0.05|2026-03-09 ; 6|b|NULL|6.50|2026-03-02 ; 7|b|15|7.75|2026-03-04"},
	{"SELECT DISTINCT * FROM W ORDER BY id DESC", "7|b|15|7.75|2026-03-04 ; 6|b|NULL|6.50|2026-03-02 ; 5|b|5|0.05|2026-03-09 ; 4|a|40|4.00|NULL ; 3|a|20|NULL|2026-03-03 ; 2|a|20|2.25|2026-03-05 ; 1|a|10|1.10|2026-03-01"},
}

var orderErrorSequences = []struct{ sql, want string }{
	{"SELECT id FROM W ORDER BY nosuch1, nosuch2", "207 Invalid column name 'nosuch1'.|207 Invalid column name 'nosuch2'."},
	{"SELECT id FROM W ORDER BY 5, 6", "108 The ORDER BY position number 5 is out of range of the number of items in the select list.|108 The ORDER BY position number 6 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 5, nosuch, 6", "108 The ORDER BY position number 5 is out of range of the number of items in the select list.|207 Invalid column name 'nosuch'.|108 The ORDER BY position number 6 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY nosuch, 5, nosuch2", "207 Invalid column name 'nosuch'.|108 The ORDER BY position number 5 is out of range of the number of items in the select list.|207 Invalid column name 'nosuch2'."},
	{"SELECT id FROM W ORDER BY 0, 1 + 1", "108 The ORDER BY position number 0 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 1 + 1, 0", "408 A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT id FROM W ORDER BY 0, 1 + 1, nosuch", "108 The ORDER BY position number 0 is out of range of the number of items in the select list.|207 Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY nosuch, 1 + 1, 0", "207 Invalid column name 'nosuch'.|108 The ORDER BY position number 0 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY nosuch + 1, nosuch2 + 1", "207 Invalid column name 'nosuch'.|207 Invalid column name 'nosuch2'."},
	{"SELECT id FROM W ORDER BY nosuch + 1, 5", "207 Invalid column name 'nosuch'.|108 The ORDER BY position number 5 is out of range of the number of items in the select list."},
	{"SELECT id FROM W ORDER BY 5, nosuch + 1", "108 The ORDER BY position number 5 is out of range of the number of items in the select list.|207 Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY 1 / 0, nosuch", "207 Invalid column name 'nosuch'."},
	{"SELECT id FROM W ORDER BY nosuch, 1 / 0", "207 Invalid column name 'nosuch'."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY x, id", "8127 Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY x, 9", "8127 Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause.|108 The ORDER BY position number 9 is out of range of the number of items in the select list."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY 9, x", "108 The ORDER BY position number 9 is out of range of the number of items in the select list."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY x, nosuch", "8127 Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause.|207 Invalid column name 'nosuch'."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY nosuch, x", "207 Invalid column name 'nosuch'."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY x, 1 + 1", "8127 Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY 1 + 1, x", "408 A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY g + 'x'", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY UPPER(g)", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY g, 9", "108 The ORDER BY position number 9 is out of range of the number of items in the select list.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY 9, g", "108 The ORDER BY position number 9 is out of range of the number of items in the select list.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY 9, 8", "108 The ORDER BY position number 9 is out of range of the number of items in the select list.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator.|108 The ORDER BY position number 8 is out of range of the number of items in the select list.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY nosuch, nosuch2", "207 Invalid column name 'nosuch'.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator.|207 Invalid column name 'nosuch2'.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY 1 + 1, 9", "408 A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY 9, 1 + 1", "108 The ORDER BY position number 9 is out of range of the number of items in the select list.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W UNION SELECT g AS a FROM W ORDER BY a", "207 Invalid column name 'a'.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g, x FROM W UNION SELECT g, x FROM W ORDER BY x + 1", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g, x FROM W UNION SELECT g, x FROM W ORDER BY -x", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g, x FROM W UNION SELECT g, x FROM W ORDER BY g, x + 1", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g, x FROM W UNION SELECT g, x FROM W ORDER BY CASE WHEN x > 5 THEN 1 ELSE 0 END", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT DISTINCT g FROM W ORDER BY id", "145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT DISTINCT g FROM W ORDER BY id, 9", "108 The ORDER BY position number 9 is out of range of the number of items in the select list.|145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT DISTINCT g FROM W ORDER BY 9, id", "108 The ORDER BY position number 9 is out of range of the number of items in the select list.|145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT DISTINCT g FROM W ORDER BY nosuch", "207 Invalid column name 'nosuch'.|145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT DISTINCT * FROM W ORDER BY nosuch", "207 Invalid column name 'nosuch'.|145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT DISTINCT g FROM W ORDER BY 1 + 1", "408 A constant expression was encountered in the ORDER BY list, position 1."},
	{"SELECT DISTINCT g FROM W ORDER BY g, 1 + 1", "408 A constant expression was encountered in the ORDER BY list, position 2."},
	{"SELECT DISTINCT g FROM W ORDER BY id, nosuch", "207 Invalid column name 'nosuch'.|145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT DISTINCT g FROM W ORDER BY nosuch, id", "207 Invalid column name 'nosuch'.|145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT DISTINCT g FROM W ORDER BY id, x", "145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT DISTINCT g FROM W ORDER BY 2", "108 The ORDER BY position number 2 is out of range of the number of items in the select list.|145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT DISTINCT g FROM W ORDER BY 0", "108 The ORDER BY position number 0 is out of range of the number of items in the select list.|145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT DISTINCT g FROM W ORDER BY -1", "108 The ORDER BY position number -1 is out of range of the number of items in the select list.|145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT DISTINCT TOP 2 g FROM W ORDER BY id", "145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."},
	{"SELECT TOP 2 g FROM W GROUP BY g ORDER BY id", "8127 Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g FROM W GROUP BY g ORDER BY id, x", "8127 Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY x + 1, id + 1", "8127 Column \"W.x\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY nosuch + 1, id + 1", "207 Invalid column name 'nosuch'."},
	{"SELECT g, COUNT(*) AS c FROM W GROUP BY g ORDER BY id + 1, nosuch + 1", "8127 Column \"W.id\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause.|207 Invalid column name 'nosuch'."},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY nosuch + 1", "207 Invalid column name 'nosuch'.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY g + nosuch", "207 Invalid column name 'nosuch'.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W INTERSECT SELECT g FROM W ORDER BY 5", "108 The ORDER BY position number 5 is out of range of the number of items in the select list.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W EXCEPT SELECT g FROM W ORDER BY nosuch", "207 Invalid column name 'nosuch'.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W UNION ALL SELECT g FROM W UNION SELECT g FROM W ORDER BY 3", "108 The ORDER BY position number 3 is out of range of the number of items in the select list.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W UNION ALL SELECT g FROM W UNION SELECT g FROM W ORDER BY 0, nosuch", "108 The ORDER BY position number 0 is out of range of the number of items in the select list.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator.|207 Invalid column name 'nosuch'.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
	{"SELECT g FROM W UNION SELECT g FROM W ORDER BY g, nosuch", "207 Invalid column name 'nosuch'.|104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."},
}

func errorSequence(err error) string {
	var out []string
	add := func(e error) {
		var num interface{ SQLNumber() int }
		n := 0
		if errors.As(e, &num) {
			n = num.SQLNumber()
		}
		out = append(out, strconv.Itoa(n)+" "+e.Error())
	}
	add(err)
	var more interface{ Following() []error }
	if errors.As(err, &more) {
		for _, f := range more.Following() {
			add(f)
		}
	}
	return strings.Join(out, "|")
}

func TestAnOrderByOverASetOrWithDistinctAnswersAsSQLServerDoesIt(t *testing.T) {
	for _, c := range orderSetCases {
		rows, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}

func TestAnOrderByWithSeveralErrorsSendsThemAllInSQLServersOrder(t *testing.T) {
	for _, c := range orderErrorSequences {
		_, err := runToError(strings.ReplaceAll(c.sql, "FROM W", "FROM "+windowFrameRows))
		if err == nil {
			t.Errorf("%s: no error, want %s", c.sql, c.want)
			continue
		}
		if got := errorSequence(err); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
