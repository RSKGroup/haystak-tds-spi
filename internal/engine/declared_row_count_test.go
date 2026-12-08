// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// A DECLARE with a value and a SET of a variable leave @@ROWCOUNT 1 and @@ERROR 0, as SQL Server leaves them; a DECLARE with no value, or of a table variable, leaves both as they were (F20).
func TestADeclareWithAValueAndASetLeaveTheRowCountOneAndTheErrorZero(t *testing.T) {
	for _, c := range rowCountGrid {
		sess := engine.NewSession(inmem.New(), "")
		for i, st := range c.steps {
			if got := probeEvents(sess, st.sql); got != st.want {
				t.Errorf("%s step %d: %s\n got %s\nwant %s", c.name, i+1, st.sql, got, st.want)
			}
		}
	}
}
