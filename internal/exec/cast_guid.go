// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// guidRefusedTarget says a uniqueidentifier converts to no value of the type (error 529): a number, a bit, a money, a date or a time, an xml.
func guidRefusedTarget(cast string) bool {
	switch cast {
	case "INT", "SMALLINT", "TINYINT", "BIGINT", "BIT", "FLOAT", "REAL", "DECIMAL", "NUMERIC", "MONEY", "SMALLMONEY",
		"DATE", "DATETIME", "SMALLDATETIME", "DATETIME2", "TIME", "DATETIMEOFFSET", "XML":
		return true
	}
	return false
}

// guidSourceName is the SQL type of an expression that no uniqueidentifier is read from, a number, a bit, a money or a date, "" for any other.
func guidSourceName(ve *tds.ValueExpr, env *Env) string {
	t := env.typeOf(ve)
	switch t.Kind {
	case types.Int8:
		return "tinyint"
	case types.Int16:
		return "smallint"
	case types.Int32:
		return "int"
	case types.Int64:
		return "bigint"
	case types.Bool:
		return "bit"
	case types.Float64:
		if t.Name == "real" {
			return "real"
		}
		return "float"
	case types.Decimal:
		if name := moneyName(t); name != "" {
			return name
		}
		if ve.Kind == tds.ValLit || ve.Kind == tds.ValCast && strings.EqualFold(ve.Cast, "NUMERIC") || strings.EqualFold(t.Name, "numeric") {
			return "numeric"
		}
		return "decimal"
	case types.Time:
		name, _ := temporalType(ve, env)
		return name
	}
	return ""
}

// castGUIDClash is the error 529 SQL Server finds from the types alone, a NULL of the type included: a uniqueidentifier cast to a number, a bit, a money, a date, a time or an xml, and any of those cast to a uniqueidentifier.
func castGUIDClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValCast || ve.Parse || ve.Left == nil || env == nil || env.plans == nil {
		return nil
	}
	if guidRefusedTarget(ve.Cast) && env.typeOf(ve.Left).Kind == types.UUID {
		return notAllowed("uniqueidentifier", ve.Cast)
	}
	if ve.Cast == "UNIQUEIDENTIFIER" {
		if name := guidSourceName(ve.Left, env); name != "" {
			return notAllowed(name, ve.Cast)
		}
	}
	return nil
}

// guidArithClash is the error SQL Server finds from the operand types of + - * / when one is a uniqueidentifier: 206 beside a number or a money, 402 beside a bit, a text, a datetime, a binary or a NULL under + and -, 8117 for the rest; nil where the other operand is not a literal, column or cast the engine can type.
func guidArithClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValBinary || ve.Left == nil || ve.Right == nil || env == nil || env.plans == nil {
		return nil
	}
	switch ve.Op {
	case "+", "-", "*", "/":
	default:
		return nil
	}
	lt, rt := env.typeOf(ve.Left), env.typeOf(ve.Right)
	lg, rg := lt.Kind == types.UUID, rt.Kind == types.UUID
	if !lg && !rg {
		return nil
	}
	verb := binaryVerb(ve.Op)
	if lg && rg {
		return &sqlError{8117, "Operand data type uniqueidentifier is invalid for " + verb + " operator."}
	}
	side, st := ve.Right, rt
	if rg {
		side, st = ve.Left, lt
	}
	fam, name, ok := partnerFamily(side, st, env)
	if !ok && st.Kind == types.Time {
		if n, _ := temporalType(side, env); n == "smalldatetime" {
			fam, name, ok = famDatetime, n, true
		}
	}
	if !ok {
		return nil
	}
	if fam == famWhole {
		name = guidSourceName(side, env)
	}
	left, right := "uniqueidentifier", name
	if rg {
		left, right = name, "uniqueidentifier"
	}
	switch fam {
	case famWhole, famNumeric, famFloat, famMoney:
		return &sqlError{206, "Operand type clash: uniqueidentifier is incompatible with " + name}
	case famOther:
		return &sqlError{8117, "Operand data type " + left + " is invalid for " + verb + " operator."}
	}
	if fam != famNull && (ve.Op == "*" || ve.Op == "/") {
		return &sqlError{8117, "Operand data type " + left + " is invalid for " + verb + " operator."}
	}
	return &sqlError{402, "The data types " + left + " and " + right + " are incompatible in the " + verb + " operator."}
}
