// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// binaryCastType is the type of CAST(x AS varbinary(n)) or AS binary(n): the length it names, 30 where it names none, max for varbinary(max).
func binaryCastType(ve *tds.ValueExpr) types.Type {
	if ve.Cast == "BINARY" {
		return binaryOf("binary", max(ve.CastLen, 1))
	}
	if ve.CastLen <= 0 {
		return binaryOf("varbinary", binaryMax)
	}
	return binaryOf("varbinary", ve.CastLen)
}

// binaryConvert is CAST, CONVERT and TRY_CAST of a binary to another type and of any other value to a binary; handled is false for any other pair.
func binaryConvert(ve *tds.ValueExpr, v any, style int, env *Env) (any, bool, error) {
	if b, ok := v.([]byte); ok {
		return binaryFrom(ve, b, style, env)
	}
	if ve.Cast == "VARBINARY" || ve.Cast == "BINARY" {
		return binaryTo(ve, v, style, env)
	}
	return nil, false, nil
}

var errBinaryNumeric error = &sqlError{8114, "Error converting data type varbinary to numeric."}

// binaryFrom is a binary converted: to a whole number or a bit by its last bytes, to a money by them as units of 0.0001, to a text as it spells or as hex, to a uniqueidentifier by its bytes in memory order, to a datetime by its days and ticks, and to a binary of another length; a decimal is error 8114, a float error 529 and a date, time or datetime2 error 241.
func binaryFrom(ve *tds.ValueExpr, b []byte, style int, env *Env) (any, bool, error) {
	src := binaryTypeName(env.typeOf(ve.Left))
	switch ve.Cast {
	case "TINYINT":
		return binaryWhole(b, wcTiny), true, nil
	case "SMALLINT":
		return binaryWhole(b, wcSmall), true, nil
	case "INT":
		return binaryWhole(b, wcInt), true, nil
	case "BIGINT":
		return binaryWhole(b, wcBig), true, nil
	case "BIT":
		return binaryBit(b), true, nil
	case "MONEY", "SMALLMONEY":
		name := strings.ToLower(ve.Cast)
		return moneyValue(binaryMoneyUnits(b, name == "smallmoney"), name), true, nil
	case "DECIMAL", "NUMERIC":
		return nil, true, errBinaryNumeric
	case "FLOAT", "REAL", "TEXT", "NTEXT":
		return nil, true, notAllowed(src, ve.Cast)
	case "DATE", "TIME", "DATETIME2", "DATETIMEOFFSET":
		return nil, true, &sqlError{241, "Conversion failed when converting date and/or time from character string."}
	case "DATETIME":
		out, err := binaryDatetime(b)
		return out, true, err
	case "SMALLDATETIME":
		out, err := binarySmalldatetime(b)
		return out, true, err
	case "UNIQUEIDENTIFIER":
		return binaryGUID(b), true, nil
	case "VARCHAR", "NVARCHAR", "CHAR", "NCHAR":
		out, err := binaryText2(ve, b, style)
		return out, true, err
	case "VARBINARY", "BINARY":
		return fitLeft(b, binaryCastType(ve)), true, nil
	}
	return nil, false, nil
}

// binaryDatetime is a binary as a datetime: its last 8 bytes, the first 4 the days since 1900-01-01 and the last 4 the 1/300 s of the day.
func binaryDatetime(b []byte) (any, error) {
	days, ticks, err := binaryDatetimeDays(b)
	if err != nil {
		return nil, err
	}
	out, err := sqlvalue.AddDays(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC), float64(days)+float64(ticks)/datetimeTicksPerDay)
	if err != nil {
		return nil, errBinaryDatetime
	}
	return out, nil
}

// binarySmalldatetime is a binary as a smalldatetime: its last 4 bytes, the first 2 the days since 1900-01-01 and the last 2 the minutes of the day.
func binarySmalldatetime(b []byte) (any, error) {
	u := binaryTail(b, 4)
	days, minutes := int(u>>16), int(u&0xFFFF)
	if minutes >= 1440 {
		return nil, errBinaryDatetime
	}
	return time.Date(1900, 1, 1, 0, minutes, 0, 0, time.UTC).AddDate(0, 0, days), nil
}

// binaryGUID is a binary as a uniqueidentifier: its first 16 bytes, a shorter one with zero bytes after it, the first three groups little-endian; upper case as the engine holds one.
func binaryGUID(b []byte) string {
	var g [16]byte
	copy(g[:], b)
	return fmt.Sprintf("%08X-%04X-%04X-%02X%02X-%02X%02X%02X%02X%02X%02X",
		binary.LittleEndian.Uint32(g[0:4]), binary.LittleEndian.Uint16(g[4:6]), binary.LittleEndian.Uint16(g[6:8]),
		g[8], g[9], g[10], g[11], g[12], g[13], g[14], g[15])
}

// binaryText2 is a binary as a text: style 0 as the bytes spell it, 1 as 0x and hex digits and 2 as hex digits, cut to whole bytes that fit the length, any other style error 9809; a char or nchar is padded to its length.
func binaryText2(ve *tds.ValueExpr, b []byte, style int) (any, error) {
	national := ve.Cast == "NVARCHAR" || ve.Cast == "NCHAR"
	n := ve.CastLen
	var text string
	switch style {
	case sqlvalue.NoStyle, 0:
		text = binaryText(b, national)
		if n > 0 && utf8.RuneCountInString(text) > n {
			text = string([]rune(text)[:n])
		}
	case 1, 2:
		prefix := ""
		room := n
		if style == 1 {
			prefix = "0x"
			room = n - 2
		}
		keep := len(b)
		if n > 0 && 2*keep > room {
			keep = max(room, 0) / 2
		}
		text = hex.EncodeToString(b[:keep])
		text = prefix + strings.ToUpper(text)
		if style == 1 && n > 0 && n < 2 {
			text = ""
		}
	default:
		target := "varchar"
		if national {
			target = "nvarchar"
		}
		return nil, &sqlError{9809, "The style " + strconv.Itoa(style) + " is not supported for conversions from varbinary to " + target + "."}
	}
	if (ve.Cast == "CHAR" || ve.Cast == "NCHAR") && n > 0 {
		if k := utf8.RuneCountInString(text); k < n {
			text += strings.Repeat(" ", n-k)
		}
	}
	return text, nil
}

// fitLeft is a binary cut or padded to the length of a type, its bytes kept from the first: a varbinary is cut to its length, a binary is cut or padded with zero bytes after it.
func fitLeft(b []byte, t types.Type) []byte {
	n := t.MaxLen
	if n > 0 && len(b) > n {
		return append([]byte(nil), b[:n]...)
	}
	if t.Name == "binary" && len(b) < n {
		return append(append(make([]byte, 0, n), b...), make([]byte, n-len(b))...)
	}
	return append([]byte{}, b...)
}

// fitRight is a number's bytes cut or padded to the length of a type, the last bytes kept: a varbinary is cut to its length, a binary is cut or padded with zero bytes in front.
func fitRight(b []byte, t types.Type) []byte {
	n := t.MaxLen
	if n > 0 && len(b) > n {
		return append([]byte(nil), b[len(b)-n:]...)
	}
	if t.Name == "binary" && len(b) < n {
		return append(make([]byte, n-len(b)), b...)
	}
	return append([]byte{}, b...)
}

// binaryTo is a value converted to a binary: a whole number, a bit, a money and a float as the bytes of their type kept from the last, a decimal, a text, a uniqueidentifier as the bytes they are stored in kept from the first; a text with style 1 or 2 is read as hex. handled is false for a value it does not read.
func binaryTo(ve *tds.ValueExpr, v any, style int, env *Env) (any, bool, error) {
	t := binaryCastType(ve)
	switch x := v.(type) {
	case int64:
		return fitRight(wholeBytes(x, env.classOf(ve.Left)), t), true, nil
	case bool:
		return fitRight([]byte{byte(boolToInt(x))}, t), true, nil
	case float64:
		if floatOperandName(ve.Left, env) == "real" {
			return fitRight(binary.BigEndian.AppendUint32(nil, math.Float32bits(float32(x))), t), true, nil
		}
		return fitRight(binary.BigEndian.AppendUint64(nil, math.Float64bits(x)), t), true, nil
	case sqlvalue.Decimal:
		if name := moneyName(env.typeOf(ve.Left)); name != "" {
			if name == "smallmoney" {
				return fitRight(binary.BigEndian.AppendUint32(nil, uint32(int32(x.Unscaled().Int64()))), t), true, nil
			}
			return fitRight(binary.BigEndian.AppendUint64(nil, uint64(x.Unscaled().Int64())), t), true, nil
		}
		return fitLeft(decimalBytes(x), t), true, nil
	case string:
		return textToBinary(ve, x, t, style, env)
	case time.Time:
		name, _ := temporalType(ve.Left, env)
		switch name {
		case "datetime":
			return fitRight(datetimeBytes(x), t), true, nil
		case "smalldatetime":
			return fitRight(smalldatetimeBytes(x), t), true, nil
		case "date", "time", "datetime2", "datetimeoffset":
			_, scale := temporalType(ve.Left, env)
			return fitLeft(temporalBytes(name, scale, x), t), true, nil
		}
	}
	return nil, false, nil
}

func wholeBytes(n int64, c wholeClass) []byte {
	switch c {
	case wcTiny:
		return []byte{byte(n)}
	case wcSmall:
		return binary.BigEndian.AppendUint16(nil, uint16(n))
	case wcInt:
		return binary.BigEndian.AppendUint32(nil, uint32(n))
	}
	return binary.BigEndian.AppendUint64(nil, uint64(n))
}

// decimalBytes is a decimal as SQL Server holds one: its precision, its scale, a 0, a 1 for a number that is not negative, and the digits as a little-endian number of as many 4-byte words as they take, at least one.
func decimalBytes(d sqlvalue.Decimal) []byte {
	sign := byte(1)
	if d.Sign() < 0 {
		sign = 0
	}
	mag := new(big.Int).Abs(d.Unscaled()).Bytes()
	size := max(4, (len(mag)+3)/4*4)
	out := []byte{byte(d.Precision()), byte(d.Scale()), 0, sign}
	body := make([]byte, size)
	for i := 0; i < len(mag) && i < size; i++ {
		body[i] = mag[len(mag)-1-i]
	}
	return append(out, body...)
}

// datetimeParts is the days since 1900-01-01 and the 1/300 s ticks into the day of a datetime.
func datetimeParts(t time.Time) (days, ticks int64) {
	base := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	days, _ = sqlvalue.DateDiff("day", base, time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC))
	ticks = int64(math.Round(float64(t.Hour()*3600+t.Minute()*60+t.Second())*300 + float64(t.Nanosecond())*300/1e9))
	return days, ticks
}

func datetimeBytes(t time.Time) []byte {
	days, ticks := datetimeParts(t)
	out := binary.BigEndian.AppendUint32(nil, uint32(int32(days)))
	return binary.BigEndian.AppendUint32(out, uint32(ticks))
}

// temporalBytes is a date, time, datetime2 or datetimeoffset as SQL Server holds it: a date as 3 little-endian bytes of days since 0001-01-01, a time as its scale and the ticks of the day in 10^-scale s (3, 4 or 5 bytes by the scale), a datetime2 as those and then the date, a datetimeoffset as the same of the UTC time and then the offset in minutes as 2 bytes.
func temporalBytes(name string, scale int, t time.Time) []byte {
	scale = min(max(scale, 0), 7)
	switch name {
	case "date":
		return dateBytes(t)
	case "time":
		return append([]byte{byte(scale)}, tickBytes(t, scale)...)
	case "datetime2":
		return append(append([]byte{byte(scale)}, tickBytes(t, scale)...), dateBytes(t)...)
	case "datetimeoffset":
		u := t.UTC()
		out := append(append([]byte{byte(scale)}, tickBytes(u, scale)...), dateBytes(u)...)
		_, off := t.Zone()
		return binary.LittleEndian.AppendUint16(out, uint16(int16(off/60)))
	}
	return nil
}

func dateBytes(t time.Time) []byte {
	days := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix()/86400 + 719162
	return []byte{byte(days), byte(days >> 8), byte(days >> 16)}
}

func tickBytes(t time.Time, scale int) []byte {
	per := int64(math.Pow10(scale))
	ticks := int64(t.Hour()*3600+t.Minute()*60+t.Second())*per + int64(t.Nanosecond())/int64(math.Pow10(9-scale))
	n := 5
	switch {
	case scale <= 2:
		n = 3
	case scale <= 4:
		n = 4
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(ticks >> (8 * i))
	}
	return out
}

func smalldatetimeBytes(t time.Time) []byte {
	days, _ := datetimeParts(t)
	out := binary.BigEndian.AppendUint16(nil, uint16(days))
	return binary.BigEndian.AppendUint16(out, uint16(t.Hour()*60+t.Minute()))
}

// textToBinary is a text as a binary: style 0 (and none) as the bytes it is stored in (two a character for an nvarchar), 1 as the bytes of the hex digits after 0x, 2 as the bytes of hex digits, and any other style error 9809; a uniqueidentifier is its 16 bytes.
func textToBinary(ve *tds.ValueExpr, s string, t types.Type, style int, env *Env) (any, bool, error) {
	national := env.nationalOf(ve.Left)
	switch style {
	case sqlvalue.NoStyle, 0:
		if uuidOperandOf(env, ve.Left, "") {
			if g, ok := guidBytes(s); ok {
				return fitLeft(g, t), true, nil
			}
		}
		return fitLeft(textBinary(s, national), t), true, nil
	case 1, 2:
		digits := strings.TrimRight(s, " ")
		if style == 1 {
			if len(digits) < 2 || digits[0] != '0' || (digits[1] != 'x' && digits[1] != 'X') {
				return nil, true, textBinaryError(national)
			}
			digits = digits[2:]
		}
		if len(digits)%2 != 0 {
			return nil, true, textBinaryError(national)
		}
		out, err := hex.DecodeString(digits)
		if err != nil {
			return nil, true, textBinaryError(national)
		}
		if out == nil {
			out = []byte{}
		}
		return fitLeft(out, t), true, nil
	}
	name := "varchar"
	if national {
		name = "nvarchar"
	}
	return nil, true, &sqlError{9809, "The style " + strconv.Itoa(style) + " is not supported for conversions from " + name + " to varbinary."}
}

func textBinaryError(national bool) error {
	name := "varchar"
	if national {
		name = "nvarchar"
	}
	return &sqlError{8114, "Error converting data type " + name + " to varbinary."}
}

// guidBytes is a uniqueidentifier text as the 16 bytes it is stored in, the first three groups little-endian.
func guidBytes(s string) ([]byte, bool) {
	g, ok := readGUID(s)
	if !ok {
		return nil, false
	}
	raw, err := hex.DecodeString(strings.ReplaceAll(g, "-", ""))
	if err != nil || len(raw) != 16 {
		return nil, false
	}
	out := make([]byte, 16)
	copy(out, raw)
	for i, j := 0, 3; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	out[4], out[5] = out[5], out[4]
	out[6], out[7] = out[7], out[6]
	return out, true
}
