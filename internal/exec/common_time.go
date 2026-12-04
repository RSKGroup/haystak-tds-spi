// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A CASE, COALESCE or IIF with a date or time type among its branches answers that type (the highest by data type precedence) and reads each text branch as it, which is error 241 for a text no date reads; an ISNULL answers the type of its first argument.

// timeTypeName is the name of a date or time type, a datetime for one that has none (a time a store gave) and a datetime2 for one whose scale its source declared.
func timeTypeName(t types.Type) string {
	if n := strings.ToLower(t.Name); n != "" {
		return n
	}
	if t.ScaleDeclared {
		return "datetime2"
	}
	return "datetime"
}

func timeRank(name string) int {
	switch name {
	case "time":
		return 1
	case "date":
		return 2
	case "smalldatetime":
		return 3
	case "datetime":
		return 4
	case "datetime2":
		return 5
	case "datetimeoffset":
		return 6
	}
	return 0
}

// timeResult is the date or time type the branches share and whether they hold a text beside it; false where a branch is anything else.
func timeResult(ve *tds.ValueExpr, t func(*tds.ValueExpr) types.Type) (types.Type, bool) {
	branches := branchesOf(ve)
	if ve.Kind == tds.ValFunc && ve.Func == "ISNULL" {
		if len(branches) != 2 || t(branches[0]).Kind != types.Time || !isText(branches[1], t(branches[1])) {
			return types.Type{}, false
		}
		return t(branches[0]), timeRank(timeTypeName(t(branches[0]))) > 0
	}
	var best types.Type
	texts := false
	for _, b := range branches {
		if isNullLit(b) {
			continue
		}
		bt := t(b)
		switch {
		case bt.Kind == types.Time && timeRank(timeTypeName(bt)) > 0:
			if best.Kind != types.Time || timeRank(timeTypeName(bt)) > timeRank(timeTypeName(best)) {
				best = bt
			}
		case isText(b, bt):
			texts = true
		default:
			return types.Type{}, false
		}
	}
	return best, texts && best.Kind == types.Time
}

// chosenTime is the value a CASE, COALESCE or ISNULL answers read as the date or time type of its branches; handled is false where they have none beside a text.
func (e *Env) chosenTime(ve *tds.ValueExpr, v any) (any, bool, error) {
	if e == nil || e.plans == nil {
		return nil, false, nil
	}
	typ, ok := timeResult(ve, e.typeOf)
	if !ok {
		return nil, false, nil
	}
	s, isStr := v.(string)
	if !isStr {
		return v, true, nil
	}
	left := ve
	for _, b := range branchesOf(ve) {
		if isText(b, e.typeOf(b)) {
			left = b
			break
		}
	}
	cast := &tds.ValueExpr{Kind: tds.ValCast, Left: left, Cast: strings.ToUpper(timeTypeName(typ)), CastLen: typ.Scale}
	out, err := castDate(cast, s, sqlvalue.NoStyle, e)
	return out, true, err
}
