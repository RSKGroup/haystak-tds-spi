// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sysviews

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

type shapeCol struct {
	col catalog.Column
	def any
}

func mcol(name string, k types.Kind, nullable bool) catalog.Column {
	t := types.Type{Kind: k, Nullable: nullable}
	if k == types.Time {
		t.Name = "datetime"
	}
	return catalog.Column{Name: name, Type: t}
}

// shapeView puts a view's columns in SQL Server's order and types; a column the builder holds no data for answers its default.
func shapeView(shape []shapeCol, cols []catalog.Column, rows [][]any) ([]catalog.Column, [][]any) {
	at := make(map[string]int, len(cols))
	for i, c := range cols {
		at[strings.ToLower(c.Name)] = i
	}
	out := make([]catalog.Column, len(shape))
	for i, s := range shape {
		out[i] = s.col
	}
	shaped := make([][]any, len(rows))
	for r, row := range rows {
		nr := make([]any, len(shape))
		for i, s := range shape {
			if j, ok := at[strings.ToLower(s.col.Name)]; ok {
				nr[i] = convertTo(s.col.Type.Kind, row[j])
			} else {
				nr[i] = s.def
			}
		}
		shaped[r] = nr
	}
	return out, shaped
}

func convertTo(k types.Kind, v any) any {
	switch k {
	case types.Bool:
		switch x := v.(type) {
		case int64:
			return x != 0
		case int:
			return x != 0
		}
	case types.Int8, types.Int16, types.Int32, types.Int64:
		if b, ok := v.(bool); ok {
			return boolInt(b)
		}
	}
	return v
}
