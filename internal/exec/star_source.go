// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// maxStarDots is how many dots the name before the .* of a star may hold: database.schema.table.* has two.
const maxStarDots = 2

// StarSourceError is what SQL Server says of a * with no table to read (Msg 263), of an alias.* with no table to read or whose alias names none of the query's sources, and of a schema.table.* or database.schema.table.* whose schema or database is not that of the table it names (Msg 107, with the prefix as written): one error for each star of the select list that is wrong, in the order it is written.
func StarSourceError(q *tds.Query, env *Env) error {
	noSource := q.Table == "" && q.FromSub == nil && q.FromFunc == nil && len(q.Joins) == 0
	if len(q.Select) == 0 && noSource {
		return &sqlError{263, "Must specify table to select from."}
	}
	for _, it := range q.Select {
		if qual, ok := strings.CutSuffix(it.Column, ".*"); ok && strings.Count(qual, ".") > maxStarDots {
			return &sqlError{117, "The column name '" + qual + "' contains more than the maximum number of prefixes. The maximum is 3."}
		}
	}
	exposed := exposedNames(q)
	var errs []error
	for _, it := range q.Select {
		if !isStar(it) {
			continue
		}
		qual, ok := strings.CutSuffix(it.Column, ".*")
		switch {
		case !ok && noSource:
			errs = append(errs, &sqlError{263, "Must specify table to select from."})
		case ok && (!exposed[strings.ToLower(bareName(qual))] || schemaUnbound(q, env, it.Column)):
			errs = append(errs, &sqlError{107, "The column prefix '" + qual + "' does not match with a table name or alias name used in the query."})
		}
	}
	return ErrorList(errs)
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
	// A PIVOT or UNPIVOT hides the names of the source it reads: only its own alias is in scope.
	if q.Pivot == nil && q.Unpivot == nil {
		add(q.FromAlias, q.Table)
		if q.FromFunc != nil {
			add(q.FromAlias, q.FromFunc.Name)
		}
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
