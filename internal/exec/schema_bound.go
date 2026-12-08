// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"cmp"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// scopeName is a name a FROM source goes by; object is set for a table or view written unaliased, which a schema, and a database, may qualify.
type scopeName struct {
	name, schema, db string
	object           bool
}

func scopeNames(q *tds.Query) []scopeName {
	var out []scopeName
	add := func(table, schema, db, alias, written string, sub bool, fn *tds.TableFunc) {
		switch {
		case fn != nil:
			out = append(out, scopeName{name: cmp.Or(alias, fn.Name)})
		case table != "" && alias == "" && !strings.Contains(written, ".") && isCTEName(q, table):
			out = append(out, scopeName{name: table})
		case table != "" && alias == "":
			out = append(out, scopeName{table, schema, db, true})
		case sub && alias != "" && strings.EqualFold(alias, bareName(written)) && !isCTEName(q, written):
			out = append(out, scopeName{alias, schema, db, true})
		case alias != "":
			out = append(out, scopeName{name: alias})
		}
	}
	add(q.Table, q.Schema, q.Database, q.FromAlias, q.Written, q.FromSub != nil, q.FromFunc)
	for _, j := range q.Joins {
		add(j.Table, j.Schema, j.Database, j.Alias, j.Written, j.FromSub != nil, j.FromFunc)
	}
	if q.Pivot != nil {
		add("", "", "", q.Pivot.Alias, "", false, nil)
	}
	if q.Unpivot != nil {
		add("", "", "", q.Unpivot.Alias, "", false, nil)
	}
	return out
}

func isCTEName(q *tds.Query, name string) bool {
	for k := range q.CTEs {
		if strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}

// schemaUnbound is whether a column written [database.]schema.table.column goes to a source of q that is not in that schema, or in that database: a table or view written unaliased is in its schema (dbo where none is written), and an alias, a derived table, a WITH name or a function is in none. A name that no source of q goes by is left to the check of its table; a name of more than four parts has no server to go to.
func schemaUnbound(q *tds.Query, env *Env, name string) bool {
	parts := strings.Split(qualifierOf(name), ".")
	switch {
	case len(parts) < 2:
		return false
	case len(parts) > 3:
		return true
	}
	table, schema, db := parts[len(parts)-1], cmp.Or(parts[len(parts)-2], "dbo"), ""
	if len(parts) == 3 {
		db = parts[0]
	}
	exposed := false
	for _, s := range scopeNames(q) {
		if !strings.EqualFold(s.name, table) {
			continue
		}
		exposed = true
		if s.object && inSchema(s, env, schema, db) {
			return false
		}
	}
	return exposed
}

func inSchema(s scopeName, env *Env, schema, db string) bool {
	if strings.HasPrefix(s.name, "#") {
		return true
	}
	own := s.schema
	if own == "" {
		own = "dbo"
	}
	if !strings.EqualFold(own, schema) {
		return false
	}
	if db == "" {
		return true
	}
	home := s.db
	if home == "" && env != nil {
		home = env.CurrentDB
	}
	return strings.EqualFold(home, db)
}
