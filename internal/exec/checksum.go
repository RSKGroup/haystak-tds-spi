// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// checksumWeights is the weight of each byte of a varchar in CHECKSUM under the default collation (SQL_Latin1_General_CP1_CI_AS), read from SQL Server 2022: a letter weighs the same in either case, an accented letter adds its accent in the second nibble pair, and the space weighs 32 inside a text.
var checksumWeights = [256]uint16{
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15,
	16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31,
	32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47,
	132, 133, 134, 135, 136, 137, 138, 139, 140, 141, 48, 49, 50, 51, 52, 53,
	54, 142, 143, 144, 145, 146, 147, 148, 149, 150, 151, 152, 153, 154, 155, 156,
	157, 158, 159, 160, 161, 162, 163, 164, 165, 166, 167, 55, 56, 57, 58, 59,
	60, 142, 143, 144, 145, 146, 147, 148, 149, 150, 151, 152, 153, 154, 155, 156,
	157, 158, 159, 160, 161, 162, 163, 164, 165, 166, 167, 61, 62, 63, 64, 65,
	66, 67, 68, 69, 70, 71, 72, 73, 74, 75, 76, 77, 78, 79, 80, 81,
	82, 83, 84, 85, 86, 87, 88, 89, 90, 91, 92, 93, 94, 95, 96, 97,
	98, 99, 100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113,
	114, 115, 116, 117, 118, 119, 120, 121, 122, 123, 124, 125, 126, 127, 128, 129,
	654, 910, 1166, 1422, 1678, 1934, 6514, 400, 658, 914, 1170, 1426, 406, 662, 918, 1174,
	168, 411, 412, 668, 924, 1180, 1436, 130, 1692, 418, 674, 930, 1186, 422, 169, 7072,
	654, 910, 1166, 1422, 1678, 1934, 6514, 400, 658, 914, 1170, 1426, 406, 662, 918, 1174,
	168, 411, 412, 668, 924, 1180, 1436, 131, 1692, 418, 674, 930, 1186, 422, 169, 678,
}

// checksumExpands are the bytes (AE, ss and ae) that SQL Server sorts as two letters, so that the characters after them are shifted by two places, not one.
var checksumExpands = [256]bool{198: true, 223: true, 230: true}

const checksumNull = 0x7FFFFFFF

func rotl4(x uint32) uint32 { return x<<4 | x>>28 }

// checksumNullArgs is the compile-time error of an untyped NULL given to CHECKSUM (error 8116 for each, state 4) or to BINARY_CHECKSUM with nothing else to read (error 8184); nil for any other call.
func checksumNullArgs(ve *tds.ValueExpr) error {
	var list sqlErrorList
	nulls := 0
	for i, a := range ve.Args {
		if !isNullLiteral(a) {
			continue
		}
		nulls++
		if ve.Func == "CHECKSUM" {
			list = append(list, &stateError{&sqlError{8116, "Argument data type NULL is invalid for argument " + strconv.Itoa(i+1) + " of checksum function."}, 4})
		}
	}
	if ve.Func == "BINARY_CHECKSUM" && nulls > 0 && nulls == len(ve.Args) {
		return &sqlError{8184, "Error in binarychecksum. There are no comparable columns in the binarychecksum input."}
	}
	switch len(list) {
	case 0:
		return nil
	case 1:
		return list[0]
	}
	return list
}

// checksumCall is CHECKSUM and BINARY_CHECKSUM as SQL Server computes them: each argument is a 32-bit hash by its type, and the hashes are folded with a rotation of four bits to the left and an exclusive or; an untyped NULL is no argument to BINARY_CHECKSUM and a typed NULL is 0x7FFFFFFF. handled is false for an argument whose hash is not known (a decimal; a national text in CHECKSUM, whose weights are those of the Windows collation).
func checksumCall(ve *tds.ValueExpr, args []any, env *Env) (any, bool, error) {
	if err := checksumNullArgs(ve); err != nil {
		return nil, true, err
	}
	binary := ve.Func == "BINARY_CHECKSUM"
	var state uint32
	for i, v := range args {
		if i >= len(ve.Args) {
			return nil, false, nil
		}
		if isNullLiteral(ve.Args[i]) {
			continue
		}
		h, ok := checksumHash(v, env.typeOf(ve.Args[i]), binary)
		if !ok {
			return nil, false, nil
		}
		state = rotl4(state) ^ h
	}
	return int64(int32(state)), true, nil
}

func foldWords(n uint64) uint32 { return uint32(n) ^ uint32(n>>32) }

// checksumHash is the 32-bit hash of one value of the type t; ok is false where the hash is not known.
func checksumHash(v any, t types.Type, binary bool) (uint32, bool) {
	switch x := v.(type) {
	case nil:
		return checksumNull, true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case int64:
		switch {
		case t.Kind == types.Int8:
			return uint32(uint8(x)), true
		case t.Kind == types.Int16:
			return uint32(uint16(x)), true
		case t.Kind == types.Int64 || x != int64(int32(x)):
			return foldWords(uint64(x)), true
		}
		return uint32(int32(x)), true
	case float64:
		if x == 0 {
			return 0, true
		}
		if isRealType(t) {
			return math.Float32bits(float32(x)), true
		}
		return foldWords(math.Float64bits(x)), true
	case sqlvalue.Decimal:
		switch moneyName(t) {
		case "money", "smallmoney":
			n, ok := moneyUnits(x)
			if !ok {
				return 0, false
			}
			if moneyName(t) == "smallmoney" {
				return uint32(int32(n.Int64())), true
			}
			return foldWords(uint64(n.Int64())), true
		}
		return 0, false
	case time.Time:
		return checksumTime(x, t), true
	case []byte:
		return checksumChain(trimBytes(x, 0), func(b byte) uint32 { return uint32(b) }), true
	case string:
		return checksumText(x, t, binary)
	}
	return 0, false
}

// trimBytes is b without the bytes equal to pad at its end.
func trimBytes(b []byte, pad byte) []byte {
	for len(b) > 0 && b[len(b)-1] == pad {
		b = b[:len(b)-1]
	}
	return b
}

// checksumChain is the fold of one hash a byte (or a character): four bits to the left, then exclusive or.
func checksumChain(b []byte, unit func(byte) uint32) uint32 {
	var state uint32
	for _, c := range b {
		state = rotl4(state) ^ unit(c)
	}
	return state
}

// checksumText is the hash of a text. BINARY_CHECKSUM folds the code of each character (a byte of the code page, a signed one, for a varchar; a UTF-16 unit for an nvarchar) without the spaces at the end; CHECKSUM folds the weight of each byte under the collation, and a national text is not known to it.
func checksumText(s string, t types.Type, binary bool) (uint32, bool) {
	if t.Kind == types.UUID {
		return checksumGUID(s)
	}
	if isNationalType(t) {
		if !binary {
			return 0, false
		}
		units := utf16.Encode([]rune(strings.TrimRight(s, " ")))
		var state uint32
		for _, u := range units {
			state = rotl4(state) ^ uint32(u)
		}
		return state, true
	}
	b := trimBytes(textBinary(s, false), ' ')
	var state uint32
	for _, c := range b {
		if binary {
			state = rotl4(state) ^ uint32(int32(int8(c)))
			continue
		}
		if checksumExpands[c] {
			state = rotl4(state)
		}
		state = rotl4(state) ^ uint32(checksumWeights[c])
	}
	return state, true
}

// checksumGUID is the hash of a uniqueidentifier: its sixteen bytes in the order they are stored.
func checksumGUID(s string) (uint32, bool) {
	g, ok := readGUID(s)
	if !ok {
		return 0, false
	}
	hex := strings.ReplaceAll(g, "-", "")
	var raw [16]byte
	for i := 0; i < 16; i++ {
		n, err := strconv.ParseUint(hex[2*i:2*i+2], 16, 8)
		if err != nil {
			return 0, false
		}
		raw[i] = byte(n)
	}
	order := [16]int{3, 2, 1, 0, 5, 4, 7, 6, 8, 9, 10, 11, 12, 13, 14, 15}
	var state uint32
	for _, i := range order {
		state = rotl4(state) ^ uint32(raw[i])
	}
	return state, true
}

// daysFromUnixTo1900 is the days from 1900-01-01 to 1970-01-01.
const daysFromUnixTo1900 = 25567

func daysSince1900(t time.Time) int64 {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix()/86400 + daysFromUnixTo1900
}

// checksumTime is the hash of a date or a time by its type: the days since 1900-01-01 and, where the type has them, the ticks of the day (a hundred nanoseconds for a time, a datetime2 and a datetimeoffset, which is read at UTC, a three-hundredth of a second for a datetime) folded; a smalldatetime is its minutes with its days in the high half.
func checksumTime(t time.Time, typ types.Type) uint32 {
	name := strings.ToLower(typ.Name)
	if name == "datetimeoffset" {
		t = t.UTC()
	}
	clock := int64(t.Hour()*3600 + t.Minute()*60 + t.Second())
	ticks := uint64(clock*10_000_000 + int64(t.Nanosecond())/100)
	days := daysSince1900(t)
	switch name {
	case "date":
		return uint32(int32(days))
	case "time":
		return foldWords(ticks)
	case "smalldatetime":
		return uint32(clock/60) | uint32(days)<<16
	case "datetime":
		return uint32(int32(days)) ^ uint32(clock*300+int64(math.Round(float64(t.Nanosecond())/1e9*300)))
	}
	return uint32(int32(days)) ^ foldWords(ticks)
}
