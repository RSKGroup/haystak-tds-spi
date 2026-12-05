// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

type outerKey struct{}

// outerSources says which column of an enclosing query each literal bound into a sub-select stands for, and how that query names the table the column is in; up is the same for the query enclosing that one.
type outerSources struct {
	cols map[*tds.ValueExpr]string
	from func(string) (string, string, bool)
	up   *outerSources
}

func (o *outerSources) lookup(ve *tds.ValueExpr) (string, string, bool) {
	for ; o != nil; o = o.up {
		if col, ok := o.cols[ve]; ok {
			return o.from(col)
		}
	}
	return "", "", false
}

// outerSourceOf is the lookup of the table and own name of the enclosing column a bound literal stands for, nil where ctx runs no sub-select of an outer row.
func outerSourceOf(ctx context.Context) func(*tds.ValueExpr) (string, string, bool) {
	o, _ := ctx.Value(outerKey{}).(*outerSources)
	if o == nil {
		return nil
	}
	return o.lookup
}

// noteOuterColumns is the note a binder takes for the columns of q's row it binds, and the context to run the bound sub-select in, which carries what the note heard.
func noteOuterColumns(ctx context.Context, q *tds.Query, cols []catalog.Column, idx map[string]int) (func() context.Context, func(*tds.ValueExpr, string)) {
	var o *outerSources
	note := func(ve *tds.ValueExpr, col string) {
		if o == nil {
			up, _ := ctx.Value(outerKey{}).(*outerSources)
			o = &outerSources{cols: map[*tds.ValueExpr]string{}, up: up, from: func(col string) (string, string, bool) {
				from := exec.ColumnSource(q, cols, idx, currentDB(ctx))
				if from == nil {
					return "", "", false
				}
				return from(col)
			}}
		}
		o.cols[ve] = col
	}
	run := func() context.Context {
		if o == nil {
			return ctx
		}
		return context.WithValue(ctx, outerKey{}, o)
	}
	return run, note
}
