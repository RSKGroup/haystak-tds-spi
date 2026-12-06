// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package format writes a number as FORMAT of SQL Server 2022 does: .NET's standard and custom number patterns in the en-US culture.
package format

import (
	"github.com/RSKGroup/haystak-tds-spi/internal/culture"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

// Whole is an integer of the width of its SQL type (8, 16, 32 or 64 bits), which a negative number written as hexadecimal takes.
type Whole struct {
	V    int64
	Bits int
}

// Number is FORMAT(v, pattern) of a Whole, an int64 (a bigint), a sqlvalue.Decimal (a numeric, a decimal or a money), a float32 (a real) or a float64 (a float); false where .NET raises a format error, which SQL Server answers as NULL, and for any other v.
func Number(v any, pattern string) (string, bool) {
	switch x := v.(type) {
	case Whole:
		v = functions.Whole{V: x.V, Bits: x.Bits}
	case int64, sqlvalue.Decimal, float32, float64:
	default:
		return "", false
	}
	s, ok := functions.FormatValue(v, pattern, culture.Default()).(string)
	return s, ok
}
