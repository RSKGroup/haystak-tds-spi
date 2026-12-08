// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
)

// setItem is one column = value of the SET list of an UPDATE; name is the variable it also sets (`SET @v = col = value`).
type setItem struct{ col, op, value, name string }

// varSet is a variable the SET list sets from an expression of the row.
type varSet struct{ name, expr string }

// setItems cuts the SET list into its column items and the variables it sets; false for a list it cannot cut, and for a variable the statement was not given to set.
func setItems(ctx context.Context, sets []string) (items []setItem, vars []varSet, ok bool) {
	as := routines.AssignFrom(ctx)
	for _, set := range sets {
		col, op, value, ok := batch.SplitAssignment(set)
		if !ok {
			return nil, nil, false
		}
		if !strings.HasPrefix(col, "@") {
			items = append(items, setItem{col: col, op: op, value: value})
			continue
		}
		name := strings.ToLower(col[1:])
		if as.Type(name) == "" {
			return nil, nil, false
		}
		if c, o, v, ok := batch.SplitAssignment(value); ok && plainColumn(c) {
			items = append(items, setItem{c, o, v, name})
			continue
		}
		vars = append(vars, varSet{name, value})
	}
	return items, vars, true
}

// plainColumn is whether s is the name of a column, bracketed or not, and no expression.
func plainColumn(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if s[0] == '[' {
		return strings.Count(s, "]") == 1 && s[len(s)-1] == ']'
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; c != '_' && c != '.' && c != '#' && c != '$' && (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}

// varCast is expr as the variable of the declared type typ takes it.
func varCast(expr, typ string) string {
	if strings.EqualFold(typ, "sysname") {
		typ = "nvarchar(128)"
	}
	return "CAST((" + expr + ") AS " + typ + ")"
}
