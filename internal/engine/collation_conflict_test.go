// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// Two COLLATE labels that name different collations in one comparison, a LIKE, a BETWEEN, an IN or a set operation are Msg 468 under state 9, with the name of the operation and the later label first (1562): the first label is set against each later one and the last conflict is the one reported, two names of one collation do not conflict, and a name SQL Server does not list is Msg 448. Each answer is SQL Server 2022's for the statement as written (gen_cases.py).
func TestTwoCollateLabelsOfOneOperationAreAConflict(t *testing.T) {
	b := textBackend(t, "CN", nationalTextRows)
	for _, c := range conflictCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}
