// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A character range of a LIKE under a _CS_ or SQL_ collation follows the collation's order, not the code points (1532): [a-c]% under Latin1_General_CS_AS takes A1, A and B but not C, under a SQL_ varchar collation B but not A, and under a _BIN collation stays by code point. Each answer is SQL Server 2022's for the statement as written (gen_cases.py).
func TestACharacterRangeOfALikeFollowsTheOrderOfItsCollation(t *testing.T) {
	b := exactBackend(t, "CR", likeRows)
	for _, c := range likeCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}
