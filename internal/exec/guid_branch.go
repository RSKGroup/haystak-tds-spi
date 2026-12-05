// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A uniqueidentifier outranks a text and a binary in the type of a CASE, COALESCE, CHOOSE, IIF or UNION (each is read as one: error 8169 where a text is none) and ranks below every number, bit and date (error 206, which names the uniqueidentifier first).

// guidMeets says a branch of this type cannot be read as a uniqueidentifier.
func guidMeets(t types.Type) bool {
	switch t.Kind {
	case types.String, types.Bytes, types.UUID, types.Unknown:
		return false
	}
	return true
}

// guidSideName is the SQL name of a branch in error 206.
func guidSideName(t types.Type, ve *tds.ValueExpr) string {
	switch {
	case t.Kind == types.UUID:
		return "uniqueidentifier"
	case t.Kind == types.Time:
		return timeTypeName(t)
	case t.Kind == types.Bool:
		return "bit"
	case moneyName(t) != "":
		return moneyName(t)
	case t.Kind == types.Decimal && ve != nil && ve.Kind == tds.ValLit:
		return "numeric"
	}
	return typeName(t)
}

// guidBranchType is a uniqueidentifier where one branch is one and the others are texts, binaries or NULL; false for any other set.
func guidBranchType(branches []*tds.ValueExpr, t func(*tds.ValueExpr) types.Type) (types.Type, bool) {
	found := false
	for _, b := range branches {
		bt := t(b)
		switch {
		case bt.Kind == types.UUID:
			found = true
		case guidMeets(bt):
			return types.Type{}, false
		}
	}
	return types.Type{Kind: types.UUID}, found
}

// guidBranchClash is error 206 for a uniqueidentifier beside a number, a bit or a date in a CASE, COALESCE, CHOOSE or ISNULL; an ISNULL names its replacement first, the others the uniqueidentifier.
func guidBranchClash(ve *tds.ValueExpr, env *Env) error {
	branched := ve.Kind == tds.ValCase || ve.Kind == tds.ValFunc && (ve.Func == "COALESCE" || ve.Func == "ISNULL" || ve.Func == "CHOOSE")
	if !branched || env == nil || env.plans == nil {
		return nil
	}
	var guid, other *tds.ValueExpr
	for _, b := range branchesOf(ve) {
		switch bt := env.typeOf(b); {
		case bt.Kind == types.UUID && guid == nil:
			guid = b
		case guidMeets(bt) && other == nil:
			other = b
		}
	}
	if guid == nil || other == nil {
		return nil
	}
	if ve.Kind == tds.ValFunc && ve.Func == "ISNULL" && len(ve.Args) == 2 {
		first, second := ve.Args[0], ve.Args[1]
		return &sqlError{206, "Operand type clash: " + guidSideName(env.typeOf(second), second) + " is incompatible with " + guidSideName(env.typeOf(first), first)}
	}
	return &sqlError{206, "Operand type clash: uniqueidentifier is incompatible with " + guidSideName(env.typeOf(other), other)}
}

// guidChoice reads a text or a binary a CASE, COALESCE or CHOOSE of uniqueidentifiers answers as one.
func guidChoice(v any) (any, error) {
	switch x := v.(type) {
	case string:
		if g, ok := readGUID(x); ok {
			return g, nil
		}
		return nil, errGUID
	case []byte:
		return binaryGUID(x), nil
	}
	return v, nil
}

// UnionGUIDs gives a column of a set operation that has a uniqueidentifier arm that type: a text arm is read as one (error 8169 where it is none), a binary arm too, and an arm of any other type is error 206 naming the uniqueidentifier first. It returns the columns of each arm with that type, and a row that changes is replaced by a copy.
func UnionGUIDs(armCols [][]catalog.Column, armSel [][]tds.SelectItem, armRows [][][]any) ([][]catalog.Column, error) {
	var out [][]catalog.Column
	for j := range armCols[0] {
		guid := false
		for _, cols := range armCols {
			guid = guid || j < len(cols) && cols[j].Type.Kind == types.UUID
		}
		if !guid {
			continue
		}
		for a, cols := range armCols {
			if j >= len(cols) {
				continue
			}
			t := cols[j].Type
			if guidMeets(t) {
				var item *tds.ValueExpr
				if a < len(armSel) && j < len(armSel[a]) {
					item = armSel[a][j].Expr
				}
				return nil, &sqlError{206, "Operand type clash: uniqueidentifier is incompatible with " + guidSideName(t, item)}
			}
		}
		if out == nil {
			out = make([][]catalog.Column, len(armCols))
			for a, cols := range armCols {
				out[a] = append([]catalog.Column(nil), cols...)
			}
		}
		for a := range armCols {
			if j >= len(out[a]) {
				continue
			}
			if out[a][j].Type.Kind != types.UUID {
				if err := convertColumnArm(armRows[a], j, func(v any) (any, bool, error) {
					g, err := guidChoice(v)
					return g, err == nil, err
				}); err != nil {
					return nil, err
				}
			}
			nullable := out[a][j].Type.Nullable
			out[a][j].Type = types.Type{Kind: types.UUID, Nullable: nullable}
		}
	}
	if out == nil {
		return armCols, nil
	}
	return out, nil
}
