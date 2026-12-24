// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"testing"
)

// A statement run with no scope for # tables has no table to bind to (1557).
func TestAStatementWithNoScopeBindsToNothing(t *testing.T) {
	ctx := context.Background()
	if err := bindStatements(ctx, nil, []string{"SELECT x FROM #c", "SELECT y FROM #c"}, 1, nil); err != nil {
		t.Errorf("bindStatements: %v", err)
	}
	if err := bindControl(ctx, nil, "IF 1 = 1 SELECT x FROM #c"); err != nil {
		t.Errorf("bindControl: %v", err)
	}
}
