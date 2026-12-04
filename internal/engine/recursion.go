// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

const defaultRecursion = 100

type recursionKey struct{}

// recursionState is what one statement knows of its recursive WITH queries: the levels they may take, and the Msg 530 one of them has run into.
type recursionState struct {
	limit   int // -1 for MAXRECURSION 0, which is no limit
	pending error
}

func withRecursion(ctx context.Context, max int) context.Context {
	limit := defaultRecursion
	switch {
	case max < 0:
		limit = -1
	case max > 0:
		limit = max
	}
	return context.WithValue(ctx, recursionKey{}, &recursionState{limit: limit})
}

func recursionFrom(ctx context.Context) *recursionState {
	st, _ := ctx.Value(recursionKey{}).(*recursionState)
	return st
}

func recursionLimit(ctx context.Context) int {
	if st := recursionFrom(ctx); st != nil {
		return st.limit
	}
	return defaultRecursion
}

// runParsed runs one SELECT. A recursive WITH it reads may stop at the recursion limit; the block then either answers with that error alone, where it needs every row of its input before it sends one, or keeps the error for the end of its rows, where it sends rows as it reads them, unless a TOP has all its rows by then.
func runParsed(ctx context.Context, b tds.Backend, q *tds.Query) (tds.Rows, error) {
	st := recursionFrom(ctx)
	if st == nil || probing(ctx) {
		return runBlock(ctx, b, q)
	}
	saved := st.pending
	st.pending = nil
	rs, err := runBlock(ctx, b, q)
	if st.pending == nil {
		st.pending = saved
		return rs, err
	}
	if err != nil {
		return nil, err
	}
	if constantFalse(q.Where) {
		st.pending = saved
		return rs, nil
	}
	if blocksOnInput(q) {
		rs.Close()
		return nil, st.pending
	}
	cols, data, err := materialize(rs)
	if err != nil {
		return nil, err
	}
	if q.Union == nil && q.LimitTop && !q.LimitPercent && len(data) >= q.Limit {
		st.pending = saved
	}
	return exec.Apply(cols, data, &tds.Query{})
}

// blocksOnInput is whether a SELECT reads all of its input before it sends a row.
func blocksOnInput(q *tds.Query) bool {
	if len(q.OrderBy) > 0 || q.Distinct || len(q.GroupBy) > 0 || len(q.GroupingSets) > 0 || q.Having != nil || q.Offset > 0 || q.LimitPercent || len(q.Joins) > 0 || q.Pivot != nil || q.Unpivot != nil || exec.IsAggregate(q) {
		return true
	}
	for _, it := range q.Select {
		if it.Window != nil || windowIn(it.Expr) {
			return true
		}
	}
	return false
}

func windowIn(ve *tds.ValueExpr) bool {
	if ve == nil {
		return false
	}
	if ve.Kind == tds.ValWindow || ve.Window != nil {
		return true
	}
	for _, v := range append([]*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else}, ve.Args...) {
		if windowIn(v) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if windowIn(w.Match) || windowIn(w.Result) {
			return true
		}
	}
	return false
}

func pendingOf(ctx context.Context) error {
	if st := recursionFrom(ctx); st != nil {
		return st.pending
	}
	return nil
}

// settleSub is what a sub-select leaves of a recursion limit once the predicate that read it has its answer: EXISTS and IN stop reading when they have it, so a row found (or, for IN, any answer) takes the error away; NOT IN, ALL, and the others read every row and keep it.
func settleSub(ctx context.Context, before error, clears bool) error {
	st := recursionFrom(ctx)
	if st == nil || st.pending == nil || st.pending == before {
		return nil
	}
	if clears {
		st.pending = before
		return nil
	}
	return st.pending
}

// afterRows is the rows of a statement with the Msg 530 its recursive WITH raised once they were read.
func afterRows(rs tds.Rows, err error) (tds.Rows, error) {
	cols, data, merr := materialize(rs)
	if merr != nil {
		return nil, merr
	}
	out, aerr := exec.Apply(cols, data, &tds.Query{})
	if aerr != nil {
		return nil, aerr
	}
	return &failingRows{Rows: out, err: exec.AfterRows(err)}, nil
}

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

// constantFalse is a WHERE that compares literals and is never true, which SQL Server does not read the source for.
func constantFalse(e *tds.Expr) bool {
	switch {
	case e == nil:
		return false
	case e.Const != nil:
		return !*e.Const
	case e.Pred != nil:
		p := e.Pred
		l, ok := p.Value.(*tds.ValueExpr)
		if !ok || p.LeftExpr == nil || p.LeftExpr.Kind != tds.ValLit || l.Kind != tds.ValLit || p.LeftExpr.Bound || l.Bound || p.Sub != nil {
			return false
		}
		rs, err := exec.Apply(nil, [][]any{{}}, &tds.Query{Where: e})
		if err != nil {
			return false
		}
		_, data, err := materialize(rs)
		return err == nil && len(data) == 0
	case len(e.And) > 0:
		for _, c := range e.And {
			if constantFalse(c) {
				return true
			}
		}
	case len(e.Or) > 0:
		for _, c := range e.Or {
			if !constantFalse(c) {
				return false
			}
		}
		return true
	}
	return false
}
