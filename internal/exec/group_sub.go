// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import "github.com/RSKGroup/haystak-tds-spi/tds"

// GroupSubFn is sub with each aggregate of a column of the grouped statement alone, which SQL Server binds to the group the sub-select is read for, replaced by value of that call.
type GroupSubFn func(sub *tds.Query, idx map[string]int, value func(*tds.ValueExpr) (*tds.ValueExpr, error)) (*tds.Query, error)

// OuterRefsFn is the columns of the grouped statement a sub-select reads outside an aggregate of them.
type OuterRefsFn func(sub *tds.Query, idx map[string]int) []string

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
