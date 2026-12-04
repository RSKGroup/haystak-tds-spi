// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/RSKGroup/haystak-tds-spi/internal/textnum"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// The % operator takes two exact numbers; a bit, a text or a binary beside a whole number is read as a number, and any other pair of types is error 402 naming both, or 8117 naming the left one when both have a type % refuses.

type moduloKind int

const (
	mkUnknown moduloKind = iota
	mkNull
	mkWhole
	mkBit
	mkDecimal
	mkMoney
	mkFloat
	mkText
	mkBinary
	mkTime
	mkGUID
)

// moduloSide is the kind and the SQL name of one operand of %, mkUnknown where the engine cannot say.
func moduloSide(ve *tds.ValueExpr, env *Env) (moduloKind, string) {
	if ve == nil {
		return mkUnknown, ""
	}
	if isNullLiteral(ve) {
		return mkNull, "NULL"
	}
	if name := floatOperandName(ve, env); name != "" {
		return mkFloat, name
	}
	if name := timeName(ve, env); name != "" {
		return mkTime, name
	}
	if ve.Kind == tds.ValFunc && (ve.Func == "NEWID" || ve.Func == "NEWSEQUENTIALID") {
		return mkGUID, "uniqueidentifier"
	}
	if name, ok := plainOperandName(ve, env); ok {
		switch {
		case name == "bit":
			return mkBit, name
		case name == "uniqueidentifier":
			return mkGUID, name
		case name == "binary" || name == "varbinary":
			return mkBinary, name
		}
		return mkText, name
	}
	t := env.typeOf(ve)
	switch {
	case moneyName(t) != "":
		return mkMoney, moneyName(t)
	case t.Kind == types.Decimal:
		return mkDecimal, numberTypeName(ve, nil, env)
	}
	if _, whole := classOfKind(t.Kind); whole {
		return mkWhole, numberTypeName(ve, nil, env)
	}
	return mkUnknown, ""
}

func moduloRefused(k moduloKind) bool { return k == mkFloat || k == mkTime || k == mkGUID }

// moduloPairs holds the pairs of kinds % takes, each written once; every other pair is error 402.
var moduloPairs = map[[2]moduloKind]bool{
	{mkWhole, mkWhole}: true, {mkWhole, mkBit}: true, {mkWhole, mkDecimal}: true, {mkWhole, mkMoney}: true, {mkWhole, mkText}: true, {mkWhole, mkBinary}: true, {mkWhole, mkNull}: true,
	{mkBit, mkDecimal}: true, {mkBit, mkMoney}: true,
	{mkDecimal, mkDecimal}: true, {mkDecimal, mkMoney}: true, {mkDecimal, mkNull}: true,
	{mkMoney, mkMoney}: true, {mkMoney, mkNull}: true,
	{mkNull, mkNull}: true,
}

func moduloTakes(a, b moduloKind) bool {
	return moduloPairs[[2]moduloKind{a, b}] || moduloPairs[[2]moduloKind{b, a}]
}

// moduloClash is the error SQL Server finds in a % from the operand types alone, before any row.
func moduloClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValBinary || ve.Op != "%" || env == nil || env.plans == nil || ve.Left == nil || ve.Right == nil {
		return nil
	}
	lk, ln := moduloSide(ve.Left, env)
	rk, rn := moduloSide(ve.Right, env)
	switch {
	case lk == mkUnknown || rk == mkUnknown:
		return nil
	case moduloRefused(lk) && moduloRefused(rk):
		return &sqlError{8117, "Operand data type " + ln + " is invalid for modulo operator."}
	case !moduloTakes(lk, rk):
		return &sqlError{402, "The data types " + ln + " and " + rn + " are incompatible in the modulo operator."}
	}
	return nil
}

// moduloConvert reads a bit as 0 or 1 and a text as the whole number type of the operand beside it, as SQL Server converts them under %; a text that is no such number is the error of that conversion.
func moduloConvert(ve *tds.ValueExpr, l, r any, env *Env) (any, any, error) {
	l, err := moduloValue(l, ve.Left, r, ve.Right, env)
	if err != nil {
		return nil, nil, err
	}
	r, err = moduloValue(r, ve.Right, l, ve.Left, env)
	return l, r, err
}

func moduloValue(v any, side *tds.ValueExpr, other any, otherSide *tds.ValueExpr, env *Env) (any, error) {
	_, whole := other.(int64)
	switch x := v.(type) {
	case bool:
		if whole || isDecimal(other) {
			return boolToInt(x), nil
		}
	case string:
		if whole {
			name := ""
			if env != nil && env.plans != nil {
				_, name = moduloSide(side, env)
			}
			n, err := textnum.Whole(x, wholeNames[env.classOf(otherSide)], name == "nvarchar" || name == "nchar" || name == "ntext")
			if err != nil {
				return nil, err
			}
			return n, nil
		}
	}
	return v, nil
}
