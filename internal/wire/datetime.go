// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const (
	typeDATEN           = 0x28
	typeTIMEN           = 0x29
	typeDATETIMEOFFSETN = 0x2B
	typeDATETIMN        = 0x6F
)

// timeShape is the SQL Server type a date or time column is written as.
type timeShape int

const (
	shapeDatetime2 timeShape = iota
	shapeDate
	shapeTime
	shapeDatetimeOffset
	shapeDatetime
	shapeSmalldatetime
)

// timeShapeOf reads the type a time column is: its name, and for time, datetime2 and datetimeoffset the scale it declares; a time with no name is a datetime2 (a scale of 0 that the source did not declare is the default 7), which holds a nanosecond a store gives.
func timeShapeOf(t types.Type) (timeShape, int) {
	scale := min(max(t.Scale, 0), 7)
	switch strings.ToLower(t.Name) {
	case "date":
		return shapeDate, 0
	case "time":
		return shapeTime, scale
	case "datetime2":
		return shapeDatetime2, scale
	case "datetimeoffset":
		return shapeDatetimeOffset, scale
	case "datetime":
		return shapeDatetime, 3
	case "smalldatetime":
		return shapeSmalldatetime, 0
	}
	if scale == 0 && !t.ScaleDeclared {
		scale = 7
	}
	return shapeDatetime2, scale
}

// timeTypeInfo is the TYPE_INFO of a time column: DATEN, TIMEN or DATETIME2N or DATETIMEOFFSETN with the scale, DATETIMN of 8 bytes for a datetime and of 4 for a smalldatetime.
func timeTypeInfo(t types.Type) []byte {
	shape, scale := timeShapeOf(t)
	switch shape {
	case shapeDate:
		return []byte{typeDATEN}
	case shapeTime:
		return []byte{typeTIMEN, byte(scale)}
	case shapeDatetimeOffset:
		return []byte{typeDATETIMEOFFSETN, byte(scale)}
	case shapeDatetime:
		return []byte{typeDATETIMN, 8}
	case shapeSmalldatetime:
		return []byte{typeDATETIMN, 4}
	}
	return []byte{typeDATETIME2, byte(scale)}
}

// timeBytes is how many bytes the time of day takes at a scale.
func timeBytes(scale int) int {
	switch {
	case scale <= 2:
		return 3
	case scale <= 4:
		return 4
	}
	return 5
}

func putLE(b []byte, n uint64, size int) []byte {
	for i := 0; i < size; i++ {
		b = append(b, byte(n>>(8*i)))
	}
	return b
}

// unitsOfDay is the time of day t has in units of 10^-scale seconds.
func unitsOfDay(t time.Time, scale int) uint64 {
	secs := uint64(t.Hour()*3600 + t.Minute()*60 + t.Second())
	div := int64(1)
	for i := scale; i < 9; i++ {
		div *= 10
	}
	units := uint64(1)
	for i := 0; i < scale; i++ {
		units *= 10
	}
	return secs*units + uint64(int64(t.Nanosecond())/div)
}

// encodeTime is the value of a time column as its type writes it: held to the precision of the type (a datetime to its 1/300 s tick, a smalldatetime to the minute, a scale to its digits), its wall clock for every type but datetimeoffset, which is written in UTC with its offset in minutes; NULL for anything that is no time or a date the type cannot hold.
func encodeTime(typ types.Type, v any) []byte {
	t, ok := v.(time.Time)
	if !ok {
		return []byte{0}
	}
	shape, scale := timeShapeOf(typ)
	switch shape {
	case shapeDate:
		return putLE([]byte{3}, uint64(daysSince1(t.Year(), int(t.Month()), t.Day())), 3)
	case shapeTime:
		t = sqlvalue.RoundTime(t, "time", scale)
		n := timeBytes(scale)
		return putLE([]byte{byte(n)}, unitsOfDay(t, scale), n)
	case shapeDatetime:
		t = sqlvalue.RoundTime(t, "datetime", 3)
		days := daysSince1(t.Year(), int(t.Month()), t.Day()) - daysSince1(1900, 1, 1)
		ticks := uint64(t.Hour()*3600+t.Minute()*60+t.Second())*300 + (uint64(t.Nanosecond())*300+5e8)/1e9
		out := putLE([]byte{8}, uint64(uint32(int32(days))), 4)
		return putLE(out, ticks, 4)
	case shapeSmalldatetime:
		t = sqlvalue.RoundTime(t, "smalldatetime", 0)
		days := daysSince1(t.Year(), int(t.Month()), t.Day()) - daysSince1(1900, 1, 1)
		if days < 0 || days > 0xFFFF {
			return []byte{0}
		}
		out := putLE([]byte{4}, uint64(days), 2)
		return putLE(out, uint64(t.Hour()*60+t.Minute()), 2)
	case shapeDatetimeOffset:
		t = sqlvalue.RoundTime(t, "datetimeoffset", scale)
		_, off := t.Zone()
		u := t.UTC()
		n := timeBytes(scale)
		out := putLE([]byte{byte(n + 5)}, unitsOfDay(u, scale), n)
		out = putLE(out, uint64(daysSince1(u.Year(), int(u.Month()), u.Day())), 3)
		return putLE(out, uint64(uint16(int16(off/60))), 2)
	}
	t = sqlvalue.RoundTime(t, "datetime2", scale)
	n := timeBytes(scale)
	out := putLE([]byte{byte(n + 3)}, unitsOfDay(t, scale), n)
	return putLE(out, uint64(daysSince1(t.Year(), int(t.Month()), t.Day())), 3)
}
