// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// typingEnv reads the types of the columns of a source where no row is at hand.
func typingEnv(cols []catalog.Column, idx map[string]int) *Env {
	return &Env{srcCols: cols, srcIdx: idx, plans: &typePlans{}, colType: func(name string) (types.Type, bool) {
		if i, ok := resolveCol(idx, name); ok {
			return cols[i].Type, true
		}
		return types.Type{}, false
	}}
}

// sourceLabel is a table's name for error 260 where the statement kept no text of it: the database the session was in is left out, as the engine fills it in where the FROM names none.
func sourceLabel(database, schema, table, current string) string {
	switch {
	case database != "" && !strings.EqualFold(database, current):
		return database + "." + schema + "." + table
	case schema != "":
		return schema + "." + table
	}
	return table
}

// ColumnSource is columnSource for the engine, which names the table of a column of an enclosing query that a sub-select reads.
func ColumnSource(q *tds.Query, cols []catalog.Column, idx map[string]int, current string) func(string) (string, string, bool) {
	return columnSource(q, cols, idx, current)
}

// columnSource is the table each column of q's FROM comes from as error 260 names it, with the column's own name: a table by the text the FROM wrote for it (not its alias), a derived table by its alias; false where the source is none of those.
func columnSource(q *tds.Query, cols []catalog.Column, idx map[string]int, current string) func(string) (string, string, bool) {
	if q == nil {
		return nil
	}
	labels := map[string]string{}
	add := func(alias, database, schema, table, written string, derived bool) {
		switch {
		case derived && alias != "":
			labels[strings.ToLower(alias)] = alias
		case !derived && table != "":
			key := alias
			if key == "" {
				key = table
			}
			if written == "" {
				written = sourceLabel(database, schema, table, current)
			}
			labels[strings.ToLower(key)] = written
		}
	}
	add(q.FromAlias, q.Database, q.Schema, q.Table, q.Written, q.FromSub != nil)
	for _, j := range q.Joins {
		add(j.Alias, j.Database, j.Schema, j.Table, j.Written, j.FromSub != nil)
	}
	return func(col string) (string, string, bool) {
		i, ok := resolveCol(idx, col)
		if !ok {
			return "", "", false
		}
		name, own := cols[i].Name, cols[i].Name
		if dot := strings.LastIndex(name, "."); dot >= 0 {
			own = name[dot+1:]
			l, ok := labels[strings.ToLower(name[:dot])]
			return l, own, ok
		}
		if len(q.Joins) > 0 {
			return "", "", false
		}
		key := q.FromAlias
		if key == "" {
			key = q.Table
		}
		l, ok := labels[strings.ToLower(key)]
		return l, own, ok
	}
}
