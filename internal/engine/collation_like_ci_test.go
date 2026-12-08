// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// A character range of a LIKE in a case-insensitive condition reads the order of the Windows rules for an nvarchar and for a varchar under a Windows _CI_ name (1561): the letters that stand for two (the oe and ae ligatures, thorn) lie inside [a-z], [o-p] takes the oe ligature, and a varchar under the default or a SQL_ collation keeps its own order. Each answer is SQL Server 2022's for the statement as written (gen_cases.py).
func TestACharacterRangeOfACaseInsensitiveLikeReadsTheOrderOfItsText(t *testing.T) {
	b := exactBackend(t, "CR", likeRows)
	for _, c := range likeCICases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}
