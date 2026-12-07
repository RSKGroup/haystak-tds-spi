// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A date or time beside a text in a comparison reads the text as the type of the date or time, as SQL Server converts the side of lower precedence: a date drops the clock, a datetime rounds to its tick, a time keeps its scale, and a text no date reads is error 241.

// sideExpr is the expression of one side of a predicate: its expression, or its column where it has none.
func sideExpr(ve *tds.ValueExpr, col string) *tds.ValueExpr {
	if ve != nil {
		return ve
	}
	return &tds.ValueExpr{Kind: tds.ValCol, Col: col}
}

// rightExpr is the right side of a predicate as an expression; nil where it is a plain value.
func rightExpr(p *tds.Predicate) *tds.ValueExpr {
	switch x := p.Value.(type) {
	case *tds.ValueExpr:
		return x
	case tds.ColRef:
		return &tds.ValueExpr{Kind: tds.ValCol, Col: x.Name}
	}
	return nil
}

// rightOf is the right side of a predicate as an expression: for an ANY or an ALL over a sub-select an operand of the type of its column, for any other what rightExpr says.
func rightOf(env *Env, p *tds.Predicate) *tds.ValueExpr {
	if p.Op == tds.OpAny || p.Op == tds.OpAll {
		if t, ok := subListType(env, p); ok {
			return subStandIn(t)
		}
		return nil
	}
	return rightExpr(p)
}

// textAsTime is the text s read as the date or time type t; a time, a datetime2 or a datetimeoffset reads it at 7 digits, whatever scale the column has.
func textAsTime(env *Env, s string, t types.Type, side *tds.ValueExpr) (any, error) {
	name := timeTypeName(t)
	scale := timeScale(t)
	switch name {
	case "time", "datetime2", "datetimeoffset":
		scale = 7
	}
	if side == nil {
		side = &tds.ValueExpr{Kind: tds.ValLit}
	}
	cast := &tds.ValueExpr{Kind: tds.ValCast, Cast: strings.ToUpper(name), CastLen: scale, Left: side}
	return castDate(cast, s, sqlvalue.NoStyle, env)
}

// timeTextOperands reads the text of a comparison of a date or time with a text as the type of the date or time; any other pair is returned as it was.
func timeTextOperands(env *Env, p *tds.Predicate, l, r any) (any, any, error) {
	ls, lText := l.(string)
	rs, rText := r.(string)
	_, lTime := l.(time.Time)
	_, rTime := r.(time.Time)
	switch {
	case lText && rTime:
		right := rightOf(env, p)
		if right == nil {
			return l, r, nil
		}
		if t := env.typeOf(right); t.Kind == types.Time {
			v, err := textAsTime(env, ls, t, sideExpr(p.LeftExpr, p.Column))
			return v, r, err
		}
	case rText && lTime:
		if t := env.predType(p.LeftExpr, p.Column); t.Kind == types.Time {
			v, err := textAsTime(env, rs, t, rightExpr(p))
			return l, v, err
		}
	}
	return l, r, nil
}

// timeTextList reads the texts of the list of an IN beside a date or time as the type of the date or time, up to the first that equals it.
func timeTextList(env *Env, p *tds.Predicate, v any, list []any) ([]any, error) {
	if _, ok := v.(time.Time); !ok {
		return list, nil
	}
	t := env.predType(p.LeftExpr, p.Column)
	if t.Kind != types.Time {
		return list, nil
	}
	var out []any
	for i, item := range list {
		s, ok := item.(string)
		if !ok {
			continue
		}
		c, err := textAsTime(env, s, t, &tds.ValueExpr{Kind: tds.ValLit, Lit: s})
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = append([]any(nil), list...)
		}
		out[i] = c
		if cmpTruth(tds.OpEq, v, c, false, false) == truthTrue {
			return out[:i+1], nil
		}
	}
	if out == nil {
		return list, nil
	}
	return out, nil
}

// timeTextClash is the error SQL Server raises at compile for a text constant beside a date or time that no date reads, before any row.
func timeTextClash(p *tds.Predicate, env *Env) error {
	if compareVerb(p.Op) == "" && p.Op != tds.OpIn {
		return nil
	}
	if p.LeftExpr == nil && p.Column == "" {
		return nil
	}
	left := sideExpr(p.LeftExpr, p.Column)
	lt := env.typeOf(left)
	check := func(c any, t types.Type) error {
		side := &tds.ValueExpr{Kind: tds.ValLit}
		var s string
		switch x := c.(type) {
		case string:
			s = x
		case *tds.ValueExpr:
			lit, ok := x.Lit.(string)
			if x.Kind != tds.ValLit || !ok || x.LitType != nil {
				return nil
			}
			s, side = lit, x
		default:
			return nil
		}
		_, err := textAsTime(env, s, t, side)
		return err
	}
	if p.Op == tds.OpIn {
		list, _ := p.Value.([]any)
		if lt.Kind != types.Time || !anyValue(left, func(n *tds.ValueExpr) bool { return n.Kind == tds.ValCol }) {
			return nil
		}
		for _, item := range list {
			if err := check(item, lt); err != nil {
				return err
			}
		}
		return nil
	}
	right := rightExpr(p)
	switch {
	case lt.Kind == types.Time && right == nil:
		return check(p.Value, lt)
	case lt.Kind == types.Time && right != nil && right.Kind == tds.ValLit:
		return check(right, lt)
	case right != nil && env.typeOf(right).Kind == types.Time && left.Kind == tds.ValLit:
		return check(left, env.typeOf(right))
	}
	return nil
}
