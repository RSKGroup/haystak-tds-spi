// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestOrderListRules: an ORDER BY list: a term that sorts by what an earlier one sorts by is Msg 169, a window or sub-select is not, as SQL Server 2022 answers it.
func TestOrderListRules(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT id FROM T ORDER BY id, 1", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id FROM T ORDER BY id, T.id", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id FROM T ORDER BY T.id, id", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id AS a FROM T ORDER BY a, id", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id AS a FROM T ORDER BY a, 1", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id FROM T ORDER BY id + 1, id + 1", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id FROM T ORDER BY id, g, id", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id, id FROM T ORDER BY 1, 2", "1|1 ; 2|2 ; 3|3 ; 4|4 ; 5|5 ; 6|6 ; 7|7", nil},
		{"SELECT id, id AS b FROM T ORDER BY 1, 2", "1|1 ; 2|2 ; 3|3 ; 4|4 ; 5|5 ; 6|6 ; 7|7", nil},
		{"SELECT id, g FROM T ORDER BY id ASC, id DESC", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT * FROM T ORDER BY id, 1", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT * FROM T ORDER BY 1, id", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT g, COUNT(*) AS c FROM T GROUP BY g ORDER BY g, g", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT g, COUNT(*) AS c FROM T GROUP BY g ORDER BY c, c", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT g, COUNT(*) AS c FROM T GROUP BY g ORDER BY 2, c", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id FROM T ORDER BY id, nosuch, id", "", []string{"207 Invalid column name 'nosuch'.", "169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id FROM T ORDER BY id, id, nosuch", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique.", "207 Invalid column name 'nosuch'."}},
		{"SELECT id FROM T ORDER BY 5, 5", "", []string{"108 The ORDER BY position number 5 is out of range of the number of items in the select list.", "108 The ORDER BY position number 5 is out of range of the number of items in the select list.", "169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id FROM T ORDER BY ID, id", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id FROM T ORDER BY id OFFSET 0 ROWS", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT id FROM T UNION SELECT id FROM T ORDER BY id, id", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id FROM T UNION SELECT id FROM T ORDER BY 1, id", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT DISTINCT id FROM T ORDER BY id, id", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY id, id) FROM T", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT SUM(x) OVER (ORDER BY id, 1) FROM T", "", []string{"5308 Windowed functions, aggregates and NEXT VALUE FOR functions do not support integer indices as ORDER BY clause expressions."}},
		{"SELECT id FROM T ORDER BY (SELECT 1), (SELECT 1)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT id FROM T ORDER BY x, x + 0", "6 ; 5 ; 1 ; 7 ; 2 ; 3 ; 4", nil},
		{"SELECT id FROM T ORDER BY RAND(), RAND()", "", []string{"169 A column has been specified more than once in the order by list. Columns in the order by list must be unique."}},
		{"SELECT id FROM T ORDER BY RAND()", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT id FROM T ORDER BY RAND() DESC", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT id FROM T ORDER BY RAND(1)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT id FROM T ORDER BY ABS(RAND() - 2)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT id FROM T ORDER BY GETDATE()", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT TOP 3 id FROM T ORDER BY RAND(), id DESC", "7 ; 6 ; 5", nil},
	})
}
