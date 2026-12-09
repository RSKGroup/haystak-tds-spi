// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"encoding/base64"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// ForKind is how a FOR JSON document writes a value: a number and a bit stand bare, any other value in quotes.
type ForKind int

const (
	ForText ForKind = iota
	ForNumber
	ForBool
)

// ForCell is the text FOR JSON and FOR XML write for v, a value of type t: a bit is 1 or 0 (ForBool, written true or false in JSON), a number its digits, a float in scientific form as CONVERT style 2 (a real style 1) writes it, a decimal or a money with the digits of its scale, a date or time as ISO 8601, a binary in Base64 and a GUID in capitals.
func ForCell(t types.Type, v any) (string, ForKind) {
	switch t.Kind {
	case types.Bool:
		on, _ := v.(bool)
		if n, ok := forInt(v); ok {
			on = n != 0
		}
		if on {
			return "1", ForBool
		}
		return "0", ForBool
	case types.Int8, types.Int16, types.Int32, types.Int64:
		if n, ok := forInt(v); ok {
			return strconv.FormatInt(n, 10), ForNumber
		}
	case types.Float64:
		if f, ok := forFloat(v); ok {
			style := 2
			if strings.EqualFold(t.Name, "real") {
				style = 1
			}
			if s, ok := realText(f, style, false); ok {
				return s, ForNumber
			}
		}
	case types.Decimal:
		return forDecimal(t, v), ForNumber
	case types.Time:
		name, scale := timeTypeName(t), timeScale(t)
		if tm, ok := toDateValue(v, strings.ToUpper(name), scale, sqlvalue.NoStyle).(time.Time); ok {
			if s, err := sqlvalue.FormatDateAs(tm, name, scale, 126, false); err == nil {
				if strings.HasSuffix(s, "+00:00") {
					s = strings.TrimSuffix(s, "+00:00") + "Z"
				}
				return s, ForText
			}
		}
	case types.Bytes:
		if b, ok := v.([]byte); ok {
			return base64.StdEncoding.EncodeToString(b), ForText
		}
	case types.UUID:
		return strings.ToUpper(toStr(v)), ForText
	}
	s := toStr(v)
	if t.Kind == types.String && (strings.EqualFold(t.Name, "char") || strings.EqualFold(t.Name, "nchar")) {
		s += strings.Repeat(" ", max(0, t.MaxLen-utf8.RuneCountInString(s)))
	}
	return s, ForText
}

func forInt(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	case sqlvalue.Decimal:
		return toInt(x)
	}
	return 0, false
}

func forFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case sqlvalue.Decimal:
		return x.Float64(), true
	}
	if n, ok := forInt(v); ok {
		return float64(n), true
	}
	return 0, false
}

// forDecimal is a decimal with the digits of its scale (four for a money and a smallmoney).
func forDecimal(t types.Type, v any) string {
	scale := t.Scale
	switch strings.ToLower(t.Name) {
	case "money", "smallmoney":
		scale = 4
	}
	if d, ok := v.(sqlvalue.Decimal); ok {
		if scale == d.Scale() || t.Precision == 0 && scale == 0 {
			return d.String()
		}
		if c, err := d.Cast(38, scale); err == nil {
			return c.String()
		}
		return d.String()
	}
	if f, ok := forFloat(v); ok && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return strconv.FormatFloat(f, 'f', scale, 64)
	}
	return toStr(v)
}
