// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

var weighsNothingRows = []nationalRow{
	{id: 1, g: "ab", u: "ab"},
	{id: 2, g: "a_e1_b", u: "a\U0001f600b"},
	{id: 3, g: "a_b1_b", u: "a\u1200b"},
	{id: 4, g: "e1", u: "\U0001f600"},
	{id: 5, g: "e2", u: "\U0001f601"},
	{id: 6, g: "empty", u: ""},
	{id: 7, g: "b1b2", u: "\u1200\u3400"},
	{id: 8, null: true},
	{id: 9, g: "ab_e1", u: "ab\U0001f600"},
	{id: 10, g: "lin", u: "\U00010000"},
	{id: 11, g: "AB", u: "AB"},
	{id: 12, g: "w1", u: "\ue000"},
	{id: 13, g: "a_w1_b", u: "a\ue000b"},
	{id: 14, g: "fffd", u: "\ufffd"},
	{id: 15, g: "a_b3_b", u: "a\u02eab"},
	{id: 16, g: "x_e1", u: "x\U0001f600"},
	{id: 17, g: "zz", u: "zz"},
}

// A character that SQL Server weighs as nothing in an nvarchar (an emoji, any character above U+FFFF, the characters the collation does not define: Ethiopic, CJK extension A, U+FFFD) equals the empty text and each other, and a text holding one equals the text without it: in `=`, `<>`, `<`, `IN`, `NOT IN`, `BETWEEN`, ORDER BY, RANK, PARTITION BY, GROUP BY, DISTINCT, COUNT(DISTINCT), a join key, UNION, EXCEPT, a `_CS_AS` and a `_CI_AS` COLLATE on a comparison, `LIKE`, `NULLIF`, `REPLACE`, `LTRIM`, `UPPER` and a concatenation (1581). Each answer is SQL Server 2022's for the statement as written (spec_n581.py).
func TestACharacterThatWeighsNothingEqualsTheEmptyTextInAnNvarchar(t *testing.T) {
	b := textBackend(t, "CN", weighsNothingRows)
	for _, c := range weighsNothingCases {
		if got := answerText(t, b, c.sql); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.sql, got, c.want)
		}
	}
}
