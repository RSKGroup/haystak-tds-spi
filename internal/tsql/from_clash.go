// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

type fromSource struct {
	alias, written, bare string
	cte                  bool
}

func (s fromSource) exposed() string {
	if s.alias != "" {
		return s.alias
	}
	return s.bare
}

// correlation reports a source SQL Server reads as a correlation name: one with an alias, and a WITH name read as it is.
func (s fromSource) correlation() bool { return s.alias != "" || s.cte }

func tableSource(ctes map[string]*tds.Query, db, schema, table, alias string) fromSource {
	s := fromSource{alias: alias, bare: table, written: table}
	if table == "" {
		return s
	}
	for _, part := range []string{schema, db} {
		if part != "" {
			s.written = part + "." + s.written
		}
	}
	for name := range ctes {
		s.cte = s.cte || strings.EqualFold(name, table)
	}
	s.cte = s.cte && schema == ""
	return s
}

// fromClash is Msg 1011, 1012 or 1013 for the sources of a FROM clause whose exposed names are alike: two correlation names, a correlation name that is also a table's, two tables of one name; the error comes with the number of sources it takes to see it.
func fromClash(q *tds.Query, ctes map[string]*tds.Query) error {
	if len(q.Joins) == 0 {
		return nil
	}
	src := []fromSource{tableSource(ctes, q.Database, q.Schema, q.Table, q.FromAlias)}
	if q.FromFunc != nil && q.FromAlias == "" {
		src[0].bare = q.FromFunc.Name
	}
	for _, j := range q.Joins {
		s := tableSource(ctes, j.Database, j.Schema, j.Table, j.Alias)
		if j.FromFunc != nil && j.Alias == "" {
			s.bare = j.FromFunc.Name
		}
		src = append(src, s)
	}
	for i := 1; i < len(src); i++ {
		for j := 0; j < i; j++ {
			e, l := src[j], src[i]
			if e.exposed() == "" || !strings.EqualFold(e.exposed(), l.exposed()) {
				continue
			}
			switch {
			case e.correlation() && l.correlation():
				return &clashError{sqlError{1011, "The correlation name '" + l.exposed() + "' is specified multiple times in a FROM clause."}, i + 1}
			case e.correlation() || l.correlation():
				alias, table := e, l
				if l.correlation() {
					alias, table = l, e
				}
				return &clashError{sqlError{1012, "The correlation name '" + alias.exposed() + "' has the same exposed name as table '" + table.written + "'."}, i + 1}
			default:
				return &clashError{sqlError{1013, "The objects \"" + l.written + "\" and \"" + e.written + "\" in the FROM clause have the same exposed names. Use correlation names to distinguish them."}, i + 1}
			}
		}
	}
	return nil
}

type clashError struct {
	sqlError
	sources int
}

// Sources is how many sources of the FROM clause the engine has read when it can raise the error.
func (e *clashError) Sources() int { return e.sources }
