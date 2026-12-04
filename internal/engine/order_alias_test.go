// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestAnAliasInTheOrderByOfAGroupedQuery: a select-list alias used alone in the ORDER BY of a grouped query sorts, inside an expression it is Msg 207, as SQL Server 2022 answers it.
func TestAnAliasInTheOrderByOfAGroupedQuery(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT DATEPART(week, id) AS w, COUNT(*) AS c FROM T GROUP BY DATEPART(week, id) ORDER BY w * -1", "", []string{"207 Invalid column name 'w'."}},
		{"SELECT g AS w, COUNT(*) AS c FROM T GROUP BY g ORDER BY w + 'a'", "", []string{"207 Invalid column name 'w'."}},
		{"SELECT g, COUNT(*) AS c FROM T GROUP BY g ORDER BY COUNT(*) + 1", "b|3 ; a|4", nil},
		{"SELECT g, COUNT(*) AS c FROM T GROUP BY g ORDER BY g + 'a'", "a|4 ; b|3", nil},
		{"SELECT id AS a FROM T ORDER BY a + 1", "", []string{"207 Invalid column name 'a'."}},
		{"SELECT g, COUNT(*) AS c FROM T GROUP BY g ORDER BY c", "b|3 ; a|4", nil},
		{"SELECT g, COUNT(*) AS c FROM T GROUP BY g ORDER BY -c", "", []string{"207 Invalid column name 'c'."}},
	})
}
