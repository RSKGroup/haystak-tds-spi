// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/culture"
)

func init() {
	// FORMAT(value, format [, culture]): .NET-style formatting of a number or a date by the data of a culture; a value the format does not fit is NULL.
	register("FORMAT", func(a []any) any {
		if len(a) < 2 || a[0] == nil {
			return nil
		}
		c := culture.Default()
		if len(a) > 2 && a[2] != nil {
			var ok bool
			if c, ok = culture.Lookup(argStr(a, 2)); !ok {
				return nil
			}
		}
		return FormatValue(a[0], argStr(a, 1), c)
	})
}

// FormatValue is FORMAT of a number, a date or a time by a pattern and a culture: a Whole, int64, Decimal, float32 or float64 is a number, a Moment or a time.Time a date, a TimeOfDay a time; nil where .NET raises a format error.
func FormatValue(v any, f string, c *culture.Culture) any {
	switch x := v.(type) {
	case time.Time:
		return formatMoment(Moment{T: x}, f, c)
	case Moment:
		return formatMoment(x, f, c)
	case TimeOfDay:
		return formatClock(x, f, c)
	}
	if n, ok := numberOf(v); ok {
		return formatNumber(n, f, c)
	}
	return nil
}
