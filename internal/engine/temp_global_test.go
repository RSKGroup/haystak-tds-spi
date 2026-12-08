// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"runtime"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

func globalStores() (*TempGlobals, *tempStore, *tempStore) {
	g := NewTempGlobals()
	a, b := newTempStore(nil), newTempStore(nil)
	a.glob, b.glob = g, g
	return g, a, b
}

func hasGlobal(g *TempGlobals, name string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.store.mu.Lock()
	defer g.store.mu.Unlock()
	_, ok := g.store.tables[name]
	return ok
}

// A table whose maker has ended stays for the batch of another session that has it in sight, and goes when that batch ends (1554).
func TestATableWhoseMakerEndedStaysWhileAnotherBatchUsesIt(t *testing.T) {
	g, a, b := globalStores()
	a.create(&catalog.Table{Name: "##x"}, nil)
	g.release(a)
	if _, ok := b.get("##x"); !ok {
		t.Fatal("the second session does not see the table the first made")
	}
	g.dropOwnedBy(a)
	if !hasGlobal(g, "##x") {
		t.Error("the table went while the batch of another session had it in sight")
	}
	g.release(b)
	if hasGlobal(g, "##x") {
		t.Error("the table stayed after the batch that used it ended")
	}
}

// A table whose maker has ended goes at once when no other session uses it (1554).
func TestATableWhoseMakerEndedGoesAtOnceWhenNoneUsesIt(t *testing.T) {
	g, a, _ := globalStores()
	a.create(&catalog.Table{Name: "##y"}, nil)
	g.release(a)
	g.dropOwnedBy(a)
	if hasGlobal(g, "##y") {
		t.Error("the table stayed after its maker ended")
	}
}

// A table that another session dropped is not the maker's to drop when it ends: a table of the same name made since stays (1554).
func TestTheEndOfAMakerLeavesATableOfTheSameNameMadeSince(t *testing.T) {
	g, a, b := globalStores()
	a.create(&catalog.Table{Name: "##z"}, nil)
	g.release(a)
	b.drop("##z")
	b.create(&catalog.Table{Name: "##z"}, nil)
	g.release(b)
	g.dropOwnedBy(a)
	if !hasGlobal(g, "##z") {
		t.Error("the end of the first maker dropped the table the second made")
	}
}

// A session that names a ## table waits while another session's batch has one in sight, and goes on when that batch ends (1554).
func TestASessionWaitsForTheBatchThatHasATableInSight(t *testing.T) {
	g, a, b := globalStores()
	a.create(&catalog.Table{Name: "##w"}, nil) // a's batch runs
	done := make(chan struct{})
	go func() {
		b.get("##w")
		close(done)
	}()
	for {
		g.mu.Lock()
		waiting := g.waiting
		g.mu.Unlock()
		select {
		case <-done:
			t.Fatal("a session read a table while the batch of another had it in sight")
		default:
		}
		if waiting > 0 {
			break
		}
		runtime.Gosched()
	}
	g.release(a)
	<-done
}

// The end of a batch that never had a ## table in sight lets go of nothing a running batch holds (1554).
func TestTheEndOfAnotherSessionsBatchLetsGoOfNothing(t *testing.T) {
	g, a, b := globalStores()
	a.create(&catalog.Table{Name: "##r"}, nil) // a's batch runs
	g.release(b)
	g.mu.Lock()
	holder := g.run
	g.mu.Unlock()
	if holder != a {
		t.Error("a session that held nothing let go of the batch that runs")
	}
}

// A table the running batch of another session has not named goes with its maker at once (1554).
func TestATableTheRunningBatchDidNotNameGoesWithItsMaker(t *testing.T) {
	g, a, b := globalStores()
	a.create(&catalog.Table{Name: "##x"}, nil)
	g.release(a)
	b.create(&catalog.Table{Name: "##y"}, nil) // b's batch runs, with ##y in sight
	g.dropOwnedBy(a)
	if hasGlobal(g, "##x") {
		t.Error("a table stayed for a batch that never named it")
	}
	g.release(b)
}

// A table that was dropped while its maker's end waited is not dropped again for a table of the same name made since (1554).
func TestADroppedTableIsNotDroppedAgainWhenItsMakersEndWaits(t *testing.T) {
	g, a, b := globalStores()
	a.create(&catalog.Table{Name: "##d"}, nil)
	g.release(a)
	b.get("##d")     // b's batch runs with it in sight
	g.dropOwnedBy(a) // a ends: the drop waits for b
	b.drop("##d")    // b drops it
	b.create(&catalog.Table{Name: "##d"}, nil)
	g.release(b)
	if !hasGlobal(g, "##d") {
		t.Error("the end of the first maker's wait dropped the table made after it")
	}
}

// A write to a local table in an open transaction takes no hold on the ## tables (1554).
func TestAWriteToALocalTableTakesNoGlobalLock(t *testing.T) {
	g, a, _ := globalStores()
	var x txState
	x.count = 1
	x.noteWrites(a, "INSERT #local VALUES (1)")
	g.mu.Lock()
	holder := g.run
	g.mu.Unlock()
	if holder != nil {
		t.Error("a write to a # table held the ## tables")
	}
	if len(x.gbase) != 0 {
		t.Errorf("a write to a # table was noted as a ## write: %v", x.gbase)
	}
}
