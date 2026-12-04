// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// A number cast to a character type too short for it is error 8115 for a numeric, 232 for a float and, for a whole number, error 8115 into an nvarchar or nchar; a whole number into a varchar or char is the single *.

func castTextOverflow(ve *tds.ValueExpr, v any, env *Env) error {
	if ve.CastLen <= 0 || !textType(ve.Cast) {
		return nil
	}
	var full string
	switch x := v.(type) {
	case sqlvalue.Decimal:
		if moneyName(env.typeOf(ve.Left)) != "" {
			return nil
		}
		full = x.String()
	case float64:
		full = floatText(x)
	case int64:
		full = convertValueText(v)
	default:
		return nil
	}
	if utf8.RuneCountInString(full) <= ve.CastLen {
		return nil
	}
	national := ve.Cast == "NVARCHAR" || ve.Cast == "NCHAR"
	name := "varchar"
	if national {
		name = "nvarchar"
	}
	switch v.(type) {
	case sqlvalue.Decimal:
		return &sqlError{8115, "Arithmetic overflow error converting numeric to data type " + name + "."}
	case float64:
		return &sqlError{232, "Arithmetic overflow error for type " + name + ", value = " + full + "."}
	}
	if national {
		return &sqlError{8115, "Arithmetic overflow error converting expression to data type " + name + "."}
	}
	return nil
}

func convertValueText(v any) string {
	if s, ok := convertValue(v, "VARCHAR", 0, sqlvalue.NoStyle).(string); ok {
		return s
	}
	return ""
}
