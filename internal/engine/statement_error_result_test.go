// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// resultErr is the error of a statement the batch went on after.
func resultErr(r engine.Result) error { return r.Err }

// The error of a statement the batch went on after is its own result, in its place among the sets; the batch's last error comes back as the error of the call, and Exec answers the first of them (1563).
func TestTheErrorOfAStatementIsItsPlaceAmongTheResultSets(t *testing.T) {
	sess := engine.NewSession(inmem.New(), "")
	res, _, err := sess.ExecBatch(context.Background(), "SELECT 1/0; SELECT 7 AS v; SELECT 1/0")
	if err == nil || sqlErrorText(err) != "8134 Divide by zero error encountered." {
		t.Fatalf("the batch's last error is %v, want Msg 8134", err)
	}
	if len(res) != 2 || res[0].Err == nil || res[1].Rows == nil {
		t.Fatalf("results %+v, want the first statement's error and the rows of the second", res)
	}
	if _, _, _, err := engine.NewSession(inmem.New(), "").Exec(context.Background(), "SELECT 1/0; SELECT 7 AS v"); err == nil {
		t.Error("Exec of a batch whose first statement fails answered no error")
	}
}
