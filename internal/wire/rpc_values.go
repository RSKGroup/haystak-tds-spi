// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	typeTINYINT       = 0x30
	typeBIT           = 0x32
	typeSMALLINT      = 0x34
	typeINT           = 0x38
	typeSMALLDATETIME = 0x3A
	typeREAL          = 0x3B
	typeMONEY         = 0x3C
	typeDATETIME      = 0x3D
	typeFLOAT         = 0x3E
	typeSMALLMONEY    = 0x7A
	typeBIGINT        = 0x7F
	typeNUMERICN      = 0x6C
	typeBIGVARCHAR    = 0xA7
	typeBIGCHAR       = 0xAF
	typeNCHAR         = 0xEF
	typeIMAGE         = 0x22
	typeXML           = 0xF1
)

// sqlLit is a value already written as the SQL literal the engine reads: a number that is not a Go integer or float, a date, a binary string or a GUID.
type sqlLit string

// fixedWidth is the size of the types a parameter can carry with no length byte.
var fixedWidth = map[byte]int{typeTINYINT: 1, typeBIT: 1, typeSMALLINT: 2, typeINT: 4, typeSMALLDATETIME: 4, typeREAL: 4, typeMONEY: 8, typeDATETIME: 8, typeFLOAT: 8, typeSMALLMONEY: 4, typeBIGINT: 8}

func (c *cur) fixedValue(tok byte) (any, bool) {
	raw, ok := c.take(fixedWidth[tok])
	if !ok {
		return nil, false
	}
	switch tok {
	case typeTINYINT:
		return int64(raw[0]), true
	case typeBIT:
		return raw[0] != 0, true
	case typeSMALLINT, typeINT, typeBIGINT:
		return leInt(raw), true
	case typeREAL:
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(raw))), true
	case typeFLOAT:
		return math.Float64frombits(binary.LittleEndian.Uint64(raw)), true
	case typeMONEY, typeSMALLMONEY:
		return moneyLiteral(raw), true
	}
	return datetimeLiteral(raw), true
}

// moneyLiteral reads a money value: 8 bytes are the high half then the low half of the count of ten-thousandths, 4 bytes the count itself.
func moneyLiteral(raw []byte) sqlLit {
	var n int64
	if len(raw) == 8 {
		n = int64(int32(binary.LittleEndian.Uint32(raw[0:4])))<<32 | int64(binary.LittleEndian.Uint32(raw[4:8]))
	} else {
		n = int64(int32(binary.LittleEndian.Uint32(raw)))
	}
	return sqlLit(scaled(big.NewInt(n), 4))
}

// scaled writes n with its last scale digits after a decimal point.
func scaled(n *big.Int, scale int) string {
	neg := n.Sign() < 0
	digits := new(big.Int).Abs(n).String()
	if scale > 0 {
		if len(digits) <= scale {
			digits = strings.Repeat("0", scale-len(digits)+1) + digits
		}
		digits = digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
	}
	if neg {
		return "-" + digits
	}
	return digits
}

// datetimeLiteral reads datetime (days since 1900 and three-hundredths of a second) and smalldatetime (days and minutes).
func datetimeLiteral(raw []byte) sqlLit {
	base := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	if len(raw) == 4 {
		t := base.AddDate(0, 0, int(binary.LittleEndian.Uint16(raw[0:2]))).Add(time.Duration(binary.LittleEndian.Uint16(raw[2:4])) * time.Minute)
		return sqlLit("'" + t.Format("2006-01-02T15:04:05") + "'")
	}
	ms := (int64(binary.LittleEndian.Uint32(raw[4:8]))*10 + 1) / 3
	t := base.AddDate(0, 0, int(int32(binary.LittleEndian.Uint32(raw[0:4])))).Add(time.Duration(ms) * time.Millisecond)
	return sqlLit("'" + t.Format("2006-01-02T15:04:05.000") + "'")
}

func (c *cur) lenValue() ([]byte, bool) { return c.lenPrefixed1() }

// decimalLiteral reads decimal and numeric: a sign byte (1 is positive) and the digits as a little-endian integer, with the scale the type names.
func decimalLiteral(raw []byte, scale int) sqlLit {
	mag := make([]byte, len(raw)-1)
	for i := range mag {
		mag[i] = raw[len(raw)-1-i]
	}
	n := new(big.Int).SetBytes(mag)
	if raw[0] == 0 {
		n.Neg(n)
	}
	return sqlLit(scaled(n, scale))
}

func dateOf(raw []byte) time.Time {
	days := int(raw[0]) | int(raw[1])<<8 | int(raw[2])<<16
	return time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, days)
}

// timeText is the time of day a time value holds, with scale digits of fraction.
func timeText(raw []byte, scale int) string {
	var units uint64
	for i := len(raw) - 1; i >= 0; i-- {
		units = units<<8 | uint64(raw[i])
	}
	per := uint64(1)
	for i := 0; i < scale; i++ {
		per *= 10
	}
	secs := units / per
	out := fmt.Sprintf("%02d:%02d:%02d", secs/3600, secs%3600/60, secs%60)
	if frac := strings.TrimRight(fmt.Sprintf("%0*d", scale, units%per), "0"); scale > 0 && frac != "" {
		out += "." + frac // the zeros after the last digit are left off, so the text reads in a datetime column as well as a datetime2 one
	}
	return out
}

func timeWidth(scale int) int {
	switch {
	case scale <= 2:
		return 3
	case scale <= 4:
		return 4
	}
	return 5
}

// guidLiteral reads a uniqueidentifier, whose first three groups are little-endian.
func guidLiteral(raw []byte) sqlLit {
	return sqlLit(fmt.Sprintf("'%08X-%04X-%04X-%02X%02X-%02X%02X%02X%02X%02X%02X'",
		binary.LittleEndian.Uint32(raw[0:4]), binary.LittleEndian.Uint16(raw[4:6]), binary.LittleEndian.Uint16(raw[6:8]),
		raw[8], raw[9], raw[10], raw[11], raw[12], raw[13], raw[14], raw[15]))
}

func binaryLiteral(raw []byte) sqlLit {
	return sqlLit(fmt.Sprintf("0x%X", raw))
}

// charText reads the bytes of a char or varchar value: the text as it is when it is UTF-8, otherwise one character per byte.
func charText(raw []byte) string {
	if utf8.Valid(raw) {
		return string(raw)
	}
	r := make([]rune, len(raw))
	for i, b := range raw {
		r[i] = rune(b)
	}
	return string(r)
}

// plpBytes reads a value sent in chunks (varchar(max), nvarchar(max), varbinary(max), xml); a NULL has no bytes and is reported so.
func (c *cur) plpBytes() (b []byte, null, ok bool) {
	hdr, ok := c.take(8)
	if !ok {
		return nil, false, false
	}
	if binary.LittleEndian.Uint64(hdr) == 0xFFFFFFFFFFFFFFFF {
		return nil, true, true
	}
	for {
		lb, ok := c.take(4)
		if !ok {
			return nil, false, false
		}
		n := binary.LittleEndian.Uint32(lb)
		if n == 0 {
			return b, false, true
		}
		chunk, ok := c.take(int(n))
		if !ok {
			return nil, false, false
		}
		b = append(b, chunk...)
	}
}

// sizedBytes reads a value with a two-byte length, which is 0xFFFF for NULL, or the chunks of the max types.
func (c *cur) sizedBytes(max uint16) (b []byte, null, ok bool) {
	if max == 0xFFFF {
		return c.plpBytes()
	}
	n, ok := c.u16()
	if !ok {
		return nil, false, false
	}
	if n == 0xFFFF {
		return nil, true, true
	}
	b, ok = c.take(int(n))
	return b, false, ok
}

// moreValue reads the types a driver sends besides integers, bits, floats and nvarchar; ok is false for a type it does not know.
func (c *cur) moreValue(tok byte) (v any, known, ok bool) {
	switch tok {
	case typeTINYINT, typeBIT, typeSMALLINT, typeINT, typeBIGINT, typeREAL, typeFLOAT, typeMONEY, typeSMALLMONEY, typeDATETIME, typeSMALLDATETIME:
		v, ok = c.fixedValue(tok)
		return v, true, ok
	case typeMONEYN:
		if _, ok = c.byte(); !ok {
			return nil, true, false
		}
		raw, ok := c.lenValue()
		if !ok || raw == nil {
			return nil, true, ok
		}
		return moneyLiteral(raw), true, true
	case typeDATETIMN:
		if _, ok = c.byte(); !ok {
			return nil, true, false
		}
		raw, ok := c.lenValue()
		if !ok || raw == nil {
			return nil, true, ok
		}
		return datetimeLiteral(raw), true, true
	case typeDECIMALN, typeNUMERICN:
		head, ok := c.take(3) // the width, the precision and the scale
		if !ok {
			return nil, true, false
		}
		raw, ok := c.lenValue()
		if !ok || raw == nil {
			return nil, true, ok
		}
		return decimalLiteral(raw, int(head[2])), true, true
	case typeGUID:
		if _, ok = c.byte(); !ok {
			return nil, true, false
		}
		raw, ok := c.lenValue()
		if !ok || raw == nil {
			return nil, true, ok
		}
		if len(raw) != 16 {
			return nil, true, false
		}
		return guidLiteral(raw), true, true
	case typeDATEN:
		raw, ok := c.lenValue()
		if !ok || raw == nil {
			return nil, true, ok
		}
		if len(raw) != 3 {
			return nil, true, false
		}
		return sqlLit("'" + dateOf(raw).Format("2006-01-02") + "'"), true, true
	case typeTIMEN, typeDATETIME2, typeDATETIMEOFFSETN:
		sc, ok := c.byte()
		if !ok || sc > 7 {
			return nil, true, false
		}
		raw, ok := c.lenValue()
		if !ok || raw == nil {
			return nil, true, ok
		}
		return timeLiteral(tok, raw, int(sc))
	case typeBIGVARBINARY, typeBIGBINARY:
		max, ok := c.u16()
		if !ok {
			return nil, true, false
		}
		raw, null, ok := c.sizedBytes(max)
		if !ok || null {
			return nil, true, ok
		}
		return binaryLiteral(raw), true, true
	case typeBIGVARCHAR, typeBIGCHAR:
		max, ok := c.u16()
		if !ok {
			return nil, true, false
		}
		if _, ok = c.take(5); !ok { // collation
			return nil, true, false
		}
		raw, null, ok := c.sizedBytes(max)
		if !ok || null {
			return nil, true, ok
		}
		return charText(raw), true, true
	case typeIMAGE:
		if _, ok = c.take(4); !ok { // declared length
			return nil, true, false
		}
		n, ok := c.u32()
		if !ok {
			return nil, true, false
		}
		if n == 0xFFFFFFFF {
			return nil, true, true
		}
		raw, ok := c.take(int(n))
		if !ok {
			return nil, true, false
		}
		return binaryLiteral(raw), true, true
	case typeXML:
		schema, ok := c.byte()
		if !ok || schema != 0 { // a value that names a schema collection is not read
			return nil, true, false
		}
		raw, null, ok := c.plpBytes()
		if !ok || null {
			return nil, true, ok
		}
		return ucs2(raw), true, true
	}
	return nil, false, false
}

// timeLiteral reads time, datetime2 and datetimeoffset, which follow one layout: the time of day, then for the other two the date, then for the last the offset in minutes (the date and time of a datetimeoffset are UTC).
func timeLiteral(tok byte, raw []byte, scale int) (any, bool, bool) {
	tw := timeWidth(scale)
	want := tw
	switch tok {
	case typeDATETIME2:
		want = tw + 3
	case typeDATETIMEOFFSETN:
		want = tw + 5
	}
	if len(raw) != want {
		return nil, true, false
	}
	clock := timeText(raw[:tw], scale)
	if tok == typeTIMEN {
		return sqlLit("'" + clock + "'"), true, true
	}
	text := dateOf(raw[tw:tw+3]).Format("2006-01-02") + "T" + clock
	if tok == typeDATETIME2 {
		return sqlLit("'" + text + "'"), true, true
	}
	off := int(int16(binary.LittleEndian.Uint16(raw[tw+3:])))
	local, err := time.Parse("2006-01-02T15:04:05", text[:19])
	if err != nil {
		return nil, true, false
	}
	local = local.Add(time.Duration(off) * time.Minute)
	frac := text[19:]
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	return sqlLit(fmt.Sprintf("'%s%s%s%02d:%02d'", local.Format("2006-01-02T15:04:05"), frac, sign, off/60, off%60)), true, true
}
