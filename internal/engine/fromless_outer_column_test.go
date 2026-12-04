// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A bare name in a sub-select with no FROM is a column of the enclosing query (1358).
func TestAFromlessSubSelectReadsAColumnOfTheEnclosingQuery(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT (SELECT x) FROM T", "10 ; 20 ; 20 ; 40 ; 5 ; NULL ; 15", nil},
		{"SELECT id, (SELECT x) AS v FROM T ORDER BY id", "1|10 ; 2|20 ; 3|20 ; 4|40 ; 5|5 ; 6|NULL ; 7|15", nil},
		{"SELECT (SELECT x + 1) FROM T", "11 ; 21 ; 21 ; 41 ; 6 ; NULL ; 16", nil},
		{"SELECT (SELECT g) FROM T", "a ; a ; a ; a ; b ; b ; b", nil},
		{"SELECT id, (SELECT x) + 1 FROM T", "1|11 ; 2|21 ; 3|21 ; 4|41 ; 5|6 ; 6|NULL ; 7|16", nil},
		{"SELECT id FROM T WHERE (SELECT x) > 10", "2 ; 3 ; 4 ; 7", nil},
		{"SELECT id FROM T WHERE x = (SELECT x)", "1 ; 2 ; 3 ; 4 ; 5 ; 7", nil},
		{"SELECT id FROM T ORDER BY (SELECT -x)", "6 ; 4 ; 2 ; 3 ; 7 ; 1 ; 5", nil},
		{"SELECT (SELECT T.x) FROM T", "10 ; 20 ; 20 ; 40 ; 5 ; NULL ; 15", nil},
		{"SELECT (SELECT nosuch) FROM T", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT (SELECT 1 AS a ORDER BY a) FROM T", "", []string{"1033 The ORDER BY clause is invalid in views, inline functions, derived tables, subqueries, and common table expressions, unless TOP, OFFSET or FOR XML is also specified."}},
		{"SELECT (SELECT COUNT(*)) FROM T", "1 ; 1 ; 1 ; 1 ; 1 ; 1 ; 1", nil},
		{"SELECT (SELECT id + x) FROM T", "11 ; 22 ; 23 ; 44 ; 10 ; NULL ; 22", nil},
		{"SELECT (SELECT CASE WHEN x > 10 THEN 'big' ELSE 'small' END) FROM T", "small ; big ; big ; big ; small ; small ; big", nil},
		{"SELECT (SELECT (SELECT x)) FROM T", "10 ; 20 ; 20 ; 40 ; 5 ; NULL ; 15", nil},
		{"SELECT (SELECT x FROM (SELECT 1 AS x) q) FROM T", "1 ; 1 ; 1 ; 1 ; 1 ; 1 ; 1", nil},
		{"SELECT (SELECT TOP 1 x FROM T t2 WHERE t2.id = T.id) FROM T", "10 ; 20 ; 20 ; 40 ; 5 ; NULL ; 15", nil},
		{"SELECT * FROM (SELECT (SELECT x) AS v FROM T) d", "10 ; 20 ; 20 ; 40 ; 5 ; NULL ; 15", nil},
		{"SELECT t1.id, (SELECT x) FROM T t1", "1|10 ; 2|20 ; 3|20 ; 4|40 ; 5|5 ; 6|NULL ; 7|15", nil},
		{"SELECT t1.id, (SELECT t1.x) FROM T t1 JOIN T t2 ON t1.id = t2.id", "1|10 ; 2|20 ; 3|20 ; 4|40 ; 5|5 ; 6|NULL ; 7|15", nil},
		{"SELECT t1.id, (SELECT g) FROM T t1 JOIN (SELECT 1 AS k) t2 ON t1.id = t2.k", "1|a", nil},
		{"SELECT id FROM T WHERE EXISTS (SELECT x WHERE x > 10)", "2 ; 3 ; 4 ; 7", nil},
		{"SELECT id FROM T WHERE x IN (SELECT x)", "1 ; 2 ; 3 ; 4 ; 5 ; 7", nil},
		{"SELECT (SELECT x) FROM (SELECT 5 AS x) d", "5", nil},
		{"SELECT (SELECT d.x) FROM (SELECT 5 AS x) d", "5", nil},
		{"SELECT (SELECT X) FROM T", "10 ; 20 ; 20 ; 40 ; 5 ; NULL ; 15", nil},
		{"SELECT (SELECT value FROM STRING_SPLIT('a', ',')) FROM (SELECT 'o' AS value) d", "a", nil},
		{"SELECT (SELECT (SELECT TOP 1 id FROM (SELECT 7 AS id) q)) FROM T", "7 ; 7 ; 7 ; 7 ; 7 ; 7 ; 7", nil},
		{"SELECT a.v, (SELECT w) FROM (SELECT 1 AS v) a JOIN (SELECT 2 AS w) b ON 1 = 1", "1|2", nil},
		{"SELECT a.v, (SELECT V) FROM (SELECT 1 AS v) a JOIN (SELECT 2 AS w) b ON 1 = 1", "1|1", nil},
		{"SELECT (SELECT value FROM STRING_SPLIT('a', ',') WHERE value = 'a') FROM T", "a ; a ; a ; a ; a ; a ; a", nil},
	})
}
