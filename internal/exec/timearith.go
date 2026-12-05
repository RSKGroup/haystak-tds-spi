// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A date, a time, a datetime2, a datetimeoffset, a datetime or a smalldatetime meets no number, bit, text, binary, uniqueidentifier or other date in * or /: a number is error 206 (257 beside a datetime or smalldatetime) naming the date type first, an untyped NULL is 402 in the order of the operands, and the rest is 8117 naming the left operand.

func legacyTime(name string) bool { return name == "datetime" || name == "smalldatetime" }

// timeArithClash is the error of a * or / with a date or time on a side; nil for any other pair and where the engine cannot type the other side.
func timeArithClash(ve *tds.ValueExpr, env *Env, lk moduloKind, ln string, rk moduloKind, rn string) error {
	if ve.Op != "*" && ve.Op != "/" || lk != mkTime && rk != mkTime || lk == mkUnknown || rk == mkUnknown {
		return nil
	}
	word := arithWords[ve.Op]
	timeName, other, otherName := ln, rk, rn
	if lk != mkTime {
		timeName, other, otherName = rn, lk, ln
	}
	switch {
	case other == mkNull:
		return &sqlError{402, "The data types " + ln + " and " + rn + " are incompatible in the " + word + " operator."}
	case arithNumber(other) || other == mkMoney:
		if legacyTime(timeName) {
			timeSide := ve.Left
			if lk != mkTime {
				timeSide = ve.Right
			}
			if table, col, ok := columnTable(timeSide, timeName, env); ok {
				return &sqlError{260, "Disallowed implicit conversion from data type " + timeName + " to data type " + otherName + ", table '" + table + "', column '" + col + "'. Use the CONVERT function to run this query."}
			}
			return &sqlError{257, "Implicit conversion from data type " + timeName + " to " + otherName + " is not allowed. Use the CONVERT function to run this query."}
		}
		return &sqlError{206, "Operand type clash: " + timeName + " is incompatible with " + otherName}
	}
	return &sqlError{8117, "Operand data type " + ln + " is invalid for " + word + " operator."}
}

// timeTextCast is the text beside a datetime or smalldatetime under + or -, which SQL Server reads as that type before it adds or subtracts the two.
func timeTextCast(ve *tds.ValueExpr, lk moduloKind, ln string, rk moduloKind, rn string) (*tds.ValueExpr, *tds.ValueExpr) {
	if ve.Op != "+" && ve.Op != "-" {
		return nil, nil
	}
	switch {
	case lk == mkTime && legacyTime(ln) && rk == mkText:
		return ve.Left, &tds.ValueExpr{Kind: tds.ValCast, Cast: strings.ToUpper(ln), Left: ve.Right}
	case rk == mkTime && legacyTime(rn) && lk == mkText:
		return &tds.ValueExpr{Kind: tds.ValCast, Cast: strings.ToUpper(rn), Left: ve.Left}, ve.Right
	}
	return nil, nil
}

// nullTimeType is the type of a datetime or smalldatetime beside an untyped NULL under + or -: the datetime's own.
func nullTimeType(ve *tds.ValueExpr, lt, rt types.Type) (types.Type, bool) {
	if ve.Op != "+" && ve.Op != "-" {
		return types.Type{}, false
	}
	switch {
	case lt.Kind == types.Time && legacyTime(timeTypeName(lt)) && isNullLit(ve.Right):
		return lt, true
	case rt.Kind == types.Time && legacyTime(timeTypeName(rt)) && isNullLit(ve.Left):
		return rt, true
	}
	return types.Type{}, false
}

// columnTable is the table and the own name of a stored column of the given date type (a cast to the type it already has is the column itself), which SQL Server names where it refuses to convert it; false for any other expression. A column of an enclosing query that a sub-select reads has been bound into a literal, which the engine still knows it came from.
func columnTable(ve *tds.ValueExpr, name string, env *Env) (string, string, bool) {
	if env == nil {
		return "", "", false
	}
	if ve != nil && ve.Kind == tds.ValCast && strings.EqualFold(ve.Cast, name) {
		if inner := ve.Left; inner != nil && (inner.Kind == tds.ValCol || inner.Kind == tds.ValLit) && timeName(inner, env) == name {
			ve = inner
		}
	}
	switch {
	case ve == nil:
	case ve.Kind == tds.ValCol && env.colFrom != nil:
		return env.colFrom(ve.Col)
	case ve.Kind == tds.ValLit && env.OuterFrom != nil:
		return env.OuterFrom(ve)
	}
	return "", "", false
}
