// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestCommaJoinSources: a comma join over tables, WITH names, derived tables and the stored rows.
func TestCommaJoinSources(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT * FROM W, T WHERE W.id = T.id AND W.id < 3", "1|a|10|1.10|2026-03-01|1|a|10 ; 2|a|20|2.25|2026-03-05|2|a|20", nil},
		{"SELECT W.id, T.g FROM W, T WHERE W.id = T.id AND W.id < 3", "1|a ; 2|a", nil},
		{"SELECT a.id, b.id FROM T a, T b WHERE a.id < 2 AND b.id < 3", "1|1 ; 1|2", nil},
		{"SELECT a.id, b.id FROM T a, T b WHERE a.id = b.id AND a.id < 3 ORDER BY a.id DESC", "2|2 ; 1|1", nil},
		{"SELECT COUNT(*) FROM T a, T b", "49", nil},
		{"SELECT COUNT(*) FROM T, W", "49", nil},
		{"SELECT a.id, b.id FROM T a, T b WHERE a.id < 2", "1|1 ; 1|2 ; 1|3 ; 1|4 ; 1|5 ; 1|6 ; 1|7", nil},
		{"SELECT a.id, b.id, c.id FROM T a, T b, T c WHERE a.id = 1 AND b.id = 2 AND c.id < 3", "1|2|1 ; 1|2|2", nil},
		{"SELECT a.id, b.id FROM T a, T b JOIN T c ON c.id = b.id WHERE a.id = 1 AND b.id < 3", "1|1 ; 1|2", nil},
		{"SELECT a.id, b.id FROM T a JOIN T c ON c.id = a.id, T b WHERE a.id = 1 AND b.id < 3", "1|1 ; 1|2", nil},
		{"SELECT a.id, b.id FROM T a, T b LEFT JOIN T c ON c.id = b.id + 10 WHERE a.id = 1 AND b.id < 3", "1|1 ; 1|2", nil},
		{"SELECT * FROM T a, T b WHERE a.id = b.id AND a.id < 2", "1|a|10|1|a|10", nil},
		{"SELECT a.g, COUNT(*) FROM T a, T b WHERE a.id = b.id GROUP BY a.g", "a|4 ; b|3", nil},
		{"SELECT TOP 3 a.id, b.id FROM T a, T b ORDER BY a.id, b.id", "1|1 ; 1|2 ; 1|3", nil},
		{"SELECT a.id FROM T a, T b WHERE a.id = b.id AND b.x = 20", "2 ; 3", nil},
		{"WITH c AS (SELECT 1 AS p, 2 AS q), d AS (SELECT 3 AS r) SELECT * FROM c, d", "1|2|3", nil},
		{"WITH c AS (SELECT 1 AS p, 2 AS q), d AS (SELECT 3 AS r) SELECT c.p, d.r FROM c, d WHERE c.p < d.r", "1|3", nil},
		{"SELECT * FROM (SELECT 1 AS p) u, (SELECT 2 AS q) v", "1|2", nil},
		{"SELECT u.p, T.id FROM (SELECT 1 AS p) u, T WHERE T.id < 3", "1|1 ; 1|2", nil},
		{"SELECT T.id, u.p FROM T, (SELECT 1 AS p) u WHERE T.id < 3", "1|1 ; 2|1", nil},
		{"SELECT T.id, v.value FROM T, STRING_SPLIT('a,b', ',') v WHERE T.id < 2", "1|a ; 1|b", nil},
		{"SELECT a.id, b.id FROM T a, T b WHERE a.id IN (SELECT id FROM T WHERE id < 3) AND b.id = 1", "1|1 ; 2|1", nil},
		{"SELECT a.id FROM T a,", "", []string{"102 Incorrect syntax near ','."}},
		{"SELECT a.id FROM T a, WHERE a.id = 1", "", []string{"156 Incorrect syntax near the keyword 'WHERE'."}},
		{"SELECT a.id FROM T a ,, T b", "", []string{"102 Incorrect syntax near ','."}},
		{"SELECT a.id FROM , T a", "", []string{"102 Incorrect syntax near ','."}},
		{"SELECT a.id FROM T a, (SELECT 1) ", "", []string{"102 Incorrect syntax near ')'."}},
		{"SELECT a.id FROM T a, (SELECT 1 AS z) b WHERE a.id < 2", "1", nil},
		{"SELECT a.id FROM T a, (VALUES (1),(2)) AS v(n) WHERE a.id < 2 AND v.n = a.id", "1", nil},
		{"SELECT a.id, v.n FROM T a, (VALUES (1),(2)) AS v(n) WHERE a.id < 3", "1|1 ; 1|2 ; 2|1 ; 2|2", nil},
		{"SELECT a.id, b.x FROM T a, T b WHERE a.id < b.id AND b.id < 4 AND a.id > 1", "2|20", nil},
		{"SELECT a.id FROM T a, T b WHERE a.id = b.id UNION SELECT id FROM T WHERE id = 7", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT a.id FROM W a, T b WHERE a.id = b.id AND a.x = 20", "2 ; 3", nil},
		{"SELECT W.id FROM W, T b WHERE W.id = b.id AND W.x = 20", "2 ; 3", nil},
		{"SELECT a.id FROM T a, T b, T c, T d WHERE a.id = 1 AND b.id = 1 AND c.id = 1 AND d.id < 3", "1 ; 1", nil},
		{"SELECT a.id FROM T a, T b WHERE a.x = b.x AND a.id < b.id", "2", nil},
		{"SELECT a.id FROM T AS a, T AS b WHERE a.id = b.id AND a.id < 2", "1", nil},
		{"SELECT a.id FROM T a, T b CROSS JOIN T c WHERE a.id = 1 AND b.id = 1 AND c.id < 3", "1 ; 1", nil},
		{"SELECT a.id FROM T a, T b CROSS APPLY (SELECT b.id AS z) c WHERE a.id = 1 AND b.id < 3", "1 ; 1", nil},
		{"SELECT (SELECT COUNT(*) FROM T a, T b WHERE a.id = b.id) AS n", "7", nil},
		{"SELECT id FROM T WHERE EXISTS (SELECT 1 FROM T a, T b WHERE a.id = b.id AND a.id = T.id AND a.id < 3)", "1 ; 2", nil},
		{"SELECT a.id, MAX(b.x) FROM T a, T b WHERE a.id = b.id GROUP BY a.id HAVING MAX(b.x) > 15 ORDER BY a.id", "2|20 ; 3|20 ; 4|40", nil},
		{"SELECT a.id FROM T a, T b WHERE a.id = b.id ORDER BY b.x DESC, a.id", "4 ; 2 ; 3 ; 7 ; 1 ; 5 ; 6", nil},
		{"SELECT DISTINCT a.g FROM T a, T b WHERE a.id = b.id", "a ; b", nil},
		{"SELECT a.id FROM T a, T b WHERE a.id = b.id OPTION (MAXDOP 1)", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
	})
}
