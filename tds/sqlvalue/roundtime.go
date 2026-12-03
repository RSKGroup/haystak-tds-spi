// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sqlvalue

import "time"

// RoundTime rounds t to what a value of SQL type kind holds: a time, datetime2 or datetimeoffset to scale fraction digits (seven at most, and a time that would round past midnight is cut instead), a smalldatetime to the minute, a datetime to the 1/300 s tick it counts in (so .125 is .127); any other kind is returned as it is.
func RoundTime(t time.Time, kind string, scale int) time.Time {
	switch kind {
	case "datetime":
		return atTicks(t, dayTicks(t))
	case "smalldatetime":
		return t.Add(30 * time.Second).Truncate(time.Minute)
	case "time", "datetime2", "datetimeoffset":
		scale = max(0, min(scale, 7))
		step := time.Duration(1)
		for i := scale; i < 9; i++ {
			step *= 10
		}
		r := t.Round(step)
		if (kind == "time" && r.Day() != t.Day()) || r.Year() > 9999 {
			return t.Truncate(step)
		}
		return r
	}
	return t
}
