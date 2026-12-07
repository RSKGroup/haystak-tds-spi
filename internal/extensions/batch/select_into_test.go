// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import "testing"

// SelectInto finds the INTO of a SELECT that makes a table, and gives back the SELECT without it.
func TestSelectIntoReadsTheTargetAndTheSelectWithoutIt(t *testing.T) {
	for _, c := range []struct {
		sql, target, rest string
		ok                bool
	}{
		{"SELECT a INTO #u FROM D", "#u", "SELECT a  FROM D", true},
		{"select a into #u from D", "#u", "select a  from D", true},
		{"SELECT a INTO [#u] FROM D", "[#u]", "SELECT a  FROM D", true},
		{"SELECT a INTO ##g FROM D", "##g", "SELECT a  FROM D", true},
		{"SELECT a INTO @t FROM D", "@t", "SELECT a  FROM D", true},
		{"SELECT a INTO dbo.t FROM D", "dbo.t", "SELECT a  FROM D", true},
		{"SELECT 1 AS a INTO #u", "#u", "SELECT 1 AS a ", true},
		{"SELECT a INTO /* c */ #u FROM D", "#u", "SELECT a  FROM D", true},
		{"SELECT a, 'into #x' AS b INTO #u FROM D", "#u", "SELECT a, 'into #x' AS b  FROM D", true},
		{"SELECT a /* INTO #x */ INTO #u FROM D", "#u", "SELECT a /* INTO #x */  FROM D", true},
		{"SELECT [into] INTO #u FROM D", "#u", "SELECT [into]  FROM D", true},
		{"WITH c AS (SELECT a FROM D) SELECT a INTO #u FROM c", "#u", "WITH c AS (SELECT a FROM D) SELECT a  FROM c", true},
		{"SELECT a INTO #u FROM D UNION ALL SELECT b FROM R", "#u", "SELECT a  FROM D UNION ALL SELECT b FROM R", true},
		{"SELECT a INTO #u\nFROM D", "#u", "SELECT a \nFROM D", true},
		{"SELECT a FROM D", "", "", false},
		{"INSERT INTO #u SELECT a FROM D", "", "", false},
		{"INSERT INTO #u VALUES (1)", "", "", false},
		{"WITH c AS (SELECT a FROM D) INSERT INTO #u SELECT a FROM c", "", "", false},
		{"UPDATE t SET a = 1 OUTPUT inserted.a INTO @log", "", "", false},
		{"DELETE FROM t OUTPUT deleted.a INTO #log", "", "", false},
		{"WITH c AS (SELECT a FROM D) UPDATE t SET a = 1 OUTPUT inserted.a INTO #log", "", "", false},
		{"WITH c AS (SELECT a FROM D) DELETE FROM t OUTPUT deleted.a INTO #log", "", "", false},
		{"WITH c AS (SELECT a FROM D) MERGE INTO #t USING c ON 1 = 1 WHEN MATCHED THEN DELETE", "", "", false},
		{"SELECT (SELECT 1 FROM E WHERE k = 'into') AS a INTO #u FROM D", "#u", "SELECT (SELECT 1 FROM E WHERE k = 'into') AS a  FROM D", true},
		{"MERGE INTO t USING s ON 1 = 1 WHEN MATCHED THEN DELETE", "", "", false},
		{"FETCH NEXT FROM c INTO @a", "", "", false},
		{"SELECT (SELECT 1) AS a FROM D", "", "", false},
		{"SELECT a FROM D WHERE b = 'x INTO #u'", "", "", false},
		{"SELECT a INTO", "", "", false},
		{"SELECT a INTO (SELECT 1)", "", "", false},
		{"SELECT a INTO 'x' FROM D", "", "", false},
		{"", "", "", false},
	} {
		target, rest, ok := SelectInto(c.sql)
		if ok != c.ok || target != c.target || rest != c.rest {
			t.Errorf("%q: %q %q %v, want %q %q %v", c.sql, target, rest, ok, c.target, c.rest, c.ok)
		}
	}
}
