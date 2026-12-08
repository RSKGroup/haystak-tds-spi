// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import "testing"

// Ending a connection that has no transaction open gives back no number and leaves its tables alone (1582).
func TestRollingBackWithNoTransactionOpenLeavesTheTables(t *testing.T) {
	store := newTempStore(nil)
	store.tables["#keep"] = &tempTable{}
	var x txState
	if n := x.rollbackAll(store); n != 0 {
		t.Errorf("rollbackAll with no transaction open answers %d, want 0", n)
	}
	if _, ok := store.tables["#keep"]; !ok {
		t.Error("rollbackAll with no transaction open dropped a table")
	}
}
