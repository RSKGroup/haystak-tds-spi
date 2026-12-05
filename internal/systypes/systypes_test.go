// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package systypes

import "testing"

func TestTheRowsReturnedAreCopies(t *testing.T) {
	for name, rows := range map[string]func() [][]any{"sys.types": TypeRows, "sys.systypes": SystypeRows} {
		first := rows()
		want := first[0][0]
		first[0][0] = "changed"
		first[0], first[1] = first[1], first[0]
		if got := rows(); got[0][0] != want || len(got) != 34 {
			t.Errorf("%s: a second read is %v with %d rows, want %v with 34: the rows are shared", name, got[0][0], len(got), want)
		}
	}
}
