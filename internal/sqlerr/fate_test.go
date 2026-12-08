// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlerr

import "testing"

type numbered int

func (n numbered) Error() string  { return "numbered" }
func (n numbered) SQLNumber() int { return int(n) }

type raised struct{ numbered }

func (raised) Raised() bool  { return true }
func (raised) SQLFate() Fate { return Statement }

type thrown struct{ numbered }

func (thrown) SQLFate() Fate { return Batch }

// What an error does to its batch, number by number, as SQL Server 2022 answers each in a batch that goes on after it (1563; 3930 and 3931 are 1582's: a write in a transaction that cannot be committed ends its statement, a rollback to a savepoint of one ends the batch).
func TestWhatAnErrorDoesToItsBatch(t *testing.T) {
	for n, want := range map[int]Fate{
		8134: Statement, 8115: Statement, 220: Statement, 232: Statement, 2627: Statement, 2601: Statement, 515: Statement, 547: Statement,
		2628: Statement, 512: Statement, 3701: Statement, 2812: Statement, 266: Statement, 3902: Statement, 3903: Statement, 6401: Statement, 3930: Statement,
		245: BatchRollback, 241: BatchRollback, 8114: BatchRollback, 8169: BatchRollback, 289: BatchRollback, 3623: BatchRollback, 2714: BatchRollback, 3931: BatchRollback,
		207: Batch, 208: Batch, 50000: Batch, 102: Batch, 0: Batch,
	} {
		if got := FateOf(numbered(n)); got != want {
			t.Errorf("Msg %d: fate %d, want %d", n, got, want)
		}
	}
	if got := FateOf(raised{numbered(50000)}); got != Statement {
		t.Errorf("a RAISERROR: fate %d, want the statement", got)
	}
	if got := FateOf(thrown{numbered(50000)}); got != Batch {
		t.Errorf("a THROW: fate %d, want the batch", got)
	}
}

// The errors SQL Server finds before the batch runs, the ones that end only an EXEC, and the ones SET XACT_ABORT does not end the batch for (1563).
func TestWhenAnErrorIsFoundAndWhatItEnds(t *testing.T) {
	for n, c := range map[int]struct{ compile, scope, parse bool }{
		102: {true, true, true}, 174: {true, true, true}, 155: {true, true, true}, 131: {true, true, true}, 134: {true, true, true},
		2717: {true, true, true},
		209:  {true, true, false}, 8120: {true, true, false}, 4104: {true, true, false}, 243: {true, true, false}, 108: {true, true, false},
		207: {false, true, false}, 208: {false, true, false}, 213: {false, true, false},
		8134: {false, false, false}, 245: {false, false, false}, 2714: {false, false, false},
	} {
		if got := Compile(numbered(n)); got != c.compile {
			t.Errorf("Msg %d: compile %v, want %v", n, got, c.compile)
		}
		if got := Scope(numbered(n)); got != c.scope {
			t.Errorf("Msg %d: scope %v, want %v", n, got, c.scope)
		}
		if got := Parse(numbered(n)); got != c.parse {
			t.Errorf("Msg %d: parse %v, want %v", n, got, c.parse)
		}
	}
	if !Immune(raised{numbered(50000)}) || !Immune(numbered(3701)) || Immune(numbered(8134)) || Immune(thrown{numbered(50000)}) {
		t.Error("SET XACT_ABORT ON leaves a RAISERROR and a DROP of a name that is not there alone, and no other error")
	}
}

type foundBefore struct {
	numbered
	read bool
}

func (e foundBefore) SQLCompiled() bool { return e.read }

// A name made twice is Msg 2714 whether SQL Server finds it as it reads the batch or as the batch runs, so the error says which (1555): the first is found before the batch runs, ends only an EXEC and is no end of the batch for XACT_ABORT, and the second is none of them.
func TestAnErrorThatSaysItWasFoundWhileTheBatchWasRead(t *testing.T) {
	for _, c := range []struct {
		err                   error
		compile, scope, parse bool
	}{
		{foundBefore{numbered(2714), true}, true, true, true},
		{foundBefore{numbered(2714), false}, false, false, false},
		{foundBefore{numbered(50000), true}, true, true, true},
	} {
		if got := Compile(c.err); got != c.compile {
			t.Errorf("%+v: compile %v, want %v", c.err, got, c.compile)
		}
		if got := Scope(c.err); got != c.scope {
			t.Errorf("%+v: scope %v, want %v", c.err, got, c.scope)
		}
		if got := Parse(c.err); got != c.parse {
			t.Errorf("%+v: parse %v, want %v", c.err, got, c.parse)
		}
	}
}
