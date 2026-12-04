// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestOrderByOfAUnion: the ORDER BY of a UNION: an output name or a source column of an output item sorts, an expression is Msg 207 then 104, as SQL Server 2022 answers it.
func TestOrderByOfAUnion(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT 1 AS a UNION ALL SELECT 2 ORDER BY a + 1", "", []string{"207 Invalid column name 'a'.", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT 1 AS a, 2 AS b UNION ALL SELECT 2, 3 ORDER BY a + b", "", []string{"207 Invalid column name 'a'.", "207 Invalid column name 'b'.", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT 1 AS a, 2 AS b UNION ALL SELECT 2, 3 ORDER BY a + a", "", []string{"207 Invalid column name 'a'.", "207 Invalid column name 'a'.", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT 1 AS a UNION ALL SELECT 2 ORDER BY nosuch + 1", "", []string{"207 Invalid column name 'nosuch'.", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT 1 AS a UNION ALL SELECT 2 ORDER BY UPPER(a)", "", []string{"207 Invalid column name 'a'.", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT 1 AS a UNION ALL SELECT 2 ORDER BY 1 + 1", "", []string{"408 A constant expression was encountered in the ORDER BY list, position 1."}},
		{"SELECT g FROM T UNION SELECT g FROM T ORDER BY id", "", []string{"104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT g AS a FROM T UNION SELECT g FROM T ORDER BY g", "a ; b", nil},
		{"SELECT g AS a FROM T UNION SELECT g FROM T ORDER BY a", "a ; b", nil},
		{"SELECT g AS a FROM T UNION SELECT g FROM T ORDER BY T.g", "a ; b", nil},
		{"SELECT g AS a FROM T UNION SELECT g FROM T ORDER BY T.id", "", []string{"104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT g FROM T UNION SELECT g FROM T ORDER BY T.g", "a ; b", nil},
		{"SELECT g FROM T UNION SELECT g FROM T ORDER BY x", "", []string{"104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT g, x FROM T UNION SELECT g, x FROM T ORDER BY id", "", []string{"104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT g, x FROM T UNION SELECT g, x FROM T ORDER BY id, x", "", []string{"104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT g, x FROM T UNION SELECT g, id FROM T ORDER BY id", "", []string{"104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT g, id AS x FROM T UNION SELECT g, x FROM T ORDER BY id", "b|NULL ; a|1 ; a|2 ; a|3 ; a|4 ; b|5 ; b|6 ; b|7 ; a|10 ; b|15 ; a|20 ; a|40", nil},
		{"SELECT g AS id FROM T UNION SELECT g FROM T ORDER BY id", "a ; b", nil},
		{"SELECT * FROM T UNION SELECT * FROM T ORDER BY id", "1|a|10 ; 2|a|20 ; 3|a|20 ; 4|a|40 ; 5|b|5 ; 6|b|NULL ; 7|b|15", nil},
		{"SELECT * FROM T UNION SELECT * FROM T ORDER BY T.id", "1|a|10 ; 2|a|20 ; 3|a|20 ; 4|a|40 ; 5|b|5 ; 6|b|NULL ; 7|b|15", nil},
		{"SELECT id FROM T UNION SELECT id FROM T ORDER BY id + 1", "", []string{"104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT g FROM T UNION SELECT g FROM T ORDER BY nosuch.g", "", []string{"4104 The multi-part identifier \"nosuch.g\" could not be bound.", "104 ORDER BY items must appear in the select list if the statement contains a UNION, INTERSECT or EXCEPT operator."}},
		{"SELECT DISTINCT g FROM T ORDER BY UPPER(g)", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT g FROM T ORDER BY x + 1", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT g FROM T ORDER BY id", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT g FROM T ORDER BY g, id", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT g FROM T ORDER BY UPPER(g), id", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT g FROM T ORDER BY UPPER(g), g", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT g FROM T ORDER BY g + 'a'", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT UPPER(g) AS u FROM T ORDER BY UPPER(g)", "A ; B", nil},
		{"SELECT DISTINCT UPPER(g) AS u FROM T ORDER BY u", "A ; B", nil},
		{"SELECT DISTINCT g FROM T ORDER BY nosuch", "", []string{"207 Invalid column name 'nosuch'.", "145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT g, x FROM T ORDER BY x + 1", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT g, x FROM T ORDER BY g + 'a', x", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT g AS a FROM T ORDER BY g", "a ; b", nil},
		{"SELECT DISTINCT g AS a FROM T ORDER BY a + 'a'", "", []string{"207 Invalid column name 'a'.", "145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT TOP 3 g FROM T ORDER BY x", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT * FROM T ORDER BY id", "1|a|10 ; 2|a|20 ; 3|a|20 ; 4|a|40 ; 5|b|5 ; 6|b|NULL ; 7|b|15", nil},
		{"SELECT DISTINCT * FROM T ORDER BY id + 1", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
		{"SELECT DISTINCT g FROM T ORDER BY id OFFSET 0 ROWS", "", []string{"145 ORDER BY items must appear in the select list if SELECT DISTINCT is specified."}},
	})
}
