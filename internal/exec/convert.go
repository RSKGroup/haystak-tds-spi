// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// convertCall evaluates CAST/CONVERT/TRY_CONVERT: the value, then CONVERT's style when one is given.
func convertCall(idx map[string]int, row []any, ve *tds.ValueExpr, env *Env) (any, error) {
	v, err := evalValue(idx, row, ve.Left, env)
	if err != nil {
		return nil, err
	}
	if ve.Parse {
		return parseValue(idx, row, ve, v, env)
	}
	style := sqlvalue.NoStyle
	if len(ve.Args) > 0 {
		sv, err := evalValue(idx, row, ve.Args[0], env)
		if err != nil {
			return nil, err
		}
		if n, ok := toInt(sv); ok {
			style = int(n)
		}
	}
	if s, ok := v.(string); ok && textType(ve.Cast) && env != nil && env.plans != nil && env.typeOf(ve.Left).Kind == types.UUID {
		if g, ok := readGUID(s); ok {
			v = g
		}
	}
	if t, ok := v.(time.Time); ok && textType(ve.Cast) {
		src, scale := temporalType(ve.Left, env)
		if style == sqlvalue.NoStyle {
			return convertValue(defaultText(t, src, scale), ve.Cast, ve.CastLen, style), nil
		}
		if text, err := sqlvalue.FormatDateAs(t, src, scale, style, ve.Cast == "NVARCHAR" || ve.Cast == "NCHAR"); err == nil {
			return convertValue(text, ve.Cast, ve.CastLen, sqlvalue.NoStyle), nil
		}
	}
	if v != nil {
		if out, handled, err := binaryConvert(ve, v, style, env); handled {
			if err != nil {
				if ve.Try && !isNotAllowed(err) {
					return nil, nil
				}
				return nil, err
			}
			return out, nil
		}
		if out, handled, err := moneyConvert(ve, v, style, env); handled {
			if err != nil {
				if ve.Try && !isNotAllowed(err) {
					return nil, nil
				}
				return nil, err
			}
			return out, nil
		}
		if out, handled, err := castNumber(ve, v, env); handled {
			if err != nil {
				if ve.Try && !isNotAllowed(err) {
					return nil, nil
				}
				return nil, err
			}
			return out, nil
		}
	}
	if t, ok := v.(time.Time); ok && decimalKind(ve.Cast) {
		out, err := castTimeDecimal(ve, t, env)
		if err != nil && ve.Try && !isNotAllowed(err) {
			return nil, nil
		}
		return out, err
	}
	if text, isText := v.(string); isText && decimalKind(ve.Cast) {
		out, err := textDecimal(text, sqlvalue.NewDecimal(new(big.Int), ve.CastPrec, ve.CastScale), env.nationalOf(ve.Left))
		if err != nil && ve.Try {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return out, nil
	}
	if f, isFloat := v.(float64); isFloat && textType(ve.Cast) && env.isFloatType(ve.Left) {
		if s, ok := realText(f, style, env.isReal(ve.Left)); ok {
			if ve.CastLen > 0 && utf8.RuneCountInString(s) > ve.CastLen {
				if ve.Try {
					return nil, nil
				}
				return nil, floatTooShort(f, ve.Cast)
			}
			return finishText(s, v, ve.Cast, ve.CastLen), nil
		}
	}
	if decimalKind(ve.Cast) && v != nil {
		var out any
		if f, isFloat := v.(float64); isFloat {
			out = realDecimal(f, ve.CastPrec, ve.CastScale)
		} else {
			out = convertDecimal(v, ve.CastPrec, ve.CastScale)
		}
		if out == nil && !ve.Try {
			return nil, decimalCastError(v, ve.Left, env, ve.CastScale)
		}
		return out, nil
	}
	if v != nil && (dateTarget(ve.Cast) || ve.Cast == "UNIQUEIDENTIFIER") {
		cast := castDate
		if ve.Cast == "UNIQUEIDENTIFIER" {
			cast = func(ve *tds.ValueExpr, v any, _ int, env *Env) (any, error) { return castGUID(ve, v, env) }
		}
		out, err := cast(ve, v, style, env)
		if err != nil {
			if ve.Try && !isNotAllowed(err) {
				return nil, nil
			}
			return nil, err
		}
		return out, nil
	}
	if v != nil {
		if err := castTextOverflow(ve, v, env); err != nil {
			if ve.Try {
				return nil, nil
			}
			return nil, err
		}
	}
	return convertValue(v, ve.Cast, ve.CastLen, style), nil
}

func textType(typ string) bool {
	switch typ {
	case "VARCHAR", "NVARCHAR", "CHAR", "NCHAR", "TEXT", "NTEXT":
		return true
	}
	return false
}

func convertValue(v any, typ string, length, style int) any {
	if v == nil {
		return nil
	}
	switch typ {
	case "DATE", "DATETIME", "DATETIME2", "SMALLDATETIME", "TIME", "DATETIMEOFFSET":
		return toDateValue(v, typ, length, style)
	case "UNIQUEIDENTIFIER":
		if s, ok := v.(string); ok {
			if g, ok := readGUID(s); ok {
				return g
			}
		}
		return nil
	}
	if textType(typ) {
		s := toStr(v)
		if b, ok := v.(bool); ok {
			s = strconv.FormatInt(boolToInt(b), 10)
		}
		if t, ok := v.(time.Time); ok && style != sqlvalue.NoStyle {
			if f, ok := sqlvalue.FormatDate(t, style); ok {
				s = f
			}
		}
		return finishText(s, v, typ, length)
	}
	return castValue(v, typ)
}

// finishText is the text of a conversion cut to the declared length (a number too wide is "*") and, for a char or an nchar, padded with spaces to it.
func finishText(s string, src any, typ string, length int) string {
	s = fitLength(s, src, length)
	if (typ == "CHAR" || typ == "NCHAR") && length > 0 {
		if n := utf8.RuneCountInString(s); n < length {
			s += strings.Repeat(" ", length-n)
		}
	}
	return s
}

// toDateValue reads v as a date/time type: DATE drops the clock, TIME keeps only it (on 1900-01-01), DATETIMEOFFSET a zone.
func toDateValue(v any, typ string, scale, style int) any {
	var t time.Time
	switch x := v.(type) {
	case time.Time:
		t = x
	case string:
		core, zone, ok := splitZone(x, typ)
		if !ok || zone != "" && style == 126 && (typ == "DATETIME" || typ == "SMALLDATETIME") {
			return nil
		}
		off, hasOff := 0, false
		if typ == "DATETIMEOFFSET" && zone != "" {
			off, hasOff = offsetSeconds(zone), true
		}
		x = core
		p, ok := sqlvalue.ParseDate(x, style)
		if !ok {
			return nil
		}
		t = p
		if hasOff {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.FixedZone("", off))
		}
	case int64:
		if typ != "DATETIME" && typ != "SMALLDATETIME" {
			return nil // SQL Server converts a number to datetime and smalldatetime only
		}
		t = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(x))
	default:
		return nil
	}
	kind := strings.ToLower(typ)
	switch typ {
	case "DATE":
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	case "TIME":
		t = sqlvalue.RoundTime(t, kind, scale)
		return time.Date(1900, 1, 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	case "DATETIMEOFFSET":
		if _, off := t.Zone(); off == 0 {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.FixedZone("", 0))
		}
	}
	return sqlvalue.RoundTime(t, kind, scale)
}

func offsetSeconds(s string) int {
	if s == "Z" {
		return 0
	}
	sign := 1
	if s[0] == '-' {
		sign = -1
	}
	h, m, _ := strings.Cut(s[1:], ":")
	hh, _ := strconv.Atoi(h)
	mm, _ := strconv.Atoi(m)
	return sign * (hh*3600 + mm*60)
}

// declaredTime is the SQL time type a source declared, with its scale; false for a time that names none and gave no scale.
func declaredTime(t types.Type) (string, int, bool) {
	if t.Kind != types.Time {
		return "", 0, false
	}
	switch n := strings.ToLower(t.Name); n {
	case "date", "smalldatetime", "time", "datetime2", "datetimeoffset":
		return n, timeScale(t), true
	case "":
		if t.ScaleDeclared {
			return "datetime2", t.Scale, true // a time the source gave a scale: a datetime2 with its digits
		}
	}
	return "", 0, false
}

// branchTime is the date or time type a CASE, COALESCE or ISNULL answers where a text stands beside its date or time branches or they are of different types; false where they are all of one type.
func branchTime(ve *tds.ValueExpr, env *Env) (string, int, bool) {
	if env == nil || env.plans == nil {
		return "", 0, false
	}
	if _, ok := timeResult(ve, env.typeOf); !ok {
		return "", 0, false
	}
	t := env.typeOf(ve)
	if timeTypeName(t) == "datetime" {
		return "datetime", 3, true
	}
	return declaredTime(t)
}

// temporalType is the SQL type a datetime-valued expression has, with its scale, for CAST's default text.
func temporalType(ve *tds.ValueExpr, env *Env) (string, int) {
	if ve == nil {
		return "datetime", 3
	}
	switch ve.Kind {
	case tds.ValCast:
		switch ve.Cast {
		case "DATE", "SMALLDATETIME", "DATETIME":
			return strings.ToLower(ve.Cast), 3
		case "TIME", "DATETIME2", "DATETIMEOFFSET":
			return strings.ToLower(ve.Cast), ve.CastLen
		}
	case tds.ValLit:
		if ve.LitType != nil {
			if name, scale, ok := declaredTime(*ve.LitType); ok {
				return name, scale
			}
		}
	case tds.ValSubquery:
		if ve.SubType != nil {
			if name, scale, ok := declaredTime(*ve.SubType); ok {
				return name, scale
			}
		}
	case tds.ValCol:
		if env != nil && env.colType != nil {
			if t, ok := env.colType(ve.Col); ok {
				if name, scale, ok := declaredTime(t); ok {
					return name, scale
				}
			}
		}
	case tds.ValCase:
		if name, scale, ok := branchTime(ve, env); ok {
			return name, scale
		}
	case tds.ValFunc:
		switch ve.Func {
		case "SYSDATETIME", "SYSUTCDATETIME":
			return "datetime2", 7
		case "SYSDATETIMEOFFSET":
			return "datetimeoffset", 7
		case "SWITCHOFFSET", "TODATETIMEOFFSET":
			if len(ve.Args) > 0 && ve.Args[0].Kind == tds.ValLit {
				return "datetimeoffset", 7 // a text is a datetime2(7)
			}
			if len(ve.Args) > 0 {
				_, scale := temporalType(ve.Args[0], env)
				return "datetimeoffset", scale
			}
			return "datetimeoffset", 7
		case "EOMONTH":
			return "date", 0
		case "DATEFROMPARTS", "DATETIMEFROMPARTS", "SMALLDATETIMEFROMPARTS", "TIMEFROMPARTS", "DATETIME2FROMPARTS", "DATETIMEOFFSETFROMPARTS":
			if name, scale, ok := fromPartsType(ve, env); ok {
				return name, scale
			}
		case "DATEADD", "DATETRUNC":
			if len(ve.Args) > 0 {
				return temporalType(ve.Args[len(ve.Args)-1], env)
			}
		case "ISNULL", "COALESCE", "CHOOSE":
			if name, scale, ok := branchTime(ve, env); ok {
				return name, scale
			}
			if ve.Func != "CHOOSE" && len(ve.Args) > 0 {
				return temporalType(ve.Args[0], env)
			}
		case "MIN", "MAX":
			if len(ve.Args) > 0 {
				return temporalType(ve.Args[0], env)
			}
		}
	}
	return "datetime", 3
}

// defaultText is CAST's text with no style: style 0 for datetime/smalldatetime, ODBC form with the scale's digits otherwise.
func defaultText(t time.Time, typ string, scale int) string {
	switch typ {
	case "date":
		return t.Format("2006-01-02")
	case "time":
		return t.Format("15:04:05") + fraction(t, scale)
	case "datetime2":
		return t.Format("2006-01-02 15:04:05") + fraction(t, scale)
	case "datetimeoffset":
		return t.Format("2006-01-02 15:04:05") + fraction(t, scale) + t.Format(" -07:00")
	}
	s, _ := sqlvalue.FormatDate(t, 0)
	return s
}

// textArgs writes the date/time values, the money and the binaries a string function takes as text (pos, or AllArgs) as CAST with no style would: a money has 2 decimals, and one a function takes no money for is error 8116; a binary is the text its bytes spell, which SUBSTRING keeps as bytes.
func textArgs(fn string, exprs []*tds.ValueExpr, args []any, pos []int, env *Env) error {
	for i, a := range args {
		if i >= len(exprs) || (!slices.Contains(pos, i) && !slices.Contains(pos, functions.AllArgs)) {
			continue
		}
		switch x := a.(type) {
		case []byte:
			if err := binaryTextArgError(fn, i, env.typeOf(exprs[i])); err != nil {
				return err
			}
			if fn != "SUBSTRING" || i != 0 {
				args[i] = binaryText(x, false)
			}
		case time.Time:
			src, scale := temporalType(exprs[i], env)
			args[i] = defaultText(x, src, scale)
		case float64:
			if s, ok := realText(x, sqlvalue.NoStyle, env.isReal(exprs[i])); ok && env.isFloatType(exprs[i]) {
				args[i] = s
			}
		case sqlvalue.Decimal:
			name := moneyName(env.typeOf(exprs[i]))
			if name == "" {
				continue
			}
			if err := moneyTextArgError(fn, i, name); err != nil {
				return err
			}
			args[i] = moneyText4(x.Unscaled(), sqlvalue.NoStyle)
		}
	}
	return nil
}

// moneyTextArgError is error 8116 for a money in a place SQL Server takes no money: any argument of TRIM, the first of SUBSTRING, CHARINDEX and STRING_ESCAPE, and the second of PATINDEX.
func moneyTextArgError(fn string, i int, name string) error {
	label := strings.ToLower(fn)
	switch {
	case fn == "TRIM":
		label = "Trim"
	case (fn == "SUBSTRING" || fn == "STRING_ESCAPE") && i == 0, fn == "CHARINDEX" && i == 0, fn == "PATINDEX" && i == 1:
	default:
		return nil
	}
	return &sqlError{8116, "Argument data type " + name + " is invalid for argument " + strconv.Itoa(i+1) + " of " + label + " function."}
}

func fraction(t time.Time, scale int) string {
	if scale <= 0 {
		return ""
	}
	if scale > 7 {
		scale = 7
	}
	return "." + fmt.Sprintf("%09d", t.Nanosecond())[:scale]
}

// fitLength cuts text to a declared length; a number too wide becomes "*", as SQL Server writes it.
func fitLength(s string, src any, length int) string {
	if length <= 0 || utf8.RuneCountInString(s) <= length {
		return s
	}
	if _, ok := toFloatOk(src); ok {
		return "*"
	}
	return string([]rune(s)[:length])
}

// decimalCastError is the error SQL Server raises for a CAST to a decimal that does not fit (8115, named for the type of the source) or whose text is no number (8114); nil for a value that is no number, which answers NULL as it did.
func decimalCastError(v any, src *tds.ValueExpr, env *Env, scale int) error {
	switch x := v.(type) {
	case string:
		if _, ok := new(big.Rat).SetString(strings.TrimSpace(x)); !ok || strings.ContainsAny(x, "/") {
			return &sqlError{8114, "Error converting data type varchar to numeric."}
		}
		return overflow("varchar")
	case sqlvalue.Decimal:
		if src != nil {
			if name := moneyName(env.typeOf(src)); name != "" {
				return overflow(name)
			}
		}
		return numericOverflow(x, scale)
	case int64:
		return overflow(sourceTypeName(src, env, "int"))
	case float64:
		if env.isReal(src) {
			return overflow("real")
		}
		return overflow("float")
	case bool:
		return overflow("tinyint")
	}
	return nil
}

// sourceTypeName is the name SQL Server gives the type of a whole-number operand in a conversion error.
func sourceTypeName(src *tds.ValueExpr, env *Env, fallback string) string {
	if env == nil || env.plans == nil || src == nil {
		return fallback
	}
	switch exprType(src, env.srcCols, env.srcIdx).Kind {
	case types.Int8:
		return "tinyint"
	case types.Int16:
		return "smallint"
	case types.Int64:
		return "bigint"
	}
	return fallback
}
