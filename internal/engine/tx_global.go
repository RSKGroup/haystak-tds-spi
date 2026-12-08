// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

// A ## table is shared, so a rollback gives back only the tables that the transaction itself wrote, each as it was before the transaction's first write; the others are left as the sessions that use them have them.

// noteWrites is the ## tables that a statement is about to write in the open transaction: a table is copied before its first write, and its writer is a user of it until the transaction ends.
func (x *txState) noteWrites(store *tempStore, stmt string) {
	names := tempWriteNames(stmt)
	if store == nil {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.count == 0 {
		return
	}
	g, root := store.globals(), store.root()
	for _, name := range names {
		key := normTemp(name)
		if !isGlobalTemp(key) {
			continue
		}
		g.enter(root, key)
		if _, seen := x.gbase[key]; !seen {
			if x.gbase == nil {
				x.gbase = map[string]globalCopy{}
			}
			x.gbase[key] = g.copyOf(root, key)
		}
		g.writer(root, key)
	}
}

// globalsNow is the ## tables the transaction has written so far, as they are now: what a savepoint goes back to.
func (x *txState) globalsNow(store *tempStore) map[string]globalCopy {
	if len(x.gbase) == 0 || store == nil {
		return nil
	}
	g, root := store.globals(), store.root()
	now := make(map[string]globalCopy, len(x.gbase))
	for key := range x.gbase {
		now[key] = g.copyOf(root, key)
	}
	return now
}

// restoreGlobalsTo gives back the ## tables the transaction wrote: each as the savepoint had it, or as it was before the first write where the savepoint is before that (nil is the whole transaction).
func (x *txState) restoreGlobalsTo(store *tempStore, at map[string]globalCopy) {
	if len(x.gbase) == 0 || store == nil {
		return
	}
	back := make(map[string]globalCopy, len(x.gbase))
	for key, first := range x.gbase {
		if c, ok := at[key]; ok {
			back[key] = c
		} else {
			back[key] = first
		}
	}
	store.globals().putBack(store.root(), back)
}

// letGoOfGlobals is the end of the transaction: its writes are done, and a table whose maker is gone goes if no one else uses it.
func (x *txState) letGoOfGlobals(store *tempStore) {
	x.gbase = nil
	if store != nil {
		store.globals().leave(store.root())
	}
}
