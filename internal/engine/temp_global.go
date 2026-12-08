// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"
	"sync"
)

// TempGlobals holds the ## tables of one server: every session made with it sees the same ones. A table lives until the session that made it ends and no other session is using it, a session using it being one whose running batch has named it or whose open transaction has written it.
type TempGlobals struct {
	mu      sync.Mutex
	cond    *sync.Cond
	store   *tempStore                     // the tables
	owner   map[string]*tempStore          // the root store of the session that made each table
	run     *tempStore                     // the session whose running batch has a ## table in sight: one batch at a time
	touched map[string]bool                // the tables that batch has named
	users   map[string]map[*tempStore]bool // the sessions whose open transaction has written a table
	doomed  map[string]bool                // the tables whose maker is gone, dropped when the last user lets go
	waiting int                            // the sessions held up until the running batch ends
}

// NewTempGlobals is an empty set of ## tables, for the sessions of one server to share.
func NewTempGlobals() *TempGlobals {
	g := &TempGlobals{
		store:   newTempStore(nil),
		owner:   map[string]*tempStore{},
		touched: map[string]bool{},
		users:   map[string]map[*tempStore]bool{},
		doomed:  map[string]bool{},
	}
	g.cond = sync.NewCond(&g.mu)
	return g
}

func isGlobalTemp(key string) bool { return strings.HasPrefix(key, "##") }

// globals is the ## tables the store's session sees: the server's, or a set of its own for a session that was given none.
func (s *tempStore) globals() *TempGlobals {
	r := s.root()
	if r.glob == nil {
		r.glob = NewTempGlobals()
	}
	return r.glob
}

// enter lets the session that owns root run with the table in sight (waiting while another session's batch has one), and answers the store that holds the ## tables.
func (g *TempGlobals) enter(root *tempStore, key string) *tempStore {
	g.mu.Lock()
	g.idleLocked(root)
	g.run = root
	g.touched[key] = true
	g.mu.Unlock()
	return g.store
}

// idleLocked waits until no batch but the root session's runs.
func (g *TempGlobals) idleLocked(root *tempStore) {
	for g.run != nil && g.run != root {
		g.waiting++
		g.cond.Wait()
		g.waiting--
	}
}

// release ends the batch of the session: another session's batch may run, and a table left with no user and no maker goes.
func (g *TempGlobals) release(root *tempStore) {
	g.mu.Lock()
	if g.run == root {
		g.run, g.touched = nil, map[string]bool{}
		g.sweepLocked(root)
		g.cond.Broadcast()
	}
	g.mu.Unlock()
}

// made records the session that made the table.
func (g *TempGlobals) made(root *tempStore, key string) {
	g.mu.Lock()
	g.owner[key] = root
	g.mu.Unlock()
}

// forget drops what is known of a table that is gone.
func (g *TempGlobals) forget(key string) {
	g.mu.Lock()
	g.forgetLocked(key)
	g.mu.Unlock()
}

func (g *TempGlobals) forgetLocked(key string) {
	delete(g.owner, key)
	delete(g.doomed, key)
	delete(g.users, key)
}

// inUseLocked is whether a session but root has the table in sight: its batch is running with the table named, or an open transaction has written it.
func (g *TempGlobals) inUseLocked(key string, root *tempStore) bool {
	return g.run != nil && g.run != root && g.touched[key] || len(g.users[key]) > 0
}

// dropOwnedBy ends the tables that the session made: at once where no other session uses one, otherwise when the last user lets go.
func (g *TempGlobals) dropOwnedBy(root *tempStore) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for key, o := range g.owner {
		if o != root {
			continue
		}
		if g.inUseLocked(key, root) {
			g.doomed[key] = true
			delete(g.owner, key)
			continue
		}
		g.dropLocked(key)
	}
}

func (g *TempGlobals) dropLocked(key string) {
	g.store.mu.Lock()
	delete(g.store.tables, key)
	g.store.mu.Unlock()
	g.forgetLocked(key)
}

// sweepLocked drops the tables of a maker that is gone which no session uses now.
func (g *TempGlobals) sweepLocked(root *tempStore) {
	for key := range g.doomed {
		if !g.inUseLocked(key, root) {
			g.dropLocked(key)
		}
	}
}

// writer records that the open transaction of the session has written the table.
func (g *TempGlobals) writer(root *tempStore, key string) {
	g.mu.Lock()
	if g.users[key] == nil {
		g.users[key] = map[*tempStore]bool{}
	}
	g.users[key][root] = true
	g.mu.Unlock()
}

// leave is the end of the session's transaction: it uses no table by writing it any more.
func (g *TempGlobals) leave(root *tempStore) {
	g.mu.Lock()
	for key, u := range g.users {
		delete(u, root)
		if len(u) == 0 {
			delete(g.users, key)
		}
	}
	g.sweepLocked(root)
	g.mu.Unlock()
}

// globalCopy is a ## table as it was before the open transaction first wrote it: nil where the transaction made it, and the session that made it.
type globalCopy struct {
	t     *tempTable
	owner *tempStore
}

// copyOf is the table now, for the transaction's rollback to go back to.
func (g *TempGlobals) copyOf(root *tempStore, key string) globalCopy {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.idleLocked(root)
	g.store.mu.Lock()
	defer g.store.mu.Unlock()
	if t, ok := g.store.tables[key]; ok {
		return globalCopy{t: t.txClone(), owner: g.owner[key]}
	}
	return globalCopy{}
}

// putBack makes each table as its copy has it: a table the transaction made is gone, one it dropped is back with its maker.
func (g *TempGlobals) putBack(root *tempStore, copies map[string]globalCopy) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.idleLocked(root)
	g.store.mu.Lock()
	defer g.store.mu.Unlock()
	for key, c := range copies {
		if c.t == nil {
			delete(g.store.tables, key)
			delete(g.owner, key)
			delete(g.doomed, key)
			continue
		}
		fresh := c.t.txClone()
		if live, ok := g.store.tables[key]; ok {
			*live = *fresh
		} else {
			g.store.tables[key] = fresh
			if c.owner != nil {
				g.owner[key] = c.owner
			}
		}
	}
}
