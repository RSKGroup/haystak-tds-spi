// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestAnyAsName: ANY as a bracketed name and as a string.
func TestAnyAsName(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT id FROM T WHERE id > [ANY] (SELECT 1)", "", []string{"207 Invalid column name 'ANY'."}},
		{"SELECT id FROM T WHERE id > \"ANY\" (SELECT 1)", "", []string{"207 Invalid column name 'ANY'."}},
		{"SELECT id FROM T WHERE id > [ANY]", "", []string{"207 Invalid column name 'ANY'."}},
		{"SELECT id FROM T WHERE id > [ALL] (SELECT 1)", "", []string{"207 Invalid column name 'ALL'."}},
		{"SELECT id FROM T WHERE id = [ANY] (SELECT 1)", "", []string{"207 Invalid column name 'ANY'."}},
		{"SELECT id FROM T WHERE id <> [ANY] (SELECT 1)", "", []string{"207 Invalid column name 'ANY'."}},
		{"SELECT 'ANY' FROM T WHERE id = 1", "ANY", nil},
		{"SELECT id FROM T WHERE 'x' > [ANY] (SELECT 1)", "", []string{"207 Invalid column name 'ANY'."}},
		{"SELECT id FROM T WHERE id > [ANY] (SELECT 1 FROM T)", "", []string{"207 Invalid column name 'ANY'."}},
		{"SELECT id FROM T WHERE id > [ANY](SELECT 1)", "", []string{"207 Invalid column name 'ANY'."}},
		{"SELECT id FROM T WHERE id > [x] (SELECT 1)", "1", nil},
		{"SELECT id FROM T WHERE id > x (SELECT 1)", "", []string{"156 Incorrect syntax near the keyword 'SELECT'."}},
		{"SELECT id FROM T WHERE id > [x]", "", nil},
	})
}
