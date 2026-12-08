// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import "testing"

// A batch that does not parse binds nothing: the run gives its syntax error (1557).
func TestABatchThatDoesNotParseBindsNothing(t *testing.T) {
	for _, sql := range []string{"BEGIN TRY SELECT x FROM #c", "IF", "WHILE 1 = 1 BEGIN SELECT x FROM #c"} {
		if err := Prebind(sql, func(stmt string) error { t.Errorf("%s: bound %q", sql, stmt); return nil }); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
	}
}

// Every branch of a batch is bound in the order of the text, with the variables as the NULL of their type.
func TestEveryBranchOfABatchIsBound(t *testing.T) {
	var got []string
	err := Prebind("DECLARE @i int = 1, @s varchar(5); IF @i = 1 SELECT a FROM #c ELSE SELECT b FROM #c; WHILE @i < 3 BEGIN SELECT @i = x FROM #c; SET @i = @i + 1 END; BEGIN TRY SELECT t FROM #c END TRY BEGIN CATCH SELECT u FROM #c END CATCH",
		func(stmt string) error { got = append(got, stmt); return nil })
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"SELECT (1)",
		"SELECT CASE WHEN (CAST(NULL AS int) = 1) THEN 1 ELSE 0 END",
		"SELECT a FROM #c",
		"SELECT b FROM #c",
	}
	for i, w := range want {
		if i >= len(got) || got[i] != w {
			t.Errorf("statement %d: got %q, want %q (all: %q)", i, got, w, got)
			break
		}
	}
	if len(got) < 8 {
		t.Errorf("only %d statements bound: %q", len(got), got)
	}
}
