// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"sync/atomic"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// rowCounter is what @@ROWCOUNT answers: the rows the last statement of the session affected or sent.
type rowCounter struct{ n atomic.Int64 }

type rowCounterKey struct{}

func withRowCounter(ctx context.Context, c *rowCounter) context.Context {
	if _, ok := ctx.Value(rowCounterKey{}).(*rowCounter); ok {
		return ctx
	}
	return context.WithValue(ctx, rowCounterKey{}, c)
}

// rowCountReader reads @@ROWCOUNT for the session the context belongs to; nil where there is none.
func rowCountReader(ctx context.Context) func() int64 {
	c, ok := ctx.Value(rowCounterKey{}).(*rowCounter)
	if !ok {
		return nil
	}
	return c.n.Load
}

// resetRowCount is what a statement of control does to @@ROWCOUNT once it has read it: an IF or WHILE condition and a SET of a variable leave it 0.
func resetRowCount(ctx context.Context) {
	if c, ok := ctx.Value(rowCounterKey{}).(*rowCounter); ok {
		c.n.Store(0)
	}
}

// ddlDone is what a statement that makes or drops an object answers for its count: none is sent and @@ROWCOUNT is 0; -1 is a statement that leaves it alone.
const ddlDone int64 = -2

// countRows records what a statement of the batch affected or sent, where that is known.
func countRows(ctx context.Context, affected int64, rs tds.Rows) {
	c, ok := ctx.Value(rowCounterKey{}).(*rowCounter)
	if !ok {
		return
	}
	switch {
	case affected >= 0:
		c.n.Store(affected)
	case affected == ddlDone:
		c.n.Store(0)
	case rs != nil:
		if n, ok := exec.RowsLen(rs); ok {
			c.n.Store(int64(n))
		}
	}
}
