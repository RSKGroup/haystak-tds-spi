// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestNamesInAnOrderByAndAJoinOn: a name no source holds: Msg 207 for a column, 137 for a variable, 4104 for a qualifier no source carries and 209 for a name two sources hold, as SQL Server 2022 sends them.
func TestNamesInAnOrderByAndAJoinOn(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT g FROM T WHERE nosuch = 1", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT nosuch1 FROM T WHERE nosuch2 = 1", "", []string{"207 Invalid column name 'nosuch2'.", "207 Invalid column name 'nosuch1'."}},
		{"SELECT nosuch FROM T", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT g FROM T GROUP BY nosuch", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT g FROM T WHERE nosuch.g = 1", "", []string{"4104 The multi-part identifier \"nosuch.g\" could not be bound."}},
		{"SELECT T.x FROM (SELECT * FROM T) AS u", "", []string{"4104 The multi-part identifier \"T.x\" could not be bound."}},
		{"WITH c AS (SELECT g, x FROM T) SELECT c.x FROM c z", "", []string{"4104 The multi-part identifier \"c.x\" could not be bound."}},
		{"SELECT id FROM T ORDER BY nosuch.id", "", []string{"4104 The multi-part identifier \"nosuch.id\" could not be bound."}},
		{"SELECT id FROM T a, T b WHERE a.id = b.id AND nosuch.id = 1", "", []string{"4104 The multi-part identifier \"nosuch.id\" could not be bound.", "209 Ambiguous column name 'id'."}},
		{"SELECT a.id FROM T a JOIN T b ON a.id = b.id AND c.id = 1", "", []string{"4104 The multi-part identifier \"c.id\" could not be bound."}},
		{"SELECT g, COUNT(nosuch) FROM T GROUP BY g", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT g FROM T GROUP BY g HAVING MAX(nosuch) > 1", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT g FROM T WHERE id = 1 AND nosuch IN (1, 2)", "", []string{"207 Invalid column name 'nosuch'.", "207 Invalid column name 'nosuch'."}},
		{"SELECT T.id FROM T WHERE T.nosuch = 1", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT a.id FROM T a WHERE T.id = 1", "", []string{"4104 The multi-part identifier \"T.id\" could not be bound."}},
		{"SELECT dbo.T.id FROM T", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT id FROM T WHERE x IN (SELECT nosuch FROM T)", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT id FROM T WHERE EXISTS (SELECT 1 FROM T b WHERE b.nosuch = 1)", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT id, (SELECT MAX(nosuch) FROM T) FROM T", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT id FROM T WHERE nosuch IS NULL", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT COUNT(*) FROM T WHERE nosuch = 1", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT ROW_NUMBER() OVER (ORDER BY nosuch) FROM T", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT SUM(x) OVER (PARTITION BY nosuch) FROM T", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT id FROM T ORDER BY nosuch", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT UPPER(nosuch) FROM T", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT CASE WHEN nosuch = 1 THEN 1 END FROM T", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT nosuch + 1, id FROM T WHERE x = nosuch2", "", []string{"207 Invalid column name 'nosuch2'.", "207 Invalid column name 'nosuch'."}},
		{"SELECT id FROM T WHERE nosuch.id IN (1, 2)", "", []string{"4104 The multi-part identifier \"nosuch.id\" could not be bound.", "4104 The multi-part identifier \"nosuch.id\" could not be bound."}},
		{"SELECT * FROM T a JOIN T b ON a.nosuch = b.id", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT a.id FROM T a JOIN T b ON x.id = b.id", "", []string{"4104 The multi-part identifier \"x.id\" could not be bound."}},
		{"SELECT id FROM T a JOIN T b ON a.id = b.id", "", []string{"209 Ambiguous column name 'id'."}},
		{"SELECT a.id FROM T a LEFT JOIN T b ON a.id = b.nosuch WHERE a.id < 3", "", []string{"207 Invalid column name 'nosuch'."}},
		{"SELECT 1 FROM T a JOIN T b ON a.id = b.id WHERE nosuch.q = 1", "", []string{"4104 The multi-part identifier \"nosuch.q\" could not be bound."}},
		{"SELECT id FROM T a, T b WHERE a.id = b.id", "", []string{"209 Ambiguous column name 'id'."}},
		{"SELECT x FROM T a CROSS JOIN T b", "", []string{"209 Ambiguous column name 'x'."}},
		{"SELECT COUNT(*) FROM T a JOIN T b ON a.id = b.id HAVING id > 1", "", []string{"209 Ambiguous column name 'id'."}},
		{"SELECT a.id FROM T a JOIN T b ON a.id = b.id WHERE nosuch IN (1, 2, 3)", "", []string{"207 Invalid column name 'nosuch'.", "207 Invalid column name 'nosuch'.", "207 Invalid column name 'nosuch'."}},
	})
}
