// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// StarSourceError is what SQL Server says of a * with no table to read (Msg 263) and of an alias.* whose alias names none of the query's sources (Msg 107).
func StarSourceError(q *tds.Query) error {
	star := len(q.Select) == 0
	for _, it := range q.Select {
		star = star || isStar(it)
	}
	if !star {
		return nil
	}
	if q.Table == "" && q.FromSub == nil && q.FromFunc == nil && len(q.Joins) == 0 {
		return &sqlError{263, "Must specify table to select from."}
	}
	exposed := exposedNames(q)
	for _, it := range q.Select {
		if qual, ok := strings.CutSuffix(it.Column, ".*"); ok && !exposed[strings.ToLower(qual)] {
			return &sqlError{107, "The column prefix '" + qual + "' does not match with a table name or alias name used in the query."}
		}
	}
	return nil
}

// exposedNames are the names a query's FROM puts in scope, in lower case: each table or alias, a function, a pivot.
func exposedNames(q *tds.Query) map[string]bool {
	exposed := map[string]bool{}
	add := func(alias, table string) {
		if alias != "" {
			table = alias
		}
		if table != "" {
			exposed[strings.ToLower(table)] = true
		}
	}
	add(q.FromAlias, q.Table)
	if q.FromFunc != nil {
		add(q.FromAlias, q.FromFunc.Name)
	}
	for _, j := range q.Joins {
		add(j.Alias, j.Table)
		if j.FromFunc != nil {
			add(j.Alias, j.FromFunc.Name)
		}
	}
	if q.Pivot != nil {
		add(q.Pivot.Alias, "")
	}
	if q.Unpivot != nil {
		add(q.Unpivot.Alias, "")
	}
	return exposed
}
