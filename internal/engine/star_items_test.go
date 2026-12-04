// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestStarBesideItems: a bare star beside other select items, as SQL Server 2022 answers it.
func TestStarBesideItems(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT *, 1 AS one FROM T WHERE id < 3", "1|a|10|1 ; 2|a|20|1", nil},
		{"SELECT 1 AS one, * FROM T WHERE id < 3", "1|1|a|10 ; 1|2|a|20", nil},
		{"SELECT id, * FROM T WHERE id < 3", "1|1|a|10 ; 2|2|a|20", nil},
		{"SELECT *, * FROM T WHERE id < 3", "1|a|10|1|a|10 ; 2|a|20|2|a|20", nil},
		{"SELECT *, id FROM T WHERE id < 3", "1|a|10|1 ; 2|a|20|2", nil},
		{"SELECT *, T.* FROM T WHERE id < 3", "1|a|10|1|a|10 ; 2|a|20|2|a|20", nil},
		{"SELECT T.*, * FROM T WHERE id < 3", "1|a|10|1|a|10 ; 2|a|20|2|a|20", nil},
		{"SELECT *, id + 1 AS n FROM T ORDER BY id DESC", "7|b|15|8 ; 6|b|NULL|7 ; 5|b|5|6 ; 4|a|40|5 ; 3|a|20|4 ; 2|a|20|3 ; 1|a|10|2", nil},
		{"SELECT TOP 2 *, 1 AS one FROM T", "1|a|10|1 ; 2|a|20|1", nil},
		{"SELECT DISTINCT *, 1 AS one FROM T WHERE id < 3", "1|a|10|1 ; 2|a|20|1", nil},
		{"SELECT *, COUNT(*) FROM T", "", []string{"8120 Column 'T.id' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."}},
		{"SELECT *, COUNT(*) FROM T GROUP BY id, g, x", "1|a|10|1 ; 2|a|20|1 ; 3|a|20|1 ; 4|a|40|1 ; 5|b|5|1 ; 6|b|NULL|1 ; 7|b|15|1", nil},
		{"SELECT *, 1 AS one FROM T a JOIN T b ON a.id = b.id WHERE a.id < 3", "1|a|10|1|a|10|1 ; 2|a|20|2|a|20|1", nil},
		{"SELECT a.*, * FROM T a JOIN T b ON a.id = b.id WHERE a.id < 3", "1|a|10|1|a|10|1|a|10 ; 2|a|20|2|a|20|2|a|20", nil},
		{"SELECT *, 1 FROM (SELECT id, g FROM T WHERE id < 3) d", "1|a|1 ; 2|a|1", nil},
		{"SELECT * FROM T GROUP BY id, g, x", "1|a|10 ; 2|a|20 ; 3|a|20 ; 4|a|40 ; 5|b|5 ; 6|b|NULL ; 7|b|15", nil},
		{"SELECT * FROM T GROUP BY id, g, x ORDER BY id DESC", "7|b|15 ; 6|b|NULL ; 5|b|5 ; 4|a|40 ; 3|a|20 ; 2|a|20 ; 1|a|10", nil},
		{"SELECT * FROM T GROUP BY id", "", []string{"8120 Column 'T.g' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."}},
		{"SELECT *, 1 AS one", "", []string{"263 Must specify table to select from."}},
		{"SELECT *, 1 AS one UNION SELECT 1, 2, 3, 4", "", []string{"263 Must specify table to select from."}},
		{"SELECT 1 AS one, *", "", []string{"263 Must specify table to select from."}},
		{"WITH c AS (SELECT 1 AS a, 2 AS b) SELECT *, a FROM c", "1|2|1", nil},
		{"WITH c AS (SELECT 1 AS a, 2 AS b) SELECT * FROM c GROUP BY a, b", "1|2", nil},
		{"SELECT * FROM (SELECT id, g FROM T) d GROUP BY id, g", "1|a ; 2|a ; 3|a ; 4|a ; 5|b ; 6|b ; 7|b", nil},
		{"SELECT x, * FROM T WHERE id IN (SELECT id FROM T WHERE id < 3)", "10|1|a|10 ; 20|2|a|20", nil},
		{"SELECT (SELECT 1) AS s, * FROM T WHERE id < 3", "1|1|a|10 ; 1|2|a|20", nil},
		{"SELECT *, 1 AS one FROM T WHERE EXISTS (SELECT *, 1 FROM T b WHERE b.id = T.id)", "1|a|10|1 ; 2|a|20|1 ; 3|a|20|1 ; 4|a|40|1 ; 5|b|5|1 ; 6|b|NULL|1 ; 7|b|15|1", nil},
		{"SELECT COUNT(*) AS c, * FROM T", "", []string{"8120 Column 'T.id' is invalid in the select list because it is not contained in either an aggregate function or the GROUP BY clause."}},
		{"SELECT *, ROW_NUMBER() OVER (ORDER BY id) AS rn FROM T WHERE id < 4", "1|a|10|1 ; 2|a|20|2 ; 3|a|20|3", nil},
		{"SELECT T.id, * FROM T", "1|1|a|10 ; 2|2|a|20 ; 3|3|a|20 ; 4|4|a|40 ; 5|5|b|5 ; 6|6|b|NULL ; 7|7|b|15", nil},
		{"SELECT *, FROM T", "", []string{"156 Incorrect syntax near the keyword 'FROM'."}},
		{"SELECT , * FROM T", "", []string{"102 Incorrect syntax near ','."}},
		{"SELECT * 1 FROM T", "", []string{"102 Incorrect syntax near '1'."}},
		{"SELECT *,, FROM T", "", []string{"102 Incorrect syntax near ','."}},
		{"SELECT x AS *, 1 FROM T", "", []string{"102 Incorrect syntax near '*'."}},
		{"SELECT * AS q FROM T", "", []string{"156 Incorrect syntax near the keyword 'AS'."}},
		{"SELECT x.* FROM T", "", []string{"107 The column prefix 'x' does not match with a table name or alias name used in the query."}},
		{"SELECT x.*, id FROM T", "", []string{"107 The column prefix 'x' does not match with a table name or alias name used in the query."}},
		{"SELECT id, x.* FROM T t", "", []string{"107 The column prefix 'x' does not match with a table name or alias name used in the query."}},
	})
}
