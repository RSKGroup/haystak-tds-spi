// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestRecursivePartTypes: the types of the anchor against the recursive part.
func TestRecursivePartTypes(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"WITH r (n, s) AS (SELECT 1, 'a' UNION ALL SELECT n + 1, s + 'a' FROM r WHERE n < 3) SELECT n, s FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"s\" of recursive query \"r\"."}},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r WHERE n < 3) SELECT n FROM r", "1 ; 2 ; 3", nil},
		{"WITH r (n) AS (SELECT CAST(1 AS bigint) UNION ALL SELECT n + 1 FROM r WHERE n < 3) SELECT n FROM r", "1 ; 2 ; 3", nil},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT CAST(n AS bigint) FROM r WHERE n < 3) SELECT n FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"n\" of recursive query \"r\"."}},
		{"WITH r (n) AS (SELECT 1.5 UNION ALL SELECT n + 1 FROM r WHERE n < 3) SELECT n FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"n\" of recursive query \"r\"."}},
		{"WITH r (n) AS (SELECT CAST(1.5 AS decimal(10,1)) UNION ALL SELECT CAST(n + 1 AS decimal(10,1)) FROM r WHERE n < 3) SELECT n FROM r", "1.5 ; 2.5 ; 3.5", nil},
		{"WITH r (s) AS (SELECT CAST('a' AS varchar(10)) UNION ALL SELECT CAST(s + 'a' AS varchar(10)) FROM r WHERE LEN(s) < 3) SELECT s FROM r", "a ; aa ; aaa", nil},
		{"WITH r (s) AS (SELECT CAST('a' AS varchar(10)) UNION ALL SELECT s + 'a' FROM r WHERE LEN(s) < 3) SELECT s FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"s\" of recursive query \"r\"."}},
		{"WITH r (s) AS (SELECT CAST('a' AS varchar(10)) UNION ALL SELECT s FROM r WHERE LEN(s) < 0) SELECT s FROM r", "a", nil},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT NULL FROM r WHERE n < 3) SELECT n FROM r", "1 ; NULL", nil},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT 'x' FROM r WHERE n < 3) SELECT n FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"n\" of recursive query \"r\"."}},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n FROM r WHERE n < 0) SELECT n FROM r", "1", nil},
		{"WITH r (d) AS (SELECT CAST('2020-01-01' AS date) UNION ALL SELECT DATEADD(day, 1, d) FROM r WHERE d < '2020-01-03') SELECT d FROM r", "2020-01-01 ; 2020-01-02 ; 2020-01-03", nil},
		{"WITH r (d) AS (SELECT CAST('2020-01-01' AS date) UNION ALL SELECT CAST(DATEADD(day, 1, d) AS datetime) FROM r WHERE d < '2020-01-03') SELECT d FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"d\" of recursive query \"r\"."}},
		{"WITH r (n, m) AS (SELECT 1, 1 UNION ALL SELECT n + 1, CAST(m AS bigint) FROM r WHERE n < 3) SELECT n, m FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"m\" of recursive query \"r\"."}},
		{"WITH r (n, m) AS (SELECT 1, 1 UNION ALL SELECT CAST(n AS bigint), CAST(m AS bigint) FROM r WHERE n < 3) SELECT n, m FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"n\" of recursive query \"r\".", "240 Types don't match between the anchor and the recursive part in column \"m\" of recursive query \"r\"."}},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r WHERE n < 3 UNION ALL SELECT n + 2 FROM r WHERE n < 3) SELECT n FROM r", "1 ; 2 ; 3 ; 3 ; 4", nil},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r WHERE n < 3 UNION ALL SELECT CAST(n AS bigint) FROM r WHERE n < 3) SELECT n FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"n\" of recursive query \"r\"."}},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r WHERE n < 3) SELECT n FROM r OPTION (MAXRECURSION 5)", "1 ; 2 ; 3", nil},
		{"WITH r (n) AS (SELECT id FROM T WHERE id = 1 UNION ALL SELECT n + 1 FROM r WHERE n < 3) SELECT n FROM r", "1 ; 2 ; 3", nil},
		{"WITH r (n) AS (SELECT CAST(id AS bigint) FROM T WHERE id = 1 UNION ALL SELECT n + 1 FROM r WHERE n < 3) SELECT n FROM r", "1 ; 2 ; 3", nil},
		{"WITH r (n, x) AS (SELECT id, x FROM T WHERE id = 1 UNION ALL SELECT n + 1, x FROM r WHERE n < 3) SELECT n, x FROM r", "1|10 ; 2|10 ; 3|10", nil},
		{"WITH r (n, g) AS (SELECT id, g FROM T WHERE id = 1 UNION ALL SELECT n + 1, g FROM r WHERE n < 3) SELECT n, g FROM r", "1|a ; 2|a ; 3|a", nil},
		{"WITH r (n, g) AS (SELECT id, g FROM T WHERE id = 1 UNION ALL SELECT n + 1, g + 'x' FROM r WHERE n < 3) SELECT n, g FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"g\" of recursive query \"r\"."}},
		{"WITH r (n, g) AS (SELECT id, g FROM T WHERE id = 1 UNION ALL SELECT n + 1, UPPER(g) FROM r WHERE n < 3) SELECT n, g FROM r", "1|a ; 2|A ; 3|A", nil},
		{"WITH r (n, g) AS (SELECT id, g FROM T WHERE id = 1 UNION ALL SELECT n + 1, COALESCE(g, 'z') FROM r WHERE n < 3) SELECT n, g FROM r", "1|a ; 2|a ; 3|a", nil},
		{"WITH r (n, g) AS (SELECT id, g FROM T WHERE id = 1 UNION ALL SELECT n + 1, CASE WHEN n > 1 THEN g ELSE g END FROM r WHERE n < 3) SELECT n, g FROM r", "1|a ; 2|a ; 3|a", nil},
		{"WITH r (n, x) AS (SELECT id, x FROM T WHERE id = 1 UNION ALL SELECT n + 1, x + 1 FROM r WHERE n < 3) SELECT n, x FROM r", "1|10 ; 2|11 ; 3|12", nil},
		{"WITH r (n, x) AS (SELECT id, x FROM T WHERE id = 1 UNION ALL SELECT n + 1, ISNULL(x, 0) FROM r WHERE n < 3) SELECT n, x FROM r", "1|10 ; 2|10 ; 3|10", nil},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n * 2 FROM r WHERE n < 100) SELECT n FROM r", "1 ; 2 ; 4 ; 8 ; 16 ; 32 ; 64 ; 128", nil},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n / 2 FROM r WHERE n < 0) SELECT n FROM r", "1", nil},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT ABS(n) FROM r WHERE n < 0) SELECT n FROM r", "1", nil},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT n % 2 FROM r WHERE n < 0) SELECT n FROM r", "1", nil},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT LEN('a') FROM r WHERE n < 0) SELECT n FROM r", "1", nil},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT ROW_NUMBER() OVER (ORDER BY n) FROM r WHERE n < 0) SELECT n FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"n\" of recursive query \"r\"."}},
		{"WITH r (n) AS (SELECT 1 UNION ALL SELECT 2.0 FROM r WHERE n < 0) SELECT n FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"n\" of recursive query \"r\"."}},
		{"WITH r (n) AS (SELECT 1.0 UNION ALL SELECT 2.0 FROM r WHERE n < 0) SELECT n FROM r", "1.0", nil},
		{"WITH r (n) AS (SELECT 1.0 UNION ALL SELECT 22.0 FROM r WHERE n < 0) SELECT n FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"n\" of recursive query \"r\"."}},
		{"WITH r (s) AS (SELECT 'a' UNION ALL SELECT 'b' FROM r WHERE s < 'a') SELECT s FROM r", "a", nil},
		{"WITH r (s) AS (SELECT 'a' UNION ALL SELECT 'bb' FROM r WHERE s < 'a') SELECT s FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"s\" of recursive query \"r\"."}},
		{"WITH r (s) AS (SELECT N'a' UNION ALL SELECT 'b' FROM r WHERE s < 'a') SELECT s FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"s\" of recursive query \"r\"."}},
		{"WITH r (s) AS (SELECT 'a' UNION ALL SELECT N'b' FROM r WHERE s < 'a') SELECT s FROM r", "", []string{"240 Types don't match between the anchor and the recursive part in column \"s\" of recursive query \"r\"."}},
	})
}
