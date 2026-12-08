// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package collate

import (
	"slices"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// maxDepth bounds how many derived tables deep Carried reads, which a WITH name that reads itself never gets out of.
const maxDepth = 32

// Carried is the COLLATE each column a derived table or a WITH name answers carries, by the column's name lower-cased: that of a COLLATE written in its select item, and that of a column of the FROM it passes on as it is or through a function that keeps the collation. A column of a set operation is named by its first SELECT and carries the COLLATE of the same place in any of them; a column that carries none is not in the map, and nil is no column at all.
func Carried(q *tds.Query) map[string]string {
	return carried(q, 0, nil)
}

// carried is Carried for a query nested depth deep, where the WITH names of the queries around it, scope, are those it reads where it has none of its own.
func carried(q *tds.Query, depth int, scope map[string]*tds.Query) map[string]string {
	if q == nil || depth > maxDepth {
		return nil
	}
	if q.CTEs != nil {
		scope = q.CTEs
	}
	var out map[string]string
	put := func(name, label string) {
		if name == "" || label == "" {
			return
		}
		if out == nil {
			out = map[string]string{}
		}
		if _, taken := out[key(name)]; !taken {
			out[key(name)] = label
		}
	}
	var names []string // the names the first SELECT gives its columns, which the others take by place
	for arm := q; arm != nil; arm = arm.Union {
		if arm != q && (starred(q) || starred(arm)) {
			continue // the places of the columns of a SELECT with a * are not known
		}
		src := carriedSources(arm, depth, scope) // the WITH of a set operation is hung on its first SELECT, and is read by every one
		read := func(name string) string { return src[key(name)] }
		if len(arm.Select) == 0 {
			for name, label := range src { // SELECT *: every column of the FROM
				put(name, label)
			}
		}
		for at, it := range arm.Select {
			if star(it) {
				for name, label := range src {
					put(name, label)
				}
				continue
			}
			name := itemName(it)
			switch {
			case arm == q:
				names = append(names, name)
			case at < len(names):
				name = names[at]
			default:
				continue
			}
			put(name, itemLabel(it, read))
		}
	}
	return out
}

// itemLabel is the COLLATE a select item answers where the columns it reads carry the COLLATE read gives them.
func itemLabel(it tds.SelectItem, read func(string) string) string {
	switch {
	case it.Expr != nil:
		return of(it.Expr, read)
	case it.Agg == tds.AggMin || it.Agg == tds.AggMax:
		if it.ArgExpr != nil {
			return of(it.ArgExpr, read)
		}
		return read(it.Arg)
	case it.Window != nil:
		if windowKeeps[strings.ToUpper(it.Window.Func)] && len(it.Window.Args) > 0 {
			return of(it.Window.Args[0], read)
		}
		return ""
	}
	return read(it.Column) // a column of the FROM, or nothing where the item is none
}

// windowKeeps are the window functions that answer a value of the column they were given, which keeps its collation.
var windowKeeps = map[string]bool{"MIN": true, "MAX": true, "FIRST_VALUE": true, "LAST_VALUE": true, "LAG": true, "LEAD": true}

// Carrying is the select items of q where each that answers a COLLATE a derived table or a WITH name of its FROM carries has it written on it, as a set operation reads the COLLATE of its columns; the items are for that reading alone.
func Carrying(q *tds.Query) []tds.SelectItem {
	src := carriedSources(q, 0, q.CTEs)
	read := func(name string) string { return src[key(name)] }
	out := slices.Clone(q.Select)
	for i, it := range out {
		if it.Agg != tds.AggNone {
			continue
		}
		if label := itemLabel(it, read); label != "" {
			out[i].Expr = &tds.ValueExpr{Kind: tds.ValCol, Col: it.Column, Collate: label}
		}
	}
	return out
}

// carriedSources is the COLLATE the columns of the FROM of q carry, by name; a name two sources answer with another COLLATE each carries none.
func carriedSources(q *tds.Query, depth int, scope map[string]*tds.Query) map[string]string {
	var out map[string]string
	add := func(m map[string]string) {
		for name, label := range m {
			if out == nil {
				out = map[string]string{}
			}
			if had, taken := out[name]; !taken {
				out[name] = label
			} else if had != label {
				out[name] = "" // two sources answer the name with another COLLATE each: it names no one column
			}
		}
	}
	source := func(table, schema string, sub *tds.Query) {
		switch {
		case sub != nil:
			add(carried(sub, depth+1, scope))
		case table != "" && schema == "":
			add(carried(scope[table], depth+1, scope))
		}
	}
	source(q.Table, q.Schema, q.FromSub)
	for _, j := range q.Joins {
		source(j.Table, j.Schema, j.FromSub)
	}
	return out
}

// ColumnOf is the COLLATE the column name of a source carries, as the source says it by lower-cased name; the qualifier of a name is left out.
func ColumnOf(carried map[string]string, name string) string {
	return carried[key(name)]
}

func key(name string) string {
	if dot := strings.LastIndex(name, "."); dot >= 0 {
		name = name[dot+1:]
	}
	return strings.ToLower(name)
}

func star(it tds.SelectItem) bool {
	return it.Column == "*" || strings.HasSuffix(it.Column, ".*")
}

// itemName is the name a select item gives its column: its alias, else the column it reads.
func itemName(it tds.SelectItem) string {
	if it.Alias != "" {
		return it.Alias
	}
	return it.Column
}

// starred is whether a SELECT lists a * among its items, or is a bare * with none.
func starred(q *tds.Query) bool {
	if len(q.Select) == 0 {
		return true
	}
	for _, it := range q.Select {
		if star(it) {
			return true
		}
	}
	return false
}
