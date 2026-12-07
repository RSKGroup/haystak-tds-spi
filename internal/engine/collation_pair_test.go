// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// Two collations over one column in one statement each read their own operand, in a WHERE, a join condition, a HAVING, a CASE, a sub-select, an ORDER BY term, an expression term and a window (1534): g COLLATE Latin1_General_BIN < 'jones' AND g COLLATE Latin1_General_CS_AS > 'a' takes the rows of both, and ORDER BY g COLLATE Latin1_General_CS_AS beside a WHERE of g COLLATE Latin1_General_BIN orders by the dictionary. Each answer is SQL Server 2022's for the statement as written (gen_cases.py).
func TestTwoCollationsOverOneColumnEachReadTheirOwnOperand(t *testing.T) {
	b := exactBackend(t, "CM", exactRows)
	for _, c := range pairCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
	r := exactBackend(t, "CR", likeRows)
	for _, c := range pairLikeCases {
		if got := answerText(t, r, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}
