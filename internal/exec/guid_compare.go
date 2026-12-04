// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A uniqueidentifier compared with a number, a bit, a money or a date is error 206 at compile, before any row and whether or not a row would reach the comparison; a text, a binary and NULL beside one are read as one by the comparison itself.

// guidOtherName is the SQL type of the operand beside a uniqueidentifier that does not convert to one; "" for a text, a binary or an untyped NULL.
func guidOtherName(ve *tds.ValueExpr, env *Env) string {
	if n, whole := ve.Lit.(int64); whole && ve.Kind == tds.ValLit && ve.Dec == nil && ve.LitType == nil {
		return typeNameOf(n)
	}
	return guidSourceName(ve, env)
}

// guidBareName is guidOtherName for a value a predicate holds as it is.
func guidBareName(v any) string {
	switch v.(type) {
	case int, int64, float32, float64, sqlvalue.Decimal:
		return typeNameOf(v)
	}
	return ""
}

// guidPredClash is the error 206 of a comparison, an IN list or a BETWEEN with a uniqueidentifier on one side and a number, a bit or a date on the other; an IN list names the last member that clashes, as SQL Server does.
func guidPredClash(p *tds.Predicate, env *Env) error {
	if env == nil || env.plans == nil || p.LeftExpr == nil && p.Column == "" {
		return nil
	}
	if compareVerb(p.Op) == "" && p.Op != tds.OpIn {
		return nil
	}
	left := sideExpr(p.LeftExpr, p.Column)
	leftGUID := env.typeOf(left).Kind == types.UUID
	other := func(item any) string {
		var ve *tds.ValueExpr
		switch x := item.(type) {
		case *tds.ValueExpr:
			ve = x
		case tds.ColRef:
			ve = &tds.ValueExpr{Kind: tds.ValCol, Col: x.Name}
		}
		switch {
		case ve == nil && leftGUID:
			return guidBareName(item)
		case ve == nil || (env.typeOf(ve).Kind == types.UUID) == leftGUID:
			return ""
		case leftGUID:
			return guidOtherName(ve, env)
		}
		return guidOtherName(left, env)
	}
	items := []any{p.Value}
	if p.Op == tds.OpIn {
		items, _ = p.Value.([]any)
	}
	name := ""
	for _, it := range items {
		if n := other(it); n != "" {
			name = n
		}
	}
	if name == "" {
		return nil
	}
	return guidClash(name)
}

// guidNullifClash is the same error for NULLIF, which compares its two arguments.
func guidNullifClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValFunc || ve.Func != "NULLIF" || len(ve.Args) != 2 || env == nil || env.plans == nil {
		return nil
	}
	a, b := ve.Args[0], ve.Args[1]
	aGUID, bGUID := env.typeOf(a).Kind == types.UUID, env.typeOf(b).Kind == types.UUID
	switch {
	case aGUID && !bGUID:
		if name := guidOtherName(b, env); name != "" {
			return guidClash(name)
		}
	case bGUID && !aGUID:
		if name := guidOtherName(a, env); name != "" {
			return guidClash(name)
		}
	}
	return nil
}

// guidNullif is NULLIF of a uniqueidentifier and a text or a binary: the other argument is read as a uniqueidentifier before the two are compared (error 8169 for a text that is none), and the first argument is the answer.
func guidNullif(ve *tds.ValueExpr, args []any, env *Env) (any, bool, error) {
	if ve.Func != "NULLIF" || len(args) != 2 || len(ve.Args) != 2 || env == nil || env.plans == nil || args[0] == nil || args[1] == nil {
		return nil, false, nil
	}
	aGUID, bGUID := env.typeOf(ve.Args[0]).Kind == types.UUID, env.typeOf(ve.Args[1]).Kind == types.UUID
	if aGUID == bGUID {
		return nil, false, nil
	}
	a, b := args[0], args[1]
	var err error
	if aGUID {
		b, err = guidOperand(b, "")
	} else {
		a, err = guidOperand(a, "")
	}
	if err != nil {
		return nil, true, err
	}
	as, aok := a.(string)
	bs, bok := b.(string)
	if !aok || !bok {
		return nil, false, nil
	}
	ag, ok1 := readGUID(as)
	bg, ok2 := readGUID(bs)
	if ok1 && ok2 && ag == bg {
		return nil, true, nil
	}
	return args[0], true, nil
}
