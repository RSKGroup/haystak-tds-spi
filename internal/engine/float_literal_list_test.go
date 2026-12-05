// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A float literal, one written with an exponent, in an IN list or as a bound of a BETWEEN keeps its type, so a real beside it is compared as the float it is where a plain number with a point is the decimal it was written as; each answer is SQL Server 2022's for the same rows.
func TestAFloatLiteralInAnInListOrABetweenKeepsItsType(t *testing.T) {
	b := subTypeBackend(t)
	cases := []struct{ sql, ids, err string }{
		{"SELECT id FROM tbv WHERE rl IN (0.1e0) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (0.1e0, 0.5) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (0.5, 0.1e0) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl NOT IN (0.1e0) ORDER BY id", "1,2,3,5,6", ""},
		{"SELECT id FROM tbv WHERE rl IN (0.1) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE rl NOT IN (0.1) ORDER BY id", "2,3,5,6", ""},
		{"SELECT id FROM tbv WHERE rl IN (1e0, 0.1e0, NULL) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 0.1e0 AND 0.1e0 ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl NOT BETWEEN 0.1e0 AND 0.1e0 ORDER BY id", "1,2,3,5,6", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 0.1 AND 0.1 ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 0.1e0 AND 1 ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 0 AND 0.1e0 ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 0.05e0 AND 0.2e0 ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 0.05 AND 0.2 ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 1234.5677e0 AND 1234.5677e0 ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 1234.5677 AND 1234.5677 ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE rl IN (1234.5677e0) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (1234.5677) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE rl IN (16777216e0) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE rl IN (16777217e0) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (16777217) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 16777216e0 AND 16777217e0 ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 16777217e0 AND 16777217e0 ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 16777217 AND 16777217 ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE rl IN (-0.5e0) ORDER BY id", "6", ""},
		{"SELECT id FROM tbv WHERE rl IN (-0.5) ORDER BY id", "6", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN -0.5e0 AND -0.5e0 ORDER BY id", "6", ""},
		{"SELECT id FROM tbv WHERE rl IN (3.4028235e38) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (3.4028235) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE fl IN (0.1e0) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE fl IN (0.1) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE fl IN (1234.5678e0) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE fl IN (1234.5678) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE fl IN (16777217e0) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE fl IN (16777217) ORDER BY id", "3", ""},
		{"SELECT id FROM tbv WHERE fl BETWEEN 0.1e0 AND 0.1e0 ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE fl BETWEEN 0.1 AND 0.1 ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE fl BETWEEN 1234.5678e0 AND 1234.5678e0 ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE fl BETWEEN 1234.5678 AND 1234.5678 ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE fl NOT IN (0.1e0, 1234.5678e0) ORDER BY id", "3,5,6", ""},
		{"SELECT id FROM tbv WHERE rl = 0.1e0 ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl <> 0.1e0 ORDER BY id", "1,2,3,5,6", ""},
		{"SELECT id FROM tbv WHERE rl >= 0.1e0 ORDER BY id", "1,2,3,5", ""},
		{"SELECT id FROM tbv WHERE rl <= 0.1e0 ORDER BY id", "6", ""},
		{"SELECT id FROM tbv WHERE rl = 0.1 ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE rl IN (CAST(0.1 AS float)) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (CAST(0.1 AS real)) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN CAST(0.1 AS float) AND CAST(0.1 AS float) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN CAST(0.1 AS real) AND CAST(0.1 AS real) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE 0.1e0 IN (SELECT rl FROM tbv) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE CASE WHEN rl IN (0.1e0) THEN 1 ELSE 0 END = 1 ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (0.1e0) AND id = 1 ORDER BY id", "", ""},
		{"SELECT CASE WHEN rl IN (0.1e0) THEN 1 ELSE 0 END FROM tbv ORDER BY id", "0,0,0,0,0,0", ""},
		{"SELECT CASE WHEN rl BETWEEN 0.1e0 AND 0.1e0 THEN 1 ELSE 0 END FROM tbv ORDER BY id", "0,0,0,0,0,0", ""},
		{"SELECT id FROM tbv GROUP BY id, rl HAVING rl IN (0.1e0) ORDER BY id", "", ""},
		{"SELECT id FROM tbv GROUP BY id, rl HAVING rl BETWEEN 0.1e0 AND 0.1e0 ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (1e1, 2e0) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE id IN (1e0, 2e0) ORDER BY id", "1,2", ""},
		{"SELECT id FROM tbv WHERE id BETWEEN 1e0 AND 2e0 ORDER BY id", "1,2", ""},
		{"SELECT id FROM tbv WHERE id IN (1.5e0, 2) ORDER BY id", "2", ""},
		{"SELECT id FROM tbv WHERE rl IN (0.1e0, 0.1) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE rl IN (0.1e0, CAST(0.1 AS real)) ORDER BY id", "1", ""},
		{"SELECT id FROM tbv WHERE fl IN (0.1e0, 1234.5678) ORDER BY id", "1,2", ""},
		{"SELECT id FROM tbv WHERE fl NOT IN (0.1e0, NULL) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl NOT IN (0.1e0, NULL) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl NOT IN (0.1, NULL) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE id IN (1e0, 2.5e0, 3) ORDER BY id", "1,3", ""},
		{"SELECT id FROM tbv WHERE id NOT IN (1e0, 2.5e0, 3) ORDER BY id", "2,4,5,6", ""},
		{"SELECT id FROM tbv WHERE vc IN (1e0) ORDER BY id", "", "8114 Error converting data type varchar to float."},
		{"SELECT id FROM tbv WHERE nv IN (N'A', 1e0) ORDER BY id", "", "8114 Error converting data type nvarchar to float."},
		{"SELECT id FROM tbv WHERE rl BETWEEN -0.5e0 AND 0.1e0 ORDER BY id", "6", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN -1e0 AND 1e0 ORDER BY id", "1,6", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 0.5 AND -0.5e0 ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl BETWEEN 1e-1 AND 1E-1 ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE rl IN (1E-1) ORDER BY id", "", ""},
		{"SELECT id FROM tbv WHERE dd IN (1e0) ORDER BY id", "", "206 Operand type clash: date is incompatible with float"},
		{"SELECT id FROM tbv WHERE dd BETWEEN 1e0 AND 2e0 ORDER BY id", "", "206 Operand type clash: date is incompatible with float"},
		{"SELECT id FROM tbv WHERE vb IN (1e0) ORDER BY id", "", "206 Operand type clash: varbinary is incompatible with float"},
	}
	for _, c := range cases {
		ids, err := daysAnswer(b, c.sql)
		if ids != c.ids || err != c.err {
			t.Errorf("%s: got %q %q, want %q %q", c.sql, ids, err, c.ids, c.err)
		}
	}
}
