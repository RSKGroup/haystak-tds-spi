// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"slices"
	"strings"
)

// txSnapshot is a copy of the #temp tables of the stores a transaction ran in, taken where the transaction or a savepoint began; the table variables are left out, as SQL Server does not roll them back.
type txSnapshot map[*tempStore]map[string]*tempTable

func isVariableTable(key string) bool { return strings.HasPrefix(key, "#@") }

// snapshotTables copies the tables of s and of the stores it sees through.
func snapshotTables(s *tempStore) txSnapshot {
	snap := txSnapshot{}
	for ; s != nil; s = s.parent {
		s.mu.Lock()
		tabs := make(map[string]*tempTable, len(s.tables))
		for k, t := range s.tables {
			if !isVariableTable(k) {
				tabs[k] = t.clone()
			}
		}
		s.mu.Unlock()
		snap[s] = tabs
	}
	return snap
}

// restoreTables puts the tables back as the snapshot has them: a table the transaction made is gone, one it dropped is back, and the rows and columns of the others are the snapshot's; the identity counters of a table that is still there stay where the transaction left them, as SQL Server does not give a number back. s is the scope the rollback runs in.
func restoreTables(s *tempStore, snap txSnapshot) {
	for st, tabs := range snap {
		st.mu.Lock()
		for k := range st.tables {
			if _, kept := tabs[k]; !kept && !isVariableTable(k) {
				delete(st.tables, k)
			}
		}
		for k, c := range tabs {
			fresh := c.clone()
			if live, ok := st.tables[k]; ok && live.id == fresh.id && len(live.next) == len(fresh.next) {
				fresh.next = slices.Clone(live.next)
			}
			if live, ok := st.tables[k]; ok {
				*live = *fresh
			} else {
				st.tables[k] = fresh
			}
		}
		st.mu.Unlock()
	}
	for ; s != nil; s = s.parent { // a scope that was made after the snapshot holds only what the transaction made
		if _, had := snap[s]; !had {
			s.mu.Lock()
			for k := range s.tables {
				if !isVariableTable(k) {
					delete(s.tables, k)
				}
			}
			s.mu.Unlock()
		}
	}
}

// clone is a copy of the table that shares nothing a statement changes: the rows, the columns and the identity counters; the keys it has seen are worked out again from the rows.
func (t *tempTable) clone() *tempTable {
	c := *t
	c.cols = slices.Clone(t.cols)
	c.decls = slices.Clone(t.decls)
	c.next = slices.Clone(t.next)
	c.step = slices.Clone(t.step)
	c.computed = slices.Clone(t.computed)
	c.keys = slices.Clone(t.keys)
	c.checks = slices.Clone(t.checks)
	c.exact = slices.Clone(t.exact)
	c.order = slices.Clone(t.order)
	c.keyNames = slices.Clone(t.keyNames)
	c.checkNames = slices.Clone(t.checkNames)
	c.rows = make([][]any, len(t.rows))
	for i, r := range t.rows {
		c.rows[i] = slices.Clone(r)
	}
	c.seen = nil
	return &c
}
