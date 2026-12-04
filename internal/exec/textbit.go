// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// + - * / take a bit or a text beside a number as SQL Server does: it is converted to the type of the number, so '7' + 5 is 12 and a bit beside a decimal(5,2) is a decimal(5,2); two bits, a bit beside a text, and two texts under - * / are error 402 or 8117 from the types alone, and a bit or a text beside a NULL with no type is error 402.

func arithOp(op string) bool { return op == "+" || op == "-" || op == "*" || op == "/" }

var arithWords = map[string]string{"+": "add", "-": "subtract", "*": "multiply", "/": "divide"}

func arithNumber(k moduloKind) bool { return k == mkWhole || k == mkDecimal || k == mkFloat }

// arithCast is ve with its bit or text side wrapped in a CAST to the type of the number beside it, ve itself where it has none; where the evaluator knows no column types only an expression of constants is read.
func arithCast(ve *tds.ValueExpr, env *Env) *tds.ValueExpr {
	if ve.Kind != tds.ValBinary || !arithOp(ve.Op) || ve.Unary || ve.Left == nil || ve.Right == nil {
		return ve
	}
	if env == nil || env.plans == nil {
		if !isConst(ve) {
			return ve
		}
		return arithPlan(ve, env)
	}
	if c, ok := env.plans.arith.Load(ve); ok {
		return c.(*tds.ValueExpr)
	}
	out := arithPlan(ve, env)
	env.plans.arith.Store(ve, out)
	return out
}

func arithPlan(ve *tds.ValueExpr, env *Env) *tds.ValueExpr {
	if env == nil {
		env = &Env{}
	}
	lk, ln := moduloSide(ve.Left, env)
	rk, rn := moduloSide(ve.Right, env)
	left, right := ve.Left, ve.Right
	if l, r := timeTextCast(ve, lk, ln, rk, rn); l != nil {
		cp := *ve
		cp.Left, cp.Right = l, r
		return &cp
	}
	switch {
	case arithConverts(lk, rk):
		c := arithTo(ve.Left, ve.Right, env)
		if c == nil {
			return ve
		}
		left = c
	case arithConverts(rk, lk):
		c := arithTo(ve.Right, ve.Left, env)
		if c == nil {
			return ve
		}
		right = c
	default:
		return ve
	}
	cp := *ve
	cp.Left, cp.Right = left, right
	return &cp
}

// arithConverts says a side of kind k is read as the number beside it: a bit beside any number, a text beside a whole number or a float (a text beside a decimal is read where the digits are worked out).
func arithConverts(k, other moduloKind) bool {
	switch k {
	case mkBit:
		return arithNumber(other)
	case mkText:
		return other == mkWhole || other == mkFloat
	}
	return false
}

// arithTo is side as a CAST to the type of other, nil where other has no type to cast to.
func arithTo(side, other *tds.ValueExpr, env *Env) *tds.ValueExpr {
	t := env.typeOf(other)
	c := &tds.ValueExpr{Kind: tds.ValCast, Left: side}
	switch t.Kind {
	case types.Int8:
		c.Cast = "TINYINT"
	case types.Int16:
		c.Cast = "SMALLINT"
	case types.Int32:
		c.Cast = "INT"
	case types.Int64:
		c.Cast = "BIGINT"
	case types.Decimal:
		c.Cast, c.CastPrec, c.CastScale = "DECIMAL", t.Precision, t.Scale
	case types.Float64:
		c.Cast = "FLOAT"
		if isRealType(t) {
			c.Cast = "REAL"
		}
	default:
		return nil
	}
	return c
}

// arithClash is the error SQL Server finds in a + - * / from the operand types alone, before any row.
func arithClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValBinary || !arithOp(ve.Op) || ve.Unary || env == nil || env.plans == nil || ve.Left == nil || ve.Right == nil {
		return nil
	}
	lk, ln := moduloSide(ve.Left, env)
	rk, rn := moduloSide(ve.Right, env)
	if err := timeArithClash(ve, env, lk, ln, rk, rn); err != nil {
		return err
	}
	word := arithWords[ve.Op]
	incompatible := &sqlError{402, "The data types " + ln + " and " + rn + " are incompatible in the " + word + " operator."}
	refused := &sqlError{8117, "Operand data type " + ln + " is invalid for " + word + " operator."}
	asNumber := ve.Op == "*" || ve.Op == "/"
	switch {
	case lk == mkBit && rk == mkNull, lk == mkNull && rk == mkBit:
		return incompatible
	case lk == mkBit && (rk == mkBit || rk == mkText), lk == mkText && rk == mkBit:
		if asNumber {
			return refused
		}
		return incompatible
	case lk == mkText && rk == mkText:
		switch ve.Op {
		case "-":
			return incompatible
		case "*", "/":
			return refused
		}
	case lk == mkText && rk == mkNull, lk == mkNull && rk == mkText:
		if ve.Op != "+" {
			return incompatible
		}
	}
	return nil
}
