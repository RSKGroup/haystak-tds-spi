// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// truncateTemp is TRUNCATE TABLE of a # table: its rows go and an IDENTITY column starts again at its seed, where a DELETE keeps counting; a name that is no # table is Msg 4701, as it is for a login with no right to a stored table.
func truncateTemp(ctx context.Context, b tds.Backend, s *tempStore, sql string) (bool, error) {
	p := newLx(sql)
	p.eat("TRUNCATE")
	if !p.eat("TABLE") {
		return true, p.syntax() // TRUNCATE #t, TRUNCATE @t, TRUNCATE foo: SQL Server wants TABLE there
	}
	ref, ok := p.tableRef()
	if !ok {
		return true, p.syntax()
	}
	name := ref.name()
	if isVariableName(name) {
		return true, &numberedError{102, "Incorrect syntax near '" + ownName(name) + "'."} // a table variable cannot be truncated
	}
	partitions := false
	if p.is(0, "WITH") {
		p.i++
		if !p.eatPunct("(") {
			return true, p.syntax()
		}
		partitions = p.is(0, "PARTITIONS") && p.isPunct(1, "(")
		depth := 1
		for ; !p.eof() && depth > 0; p.i++ {
			switch {
			case p.isPunct(0, "("):
				depth++
			case p.isPunct(0, ")"):
				if depth == 1 && !partitions {
					return true, p.syntax() // a list that is not PARTITIONS (...)
				}
				depth--
			case p.isPunct(0, ",") && depth == 1:
				return true, p.syntax() // PARTITIONS (...) is the one item
			}
		}
		if depth > 0 {
			return true, p.syntax()
		}
	}
	if !p.eof() {
		return true, p.syntax()
	}
	t, found := s.get(name)
	if !found {
		return true, &numberedError{4701, "Cannot find the object \"" + name + "\" because it does not exist or you do not have permissions."}
	}
	if partitions {
		return true, withState(7729, "Cannot specify partition number in the truncate table statement as the table '"+name+"' is not partitioned.", 3)
	}
	nt := t.clone()
	nt.align()
	nt.rows = nil
	copy(nt.next, nt.seed)
	s.replace(t, nt)
	resetRowCount(ctx) // @@ROWCOUNT is 0 after it
	return true, nil
}
