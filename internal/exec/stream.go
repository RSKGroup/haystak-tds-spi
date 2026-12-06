// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"sort"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// A SELECT that reads a row it fails on, the rows before it sent to the client, answers those rows and then the error; SQL Server computes the select list and the WHERE of each row as it sends it, so only a statement that must read every row first (DISTINCT, an aggregate, a window, a sort on a computed term) answers the error alone.

// failingRows is the rows a statement answered before the error it then raised.
type failingRows struct {
	tds.Rows
	err error
}

func (r *failingRows) Err() error {
	if e := r.Rows.Err(); e != nil {
		return e
	}
	return r.err
}

// Pending is the error a statement raised once its rows were read, nil for a result that has none.
func Pending(rs tds.Rows) error {
	if f, ok := rs.(*failingRows); ok {
		return f.err
	}
	return nil
}

// CapStreamed is a result that ends with an error cut to n rows: SET ROWCOUNT stops the statement before it reaches the row that fails when the rows before it are n or more.
func CapStreamed(rs tds.Rows, n int) tds.Rows {
	f, ok := rs.(*failingRows)
	if !ok {
		return rs
	}
	if m, ok := f.Rows.(*memRows); ok && len(m.data) >= n {
		return &memRows{cols: m.cols, data: m.data[:n]}
	}
	return rs
}

// WithError is rs with err raised after its last row.
func WithError(rs tds.Rows, err error) tds.Rows { return &failingRows{Rows: rs, err: AfterRows(err)} }

// streamsRows says whether SQL Server sends the rows of q as it reads them: no DISTINCT, aggregate or window, no TOP that has WITH TIES, and an ORDER BY of columns of the source only, which it sorts before it computes the select list; a term that is a select list expression or an expression is computed first and sorted, so the error comes alone.
func streamsRows(q *tds.Query, idx map[string]int) bool {
	if q.Distinct || q.WithTies || isAggregate(q) || queryHasWindow(q) {
		return false
	}
	for _, o := range resolveOrderAliases(q.OrderBy, q.Select) {
		if _, ok := resolveCol(idx, o.Column); !ok {
			return false
		}
		for _, it := range q.Select {
			if it.Alias != "" && it.Column == "" && strings.EqualFold(it.Alias, o.Column) {
				return false
			}
		}
	}
	return true
}

// streamedBeforeError reads q one row at a time, in the order SQL Server sends them, up to the row that fails: the rows before it are the answer and the error of that row follows them. A TOP or an OFFSET that never reaches the row that fails answers without the error. It is false where the statement fails with no row to read, an error SQL Server raises when it compiles the statement and so alone, where no row came before the error, and where every row read, which is not the error that was raised.
func streamedBeforeError(cols []catalog.Column, data [][]any, q *tds.Query, env *Env) (tds.Rows, bool) {
	idx := indexCols(cols)
	if !streamsRows(q, idx) {
		return nil, false
	}
	if _, err := applyWith(cols, nil, q, env); err != nil {
		return nil, false
	}
	rows := data
	one := *q
	if q.Where != nil && (len(q.OrderBy) > 0 || q.LimitPercent) {
		rows = nil
		where := *q
		where.Select, where.OrderBy, where.Offset, where.Limit, where.LimitTop = nil, nil, 0, 0, false
		for _, row := range data {
			rs, err := applyWith(cols, [][]any{row}, &where, env)
			if err != nil {
				return nil, false
			}
			if got, ok := rs.(*memRows); ok && len(got.data) > 0 {
				rows = append(rows, row)
			}
		}
	}
	if len(q.OrderBy) > 0 {
		order := resolveOrderAliases(q.OrderBy, q.Select)
		rows = append([][]any(nil), rows...)
		sorter := *env
		sorter.collated, sorter.colType = q.Collated, colTypeOf(cols, idx)
		sort.SliceStable(rows, func(i, j int) bool { return less(idx, rows[i], rows[j], order, &sorter) })
	}
	one.OrderBy, one.Offset = nil, 0
	one.Limit, one.LimitTop = 0, false
	skip, limit := q.Offset, effLimit(q, len(rows))
	var out [][]any
	var outCols []catalog.Column
	var raised error
	cut := false
	for _, row := range rows {
		if limit > 0 && len(out) >= limit {
			cut = true
			break
		}
		if skip > 0 {
			skip--
			cut = true
			continue
		}
		rs, err := applyWith(cols, [][]any{row}, &one, env)
		if err != nil {
			raised = err
			break
		}
		got, ok := rs.(*memRows)
		if !ok {
			return nil, false
		}
		outCols = got.cols
		out = append(out, got.data...)
	}
	if len(out) == 0 || raised == nil && !cut {
		return nil, false
	}
	if raised == nil {
		return &memRows{cols: outCols, data: out}, true
	}
	return WithError(&memRows{cols: outCols, data: out}, raised), true
}
