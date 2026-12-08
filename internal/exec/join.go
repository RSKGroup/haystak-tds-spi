// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func Join(lcols []catalog.Column, lrows [][]any, jt tds.JoinType, rcols []catalog.Column, rrows [][]any, on *tds.Expr, env *Env) ([]catalog.Column, [][]any, error) {
	if jt == tds.JoinLeft || jt == tds.JoinFull {
		rcols = nullSupplied(rcols)
	}
	if jt == tds.JoinRight || jt == tds.JoinFull {
		lcols = nullSupplied(lcols)
	}
	cols := make([]catalog.Column, 0, len(lcols)+len(rcols))
	cols = append(cols, lcols...)
	cols = append(cols, rcols...)
	idx := indexCols(cols)
	if name := ambiguousInCond(cols, on); name != "" {
		return nil, nil, &sqlError{209, "Ambiguous column name '" + bareName(name) + "'."}
	}
	if env != nil && len(env.SrcLabels) > 0 {
		carry := &carrier{cols: cols, idx: idx, labels: env.SrcLabels}
		if on = carry.expr(on); carry.err != nil {
			return nil, nil, carry.err
		}
	}
	env = joinEnv(env, cols, idx)
	rightMatched := make([]bool, len(rrows))
	var out [][]any
	for _, lr := range lrows {
		matched := false
		for ri, rr := range rrows {
			combined := make([]any, 0, len(lr)+len(rr))
			combined = append(combined, lr...)
			combined = append(combined, rr...)
			keep := true
			if on != nil {
				ok, err := evalExpr(idx, combined, on, env)
				if err != nil {
					return nil, nil, err
				}
				keep = ok
			}
			if keep {
				out = append(out, combined)
				matched = true
				rightMatched[ri] = true
			}
		}
		if !matched && (jt == tds.JoinLeft || jt == tds.JoinFull) {
			combined := append(append([]any{}, lr...), make([]any, len(rcols))...)
			out = append(out, combined)
		}
	}
	if jt == tds.JoinRight || jt == tds.JoinFull {
		for ri, rr := range rrows {
			if !rightMatched[ri] {
				combined := append(make([]any, len(lcols)), rr...)
				out = append(out, combined)
			}
		}
	}
	return cols, out, nil
}

// ambiguousInCond is the first bare column name of e that two of the sources whose columns are cols both carry, or "".
func ambiguousInCond(cols []catalog.Column, e *tds.Expr) string {
	env := &Env{srcCols: cols}
	var name string
	walkCondCols(e, func(c string) bool {
		if ambiguousColumn(env, c) {
			name = c
			return true
		}
		return false
	})
	return name
}

// joinEnv is env knowing the types of the joined columns, which an ON reads its comparisons by.
func joinEnv(env *Env, cols []catalog.Column, idx map[string]int) *Env {
	var e Env
	if env != nil {
		e = *env
	}
	e.colType = func(name string) (types.Type, bool) {
		if i, ok := resolveCol(idx, name); ok {
			return cols[i].Type, true
		}
		return types.Type{}, false
	}
	e.srcTypes(cols, idx)
	return &e
}
