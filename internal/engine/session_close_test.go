// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

func TestClosingASessionEndsItsTemporaryTables(t *testing.T) {
	sess := engine.NewSession(storedFixture(t), "")
	sess.StreamRows()
	if got := batchAnswer(t, sess, "CREATE TABLE #t (a int); INSERT #t VALUES (1); SELECT COUNT(*) FROM #t"); got != "1" {
		t.Fatalf("before the close: %s", got)
	}
	sess.Close()
	if got := batchAnswer(t, sess, "SELECT COUNT(*) FROM #t"); got != "208 Invalid object name '#t'." {
		t.Errorf("after the close: %s", got)
	}
}
