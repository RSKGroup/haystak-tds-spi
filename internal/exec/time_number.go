// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strconv"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// A date, a time, a datetime2 or a datetimeoffset beside a number or a bit in a comparison, an IN list, a BETWEEN, a simple CASE or a NULLIF is error 206 at compile, before any row and whether or not a row would reach it; SQL Server names the date type first, whichever side it is on.

// timeNumberName is the SQL type of an operand that does not convert to a date: a number or a bit; "" for any other, a NULL that has no type included.
func timeNumberName(ve *tds.ValueExpr, env *Env) string {
	switch name := guidOtherName(ve, env); name {
	case "tinyint", "smallint", "int", "bigint", "numeric", "decimal", "float", "real", "money", "smallmoney", "bit":
		return name
	}
	return ""
}

// timeOperand is a side of a predicate as an expression: a plain whole number or decimal a predicate holds as it is becomes a literal, a plain float the decimal literal the parser wrote it from; nil for any other plain value.
func timeOperand(item any) *tds.ValueExpr {
	switch x := item.(type) {
	case *tds.ValueExpr:
		return x
	case tds.ColRef:
		return &tds.ValueExpr{Kind: tds.ValCol, Col: x.Name}
	case int64:
		return &tds.ValueExpr{Kind: tds.ValLit, Lit: x}
	case sqlvalue.Decimal:
		return &tds.ValueExpr{Kind: tds.ValLit, Lit: x.Float64(), Dec: &x}
	case float64:
		if d, ok := sqlvalue.ParseDecimal(strconv.FormatFloat(x, 'f', -1, 64)); ok {
			return &tds.ValueExpr{Kind: tds.ValLit, Lit: x, Dec: &d}
		}
	}
	return nil
}

// timeNumberPair is the error 206 of two compared operands one of which is such a date or time and the other a number or a bit; nil for any other pair.
func timeNumberPair(a, b *tds.ValueExpr, env *Env) error {
	if b == nil {
		return nil
	}
	an, bn := timeName(a, env), timeName(b, env)
	switch {
	case clashingTime(an):
		if n := timeNumberName(b, env); n != "" {
			return &sqlError{206, "Operand type clash: " + an + " is incompatible with " + n}
		}
	case clashingTime(bn):
		if n := timeNumberName(a, env); n != "" {
			return &sqlError{206, "Operand type clash: " + bn + " is incompatible with " + n}
		}
	}
	return nil
}

// timeNumberClash is that error for a comparison, an IN list or a BETWEEN (two comparisons); an IN list names the last member that clashes, as SQL Server does.
func timeNumberClash(p *tds.Predicate, env *Env) error {
	if compareVerb(p.Op) == "" && p.Op != tds.OpIn {
		return nil
	}
	left := sideExpr(p.LeftExpr, p.Column)
	items := []any{p.Value}
	if p.Op == tds.OpIn {
		items, _ = p.Value.([]any)
	}
	var err error
	for _, it := range items {
		if e := timeNumberPair(left, timeOperand(it), env); e != nil {
			err = e
		}
	}
	return err
}

// timeNullifClash is the same error for NULLIF, which compares its two arguments.
func timeNullifClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValFunc || ve.Func != "NULLIF" || len(ve.Args) != 2 {
		return nil
	}
	return timeNumberPair(ve.Args[0], ve.Args[1], env)
}

// timeCaseClash is the same error for a simple CASE, which compares its operand with each WHEN in turn.
func timeCaseClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValCase || ve.Operand == nil {
		return nil
	}
	for _, w := range ve.Whens {
		if err := timeNumberPair(ve.Operand, w.Match, env); err != nil {
			return err
		}
	}
	return nil
}
