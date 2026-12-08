// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// tryUpdateAssign handles `UPDATE t SET @v = expr, ...`: the statement runs with the variables left as written and the declared type of each, and the variable takes the value of the last row it visited. A statement that reads a variable it sets (a running total) or sets one that is not declared runs as it did before, with the marker that keeps the engine from sending it back here.
func tryUpdateAssign(ctx context.Context, sql string, sc *scope, run routines.Runner) ([]tds.Rows, bool, error) {
	toks := lex(sql)
	if len(toks) == 0 || !eqKw(toks[0], "UPDATE") || !updatesVariable(toks, 0) {
		return nil, false, nil
	}
	m, plain := batch.ParseModify(sql)
	assigned := map[string]string{}
	var sets []string
	for _, set := range m.Sets {
		col, _, value, ok := batch.SplitAssignment(set)
		if !ok {
			plain = false
			continue
		}
		sets = append(sets, value)
		if !strings.HasPrefix(col, "@") {
			continue
		}
		name := strings.ToLower(col[1:])
		if _, declared := sc.types[name]; !declared {
			plain = false
		}
		assigned[name] = sc.types[name]
	}
	hidden := map[string]string{}
	for name := range assigned {
		hidden[name] = "\x00"
	}
	for _, value := range append(sets, m.Where, m.From, m.Top, m.Output) {
		if batch.Substitute(value, hidden) != value {
			plain = false
		}
	}
	if !plain {
		all, err := run.ExecAll(routines.WithAssign(ctx, &routines.Assign{}), subst(sql, sc))
		return all, true, err
	}
	rest := map[string]string{}
	for name, v := range sc.vars {
		if _, set := assigned[name]; !set {
			rest[name] = v
		}
	}
	a := &routines.Assign{Types: assigned}
	all, err := run.ExecAll(routines.WithAssign(ctx, a), batch.Substitute(sql, rest))
	if err != nil {
		return nil, true, err
	}
	for name, v := range a.Values {
		sc.vars[name] = litOf(v)
	}
	return all, true, nil
}
