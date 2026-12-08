// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import "github.com/RSKGroup/haystak-tds-spi/tds"

// GroupSubFn is sub with each aggregate of a column of the grouped statement alone, which SQL Server binds to the group the sub-select is read for, replaced by value of that call.
type GroupSubFn func(sub *tds.Query, idx map[string]int, value func(*tds.ValueExpr) (*tds.ValueExpr, error)) (*tds.Query, error)

// OuterRefsFn is the columns of the grouped statement a sub-select reads outside an aggregate of them, and those it reads inside an aggregate that is the statement's own.
type OuterRefsFn func(sub *tds.Query, idx map[string]int) (outside, inside []string)

// IsAggCall is whether ve calls an aggregate function.
func IsAggCall(ve *tds.ValueExpr) bool {
	return ve != nil && ve.Kind == tds.ValFunc && aggFuncFromName(ve.Func) != tds.AggNone
}

// bindGroupSub reads sub for one group: an aggregate in it over columns of the group's own rows is that aggregate over the group, not a call the sub-select makes.
func bindGroupSub(sub *tds.Query, idx map[string]int, group [][]any, env *Env) (*tds.Query, error) {
	if sub == nil || env == nil || env.GroupSub == nil {
		return sub, nil
	}
	return env.GroupSub(sub, idx, func(call *tds.ValueExpr) (*tds.ValueExpr, error) { return bindAggregates(call, idx, group, env) })
}

// SubAggFn is whether sub holds an aggregate over columns of the statement alone, which SQL Server binds to the statement, so that the statement is an aggregate query whatever else it reads.
type SubAggFn func(sub *tds.Query) bool

// aggNames is the name of each aggregate function.
var aggNames = func() map[tds.AggFunc]string {
	m := make(map[tds.AggFunc]string, len(aggByName))
	for name, fn := range aggByName {
		m[fn] = name
	}
	return m
}()

// ItemCall is the call a select item that is an aggregate makes, as the call of an expression is written; nil where the item is no aggregate.
func ItemCall(it tds.SelectItem) *tds.ValueExpr {
	name, ok := aggNames[it.Agg]
	if !ok {
		return nil
	}
	call := &tds.ValueExpr{Kind: tds.ValFunc, Func: name, AggDist: it.AggDist, AggOrder: it.AggOrder}
	switch {
	case it.ArgExpr != nil:
		call.Args = []*tds.ValueExpr{it.ArgExpr}
	case it.Arg != "*":
		call.Args = []*tds.ValueExpr{{Kind: tds.ValCol, Col: it.Arg}}
	}
	if it.Agg == tds.AggStringAgg {
		call.Args = append(call.Args, &tds.ValueExpr{Kind: tds.ValLit, Lit: it.Sep})
	}
	return call
}
