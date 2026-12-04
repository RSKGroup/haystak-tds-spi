// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"strings"
	"time"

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

// sameTimeType says two date or time types have one name and one scale.
func sameTimeType(a, b types.Type) bool {
	return timeTypeName(a) == timeTypeName(b) && timeScale(a) == timeScale(b)
}

// timeResult is the date or time type the branches share, true where the branches are not all of one type or hold a text beside it (an ISNULL answers its first argument's type); false where a branch is anything else.
func timeResult(ve *tds.ValueExpr, t func(*tds.ValueExpr) types.Type) (types.Type, bool) {
	branches := branchesOf(ve)
	if ve.Kind == tds.ValFunc && ve.Func == "ISNULL" {
		if len(branches) != 2 || t(branches[0]).Kind != types.Time {
			return types.Type{}, false
		}
		first, second := t(branches[0]), t(branches[1])
		if timeRank(timeTypeName(first)) == 0 {
			return types.Type{}, false
		}
		if isText(branches[1], t) || second.Kind == types.Time && timeRank(timeTypeName(second)) > 0 && !sameTimeType(first, second) {
			return first, true
		}
		return types.Type{}, false
	}
	var best types.Type
	texts, mixed, scale := false, false, 0
	for _, b := range branches {
		if isNullLit(b) {
			continue
		}
		bt := t(b)
		switch {
		case bt.Kind == types.Time && timeRank(timeTypeName(bt)) > 0:
			scale = max(scale, timeScale(bt))
			if best.Kind != types.Time {
				best = bt
				continue
			}
			mixed = mixed || !sameTimeType(bt, best)
			if timeRank(timeTypeName(bt)) > timeRank(timeTypeName(best)) {
				best = bt
			}
		case isText(b, t):
			texts = true
		default:
			return types.Type{}, false
		}
	}
	if best.Kind != types.Time || !texts && !mixed {
		return types.Type{}, false
	}
	switch timeTypeName(best) {
	case "time", "datetime2", "datetimeoffset":
		best.Scale = scale
	}
	return best, true
}

// timeBranchValue is v, the value of a branch of the type bt, read as typ, the type the CASE, COALESCE or ISNULL answers: error 242 for a datetime2 an ISNULL cannot hold in its datetime.
func timeBranchValue(v any, bt, typ types.Type) (any, error) {
	t, ok := v.(time.Time)
	if !ok || sameTimeType(bt, typ) {
		return v, nil
	}
	target := strings.ToUpper(timeTypeName(typ))
	if timeTypeName(bt) == "datetime" && typ.Scale > 3 {
		t = datetimeOwnValue(t)
	}
	return checkDateRange(convertValue(t, target, typ.Scale, sqlvalue.NoStyle), target, timeTypeName(bt))
}

// datetimeOwnValue is a datetime at its own tick, 1/300 of a second: the engine holds the value to the millisecond, and a finer type shows the tick (.123 is .1233333).
func datetimeOwnValue(t time.Time) time.Time {
	tick := (int64(t.Nanosecond())*300 + 5e8) / 1e9
	ns := int64(math.Round(float64(tick)*1e7/3/100)) * 100
	return t.Add(time.Duration(ns - int64(t.Nanosecond())))
}

// timeDateClash is error 206 of a CASE, COALESCE, IIF or CHOOSE with a time and a date among its branches and no type above them to read both as; SQL Server names the time first, and an ISNULL names its replacement first.
func timeDateClash(ve *tds.ValueExpr, env *Env) error {
	if env == nil || env.plans == nil || ve.Kind != tds.ValCase && (ve.Kind != tds.ValFunc || ve.Func != "COALESCE" && ve.Func != "ISNULL" && ve.Func != "CHOOSE") {
		return nil
	}
	hasTime, hasDate, above := false, false, false
	var first, second string
	for i, b := range branchesOf(ve) {
		if isNullLit(b) {
			continue
		}
		t := env.typeOf(b)
		if t.Kind != types.Time {
			continue
		}
		name := timeTypeName(t)
		switch {
		case name == "time":
			hasTime = true
		case name == "date":
			hasDate = true
		case timeRank(name) > 2:
			above = true
		}
		switch i {
		case 0:
			first = name
		case 1:
			second = name
		}
	}
	if ve.Func == "ISNULL" && len(ve.Args) == 2 && (first == "time" && second == "date" || first == "date" && second == "time") {
		return &sqlError{206, "Operand type clash: " + second + " is incompatible with " + first}
	}
	if hasTime && hasDate && !above {
		return &sqlError{206, "Operand type clash: time is incompatible with date"}
	}
	return nil
}

// chosenTime is the value a CASE, COALESCE or ISNULL answers read as the date or time type of its branches; handled is false where they have none beside a text.
func (e *Env) chosenTime(ve *tds.ValueExpr, v any, branch *tds.ValueExpr) (any, bool, error) {
	if e == nil || e.plans == nil {
		return nil, false, nil
	}
	typ, ok := timeResult(ve, e.typeOf)
	if !ok {
		return nil, false, nil
	}
	s, isStr := v.(string)
	if !isStr {
		if branch == nil {
			return v, true, nil
		}
		out, err := timeBranchValue(v, e.typeOf(branch), typ)
		return out, true, err
	}
	left := ve
	for _, b := range branchesOf(ve) {
		if isText(b, e.typeOf) {
			left = b
			break
		}
	}
	cast := &tds.ValueExpr{Kind: tds.ValCast, Left: left, Cast: strings.ToUpper(timeTypeName(typ)), CastLen: typ.Scale}
	out, err := castDate(cast, s, sqlvalue.NoStyle, e)
	return out, true, err
}
