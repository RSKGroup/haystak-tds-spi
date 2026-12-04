// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestObjectBehindSchema: a name behind a schema, a database or a temp table that is not there.
func TestObjectBehindSchema(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"WITH c (a) AS (SELECT 1) SELECT 1 FROM dbo.c", "", []string{"208 Invalid object name 'dbo.c'."}},
		{"WITH c (a) AS (SELECT 1) SELECT 1 FROM x.c", "", []string{"208 Invalid object name 'x.c'."}},
		{"WITH c (a) AS (SELECT 1) SELECT 1 FROM n4db.dbo.c", "", []string{"208 Invalid object name 'n4db.dbo.c'."}},
		{"WITH c (a) AS (SELECT 1) SELECT 1 FROM n4db..c", "", []string{"208 Invalid object name 'n4db..c'."}},
		{"WITH c (a) AS (SELECT 1) SELECT 1 FROM nodb.dbo.c", "", []string{"208 Invalid object name 'nodb.dbo.c'."}},
		{"SELECT 1 FROM dbo.nosuch", "", []string{"208 Invalid object name 'dbo.nosuch'."}},
		{"SELECT 1 FROM nosuch", "", []string{"208 Invalid object name 'nosuch'."}},
		{"SELECT 1 FROM x.nosuch", "", []string{"208 Invalid object name 'x.nosuch'."}},
		{"SELECT 1 FROM n4db.dbo.nosuch", "", []string{"208 Invalid object name 'n4db.dbo.nosuch'."}},
		{"SELECT 1 FROM n4db..nosuch", "", []string{"208 Invalid object name 'n4db..nosuch'."}},
		{"SELECT 1 FROM nodb.dbo.nosuch", "", []string{"208 Invalid object name 'nodb.dbo.nosuch'."}},
		{"SELECT 1 FROM nodb..nosuch", "", []string{"208 Invalid object name 'nodb..nosuch'."}},
		{"SELECT * FROM T JOIN dbo.nosuch ON 1 = 1", "", []string{"208 Invalid object name 'dbo.nosuch'."}},
		{"SELECT * FROM T JOIN nosuch ON 1 = 1", "", []string{"208 Invalid object name 'nosuch'."}},
		{"SELECT * FROM T a, dbo.nosuch", "", []string{"208 Invalid object name 'dbo.nosuch'."}},
		{"SELECT * FROM T WHERE id IN (SELECT id FROM dbo.nosuch)", "", []string{"208 Invalid object name 'dbo.nosuch'."}},
		{"WITH c AS (SELECT 1 AS a) SELECT * FROM dbo.c", "", []string{"208 Invalid object name 'dbo.c'."}},
		{"WITH c AS (SELECT 1 AS a) SELECT * FROM c JOIN dbo.c d ON 1 = 1", "", []string{"208 Invalid object name 'dbo.c'."}},
		{"SELECT 1 FROM dbo.nosuch WHERE nosuch.x = 1", "", []string{"208 Invalid object name 'dbo.nosuch'."}},
		{"SELECT x.* FROM dbo.nosuch x", "", []string{"208 Invalid object name 'dbo.nosuch'."}},
		{"SELECT * FROM #nosuch", "", []string{"208 Invalid object name '#nosuch'."}},
		{"SELECT * FROM dbo.#nosuch", "", []string{"208 Invalid object name '#nosuch'."}},
		{"SELECT 1 FROM [dbo].[nosuch]", "", []string{"208 Invalid object name 'dbo.nosuch'."}},
		{"SELECT 1 FROM [Nosuch]", "", []string{"208 Invalid object name 'Nosuch'."}},
		{"SELECT 1 FROM dbo.[no such]", "", []string{"208 Invalid object name 'dbo.no such'."}},
		{"SELECT 1 FROM [n4db].[dbo].[NoSuch]", "", []string{"208 Invalid object name 'n4db.dbo.NoSuch'."}},
		{"SELECT 1 FROM dbo . nosuch", "", []string{"208 Invalid object name 'dbo.nosuch'."}},
	})
}
