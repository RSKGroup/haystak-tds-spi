// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
)

const textNullRows = "(VALUES (1,'Ab',5),(2,NULL,6),(3,'',7),(4,'ab',8),(5,NULL,9)) AS v(id,s,n)"

// Each answer is SQL Server 2022's for the same statement over the same VALUES.
var textNullCases = []struct{ sql, want string }{
	{"SELECT LOWER(s) AS l, COUNT(*) AS c FROM V GROUP BY LOWER(s) ORDER BY l", "NULL|2 ; |1 ; ab|2"},
	{"SELECT UPPER(s) AS u, COUNT(*) AS c FROM V GROUP BY UPPER(s) ORDER BY u", "NULL|2 ; |1 ; AB|2"},
	{"SELECT DISTINCT LOWER(s) AS l, 1 AS k FROM V ORDER BY l", "NULL|1 ; |1 ; ab|1"},
	{"SELECT id FROM V WHERE UPPER(s) IS NULL ORDER BY id", "2 ; 5"},
	{"SELECT id FROM V WHERE LOWER(s) = '' ORDER BY id", "3"},
	{"SELECT id FROM V WHERE LOWER(s) <> 'zzz' ORDER BY id", "1 ; 3 ; 4"},
	{"SELECT id FROM V WHERE LEFT(s, 1) = 'A' ORDER BY id", "1 ; 4"},
	{"SELECT COUNT(LOWER(s)) AS c FROM V", "3"},
	{"SELECT MIN(UPPER(s)) AS a, MAX(LOWER(s)) AS b FROM V", "|ab"},
	{"SELECT id, LEFT(s, 1) AS a, RIGHT(s, 1) AS b, SUBSTRING(s, 1, 1) AS c FROM V ORDER BY id", "1|A|b|A ; 2|NULL|NULL|NULL ; 3||| ; 4|a|b|a ; 5|NULL|NULL|NULL"},
	{"SELECT id, CONCAT(s, '!') AS a FROM V ORDER BY id", "1|Ab! ; 2|! ; 3|! ; 4|ab! ; 5|!"},
	{"SELECT id, REPLICATE(s, 2) AS a, QUOTENAME(s) AS b FROM V ORDER BY id", "1|AbAb|[Ab] ; 2|NULL|NULL ; 3||[] ; 4|abab|[ab] ; 5|NULL|NULL"},
	{"SELECT id, STUFF(s, 1, 1, 'x') AS a, TRANSLATE(s, 'A', 'z') AS b FROM V ORDER BY id", "1|xb|zb ; 2|NULL|NULL ; 3|NULL| ; 4|xb|zb ; 5|NULL|NULL"},
	{"SELECT id, CHARINDEX('b', s, n) AS a, PATINDEX('%b%', s) AS b FROM V ORDER BY id", "1|0|2 ; 2|NULL|NULL ; 3|0|0 ; 4|0|2 ; 5|NULL|NULL"},
	{"SELECT id, SOUNDEX(s) AS a, DIFFERENCE(s, 'Ab') AS b FROM V ORDER BY id", "1|A100|4 ; 2|NULL|NULL ; 3|0000|2 ; 4|A100|4 ; 5|NULL|NULL"},
	{"SELECT id FROM V ORDER BY UPPER(s), id", "2 ; 5 ; 3 ; 1 ; 4"},
	{"SELECT x.u, COUNT(*) AS c FROM (SELECT UPPER(s) AS u FROM V) AS x GROUP BY x.u ORDER BY x.u", "NULL|2 ; |1 ; AB|2"},
	{"SELECT id, UPPER(n) AS a, CONCAT(n, s) AS b, LEFT(n, 1) AS c FROM V ORDER BY id", "1|5|5Ab|5 ; 2|6|6|6 ; 3|7|7|7 ; 4|8|8ab|8 ; 5|9|9|9"},
	{"SELECT id, ISNULL(UPPER(s), '-') AS a, COALESCE(LOWER(s), '-') AS b FROM V ORDER BY id", "1|AB|ab ; 2|-|- ; 3|| ; 4|AB|ab ; 5|-|-"},
	{"SELECT id, LEN(UPPER(s)) AS l FROM V ORDER BY id", "1|2 ; 2|NULL ; 3|0 ; 4|2 ; 5|NULL"},
	{"SELECT id, UPPER(s) + '!' AS a FROM V ORDER BY id", "1|AB! ; 2|NULL ; 3|! ; 4|AB! ; 5|NULL"},
	{"SELECT id, CASE WHEN UPPER(s) IS NULL THEN 'n' ELSE 'v' END AS a FROM V ORDER BY id", "1|v ; 2|n ; 3|v ; 4|v ; 5|n"},
}

func TestTextFunctionsOverANullAnswerNullAndKeepTheEmptyTextApart(t *testing.T) {
	for _, c := range textNullCases {
		rs, err := queryText(strings.ReplaceAll(c.sql, "FROM V", "FROM "+textNullRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
