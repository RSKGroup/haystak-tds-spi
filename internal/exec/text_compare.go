// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"slices"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// numberTextOperands reads the text side of a comparison of a number with a text as a number of the number's own type, so a text that is no number is error 245 or 8114 and one past the type 248 or 8115; any other pair is returned as it was.
func numberTextOperands(env *Env, p *tds.Predicate, l, r any) (any, any, error) {
	ls, lText := l.(string)
	rs, rText := r.(string)
	if lText == rText {
		return l, r, nil
	}
	right, _ := p.Value.(*tds.ValueExpr)
	if nullConstant(p.LeftExpr) || nullConstant(right) {
		return l, r, nil
	}
	lt, rt := env.predType(p.LeftExpr, p.Column), predValueType(env, p)
	if lText && isNumericType(rt) {
		v, err := convertNumber(ls, rt, false, "", isNationalType(lt))
		return v, r, err
	}
	if rText && isNumericType(lt) {
		v, err := convertNumber(rs, lt, false, "", isNationalType(rt))
		return l, v, err
	}
	return l, r, nil
}

// numberTextIn reads a text beside a list of numbers as a number of the list's type, and each text of a list beside a number as a number of that number's type, as numberTextOperands reads a pair.
func numberTextIn(env *Env, p *tds.Predicate, v any, list []any) (any, []any, error) {
	if nullConstant(p.LeftExpr) {
		return v, list, nil
	}
	if s, ok := v.(string); ok {
		t, ok := listNumberType(list)
		if !ok {
			return v, list, nil
		}
		n, err := convertNumber(s, t, false, "", isNationalType(env.predType(p.LeftExpr, p.Column)))
		return n, list, err
	}
	if !slices.ContainsFunc(list, func(m any) bool { _, text := m.(string); return text }) {
		return v, list, nil
	}
	lt := env.predType(p.LeftExpr, p.Column)
	out := append([]any(nil), list...)
	for i, m := range out {
		if s, ok := m.(string); ok {
			n, err := convertNumber(s, lt, false, "", memberNational(env, p, i))
			if err != nil {
				return v, list, err
			}
			out[i] = n
		}
	}
	return v, out, nil
}

// listNumberType is the type SQL Server gives a list of numbers: a decimal where one is or a literal is past an int, else an int; the list keeps a decimal literal as a float, which is read as a decimal here.
func listNumberType(list []any) (types.Type, bool) {
	t, found := types.Type{Kind: types.Int32}, false
	for _, m := range list {
		switch x := m.(type) {
		case float64:
			t, found = types.Type{Kind: types.Decimal, Precision: sqlvalue.MaxPrecision, Scale: 18}, true
		case int64:
			if x < math.MinInt32 || x > math.MaxInt32 {
				t = types.Type{Kind: types.Decimal, Precision: sqlvalue.MaxPrecision}
			}
			found = true
		}
	}
	return t, found
}

// predValueType is the static type of the right side of a predicate; a bare literal is typed as the value it was written as.
func predValueType(env *Env, p *tds.Predicate) types.Type {
	if _, ok := p.Value.(int64); ok {
		return types.Type{Kind: types.Int32}
	}
	return rightTypeOf(env, p)
}

// isNumberType says t is a whole number, a bit, a decimal or a float; a money is read by moneyTextOperands.
func isNumericType(t types.Type) bool {
	switch t.Kind {
	case types.Bool, types.Int8, types.Int16, types.Int32, types.Int64, types.Float64:
		return true
	case types.Decimal:
		return t.Precision > 0
	}
	return false
}

// textLiteralClashes is textLiteralClash for each comparison of a WHERE or an ON, which SQL Server compiles: a CASE, a HAVING or an ORDER BY reads the text only when a row reaches it.
func textLiteralClashes(e *tds.Expr, env *Env) error {
	if e == nil {
		return nil
	}
	if e.Pred != nil {
		if err := textLiteralClash(e.Pred, env); err != nil {
			return err
		}
		return timeDaysClash(e.Pred, env)
	}
	for _, group := range [][]*tds.Expr{e.And, e.Or, {e.Not}} {
		for _, c := range group {
			if err := textLiteralClashes(c, env); err != nil {
				return err
			}
		}
	}
	return nil
}

// textLiteralClash is the error of a text constant that is no number beside a number, which SQL Server reads when it compiles the statement, so a table with no row that reaches the comparison raises it too.
func textLiteralClash(p *tds.Predicate, env *Env) error {
	if env == nil || compareVerb(p.Op) == "" && p.Op != tds.OpIn {
		return nil
	}
	right, _ := p.Value.(*tds.ValueExpr)
	if nullConstant(p.LeftExpr) || nullConstant(right) {
		return nil
	}
	lt, rt := env.predType(p.LeftExpr, p.Column), predValueType(env, p)
	if s, national, ok := textConstant(p.LeftExpr, nil); ok && isNumericType(rt) {
		_, err := convertNumber(s, rt, false, "", national || isNationalType(env.typeOf(p.LeftExpr)))
		return err
	}
	switch x := p.Value.(type) {
	case []any:
		for i, m := range x {
			if s, ok := m.(string); ok {
				if _, err := convertNumber(s, lt, false, "", listNational(p, i)); err != nil {
					return err
				}
			}
		}
	default:
		ve, _ := p.Value.(*tds.ValueExpr)
		if s, national, ok := textConstant(ve, p.Value); ok {
			if ve != nil {
				national = national || isNationalType(env.typeOf(ve))
			}
			_, err := convertNumber(s, lt, false, "", national)
			return err
		}
	}
	return nil
}

// textConstant is the text of a literal operand: a bare string, or a text literal of an expression.
func textConstant(ve *tds.ValueExpr, bare any) (string, bool, bool) {
	if s, ok := bare.(string); ok {
		return s, false, true
	}
	if ve != nil && ve.Kind == tds.ValLit {
		if s, ok := ve.Lit.(string); ok {
			return s, false, true
		}
	}
	return "", false, false
}

// foldLiterals is the truth of a condition that two literals settle whatever the rest of it says, as SQL Server folds it when it compiles the statement: a comparison of two literals, an AND with a false one, an OR with a true one, a NOT of one.
func foldLiterals(e *tds.Expr) (truth, bool) {
	switch {
	case e == nil:
		return truthTrue, false
	case e.Pred != nil:
		return foldPair(e.Pred)
	case e.Not != nil:
		t, ok := foldLiterals(e.Not)
		return t.not(), ok
	case len(e.And) > 0:
		return foldGroup(e.And, truthFalse)
	case len(e.Or) > 0:
		return foldGroup(e.Or, truthTrue)
	}
	return truthTrue, false
}

// foldGroup is the truth of an AND (decided by a false member) or an OR (by a true one) when a member decides it, or when every member folds.
func foldGroup(members []*tds.Expr, decides truth) (truth, bool) {
	all := true
	for _, m := range members {
		t, ok := foldLiterals(m)
		if ok && t == decides {
			return decides, true
		}
		all = all && ok
	}
	if all {
		return decides.not(), true
	}
	return truthTrue, false
}

// foldPair is the comparison, the IN or the LIKE of literals of one family, numbers or texts.
func foldPair(p *tds.Predicate) (truth, bool) {
	if p.LeftExpr == nil || p.LeftExpr.Kind != tds.ValLit || isSubList(p) {
		return truthTrue, false
	}
	l := p.LeftExpr.Lit
	if list, ok := p.Value.([]any); ok && p.Op == tds.OpIn {
		if !slices.ContainsFunc(list, func(m any) bool { return !sameFamily(l, m) }) {
			return inTruth(l, list, p.CaseSensitive, func(i int) bool { return p.LeftExpr.National || listNational(p, i) }), true
		}
		return truthTrue, false
	}
	r, national := p.Value, p.LeftExpr.National
	if ve, ok := r.(*tds.ValueExpr); ok {
		if ve.Kind != tds.ValLit {
			return truthTrue, false
		}
		r, national = ve.Lit, national || ve.National
	}
	if !sameFamily(l, r) {
		return truthTrue, false
	}
	switch {
	case p.Op == tds.OpLike:
		return likeTruth(l, r, p.CaseSensitive, foldKind(p, national), windowsCI(p.Collate), p.Escape, national || listNational(p, 0)), true
	case compareVerb(p.Op) != "":
		return cmpTruth(p.Op, l, r, p.CaseSensitive, national), true
	}
	return truthTrue, false
}

// foldKind is the order of the COLLATE a comparison of two literals is written with.
func foldKind(p *tds.Predicate, national bool) collKind {
	k := collationOrder(p.LeftExpr.Collate)
	if ve, ok := p.Value.(*tds.ValueExpr); ok && k == collNone {
		k = collationOrder(ve.Collate)
	}
	return settled(k, national)
}

// sameFamily says two literals are both numbers or both texts.
func sameFamily(l, r any) bool {
	_, lText := l.(string)
	_, rText := r.(string)
	_, lNum := toFloatOk(l)
	_, rNum := toFloatOk(r)
	return lText && rText || lNum && rNum
}

func constCond(v bool) *tds.Expr { return &tds.Expr{Const: &v} }

// nullConstant says an operand is a NULL written out, a cast of one, or a sub-select that answered NULL: SQL Server folds a comparison with a NULL constant to unknown without reading the other side.
func nullConstant(ve *tds.ValueExpr) bool {
	switch {
	case ve == nil:
		return false
	case ve.Kind == tds.ValCast:
		return nullConstant(ve.Left)
	}
	return ve.Kind == tds.ValLit && ve.Lit == nil && ve.Dec == nil && !ve.Bound
}
