// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import "testing"

// The interpreter is opt-in: plain batches (no control statement) must not route to it, so the flat
// query path stays untouched. A column or alias merely named like a keyword must not trigger it either.
func TestHasControlFlowIsolation(t *testing.T) {
	plain := []string{
		"SELECT name FROM users WHERE id = 2",
		"SELECT 1 + 2",
		"INSERT INTO t (a) VALUES (1)",
		"UPDATE t SET a = 1 WHERE id = 2",
		"SELECT iff AS while_col FROM t",                     // names that look like keywords, not statements
		"EXEC sp_help",                                       // bare proc
		"SELECT * FROM (SELECT 1 WHERE EXISTS (SELECT 1)) x", // EXISTS deep in a subquery is not a statement
		"BEGIN TRANSACTION",                                  // transaction, not a control block
		"SELECT @x AS r",                                     // reading a variable is a result-set query, not assignment
	}
	for _, sql := range plain {
		if HasControlFlow(sql) {
			t.Errorf("HasControlFlow(%q) = true, want false (must keep the flat path)", sql)
		}
	}
	control := []string{
		"IF 1 = 1 SELECT 1",
		"WHILE @i < 3 SET @i = @i + 1",
		"BEGIN SELECT 1 END",
		"PRINT 'hi'",
		"SELECT 1; RETURN",
		"BEGIN TRY SELECT 1 END TRY BEGIN CATCH SELECT 2 END CATCH",
		"SELECT @x = id FROM t", // assignment-select is procedural
		"WAITFOR DELAY '00:00:01'",
	}
	for _, sql := range control {
		if !HasControlFlow(sql) {
			t.Errorf("HasControlFlow(%q) = false, want true", sql)
		}
	}
}

// A bare INSERT … VALUES must not absorb a following SELECT as if it were INSERT … SELECT.
func TestInsertValuesThenSelectSplit(t *testing.T) {
	blk, err := parse("insert into #t values(6)\nselect a from #t")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var raws []string
	for _, s := range blk.Stmts {
		if r, ok := s.(*Raw); ok {
			raws = append(raws, r.SQL)
		}
	}
	if len(raws) != 2 {
		t.Fatalf("got %d statements %v, want 2 (INSERT, SELECT split)", len(raws), raws)
	}
}

// The SET of an UPDATE belongs to it in a block, and a second SET after it is the next statement.
func TestUpdateKeepsItsSetInABlock(t *testing.T) {
	for _, c := range []struct {
		sql  string
		want []string
	}{
		{"update #t set a = a + 1", []string{"update #t set a = a + 1"}},
		{"update #t set a = 1, b = 2 where c = 3\nselect a from #t", []string{"update #t set a = 1 , b = 2 where c = 3", "select a from #t"}},
		{"update #t set a = 1 set nocount on", []string{"update #t set a = 1", "SET nocount on"}},
		{"update t set b = d.n from #t t join D d on d.Id = t.a", []string{"update t set b = d.n from #t t join D d on d.Id = t.a"}},
		{"update top (2) #t set a = 0", []string{"update top ( 2 ) #t set a = 0"}},
		{"select 1 set nocount on", []string{"select 1", "SET nocount on"}},
	} {
		blk, err := parse(c.sql)
		if err != nil {
			t.Errorf("%q: %v", c.sql, err)
			continue
		}
		var raws []string
		for _, s := range blk.Stmts {
			if r, ok := s.(*Raw); ok {
				raws = append(raws, r.SQL)
			}
		}
		if len(raws) != len(c.want) {
			t.Errorf("%q: %d statements %q, want %q", c.sql, len(raws), raws, c.want)
			continue
		}
		for i := range raws {
			if raws[i] != c.want[i] {
				t.Errorf("%q: statement %d is %q, want %q", c.sql, i, raws[i], c.want[i])
			}
		}
	}
}

func TestAVariableThatTakesTheRowCountIsRunInOrder(t *testing.T) {
	for _, c := range []struct {
		sql  string
		want bool
	}{
		{"UPDATE #t SET a = 1; SET @n = @@ROWCOUNT; SELECT @n", true},
		{"DECLARE @n int; DELETE FROM #t; SET @n = @@rowcount", true},
		{"DELETE FROM #t; DECLARE @n int = @@ROWCOUNT; SELECT @n", true},
		{"DELETE FROM #t DECLARE @a int = 1, @n int = @@ROWCOUNT SELECT @n", true},
		{"UPDATE #t SET a = 1 SET @n = @@ROWCOUNT SELECT @n", true},
		{"SELECT @@ROWCOUNT", false},
		{"DECLARE @n int = 5; SET @n = 6; SELECT @n, @@ROWCOUNT", false},
		{"UPDATE #t SET a = @@ROWCOUNT", false},
		{"SET NOCOUNT ON; SELECT @@ROWCOUNT", false},
		{"DECLARE @n int; SELECT @@ROWCOUNT; SET @n = 1", false},
		{"DECLARE @n int; UPDATE #t SET a = @@ROWCOUNT", false},
		{"DECLARE @n int SELECT @@ROWCOUNT", false},
		{"SET @n = 1 SELECT @@ROWCOUNT", false},
	} {
		if got := HasControlFlow(c.sql); got != c.want {
			t.Errorf("HasControlFlow(%q) = %v, want %v", c.sql, got, c.want)
		}
	}
}
