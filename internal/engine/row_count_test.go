// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"testing"
)

func TestRowCounterOfAContextWithoutOne(t *testing.T) {
	ctx := context.Background()
	if rowCountReader(ctx) != nil {
		t.Error("a context with no session has a counter")
	}
	resetRowCount(ctx)
	countRows(ctx, 3, nil)
	var c rowCounter
	inner := withRowCounter(ctx, &c)
	countRows(inner, 3, nil)
	if got := rowCountReader(inner)(); got != 3 {
		t.Errorf("got %d, want 3", got)
	}
	var other rowCounter
	if withRowCounter(inner, &other) != inner {
		t.Error("a nested session replaced the counter of the batch it runs in")
	}
}
