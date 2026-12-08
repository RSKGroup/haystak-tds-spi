// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// rowPosColumn is the column a read for an UPDATE or a DELETE adds to the table it changes: the position of each row.
const rowPosColumn = "%rowpos"

type rowPosKey struct{}

func withRowPos(ctx context.Context, table string) context.Context {
	return context.WithValue(ctx, rowPosKey{}, normTemp(table))
}

func rowPosFor(ctx context.Context) string {
	name, _ := ctx.Value(rowPosKey{}).(string)
	return name
}

// execTempModify runs an UPDATE or a DELETE of a temporary table or a table variable: the SELECT of the row positions and of the new values (the SET read as expressions, the FROM, the joins and the WHERE as the SELECT reads them) runs first, and its rows change the table, each row once. A statement it cannot cut or whose table is not one of the session's goes on as before.
func execTempModify(ctx context.Context, b tds.Backend, sql string) (bool, int64, tds.Rows, error) {
	var out tds.Rows
	handled, n, err := execTempModifyRun(ctx, b, sql, &out)
	return handled, n, out, err
}

// execTempModifyRun is execTempModify with the rows of an OUTPUT clause for the client put in out.
func execTempModifyRun(ctx context.Context, b tds.Backend, sql string, res *tds.Rows) (bool, int64, error) {
	s := tempStoreFrom(ctx)
	if s == nil {
		return false, 0, nil
	}
	if lead := leadKeyword(sql); lead != "UPDATE" && lead != "DELETE" {
		return false, 0, nil
	}
	m, ok := batch.ParseModify(sql)
	if !ok {
		return false, 0, nil
	}
	name := m.Target
	if !isTempName(name) {
		table, found := batch.FromTable(m.From, m.Target)
		if !found || !isTempName(table) {
			return false, 0, nil
		}
		name = table
	}
	var hints []targetHint
	if m.Hinted || m.Unclosed {
		kind, with := byte('D'), "WITH ("+m.Hints
		if m.Update {
			kind = 'U'
		}
		if !m.Unclosed {
			with += ")"
		}
		var err error
		if hints, _, err = refuseWith(with, strings.HasPrefix(normTemp(name), "#@"), kind); err != nil {
			return true, 0, err
		}
	}
	t, ok := s.get(name)
	if !ok {
		return true, 0, withState(208, "Invalid object name '"+strings.Trim(name, "[]\"")+"'.", 0)
	}
	items, vars, ok := setItems(ctx, m.Sets)
	if !ok {
		return false, 0, nil
	}
	list := make([]string, len(items))
	values := make([]string, len(items))
	targets := make([]int, len(items))
	for k, it := range items {
		col, op, value := it.col, it.op, it.value
		bare := bareColumn(col)
		at := -1
		for i, c := range t.cols {
			if strings.EqualFold(c.Name, bare) {
				at = i
			}
		}
		switch {
		case at < 0:
			return true, 0, &numberedError{207, "Invalid column name '" + bare + "'."}
		case t.cols[at].Identity:
			return true, 0, &numberedError{8102, "Cannot update identity column '" + t.cols[at].Name + "'."}
		case t.isComputed(at):
			return true, 0, t.computedRefused([]string{bare})
		}
		switch {
		case op != "":
			value = "(" + col + ") " + op + " (" + value + ")"
		case strings.EqualFold(value, "DEFAULT"):
			if value = "NULL"; t.cols[at].Default != "" {
				value = t.cols[at].Default
			}
		}
		values[k] = value
		list[k] = "(" + value + ")"
		if len(t.decls) == len(t.cols) && t.decls[at] != "" {
			list[k] = "CAST((" + value + ") AS " + t.decls[at] + ")"
		}
		targets[k] = at
		if it.name != "" {
			vars = append(vars, varSet{it.name, list[k]})
		}
	}
	if err := boundErrors(hints, name); err != nil {
		return true, 0, err
	}
	pos, source, qual := "["+rowPosColumn+"]", m.Target, m.Target
	if m.From != "" {
		if isTempName(qual) {
			qual = batch.FromAlias(m.From, qual)
		}
		pos, source = qual+"."+pos, m.From
	}
	var others []string
	for _, src := range batch.FromSources(m.From) {
		if !strings.EqualFold(src, strings.Trim(qual, "[]\"")) {
			others = append(others, src)
		}
	}
	var out *outputSpec
	if m.Output != "" {
		out = &outputSpec{items: m.Output, into: m.Into, old: true, new: m.Update, sources: others}
		if err := out.bind(s, t); err != nil {
			return true, 0, err
		}
	}
	var sel strings.Builder
	sel.WriteString("SELECT ")
	if m.Top != "" {
		sel.WriteString("TOP (" + m.Top + ") ")
		if m.Percent {
			sel.WriteString("PERCENT ")
		}
	}
	sel.WriteString(pos)
	for _, v := range list {
		sel.WriteString(", " + v)
	}
	var raw []int
	for k, at := range targets {
		if _, _, ok := lengthBound(declAt(t, at)); ok || t.binaryTarget(at) != "" {
			sel.WriteString(", (" + values[k] + ")")
			raw = append(raw, k)
		}
	}
	for _, v := range vars {
		sel.WriteString(", " + varCast(v.expr, routines.AssignFrom(ctx).Type(v.name)))
	}
	extra := 1 + len(list) + len(raw) + len(vars)
	if out != nil {
		for _, e := range out.extras {
			sel.WriteString(", " + e)
		}
	}
	sel.WriteString(" FROM " + source)
	if m.Where != "" {
		sel.WriteString(" WHERE " + m.Where)
	}
	bare := strings.Trim(qual, "[]\"")
	var found []catalog.Column
	var data [][]any
	rs, err := selectQuery(withRowPos(ctx, name), b, sel.String())
	if err == nil {
		found, data, err = materialize(rs)
	}
	if err != nil {
		return true, 0, t.typesFirst(ctx, b, err, targets, values, bare)
	}
	for e, k := range raw {
		if err := t.refuseForBinary(targets[k], found[1+len(targets)+e].Type); err != nil {
			return true, 0, err
		}
	}
	for _, row := range data {
		for e, k := range raw {
			if ansiWarnOffOf(ctx) {
				break
			}
			if err := t.truncation(targets[k], row[1+len(targets)+e]); err != nil {
				return true, 0, err
			}
		}
	}
	if err := t.refuseConstants(ctx, b, &m, targets, values, bare); err != nil {
		return true, 0, err
	}
	r := s.root()
	r.mu.Lock()
	hit := map[int]bool{}
	var order []int
	var news, olds, xrows [][]any
	var last []any
	for _, row := range data {
		at, ok := row[0].(int64)
		if !ok || hit[int(at)] || int(at) >= len(t.rows) {
			continue
		}
		hit[int(at)] = true
		last = row
		order = append(order, int(at))
		olds = append(olds, t.rows[at])
		xrows = append(xrows, row[extra:])
		if m.Update {
			changed := append([]any(nil), t.rows[at]...)
			for k, col := range targets {
				changed[col] = row[1+k]
			}
			news = append(news, changed)
		}
	}
	r.mu.Unlock()
	if m.Update {
		if err := t.enforceUpdate(ctx, b, order, news, targets); err != nil {
			return true, 0, err
		}
	}
	if out != nil {
		rows, err := out.emit(ctx, b, s, t, olds, news, found[extra:], xrows)
		if err != nil {
			return true, 0, err
		}
		*res = rows
	}
	r.mu.Lock()
	if m.Update {
		for i, at := range order {
			t.rows[at] = news[i]
		}
		r.mu.Unlock()
		if last != nil && len(vars) > 0 {
			as := routines.AssignFrom(ctx)
			as.Values = map[string]any{}
			for j, v := range vars {
				as.Values[v.name] = last[1+len(list)+len(raw)+j] // the variable takes the last row visited
			}
		}
		return true, int64(len(hit)), nil
	}
	kept := make([][]any, 0, len(t.rows))
	var gone [][]any
	for i, r := range t.rows {
		if hit[i] {
			gone = append(gone, r)
			continue
		}
		kept = append(kept, r)
	}
	t.rows = kept
	r.mu.Unlock()
	t.forgetKeys(ctx, b, gone)
	return true, int64(len(hit)), nil
}

// withRowPosColumn adds the position of each row to the columns and rows a read of the table named by the context returns.
func withRowPosColumn(ctx context.Context, name string, cols []catalog.Column, data [][]any) ([]catalog.Column, [][]any) {
	if rowPosFor(ctx) != normTemp(name) {
		return cols, data
	}
	cols = append(cols, catalog.Column{Name: rowPosColumn, Type: types.Type{Kind: types.Int64}})
	for i := range data {
		data[i] = append(data[i], int64(i))
	}
	return cols, data
}

func declAt(t *tempTable, k int) string {
	if len(t.decls) != len(t.cols) {
		return ""
	}
	return t.decls[k]
}
