// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

var reDateShape = regexp.MustCompile(`^(?:\d{4}-\d{1,2}-\d{1,2}(?:[ T]\d{1,2}:\d{2}(?::\d{2}(?:[.:]\d{1,3})?)?(?: ?[AaPp][Mm])?)?|\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,3})?Z|(?:\d{8}|\d{1,2}/\d{1,2}/\d{2,4}|[A-Za-z]{3,9}\.? \d{1,2},? \d{4})(?: \d{1,2}:\d{2}(?::\d{2}(?:[.:]\d{1,3})?)?(?: ?[AaPp][Mm])?)?|\d{1,2}:\d{2}(?::\d{2}(?:[.:]\d{1,3})?)?(?: ?[AaPp][Mm])?)$`)

var reLongFraction = regexp.MustCompile(`\.\d{4,}`)

func dateTarget(typ string) bool {
	switch typ {
	case "DATE", "TIME", "DATETIME", "SMALLDATETIME", "DATETIME2", "DATETIMEOFFSET":
		return true
	}
	return false
}

// castDate is CAST, CONVERT and TRY_CAST of v to a date or time type with the error SQL Server raises: error 241 for a text no date reads, 242 (295 for a smalldatetime text of no shape) for a text that has the shape of a date and is not one, 242 for a datetime or smalldatetime out of its range, and 529 for a number or a date beside a time that SQL Server does not convert.
func castDate(ve *tds.ValueExpr, v any, style int, env *Env) (any, error) {
	target := ve.Cast
	switch x := v.(type) {
	case string:
		national := env.nationalOf(ve.Left)
		if (target == "DATETIME" || target == "SMALLDATETIME") && reLongFraction.MatchString(x) {
			return nil, dateTextErrorStyle(x, target, national, style)
		}
		out := convertValue(x, target, ve.CastLen, style)
		if out == nil {
			return nil, dateTextErrorStyle(x, target, national, style)
		}
		if national {
			return checkDateRange(out, target, "nvarchar")
		}
		return checkDateRange(out, target, "varchar")
	case time.Time:
		src, _ := temporalType(ve.Left, env)
		if (src == "date" && target == "TIME") || (src == "time" && target == "DATE") {
			return nil, notAllowed(src, target)
		}
		return checkDateRange(convertValue(x, target, ve.CastLen, style), target, src)
	case int, int64, bool, float64, sqlvalue.Decimal:
		return castNumberToDate(ve, v, env)
	}
	return convertValue(v, target, ve.CastLen, style), nil
}

func notAllowed(src, target string) error {
	return &sqlError{529, "Explicit conversion from data type " + src + " to " + strings.ToLower(target) + " is not allowed."}
}

// isNotAllowed says the error is 529, which TRY_CAST does not turn into NULL: SQL Server finds it from the types, before any value is read.
func isNotAllowed(err error) bool {
	e, ok := err.(*sqlError)
	return ok && e.number == 529
}

// dateTextErrorStyle is dateTextError for a conversion with a style; style 126 reads no zone in a datetime or a smalldatetime, so a text that ends in a Z is no date it reads.
func dateTextErrorStyle(text, target string, national bool, style int) error {
	if style == 126 && (target == "DATETIME" || target == "SMALLDATETIME") && strings.HasSuffix(strings.TrimSpace(text), "Z") {
		return dateTextUnshaped(target)
	}
	return dateTextError(text, target, national)
}

func dateTextUnshaped(target string) error {
	if target == "SMALLDATETIME" {
		return &sqlError{295, "Conversion failed when converting character string to smalldatetime data type."}
	}
	return &sqlError{241, "Conversion failed when converting date and/or time from character string."}
}

// dateTextError is the error for a text that no date type reads.
func dateTextError(text, target string, national bool) error {
	shaped := reDateShape.MatchString(strings.TrimSpace(text))
	name := "varchar"
	if national {
		name = "nvarchar"
	}
	switch {
	case target == "DATETIME" && shaped:
		return &sqlError{242, "The conversion of a " + name + " data type to a datetime data type resulted in an out-of-range value."}
	case target == "SMALLDATETIME" && shaped:
		return &sqlError{242, "The conversion of a " + name + " data type to a smalldatetime data type resulted in an out-of-range value."}
	}
	return dateTextUnshaped(target)
}

// checkDateRange is out unless it is a datetime before 1753 or a smalldatetime outside 1900 to 2079-06-06, which is error 242 naming the type it came from.
func checkDateRange(out any, target, src string) (any, error) {
	t, ok := out.(time.Time)
	if !ok || !pastDateRange(t, target) {
		return out, nil
	}
	return nil, &sqlError{242, "The conversion of a " + src + " data type to a " + strings.ToLower(target) + " data type resulted in an out-of-range value."}
}

func pastDateRange(t time.Time, target string) bool {
	switch target {
	case "DATETIME":
		return t.Year() < 1753 || t.Year() > 9999
	case "SMALLDATETIME":
		w := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, time.UTC)
		return w.Before(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)) || w.After(time.Date(2079, 6, 6, 23, 59, 0, 0, time.UTC))
	}
	return false
}

// numberSource is a number as the float it counts days or as, and the name SQL Server gives its type in error 529.
func numberSource(ve *tds.ValueExpr, v any, env *Env) (float64, string) {
	switch x := v.(type) {
	case int:
		return float64(x), sourceTypeName(ve.Left, env, "int")
	case int64:
		return float64(x), sourceTypeName(ve.Left, env, "int")
	case bool:
		return float64(boolToInt(x)), "bit"
	case sqlvalue.Decimal:
		if name := moneyName(env.typeOf(ve.Left)); name != "" {
			return x.Float64(), name
		}
		if ve.Left.Kind == tds.ValLit {
			return x.Float64(), "numeric"
		}
		return x.Float64(), "decimal"
	case float64:
		if floatOperandName(ve.Left, env) == "real" {
			return x, "real"
		}
		if name := env.typeOf(ve.Left).Name; name == "money" || name == "smallmoney" {
			return x, name
		}
		return x, "float"
	}
	return 0, ""
}

// castNumberToDate is a number as a datetime or smalldatetime, the days since 1900-01-01 with the day's fraction; any other date type is error 529 for the type of the number.
func castNumberToDate(ve *tds.ValueExpr, v any, env *Env) (any, error) {
	target := ve.Cast
	days, name := numberSource(ve, v, env)
	if target != "DATETIME" && target != "SMALLDATETIME" {
		return nil, notAllowed(name, target)
	}
	whole := math.Floor(days)
	if math.IsNaN(days) || math.Abs(whole) > 1e7 {
		return nil, overflowExpression(strings.ToLower(target))
	}
	t := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(whole)).Add(time.Duration((days - whole) * 86400e9))
	t = sqlvalue.RoundTime(t, strings.ToLower(target), 3)
	if pastDateRange(t, target) {
		return nil, overflowExpression(strings.ToLower(target))
	}
	return t, nil
}

// castGUID is CAST of v to a uniqueidentifier: a text no uniqueidentifier reads is error 8169, a number or a date is error 529.
func castGUID(ve *tds.ValueExpr, v any, env *Env) (any, error) {
	switch x := v.(type) {
	case string:
		g, ok := readGUID(x)
		if !ok {
			return nil, errGUID
		}
		return g, nil
	case time.Time:
		src, _ := temporalType(ve.Left, env)
		return nil, notAllowed(src, ve.Cast)
	case int, int64, bool, float64, sqlvalue.Decimal:
		_, name := numberSource(ve, v, env)
		return nil, notAllowed(name, ve.Cast)
	}
	return convertValue(v, ve.Cast, ve.CastLen, sqlvalue.NoStyle), nil
}
