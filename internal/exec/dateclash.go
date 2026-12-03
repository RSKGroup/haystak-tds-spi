// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A date, time, datetime2 or datetimeoffset beside a number or a NULL under + or - is an error SQL Server finds from the operand types, before any row is read.

func clashingTime(name string) bool {
	switch name {
	case "date", "time", "datetime2", "datetimeoffset":
		return true
	}
	return false
}

// timeName is the SQL type of an expression that is a date or a time, "" for anything else.
func timeName(ve *tds.ValueExpr, env *Env) string {
	if ve == nil || exprType(ve, env.srcCols, env.srcIdx).Kind != types.Time {
		return ""
	}
	name, _ := temporalType(ve, env)
	return name
}

func isNullLiteral(ve *tds.ValueExpr) bool {
	return ve.Kind == tds.ValLit && ve.Lit == nil && ve.Dec == nil
}

func isNumberType(k types.Kind) bool {
	switch k {
	case types.Int8, types.Int16, types.Int32, types.Int64, types.Float64, types.Decimal:
		return true
	}
	return false
}

// dateClash is that error for one operator node: 206 for a number (a NULL typed as one included), 402 for a NULL that has no type; nil where the operands are not such a pair or the engine cannot type them.
func dateClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValBinary || (ve.Op != "+" && ve.Op != "-") || env == nil || env.plans == nil || ve.Left == nil || ve.Right == nil {
		return nil
	}
	ln, rn := timeName(ve.Left, env), timeName(ve.Right, env)
	switch {
	case clashingTime(ln) && rn == "":
		return clashWith(ve, ln, ve.Right, env, true)
	case clashingTime(rn) && ln == "":
		return clashWith(ve, rn, ve.Left, env, false)
	}
	return nil
}

func clashWith(ve *tds.ValueExpr, name string, other *tds.ValueExpr, env *Env, timeFirst bool) error {
	if isNullLiteral(other) {
		verb, l, r := "add", name, "NULL"
		if ve.Op == "-" {
			verb = "subtract"
		}
		if !timeFirst {
			l, r = r, l
		}
		return &sqlError{402, "The data types " + l + " and " + r + " are incompatible in the " + verb + " operator."}
	}
	if isNumberType(exprType(other, env.srcCols, env.srcIdx).Kind) {
		return &sqlError{206, "Operand type clash: " + name + " is incompatible with " + numberTypeName(other, nil, env)}
	}
	return nil
}

// staticChecks raises what SQL Server raises at compile for the expressions of q, whether or not a row reaches them.
func staticChecks(q *tds.Query, env *Env) error {
	if err := windowPlacement(q); err != nil {
		return err
	}
	var walk func(*tds.ValueExpr) error
	var walkExpr func(*tds.Expr) error
	walk = func(ve *tds.ValueExpr) error {
		if ve == nil || ve.Kind == tds.ValSubquery {
			return nil
		}
		if err := dateClash(ve, env); err != nil {
			return err
		}
		for _, c := range []*tds.ValueExpr{ve.Left, ve.Right, ve.Operand, ve.Else} {
			if err := walk(c); err != nil {
				return err
			}
		}
		for _, a := range ve.Args {
			if err := walk(a); err != nil {
				return err
			}
		}
		for _, w := range ve.Whens {
			if err := walk(w.Match); err != nil {
				return err
			}
			if err := walk(w.Result); err != nil {
				return err
			}
			if err := walkExpr(w.Cond); err != nil {
				return err
			}
		}
		return nil
	}
	walkExpr = func(e *tds.Expr) error {
		if e == nil {
			return nil
		}
		if p := e.Pred; p != nil {
			if err := walk(p.LeftExpr); err != nil {
				return err
			}
			if ve, ok := p.Value.(*tds.ValueExpr); ok {
				if err := walk(ve); err != nil {
					return err
				}
			}
		}
		for _, group := range [][]*tds.Expr{e.And, e.Or, {e.Not}} {
			for _, c := range group {
				if err := walkExpr(c); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, it := range q.Select {
		if err := walk(it.Expr); err != nil {
			return err
		}
		if err := walk(it.ArgExpr); err != nil {
			return err
		}
	}
	if err := walkExpr(q.Where); err != nil {
		return err
	}
	if err := walkExpr(q.Having); err != nil {
		return err
	}
	for _, o := range q.OrderBy {
		if err := walk(o.Expr); err != nil {
			return err
		}
	}
	for _, g := range q.GroupExprs {
		if err := walk(g.Expr); err != nil {
			return err
		}
	}
	return nil
}
