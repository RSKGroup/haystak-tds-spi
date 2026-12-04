// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"math/big"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// A datetime or a smalldatetime converts to a number as the days since 1900-01-01 it counts (a fraction of a day in 1/300 s ticks); a date, time, datetime2 or datetimeoffset converts to no number (Msg 529).

func numberTarget(cast string) bool {
	switch cast {
	case "INT", "SMALLINT", "TINYINT", "BIGINT", "BIT", "FLOAT", "REAL", "DECIMAL", "NUMERIC", "MONEY", "SMALLMONEY":
		return true
	}
	return false
}

// dayCount is the number of days a number or a bit adds to a datetime.
func dayCount(v any) (float64, bool) {
	if b, ok := v.(bool); ok {
		return float64(boolToInt(b)), true
	}
	return toFloatOk(v)
}

// daysOf is the days since 1900-01-01 of a datetime, exact.
func daysOf(t time.Time) *big.Rat {
	return new(big.Rat).SetFrac64(datetimeTicks(t), ticksPerDay)
}

// castTimeNumber is a date or a time cast to a whole number, a bit or a float: a datetime or smalldatetime is its days (a whole number is rounded half away from zero and checked against the type, error 8115), any other type is error 529; handled is false for a target it does not read.
func castTimeNumber(ve *tds.ValueExpr, t time.Time, env *Env) (any, bool, error) {
	switch ve.Cast {
	case "INT", "SMALLINT", "TINYINT", "BIGINT", "BIT", "FLOAT", "REAL":
	default:
		return nil, false, nil
	}
	src, _ := temporalType(ve.Left, env)
	if !isDatetimeName(src) {
		return nil, true, notAllowed(src, ve.Cast)
	}
	switch ve.Cast {
	case "BIT":
		return datetimeTicks(t) != 0, true, nil
	case "FLOAT", "REAL":
		return float64(datetimeTicks(t)) / ticksPerDay, true, nil
	}
	name := map[string]string{"INT": "int", "SMALLINT": "smallint", "TINYINT": "tinyint", "BIGINT": "bigint"}[ve.Cast]
	bounds := castBounds[name]
	q := sqlvalue.RoundHalfAway(daysOf(t), 0)
	if !q.IsInt64() || q.Int64() < bounds[0] || q.Int64() > bounds[1] {
		return nil, true, overflowExpression(name)
	}
	return q.Int64(), true, nil
}

// castTimeDecimal is a date or a time cast to a decimal: the exact days of a datetime or smalldatetime rounded to the scale, error 8115 naming the source where they do not fit, error 529 for any other type.
func castTimeDecimal(ve *tds.ValueExpr, t time.Time, env *Env) (any, error) {
	src, _ := temporalType(ve.Left, env)
	if !isDatetimeName(src) {
		return nil, notAllowed(src, ve.Cast)
	}
	d, err := sqlvalue.CastRat(daysOf(t), ve.CastPrec, ve.CastScale)
	if err != nil {
		return nil, overflow(src)
	}
	return d, nil
}

// castTimeClash is the error 529 SQL Server finds from the types alone: a date, time, datetime2 or datetimeoffset cast to a number, a NULL of one included.
func castTimeClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind != tds.ValCast || ve.Parse || ve.Left == nil || env == nil || env.plans == nil || !numberTarget(ve.Cast) {
		return nil
	}
	if name := timeName(ve.Left, env); clashingTime(name) {
		return notAllowed(name, ve.Cast)
	}
	return nil
}

// daysTicks is n days in ticks, false where n is past any datetime.
func daysTicks(n float64) (int64, bool) {
	if math.IsNaN(n) {
		return 0, true
	}
	if math.Abs(n) > 1e7 {
		return 0, false
	}
	return int64(math.Round(n * ticksPerDay)), true
}
