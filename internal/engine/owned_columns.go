// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"
	"sync"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// enclosingKey holds the query whose sub-selects a statement is resolving, which a sub-select that reads one of its columns by a bare name is correlated with (1493).
type enclosingKey struct{}

// ownedColumns reads, once for each query, the names of the columns its own sources carry, by reading its FROM clause for no row.
type ownedColumns struct {
	ctx  context.Context
	b    tds.Backend
	mu   sync.Mutex
	sets map[*tds.Query]ownedSet
}

type ownedSet struct {
	names map[string]bool
	ok    bool
}

func newOwnedColumns(ctx context.Context, b tds.Backend) *ownedColumns {
	return &ownedColumns{ctx: ctx, b: b, sets: map[*tds.Query]ownedSet{}}
}

// of is the lower-cased names of the columns q's sources carry; ok is false where reading them fails, and a name is then left to the query as it was.
func (o *ownedColumns) of(q *tds.Query) (map[string]bool, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if s, ok := o.sets[q]; ok {
		return s.names, s.ok
	}
	names, ok := o.read(q)
	o.sets[q] = ownedSet{names, ok}
	return names, ok
}

func (o *ownedColumns) read(q *tds.Query) (map[string]bool, bool) {
	p := *q
	p.Select = []tds.SelectItem{{Column: "*"}}
	p.Distinct, p.Where, p.Having, p.GroupBy, p.GroupExprs, p.GroupingSets, p.OrderBy = false, nil, nil, nil, nil, nil, nil
	p.Limit, p.LimitTop, p.LimitPercent, p.LimitExpr, p.LimitPct, p.WithTies, p.Offset = 0, true, false, nil, 0, false, 0
	p.Union, p.Collated = nil, nil
	ctx := context.WithValue(context.WithValue(o.ctx, probeKey{}, true), collectKey{}, (*nameCollector)(nil))
	cols, _, err := runMaterialize(ctx, o.b, &p)
	if err != nil {
		return nil, false
	}
	names := make(map[string]bool, len(cols))
	for _, c := range cols {
		names[strings.ToLower(c.Name)] = true
	}
	return names, true
}

// readsEnclosing is whether err says only that columns are invalid which the sources of the query being resolved carry: the sub-select that raised it reads them by a bare name, and is correlated.
func readsEnclosing(ctx context.Context, b tds.Backend, err error) bool {
	names, ok := exec.InvalidColumnNames(err)
	q, _ := ctx.Value(enclosingKey{}).(*tds.Query)
	if !ok || q == nil {
		return false
	}
	own, ok := newOwnedColumns(ctx, b).of(q)
	if !ok {
		return false
	}
	for _, n := range names {
		if !own[strings.ToLower(n)] {
			return false
		}
	}
	return true
}
