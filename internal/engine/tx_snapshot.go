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
				tabs[k] = t.txClone()
			}
		}
		s.mu.Unlock()
		snap[s] = tabs
	}
	return snap
}

// restoreTables puts the tables back as the snapshot has them: a table the transaction made is gone, one it dropped is back, and the rows and columns of the others are the snapshot's; the identity counters stay where the transaction left them (a copy counts with its table), as SQL Server does not give a number back. s is the scope the rollback runs in.
func restoreTables(s *tempStore, snap txSnapshot) {
	for st, tabs := range snap {
		st.mu.Lock()
		for k := range st.tables {
			if _, kept := tabs[k]; !kept && !isVariableTable(k) {
				delete(st.tables, k)
			}
		}
		for k, c := range tabs {
			fresh := c.txClone()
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

// rowless is a copy of the table with its columns and its rules and none of its rows, for a statement to be read against; it shares only the identity counters, which no statement it is read for moves.
func (t *tempTable) rowless() *tempTable {
	c := *t
	c.cols = slices.Clone(t.cols)
	c.decls = slices.Clone(t.decls)
	c.step = slices.Clone(t.step)
	c.computed = slices.Clone(t.computed)
	c.keys = slices.Clone(t.keys)
	c.checks = slices.Clone(t.checks)
	c.exact = slices.Clone(t.exact)
	c.order = slices.Clone(t.order)
	c.keyNames = slices.Clone(t.keyNames)
	c.checkNames = slices.Clone(t.checkNames)
	c.seed = slices.Clone(t.seed)
	c.defNames = slices.Clone(t.defNames)
	c.indexes = make([]tempIndex, len(t.indexes))
	for i, x := range t.indexes {
		x.cols, x.include = slices.Clone(x.cols), slices.Clone(x.include)
		c.indexes[i] = x
	}
	if t.indexes == nil {
		c.indexes = nil
	}
	c.rows, c.seen = nil, nil
	return &c
}

// txClone is a copy of the table for a transaction's snapshot; it shares nothing a statement changes but the identity counters, which a rollback does not give back; the keys it has seen are worked out again from the rows.
func (t *tempTable) txClone() *tempTable {
	c := t.rowless()
	c.rows = make([][]any, len(t.rows))
	for i, r := range t.rows {
		c.rows[i] = slices.Clone(r)
	}
	return c
}
