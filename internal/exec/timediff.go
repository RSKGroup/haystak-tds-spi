// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const ticksPerDay = 86400 * 300

var (
	datetimeEpoch = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	datetimeMin   = time.Date(1753, 1, 1, 0, 0, 0, 0, time.UTC)
	smallMax      = time.Date(2079, 6, 6, 23, 59, 0, 0, time.UTC)
)

// datetimeTicks is a datetime counted from 1900-01-01 in the 1/300 s ticks SQL Server keeps it in.
func datetimeTicks(t time.Time) int64 {
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	days := day.Unix()/86400 - datetimeEpoch.Unix()/86400
	secs := int64(t.Hour()*3600 + t.Minute()*60 + t.Second())
	return days*ticksPerDay + secs*300 + (int64(t.Nanosecond())*300+5e8)/1e9
}

func isDatetimeName(name string) bool { return name == "datetime" || name == "smalldatetime" }

// timeDifference is a datetime or smalldatetime beside another one under + or -, and a number minus one: the other side is read as a datetime (a number is days from 1900-01-01) and the result is the datetime that many ticks from 1900-01-01, a smalldatetime only when both sides are; a result outside the type is Msg 8115. ok is false when the operands are not such a pair.
func timeDifference(ve *tds.ValueExpr, l, r any, env *Env) (out any, ok bool, err error) {
	lt, lok := l.(time.Time)
	rt, rok := r.(time.Time)
	var lticks, rticks int64
	var small bool
	switch {
	case lok && rok:
		ln, _ := temporalType(ve.Left, env)
		rn, _ := temporalType(ve.Right, env)
		if !isDatetimeName(ln) || !isDatetimeName(rn) {
			return nil, false, nil
		}
		lticks, rticks = datetimeTicks(lt), datetimeTicks(rt)
		small = ln == "smalldatetime" && rn == "smalldatetime"
	case rok && ve.Op == "-":
		rn, _ := temporalType(ve.Right, env)
		f, nok := toFloatOk(l)
		if !nok || !isDatetimeName(rn) || math.IsNaN(f) || math.Abs(f) > 1e9 {
			return nil, false, nil
		}
		lticks, rticks = int64(math.Round(f*ticksPerDay)), datetimeTicks(rt)
		small = rn == "smalldatetime"
	default:
		return nil, false, nil
	}
	total := lticks + rticks
	if ve.Op == "-" {
		total = lticks - rticks
	}
	name := "datetime"
	if small {
		name = "smalldatetime"
	}
	if !lok {
		if _, err := ticksTime(lticks, small); err != nil {
			return nil, true, overflowTo(name)
		}
	}
	res, err := ticksTime(total, small)
	if err != nil {
		return nil, true, overflowTo(name)
	}
	return res, true, nil
}

func overflowTo(name string) error {
	return &sqlError{8115, "Arithmetic overflow error converting expression to data type " + name + "."}
}

// ticksTime is the datetime (or smalldatetime) that many ticks from 1900-01-01, ErrDateRange outside the type.
func ticksTime(ticks int64, small bool) (time.Time, error) {
	res, err := sqlvalue.AddDays(datetimeEpoch, float64(ticks)/ticksPerDay)
	switch {
	case err != nil:
		return time.Time{}, err
	case small:
		res = sqlvalue.RoundTime(res, "smalldatetime", 0)
		if res.Before(datetimeEpoch) || res.After(smallMax) {
			return time.Time{}, sqlvalue.ErrDateRange
		}
	case res.Before(datetimeMin):
		return time.Time{}, sqlvalue.ErrDateRange
	}
	return res, nil
}

// timeDifferenceType is the type of timeDifference: a datetime, or a smalldatetime where both sides are one.
func timeDifferenceType(op string, lt, rt types.Type) (types.Type, bool) {
	number := func(t types.Type) bool {
		return t.Kind == types.Int32 || t.Kind == types.Int64 || t.Kind == types.Float64 || t.Kind == types.Decimal
	}
	isTime := func(t types.Type) bool { return t.Kind == types.Time && !clashingTime(t.Name) }
	small := func(t types.Type) bool { return t.Name == "smalldatetime" }
	switch {
	case isTime(lt) && isTime(rt) && (op == "+" || op == "-"):
		if small(lt) && small(rt) {
			return types.Type{Kind: types.Time, Name: "smalldatetime"}, true
		}
		return types.Type{Kind: types.Time, Name: "datetime"}, true
	case number(lt) && isTime(rt) && op == "-":
		if small(rt) {
			return types.Type{Kind: types.Time, Name: "smalldatetime"}, true
		}
		return types.Type{Kind: types.Time, Name: "datetime"}, true
	}
	return types.Type{}, false
}
