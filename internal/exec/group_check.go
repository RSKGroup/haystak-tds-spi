// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"reflect"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const (
	msgAggregateInAggregate = "Cannot perform an aggregate function on an expression containing an aggregate or a subquery."
	msgAggregateInGroupBy   = "Cannot use an aggregate or a subquery in an expression used for the group by list of a GROUP BY clause."
	msgAggregateInWhere     = "An aggregate may not appear in the WHERE clause unless it is in a subquery contained in a HAVING clause or a select list, and the column being aggregated is an outer reference."
	msgAggregateInOn        = "An aggregate cannot appear in an ON clause unless it is in a subquery contained in a HAVING clause or select list, and the column being aggregated is an outer reference."
)

// groupCheck binds an aggregate or windowed statement as SQL Server does, before a row is read.
type groupCheck struct {
	q        *tds.Query
	env      *Env
	c        *orderErrors
	scalar   bool      // no GROUP BY: a column outside an aggregate is found only after every item has been bound
	grouping bool      // the statement is an aggregate query, so a plain column must be a GROUP BY column
	deferred [][]error // scalar: the grouping errors of each item, in order
}

// itemWalk walks one select item, the HAVING or a window.
type itemWalk struct {
	g       *groupCheck
	number  int
	names   bool
	pending []error
	failed  bool
	where   bool
	on      bool
}

// groupErrors sends the errors SQL Server sends for the aggregates and grouping of q, in its order.
func groupErrors(q *tds.Query, env *Env) *orderErrors {
	c := &orderErrors{}
	if env == nil || env.setOp {
		return c
	}
	grouping := isAggregate(q) || q.Having != nil
	g := &groupCheck{q: q, env: env, c: c, grouping: grouping, scalar: grouping && len(q.GroupBy) == 0 && len(q.GroupingSets) == 0}
	g.joinOn()
	g.where()
	if grouping {
		g.groupBy()
		g.having()
	}
	g.selectList()
	g.flush()
	if len(c.list) == 0 && orderedAggsClash(q) {
		c.add(8711, "Multiple ordered aggregate functions in the same scope have mutually incompatible orderings.")
	}
	return c
}

// orderedAggsClash is whether two WITHIN GROUP orders of one statement are not the same list or the head of the other: an expression term is never the same as another.
func orderedAggsClash(q *tds.Query) bool {
	var lists [][]tds.OrderItem
	for _, it := range q.Select {
		if len(it.AggOrder) > 0 {
			lists = append(lists, it.AggOrder)
		}
		collectOrdered(it.Expr, &lists)
	}
	collectOrderedCond(q.Having, &lists)
	for _, o := range q.OrderBy {
		collectOrdered(o.Expr, &lists)
	}
	for i, a := range lists {
		for _, b := range lists[i+1:] {
			for k := 0; k < min(len(a), len(b)); k++ {
				if a[k].Expr != nil || b[k].Expr != nil || !sameColumn(a[k].Column, b[k].Column) || a[k].Desc != b[k].Desc {
					return true
				}
			}
		}
	}
	return false
}

func collectOrdered(ve *tds.ValueExpr, out *[][]tds.OrderItem) {
	if ve == nil || ve.Kind == tds.ValSubquery {
		return
	}
	if len(ve.AggOrder) > 0 {
		*out = append(*out, ve.AggOrder)
	}
	for _, c := range append([]*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else}, ve.Args...) {
		collectOrdered(c, out)
	}
	for _, w := range ve.Whens {
		collectOrdered(w.Match, out)
		collectOrdered(w.Result, out)
		collectOrderedCond(w.Cond, out)
	}
}

func collectOrderedCond(e *tds.Expr, out *[][]tds.OrderItem) {
	if e == nil {
		return
	}
	if p := e.Pred; p != nil {
		collectOrdered(p.LeftExpr, out)
		if v, ok := p.Value.(*tds.ValueExpr); ok {
			collectOrdered(v, out)
		}
	}
	for _, group := range [][]*tds.Expr{e.And, e.Or, {e.Not}} {
		for _, c := range group {
			collectOrderedCond(c, out)
		}
	}
}

func (g *groupCheck) walk(number int, names bool) *itemWalk {
	return &itemWalk{g: g, number: number, names: names}
}

func (g *groupCheck) end(w *itemWalk, start int) {
	if g.scalar {
		g.deferred = append(g.deferred, w.pending)
		return
	}
	if start == 0 {
		for _, e := range w.pending {
			g.c.addErr(e)
		}
	}
}

func (g *groupCheck) flush() {
	for _, pending := range g.deferred {
		if len(g.c.list) > 0 {
			return
		}
		for _, e := range pending {
			g.c.addErr(e)
		}
	}
}

func (g *groupCheck) where() {
	if g.q.Where == nil {
		return
	}
	w := g.walk(0, true)
	w.where = true
	w.cond(g.q.Where, false)
}

func (g *groupCheck) joinOn() {
	for _, j := range g.q.Joins {
		if j.On != nil {
			w := g.walk(0, true)
			w.on = true
			w.cond(j.On, false)
		}
	}
}

func (g *groupCheck) groupBy() {
	synthetic := map[string]bool{}
	for _, ge := range g.q.GroupExprs {
		synthetic[ge.Name] = true
	}
	w := g.walk(0, true)
	for _, name := range g.q.GroupBy {
		switch {
		case synthetic[name]:
		case unboundQualifier(g.q, g.env, name):
			g.c.add(4104, "The multi-part identifier \""+name+"\" could not be bound.")
		case !anySourceColumn(g.env, name):
			g.c.add(207, "Invalid column name '"+bareName(name)+"'.")
		case ambiguousColumn(g.env, name):
			g.c.add(209, "Ambiguous column name '"+bareName(name)+"'.")
		}
	}
	for _, ge := range g.q.GroupExprs {
		w.value(ge.Expr, true)
		if len(g.c.list) == 0 && containsAggOrSubquery(ge.Expr) {
			g.c.add(144, msgAggregateInGroupBy)
		}
	}
}

func (g *groupCheck) having() {
	if g.q.Having == nil {
		return
	}
	start := len(g.c.list)
	w := g.walk(8121, true)
	w.cond(g.q.Having, false)
	g.end(w, start)
}

func (g *groupCheck) selectList() {
	if len(g.q.Select) == 0 {
		w := g.walk(8120, true)
		w.star("*")
		g.end(w, len(g.c.list))
	}
	for _, it := range g.q.Select {
		start := len(g.c.list)
		w := g.walk(8120, true)
		w.item(it)
		g.end(w, start)
	}
}

func (w *itemWalk) item(it tds.SelectItem) {
	switch {
	case it.Window != nil:
		w.window(it.Window)
	case it.Agg != tds.AggNone:
		var arg *tds.ValueExpr
		switch {
		case it.ArgExpr != nil:
			arg = it.ArgExpr
		case it.Arg != "" && it.Arg != "*":
			arg = &tds.ValueExpr{Kind: tds.ValCol, Col: it.Arg}
		}
		w.aggregate(it.Agg, append([]*tds.ValueExpr{arg}, orderValues(it.AggOrder)...), nil)
	case it.Expr != nil:
		w.value(it.Expr, false)
	case it.Column == "*" || strings.HasSuffix(it.Column, ".*"):
		w.star(it.Column)
	case it.Column != "":
		w.col(it.Column, false)
	}
}

func (w *itemWalk) star(col string) {
	if !w.g.grouping {
		return
	}
	q := w.g.q
	home := q.FromAlias
	if home == "" {
		home = q.Table
	}
	qual := strings.TrimSuffix(strings.TrimSuffix(col, "*"), ".")
	for _, c := range w.g.env.srcCols {
		owner := qualifierOf(c.Name)
		if owner == "" {
			owner = home
		}
		if qual != "" && !strings.EqualFold(owner, qual) {
			continue
		}
		if !groupedColumn(q, c.Name) {
			w.pending = append(w.pending, outsideGroupError(q, w.g.env, c.Name, w.number))
			return
		}
	}
}

func (w *itemWalk) col(name string, inAgg bool) {
	if name == "*" {
		return
	}
	g := w.g
	if w.names && unboundQualifier(g.q, g.env, name) {
		g.c.add(4104, "The multi-part identifier \""+name+"\" could not be bound.")
		w.failed = true
		return
	}
	if w.names && !anySourceColumn(g.env, name) {
		g.c.addErr(nameError(name))
		w.failed = true
		return
	}
	if w.names && ambiguousColumn(g.env, name) {
		g.c.add(209, "Ambiguous column name '"+bareName(name)+"'.")
		w.failed = true
		return
	}
	if !g.grouping || inAgg || w.failed || groupedColumn(g.q, name) {
		return
	}
	w.pending = append(w.pending, outsideGroupError(g.q, g.env, name, w.number))
}

// misplaced is the error of an aggregate of the statement where its WHERE (147) or an ON (1015) reads it, which only the first of the statement's errors reports.
func (w *itemWalk) misplaced() {
	if len(w.g.c.list) > 0 {
		return
	}
	switch {
	case w.where:
		w.g.c.add(147, msgAggregateInWhere)
	case w.on:
		w.g.c.add(1015, msgAggregateInOn)
	}
}

func (w *itemWalk) value(ve *tds.ValueExpr, inAgg bool) {
	if ve == nil {
		return
	}
	switch ve.Kind {
	case tds.ValSubquery:
		w.subRefs(ve.Sub, inAgg)
		return
	case tds.ValCol:
		w.col(ve.Col, inAgg)
		return
	case tds.ValWindow:
		w.window(ve.Window)
		return
	case tds.ValFunc:
		if fn := aggFuncFromName(ve.Func); fn != tds.AggNone {
			w.aggregate(fn, append(append([]*tds.ValueExpr(nil), ve.Args...), orderValues(ve.AggOrder)...), ve)
			if !inAgg {
				w.misplaced()
			}
			return
		}
	}
	if !inAgg && w.g.covered(ve) {
		return
	}
	for _, c := range []*tds.ValueExpr{ve.Operand, ve.Left} {
		w.value(c, inAgg)
	}
	for _, a := range ve.Args {
		w.value(a, inAgg)
	}
	for _, wh := range ve.Whens {
		w.cond(wh.Cond, inAgg)
		w.value(wh.Match, inAgg)
		w.value(wh.Result, inAgg)
	}
	w.value(ve.Right, inAgg)
	w.value(ve.Else, inAgg)
}

// subRefs reads a column of the grouped statement inside a sub-select as the statement's own column outside an aggregate: it must be grouped (not where the statement groups by an expression, which a sub-select may read whole).
func (w *itemWalk) subRefs(sub *tds.Query, inAgg bool) {
	if sub == nil {
		return
	}
	if !inAgg && (w.where || w.on) && w.g.env.SubAgg != nil && w.g.env.SubAgg(sub) {
		w.misplaced()
		return
	}
	if w.g.env.OuterRefs == nil || len(w.g.q.GroupExprs) > 0 {
		return
	}
	outside, inside := w.g.env.OuterRefs(sub, w.g.env.srcIdx)
	for _, c := range outside {
		w.col(c, inAgg)
	}
	for _, c := range inside {
		w.col(c, true)
	}
}

func (w *itemWalk) cond(e *tds.Expr, inAgg bool) {
	if e == nil {
		return
	}
	if p := e.Pred; p != nil {
		n := len(w.pending)
		named := len(w.g.c.list)
		w.subRefs(p.Sub, inAgg)
		if p.LeftExpr != nil {
			w.value(p.LeftExpr, inAgg)
		} else if p.Column != "" {
			w.col(p.Column, inAgg)
		}
		if list, ok := p.Value.([]any); ok && p.Op == tds.OpIn && len(list) > 1 {
			read := append([]error(nil), w.pending[n:]...)
			var sent []error
			for _, e := range w.g.c.list[named:] {
				if n := errNumber(e); n == 207 || n == 209 || n == 4104 {
					sent = append(sent, e)
				}
			}
			for i := 1; i < len(list); i++ {
				w.pending = append(w.pending, read...)
				w.g.c.list = append(w.g.c.list, sent...)
			}
		}
		switch v := p.Value.(type) {
		case *tds.ValueExpr:
			w.value(v, inAgg)
		case tds.ColRef:
			w.col(v.Name, inAgg)
		case *tds.ColRef:
			w.col(v.Name, inAgg)
		}
	}
	for _, group := range [][]*tds.Expr{e.And, e.Or, {e.Not}} {
		for _, c := range group {
			w.cond(c, inAgg)
		}
	}
}

// aggregate binds one call: operands first, then its own errors, only while nothing was sent.
func (w *itemWalk) aggregate(fn tds.AggFunc, args []*tds.ValueExpr, call *tds.ValueExpr) {
	for _, a := range args {
		w.value(a, true)
	}
	if len(w.g.c.list) > 0 {
		return
	}
	for _, a := range args {
		if containsAggOrSubquery(a) {
			w.g.c.add(130, msgAggregateInAggregate)
			w.failed = true
			return
		}
	}
	if len(args) > 0 && args[0] != nil {
		if err := aggOperandError(fn, args[0], w.g.env); err != nil {
			w.g.c.addErr(err)
			w.failed = true
		}
	}
}

// window binds a window call in the order SQL Server reads its parts, stopping at the first failure.
func (w *itemWalk) window(spec *tds.WindowSpec) {
	if spec == nil {
		return
	}
	n := len(w.pending)
	stop := func() bool { return w.failed || len(w.pending) > n }
	for i, p := range spec.PartitionBy {
		if i < len(spec.PartitionExprs) && spec.PartitionExprs[i] != nil {
			w.value(spec.PartitionExprs[i], false)
			continue
		}
		w.col(p, false)
	}
	if stop() {
		return
	}
	for _, o := range spec.OrderBy {
		switch {
		case o.Expr != nil:
			w.value(o.Expr, false)
		case o.Column != "" && o.Ordinal <= 0:
			w.col(o.Column, false)
		}
	}
	if stop() {
		return
	}
	for _, a := range spec.Args {
		w.value(a, false)
	}
	if stop() || len(spec.Args) == 0 || len(w.g.c.list) > 0 {
		return
	}
	if fn := aggFuncFromName(spec.Func); fn != tds.AggNone && !containsAggOrSubquery(spec.Args[0]) {
		if err := aggOperandError(fn, spec.Args[0], w.g.env); err != nil {
			w.g.c.addErr(err)
			w.failed = true
		}
	}
}

// covered reports an expression that is a term of the GROUP BY, which may then be read whole.
func (g *groupCheck) covered(ve *tds.ValueExpr) bool {
	for _, ge := range g.q.GroupExprs {
		if sameExpr(ge.Expr, ve) {
			return true
		}
	}
	return false
}

// containsAggOrSubquery reports an aggregate call or a sub-query inside ve, which no aggregate takes as its operand.
func containsAggOrSubquery(ve *tds.ValueExpr) bool {
	if ve == nil || ve.Kind == tds.ValWindow {
		return false
	}
	if ve.Kind == tds.ValSubquery {
		return true
	}
	if ve.Kind == tds.ValFunc && aggFuncFromName(ve.Func) != tds.AggNone {
		return true
	}
	for _, c := range []*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else} {
		if containsAggOrSubquery(c) {
			return true
		}
	}
	for _, a := range ve.Args {
		if containsAggOrSubquery(a) {
			return true
		}
	}
	for _, wh := range ve.Whens {
		if containsAggOrSubquery(wh.Match) || containsAggOrSubquery(wh.Result) || exprHasSubquery(wh.Cond) {
			return true
		}
	}
	return false
}

func exprHasSubquery(e *tds.Expr) bool {
	if e == nil {
		return false
	}
	if p := e.Pred; p != nil {
		v, _ := p.Value.(*tds.ValueExpr)
		if p.Sub != nil || containsAggOrSubquery(p.LeftExpr) || containsAggOrSubquery(v) {
			return true
		}
	}
	for _, group := range [][]*tds.Expr{e.And, e.Or, {e.Not}} {
		for _, c := range group {
			if exprHasSubquery(c) {
				return true
			}
		}
	}
	return false
}

// sameExpr reports two expressions that read the same: the same operators, functions, casts and literals over the same columns.
func sameExpr(a, b *tds.ValueExpr) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind || !strings.EqualFold(a.Op, b.Op) || !strings.EqualFold(a.Func, b.Func) || !strings.EqualFold(a.Cast, b.Cast) {
		return false
	}
	if a.CastLen != b.CastLen || a.CastPrec != b.CastPrec || a.CastScale != b.CastScale || a.Try != b.Try || a.Parse != b.Parse {
		return false
	}
	switch a.Kind {
	case tds.ValSubquery, tds.ValWindow:
		return false
	case tds.ValCol:
		return sameColumn(a.Col, b.Col)
	case tds.ValLit:
		return reflect.DeepEqual(a.Lit, b.Lit) && reflect.DeepEqual(a.Dec, b.Dec)
	}
	if len(a.Args) != len(b.Args) || len(a.Whens) != len(b.Whens) {
		return false
	}
	if !sameExpr(a.Left, b.Left) || !sameExpr(a.Right, b.Right) || !sameExpr(a.Operand, b.Operand) || !sameExpr(a.Else, b.Else) {
		return false
	}
	for i := range a.Args {
		if !sameExpr(a.Args[i], b.Args[i]) {
			return false
		}
	}
	for i := range a.Whens {
		if !sameExpr(a.Whens[i].Match, b.Whens[i].Match) || !sameExpr(a.Whens[i].Result, b.Whens[i].Result) || !reflect.DeepEqual(a.Whens[i].Cond, b.Whens[i].Cond) {
			return false
		}
	}
	return true
}

func aggVerb(fn tds.AggFunc) string {
	switch fn {
	case tds.AggCount:
		return "count"
	case tds.AggCountBig:
		return "count_big"
	case tds.AggApproxCountDistinct:
		return "approx_count_distinct"
	case tds.AggStringAgg:
		return "string_agg"
	case tds.AggSum:
		return "sum"
	case tds.AggAvg:
		return "avg"
	case tds.AggMin:
		return "min"
	case tds.AggMax:
		return "max"
	case tds.AggStdev:
		return "stdev"
	case tds.AggStdevp:
		return "stdevp"
	case tds.AggVar:
		return "var"
	case tds.AggVarp:
		return "varp"
	case tds.AggChecksumAgg:
		return "checksum_agg"
	}
	return ""
}

// aggOperandError is the error of an operand the aggregate refuses; an operand it cannot name is taken.
func aggOperandError(fn tds.AggFunc, ve *tds.ValueExpr, env *Env) error {
	verb := aggVerb(fn)
	if verb == "" || ve == nil || env == nil || env.plans == nil {
		return nil
	}
	if isNullLiteral(ve) {
		if fn == tds.AggStringAgg {
			return &sqlError{8116, "Argument data type NULL is invalid for argument 1 of string_agg function."}
		}
		return &sqlError{8117, "Operand data type NULL is invalid for " + verb + " operator."}
	}
	if err := valueClash(ve, env); err != nil {
		return err
	}
	op, ok := operandOf(ve, env)
	if !ok {
		return nil
	}
	if fn == tds.AggStringAgg {
		if op.name != "" && (op.kind == types.UUID || op.kind == types.Bytes) {
			return &sqlError{8116, "Argument data type " + op.name + " is invalid for argument 1 of string_agg function."}
		}
		return nil
	}
	refused := false
	switch fn {
	case tds.AggMin, tds.AggMax:
		refused = op.kind == types.Bool
	case tds.AggSum, tds.AggAvg, tds.AggStdev, tds.AggStdevp, tds.AggVar, tds.AggVarp, tds.AggChecksumAgg:
		refused = op.kind == types.Bool || op.kind == types.String || op.kind == types.Time || op.kind == types.UUID || op.kind == types.Bytes
	}
	if !refused || op.name == "" {
		return nil
	}
	return &sqlError{8117, "Operand data type " + op.name + " is invalid for " + verb + " operator."}
}

type operand struct {
	name string
	kind types.Kind
}

func operandOf(ve *tds.ValueExpr, env *Env) (operand, bool) {
	if n := timeName(ve, env); n != "" {
		return operand{name: n, kind: types.Time}, true
	}
	if n, ok := plainOperandName(ve, env); ok {
		switch {
		case n == "bit":
			return operand{name: n, kind: types.Bool}, true
		case n == "uniqueidentifier":
			return operand{name: n, kind: types.UUID}, true
		case strings.Contains(n, "binary"):
			return operand{name: n, kind: types.Bytes}, true
		}
		return operand{name: n, kind: types.String}, true
	}
	switch ve.Kind {
	case tds.ValCol:
		if i, ok := resolveCol(env.srcIdx, ve.Col); ok {
			if t := env.srcCols[i].Type; isNumberType(t.Kind) {
				if name := typeName(t); name != "" {
					return operand{name: name, kind: t.Kind}, true
				}
			}
		}
	case tds.ValCase:
		var first operand
		seen := false
		branches := make([]*tds.ValueExpr, 0, len(ve.Whens)+1)
		for _, wh := range ve.Whens {
			branches = append(branches, wh.Result)
		}
		branches = append(branches, ve.Else)
		for _, b := range branches {
			if b == nil || isNullLiteral(b) {
				continue
			}
			op, ok := operandOf(b, env)
			if !ok || (seen && (op.kind != first.kind || op.name != first.name)) {
				return operand{}, false
			}
			first, seen = op, true
		}
		return first, seen
	}
	return operand{}, false
}

// unboundQualifier is whether a column is written with a table or alias that neither the query's FROM nor the rows it reads carry.
func unboundQualifier(q *tds.Query, env *Env, name string) bool {
	qual := bareName(qualifierOf(name))
	if qual == "" || (q.Table == "" && q.FromAlias == "" && q.FromSub == nil && q.FromFunc == nil && len(q.Joins) == 0) {
		return false
	}
	if schemaUnbound(q, env, name) {
		return true
	}
	if exposedNames(q)[strings.ToLower(qual)] {
		return false
	}
	for _, c := range env.srcCols {
		if strings.EqualFold(bareName(qualifierOf(c.Name)), qual) {
			return false
		}
	}
	return true
}

// ambiguousColumn is whether an unqualified name is carried by the columns of two sources.
func ambiguousColumn(env *Env, name string) bool {
	n := 0
	for _, c := range env.srcCols {
		if qualifierOf(c.Name) != "" && strings.EqualFold(bareName(c.Name), name) {
			n++
		}
	}
	return n > 1
}

// orderValues are the terms of an aggregate's WITHIN GROUP as values, a named column read as a column reference.
func orderValues(order []tds.OrderItem) []*tds.ValueExpr {
	out := make([]*tds.ValueExpr, 0, len(order))
	for _, o := range order {
		switch {
		case o.Expr != nil:
			out = append(out, o.Expr)
		case o.Column != "":
			out = append(out, &tds.ValueExpr{Kind: tds.ValCol, Col: o.Column})
		}
	}
	return out
}
