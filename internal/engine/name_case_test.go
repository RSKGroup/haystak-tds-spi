// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestColumnNamesIgnoreCase: a column written in another case than its name is the same column, as SQL Server 2022 reads it.
func TestColumnNamesIgnoreCase(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT ID FROM T ORDER BY ID DESC", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1", nil},
		{"SELECT id FROM T ORDER BY ID DESC", "7 ; 6 ; 5 ; 4 ; 3 ; 2 ; 1", nil},
		{"SELECT ID FROM T", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT id FROM T ORDER BY id", "1 ; 2 ; 3 ; 4 ; 5 ; 6 ; 7", nil},
		{"SELECT g, ID FROM T WHERE G = 'a'", "a|1 ; a|2 ; a|3 ; a|4", nil},
	})
}
