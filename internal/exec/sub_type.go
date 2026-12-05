// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"slices"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// An IN, ANY or ALL over a sub-select compares its left side with the values of one column, whose type SQL Server reads before any row: the engine keeps it with the list (Predicate.SubType), and works it out by a probe for a sub-select that reads the outer row.

type plannedSub struct {
	typ types.Type
	ok  bool
}

// subListType is the type of the column a sub-select of an IN, ANY or ALL answers; false where it is not known.
func subListType(env *Env, p *tds.Predicate) (types.Type, bool) {
	if p.SubType != nil {
		return *p.SubType, true
	}
	if p.Sub == nil || env == nil || env.SubType == nil || env.plans == nil {
		return types.Type{}, false
	}
	if c, ok := env.plans.subs.Load(p); ok {
		return c.(plannedSub).typ, c.(plannedSub).ok
	}
	t, ok := env.SubType(env.srcCols, env.srcIdx, p.Sub)
	env.plans.subs.Store(p, plannedSub{t, ok})
	return t, ok
}

// subStandIn is an operand of the type of the column of a sub-select, which stands for each of its values where only the type matters.
func subStandIn(t types.Type) *tds.ValueExpr {
	t.Nullable = true
	return &tds.ValueExpr{Kind: tds.ValSubquery, SubType: &t}
}

// isSubList says a predicate compares its left side with the values of a sub-select.
func isSubList(p *tds.Predicate) bool {
	return p.Sub != nil || p.SubType != nil
}

// rightTypeOf is the static type of the right side of a predicate where that is an expression, a column, or the column of a sub-select of an ANY or an ALL; the zero type for any other.
func rightTypeOf(env *Env, p *tds.Predicate) types.Type {
	switch x := p.Value.(type) {
	case *tds.ValueExpr:
		return env.predType(x, "")
	case tds.ColRef:
		return env.predType(nil, x.Name)
	}
	if p.Op == tds.OpAny || p.Op == tds.OpAll {
		if t, ok := subListType(env, p); ok {
			return t
		}
	}
	return types.Type{}
}

// memberNational says member i of the list of an IN is an nvarchar: it was written N'...', or the list is the column of a sub-select of an nvarchar type.
func memberNational(env *Env, p *tds.Predicate, i int) bool {
	t, ok := subListType(env, p)
	return listNational(p, i) || ok && isNationalType(t)
}

// subNationalList is the type of the column of a sub-select list, and whether it is an nvarchar.
func subNationalList(env *Env, p *tds.Predicate) (types.Type, bool) {
	t, ok := subListType(env, p)
	return t, ok && isNationalType(t)
}

// predItems is the operands the right side of a comparison, an IN, an ANY or an ALL stands for: the value of a comparison, the members of a list, and for a sub-select an operand of the type of its column; false for any other predicate and for a sub-select whose type is not known.
func predItems(p *tds.Predicate, env *Env) ([]any, bool) {
	op := p.Op
	if op == tds.OpAny || op == tds.OpAll {
		op = p.Cmp
	}
	if compareVerb(op) == "" && op != tds.OpIn {
		return nil, false
	}
	if p.Op == tds.OpIn || p.Op == tds.OpAny || p.Op == tds.OpAll {
		if isSubList(p) {
			if t, ok := subListType(env, p); ok {
				return []any{subStandIn(t)}, true
			}
			return nil, false
		}
		if p.Op != tds.OpIn {
			return nil, false
		}
		list, _ := p.Value.([]any)
		return list, true
	}
	return []any{p.Value}, true
}

// namesNumeric says an expression gives a decimal the name numeric, as SQL Server does for a decimal literal, a whole literal past an int, a cast to numeric, and what one of them takes part in; any other decimal is a decimal.
func namesNumeric(ve *tds.ValueExpr) bool {
	if ve == nil {
		return false
	}
	switch ve.Kind {
	case tds.ValLit:
		n, whole := ve.Lit.(int64)
		return ve.Dec != nil || whole && (n > math.MaxInt32 || n < math.MinInt32)
	case tds.ValCast:
		return strings.EqualFold(ve.Cast, "NUMERIC")
	case tds.ValBinary:
		return namesNumeric(ve.Left) || namesNumeric(ve.Right)
	case tds.ValFunc:
		return slices.ContainsFunc(ve.Args, namesNumeric)
	case tds.ValCase:
		return namesNumeric(ve.Else) || slices.ContainsFunc(ve.Whens, func(w tds.CaseWhen) bool { return namesNumeric(w.Result) })
	}
	return false
}

// SubSelectType is the type of the one column a sub-select answers, t as the engine read it, with the name SQL Server gives a decimal that is numeric.
func SubSelectType(q *tds.Query, t types.Type) types.Type {
	if t.Kind != types.Decimal || t.Name != "" || len(q.Select) != 1 {
		return t
	}
	item := q.Select[0]
	if item.Expr == nil {
		item.Expr = item.ArgExpr
	}
	if namesNumeric(item.Expr) {
		t.Name = "numeric"
	}
	return t
}

func notNil(m any) bool { return m != nil }

// subLeftType is the type of the column of a sub-select list that has a value to compare with, which SQL Server converts the left side to for each such value, so a list of none or of NULLs raises nothing.
func subLeftType(env *Env, p *tds.Predicate, list []any) (types.Type, bool) {
	if !slices.ContainsFunc(list, notNil) {
		return types.Type{}, false
	}
	return subListType(env, p)
}

// subTextLeft reads a text beside the values of a sub-select of dates or times as the type of the column, and a text beside a sub-select of money as that money.
func subTextLeft(env *Env, p *tds.Predicate, v any, list []any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return v, nil
	}
	t, _ := subLeftType(env, p, list)
	switch {
	case t.Kind == types.Time:
		return textAsTime(env, s, t, sideExpr(p.LeftExpr, p.Column))
	case moneyName(t) != "":
		return convertMoney(s, moneyName(t), false)
	}
	return v, nil
}

// subBinaryLeft reads a binary beside the values of a sub-select of whole numbers as the whole number of the column's own type.
func subBinaryLeft(env *Env, p *tds.Predicate, v any, list []any) any {
	b, ok := v.([]byte)
	if !ok {
		return v
	}
	t, _ := subLeftType(env, p, list)
	if class, ok := classOfKind(t.Kind); ok {
		return binaryWhole(b, class)
	}
	return v
}
