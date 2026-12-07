// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import "testing"

func TestRowCountReadsTheCounterOfTheEnvironment(t *testing.T) {
	if got := evalFunc("@@ROWCOUNT", nil, &Env{RowCount: func() int64 { return 7 }}); got != int64(7) {
		t.Errorf("got %v, want 7", got)
	}
	evalFunc("@@ROWCOUNT", nil, &Env{})
	evalFunc("@@ROWCOUNT", nil, nil)
}
