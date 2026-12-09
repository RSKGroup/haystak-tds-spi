// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

type collectKey struct{}

// nameCollector gathers the errors about the names of every source of a statement, which SQL Server sends together where a run stops at the first.
type nameCollector struct {
	errs    []error // the sources of the WITH clause and of the FROM clause, in the order they bind
	sub     []error // the sources of sub-selects, which come after
	clash   error
	seen    map[any]bool
	nested  int
	bad     map[string]bool // the WITH names whose own sources raised errors: a source that reads one ends the binding
	subStop bool            // a sub-select read a WITH name with errors of its own
	stopped bool            // a column list that does not fit its source ends the statement's binding
}

// add records the errors of one source once, however often the run reads it.
func (c *nameCollector) add(q *tds.Query, err error) {
	if c.stopped || c.nested > 0 && c.subStop {
		return
	}
	var key any = q
	if len(q.Select) > 0 {
		key = &q.Select[0]
	}
	if c.seen[key] {
		return
	}
	c.seen[key] = true
	list := exec.SplitErrors(err)
	if c.nested > 0 {
		c.sub = append(c.sub, list...)
	} else {
		c.errs = append(c.errs, list...)
	}
	for _, e := range list {
		if n := exec.NameErrorNumber(e); n == 8158 || n == 8159 {
			c.stopped = true
		}
	}
}

func (c *nameCollector) result(withClash bool) error {
	errs := append(append([]error{}, c.errs...), c.sub...)
	if withClash && c.clash != nil && !c.stopped {
		errs = append(errs, c.clash)
	}
	return exec.ErrorList(errs)
}

// noteCTERead is a read of a WITH name by a source: where that name has errors of its own a collector of names ends there, with the errors it has.
func noteCTERead(ctx context.Context, name string) {
	c := collectorFrom(ctx)
	if c == nil || !c.bad[strings.ToLower(name)] {
		return
	}
	if c.nested > 0 {
		c.subStop = true
		return
	}
	c.stopped = true
}

func collectorFrom(ctx context.Context) *nameCollector {
	c, _ := ctx.Value(collectKey{}).(*nameCollector)
	return c
}

// allNameErrors reads a fresh copy of the statement with no rows (a run replaces the sub-selects of the tree it reads), each source in the order SQL Server binds them: the WITH names as the clause wrote them, then the FROM clause; it is nil where the run finds no error to report.
func allNameErrors(ctx context.Context, b tds.Backend, fresh func() *tds.Query) error {
	q := fresh()
	if q == nil {
		return nil
	}
	c := &nameCollector{seen: map[any]bool{}, bad: map[string]bool{}}
	ctx = context.WithValue(context.WithValue(ctx, probeKey{}, true), collectKey{}, c)
	for _, name := range q.CTEOrder {
		if body := q.CTEs[name]; body != nil && !isRecursiveCTE(body, name) {
			before := len(c.errs)
			_, _, _ = runMaterialize(ctx, b, body)
			c.bad[strings.ToLower(name)] = len(c.errs) > before || c.bad[strings.ToLower(name)]
		}
	}
	_, _ = runTop(ctx, b, q)
	return c.result(true)
}

// runTop runs a parsed statement: its set operation, or its one SELECT.
func runTop(ctx context.Context, b tds.Backend, q *tds.Query) (tds.Rows, error) {
	if q.For != nil {
		return runFor(ctx, b, q)
	}
	if q.Union != nil {
		return unionRun(ctx, b, q)
	}
	return runParsed(ctx, b, q)
}

// unreachable lists the WITH names, in the order written, that neither the statement nor a name it reads ever reads.
func unreachable(q *tds.Query) []string {
	reached := map[string]bool{}
	for name := range q.CTEs {
		if readsAny(q, map[string]*tds.Query{name: nil}) {
			reached[strings.ToLower(name)] = true
		}
	}
	for grew := true; grew; {
		grew = false
		for name, body := range q.CTEs {
			if !reached[strings.ToLower(name)] {
				continue
			}
			for other := range q.CTEs {
				if !reached[strings.ToLower(other)] && readsAny(body, map[string]*tds.Query{other: nil}) {
					reached[strings.ToLower(other)] = true
					grew = true
				}
			}
		}
	}
	var out []string
	for _, name := range q.CTEOrder {
		if !reached[strings.ToLower(name)] {
			out = append(out, name)
		}
	}
	return out
}

// readsAny is whether the query names one of the WITH names as a table anywhere outside the WITH clause: in its FROM, a join, a derived table or a sub-select.
func readsAny(q *tds.Query, names map[string]*tds.Query) bool {
	has := func(schema, written, table string) bool {
		if qualified(schema, written, table) || table == "" {
			return false
		}
		for n := range names {
			if strings.EqualFold(n, table) {
				return true
			}
		}
		return false
	}
	for a := q; a != nil; a = a.Union {
		if has(a.Schema, a.Written, a.Table) || a.FromSub != nil && readsAny(a.FromSub, names) {
			return true
		}
		for _, j := range a.Joins {
			if has(j.Schema, j.Written, j.Table) || j.FromSub != nil && readsAny(j.FromSub, names) || exprReads(j.On, names) {
				return true
			}
		}
		if exprReads(a.Where, names) || exprReads(a.Having, names) {
			return true
		}
		for _, it := range a.Select {
			if valueReads(it.Expr, names) || valueReads(it.ArgExpr, names) {
				return true
			}
		}
	}
	return false
}

func exprReads(e *tds.Expr, names map[string]*tds.Query) bool {
	if e == nil {
		return false
	}
	if p := e.Pred; p != nil {
		if p.Sub != nil && readsAny(p.Sub, names) || valueReads(p.LeftExpr, names) {
			return true
		}
		if ve, ok := p.Value.(*tds.ValueExpr); ok && valueReads(ve, names) {
			return true
		}
	}
	for _, c := range e.And {
		if exprReads(c, names) {
			return true
		}
	}
	for _, c := range e.Or {
		if exprReads(c, names) {
			return true
		}
	}
	return exprReads(e.Not, names)
}

func valueReads(ve *tds.ValueExpr, names map[string]*tds.Query) bool {
	if ve == nil {
		return false
	}
	if ve.Sub != nil && readsAny(ve.Sub, names) {
		return true
	}
	for _, v := range append([]*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else}, ve.Args...) {
		if valueReads(v, names) {
			return true
		}
	}
	for _, w := range ve.Whens {
		if exprReads(w.Cond, names) || valueReads(w.Match, names) || valueReads(w.Result, names) {
			return true
		}
	}
	return false
}
