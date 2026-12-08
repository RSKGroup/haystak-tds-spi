// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A SELECT that sets a variable is its own statement after a statement written with no semicolon, as SQL Server reads it; each answer is SQL Server 2022's (1542).
func TestASelectThatSetsAVariableAfterAStatementWithNoSemicolon(t *testing.T) {
	for _, c := range selectAssignGrid {
		if got := batchLines(t, errorSession(t, false), c.sql); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
