// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/big"
	"strings"
	"unicode/utf16"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const (
	tokenColMetadata = 0x81
	tokenRow         = 0xD1

	typeINTN     = 0x26
	typeBITN     = 0x68
	typeFLTN     = 0x6D
	typeMONEYN   = 0x6E
	typeNVARCHAR = 0xE7
	typeNTEXT    = 0x63 // SMO sends large sp_executesql SQL-text params as NTEXT
	typeTEXT     = 0x23

	typeGUID         = 0x24
	typeDECIMALN     = 0x6A
	typeDATETIME2    = 0x2A
	typeBIGVARBINARY = 0xA5
	typeBIGBINARY    = 0xAD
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
)

// DecodeSQLBatch extracts the UCS-2 query text from a SQL_BATCH payload, skipping the
// optional ALL_HEADERS block (TDS 7.2+).
func DecodeSQLBatch(payload []byte) string {
	body := payload
	if len(payload) >= 4 {
		total := int(binary.LittleEndian.Uint32(payload[0:4]))
		if total >= 4 && total <= len(payload) {
			body = payload[total:]
		}
	}
	return ucs2(body)
}

// BuildResultResponse builds COLMETADATA + ROWs + DONE(count) for a result set.
func BuildResultResponse(cols []catalog.Column, rows [][]any) ([]byte, error) {
	return BuildResultSet(cols, rows, false), nil
}

func BuildResultSet(cols []catalog.Column, rows [][]any, more bool) []byte {
	return buildResultSet(fitTextColumns(cols, rows), rows, more)
}

// BuildResultSetCount is BuildResultSet for a session that has SET NOCOUNT ON: the DONE carries the rows but not the bit that tells a client to show their count.
func BuildResultSetCount(cols []catalog.Column, rows [][]any, more, count bool) []byte {
	return buildResultSetCount(fitTextColumns(cols, rows), rows, more, count)
}

func buildResultSet(cols []catalog.Column, rows [][]any, more bool) []byte {
	return buildResultSetCount(cols, rows, more, true)
}

func buildResultSetCount(cols []catalog.Column, rows [][]any, more, count bool) []byte {
	cols = nullableWhereFixedCannotCarry(cols, rows)
	out := colMetadata(cols)
	for _, row := range rows {
		out = append(out, tokenRow)
		for i, c := range cols {
			out = append(out, encodeValue(c.Type, row[i])...)
		}
	}
	status := doneStatus(more)
	if count {
		status |= DoneCount
	}
	return append(out, done(status, 0, uint64(len(rows)))...)
}

// DoneRows is the DONE of a statement that wrote n rows, with the command SQL Server names it by (195 for an INSERT, 0 for none); a driver reads the count of an update only from a DONE that names one.
func DoneRows(n uint64, cmd uint16, more bool) []byte {
	return done(doneStatus(more)|DoneCount, cmd, n)
}

func doneStatus(more bool) uint16 {
	if more {
		return DoneMore
	}
	return DoneFinal
}

// BuildError builds an ERROR token + DONE(error) for a failed batch.
func BuildError(msg string) []byte { return BuildErrorNumber(0, msg) }

// BuildErrorNumber is BuildError with the error number SQL Server gives the failure (8169 for a text no uniqueidentifier reads).
func BuildErrorNumber(number uint32, msg string) []byte {
	return BuildErrors([]ErrorToken{{Number: number, Msg: msg}})
}

// ErrorToken is one error SQL Server sends for a statement; a Class of 0 is class 16 and state 1, and any other Class is sent with its State.
type ErrorToken struct {
	Number uint32
	Msg    string
	Class  uint8
	State  uint8
	Proc   string
}

// BuildRowsThenErrors is a result set whose rows SQL Server sent before it raised the errors: COLMETADATA, the ROWs, an ERROR token for each error, and a DONE(error) that counts the rows.
func BuildRowsThenErrors(cols []catalog.Column, rows [][]any, errs []ErrorToken) []byte {
	return BuildRowsThenErrorsMore(cols, rows, errs, false)
}

// BuildRowsThenErrorsMore is BuildRowsThenErrors for a statement the batch goes on after: its DONE says more follows.
func BuildRowsThenErrorsMore(cols []catalog.Column, rows [][]any, errs []ErrorToken, more bool) []byte {
	out := BuildResultSet(cols, rows, true)
	out = out[:len(out)-13]
	out = append(out, BuildErrors(errs)...)
	out = out[:len(out)-13]
	return append(out, done(doneStatus(more)|0x0002|DoneCount, 0, uint64(len(rows)))...)
}

// BuildErrors is one ERROR token for each error, in order, and a DONE(error) after the last: SQL Server sends two errors for some statements (a position outside a UNION's select list is Msg 108 and then Msg 104).
func BuildErrors(errs []ErrorToken) []byte { return BuildErrorsMore(errs, false) }

// BuildErrorsMore is BuildErrors for a statement the batch goes on after: its DONE says more follows.
func BuildErrorsMore(errs []ErrorToken, more bool) []byte {
	var out []byte
	for _, e := range errs {
		var data []byte
		data = binary.LittleEndian.AppendUint32(data, e.Number)
		class, state := e.Class, e.State
		if class == 0 {
			class, state = 16, 1
		}
		data = append(data, state)
		data = append(data, class)
		data = append(data, usVarchar(e.Msg)...)
		data = append(data, bVarchar("haystak")...) // server name
		data = append(data, bVarchar(e.Proc)...)
		data = append(data, 0, 0, 0, 0) // line number
		out = append(out, mkToken(tokenError, data)...)
	}
	return append(out, done(doneStatus(more)|0x0002, 0, 0)...)
}

// InfoToken is one informational message SQL Server sends between the result sets of a batch: a PRINT, or an error of severity 10 or less. A State of 0 is state 1.
type InfoToken struct {
	Number uint32
	Msg    string
	Class  uint8
	State  uint8
}

// BuildInfo is the INFO token of a message; the DONE that ends the batch follows the last token of the response.
func BuildInfo(i InfoToken) []byte {
	var data []byte
	data = binary.LittleEndian.AppendUint32(data, i.Number)
	data = append(data, i.State, i.Class)
	data = append(data, usVarchar(i.Msg)...)
	data = append(data, bVarchar("haystak")...) // server name
	data = append(data, bVarchar("")...)        // proc name
	data = append(data, 0, 0, 0, 0)             // line number
	return mkToken(tokenInfo, data)
}

// LoginError is a LOGIN7-phase rejection: a login-failed (18456, severity 14) ERROR token + DONE.
func LoginError(msg string) []byte {
	var data []byte
	data = append(data, 0x18, 0x48, 0x00, 0x00) // error number 18456
	data = append(data, 1)                      // state
	data = append(data, 14)                     // severity (login failed)
	data = append(data, usVarchar(msg)...)
	data = append(data, bVarchar("haystak")...) // server name
	data = append(data, bVarchar("")...)        // proc name
	data = append(data, 0, 0, 0, 0)             // line number
	out := mkToken(tokenError, data)
	return append(out, done(DoneFinal|0x0002, 0, 0)...)
}

func colMetadata(cols []catalog.Column) []byte {
	out := []byte{tokenColMetadata, 0, 0}
	binary.LittleEndian.PutUint16(out[1:3], uint16(len(cols)))
	for _, c := range cols {
		out = append(out, 0, 0, 0, 0) // UserType
		if c.Type.NonNull {
			out = append(out, 0x00, 0x00) // Flags (not nullable)
		} else {
			out = append(out, 0x01, 0x00) // Flags (nullable)
		}
		out = append(out, typeInfo(c.Type)...)
		out = append(out, bVarchar(c.Name)...)
	}
	return out
}

// nullableWhereFixedCannotCarry describes as able to hold a NULL each never-NULL column of a fixed type that holds a value its fixed form cannot carry (the total row of a ROLLUP, an empty PIVOT cell), as SQL Server does; the columns of the caller are not written.
func nullableWhereFixedCannotCarry(cols []catalog.Column, rows [][]any) []catalog.Column {
	var out []catalog.Column
	for i, c := range cols {
		code, width := fixedType(c.Type)
		if code == 0 || fixedCarriesEvery(c.Type, width, i, rows) {
			continue
		}
		if out == nil {
			out = append([]catalog.Column(nil), cols...)
		}
		out[i].Type.NonNull = false
	}
	if out == nil {
		return cols
	}
	return out
}

func fixedCarriesEvery(t types.Type, width, col int, rows [][]any) bool {
	onlyNil := false
	switch t.Kind {
	case types.Int8, types.Int16, types.Int32, types.Int64, types.Bool, types.Float64:
		onlyNil = true
	}
	t.NonNull = false
	for _, row := range rows {
		if onlyNil && row[col] != nil {
			continue
		}
		if len(encodeValue(t, row[col])) != width+1 {
			return false
		}
	}
	return true
}

// fixedType is the TDS type SQL Server sends a NOT NULL tinyint, smallint, int, bigint, bit, float, real, money, smallmoney, datetime or smalldatetime as, with the bytes of a value: a client reads the nullable form of these with a flag that says NOT NULL as a fixed one, and Microsoft.Data.SqlClient ends the connection at the first row; 0 for any other type.
func fixedType(t types.Type) (code byte, width int) {
	if !t.NonNull {
		return 0, 0
	}
	switch t.Kind {
	case types.Int8:
		return typeTINYINT, 1
	case types.Int16:
		return typeSMALLINT, 2
	case types.Int32:
		return typeINT, 4
	case types.Int64:
		return typeBIGINT, 8
	case types.Bool:
		return typeBIT, 1
	case types.Float64:
		if strings.EqualFold(t.Name, "real") {
			return typeREAL, 4
		}
		return typeFLOAT, 8
	case types.Decimal:
		switch moneyWidth(t) {
		case 8:
			return typeMONEY, 8
		case 4:
			return typeSMALLMONEY, 4
		}
	case types.Time:
		switch shape, _ := timeShapeOf(t); shape {
		case shapeDatetime:
			return typeDATETIME, 8
		case shapeSmalldatetime:
			return typeSMALLDATETIME, 4
		}
	}
	return 0, 0
}

func typeInfo(t types.Type) []byte {
	if code, _ := fixedType(t); code != 0 {
		return []byte{code}
	}
	switch t.Kind {
	case types.Int64:
		return []byte{typeINTN, 8}
	case types.Int32:
		return []byte{typeINTN, 4}
	case types.Int8:
		return []byte{typeINTN, 1}
	case types.Int16:
		return []byte{typeINTN, 2}
	case types.Bool:
		return []byte{typeBITN, 1}
	case types.Float64:
		if strings.EqualFold(t.Name, "real") {
			return []byte{typeFLTN, 4}
		}
		return []byte{typeFLTN, 8}
	case types.Decimal:
		if w := moneyWidth(t); w != 0 {
			return []byte{typeMONEYN, byte(w)}
		}
		prec := t.Precision
		if prec == 0 {
			prec = 18
		}
		return []byte{typeDECIMALN, decStorage(prec), byte(prec), byte(t.Scale)}
	case types.UUID:
		return []byte{typeGUID, 16}
	case types.Time:
		return timeTypeInfo(t)
	case types.Bytes:
		if t.MaxLen < 0 {
			return []byte{typeBIGVARBINARY, 0xFF, 0xFF} // varbinary(max) - values are PLP-encoded
		}
		maxBytes := 8000
		if t.MaxLen > 0 && t.MaxLen < maxBytes {
			maxBytes = t.MaxLen
		}
		code := byte(typeBIGVARBINARY)
		if strings.EqualFold(t.Name, "binary") {
			code = typeBIGBINARY
		}
		out := []byte{code, 0, 0}
		binary.LittleEndian.PutUint16(out[1:3], uint16(maxBytes))
		return out
	default:
		out := []byte{typeNVARCHAR, 0, 0}
		if nvarcharIsMax(t) {
			binary.LittleEndian.PutUint16(out[1:3], 0xFFFF) // nvarchar(max) — value is PLP-encoded
		} else {
			binary.LittleEndian.PutUint16(out[1:3], uint16(t.MaxLen*2))
		}
		// SQL_Latin1_General_CP1_CI_AS; a zero collation breaks strict TDS clients.
		return append(out, 0x09, 0x04, 0xD0, 0x00, 0x34)
	}
}

// nvarcharIsMax reports whether a string column is unbounded or too long for a sized nvarchar
// (>4000 chars), so it must be declared nvarchar(max) and its values PLP-encoded.
func nvarcharIsMax(t types.Type) bool {
	return t.MaxLen <= 0 || t.MaxLen > 4000
}

func encodeValue(t types.Type, v any) []byte {
	if code, _ := fixedType(t); code != 0 {
		t.NonNull = false
		return encodeValue(t, v)[1:]
	}
	switch t.Kind {
	case types.Int64:
		return encodeIntN(v, 8)
	case types.Int32:
		return encodeIntN(v, 4)
	case types.Int8:
		return encodeIntN(v, 1)
	case types.Int16:
		return encodeIntN(v, 2)
	case types.Bool:
		if v == nil {
			return []byte{0}
		}
		b := byte(0)
		if x, ok := v.(bool); ok && x {
			b = 1
		}
		return []byte{1, b}
	case types.Float64:
		if v == nil {
			return []byte{0}
		}
		if strings.EqualFold(t.Name, "real") {
			out := make([]byte, 5)
			out[0] = 4
			binary.LittleEndian.PutUint32(out[1:], math.Float32bits(float32(toFloat(v))))
			return out
		}
		out := make([]byte, 9)
		out[0] = 8
		binary.LittleEndian.PutUint64(out[1:], math.Float64bits(toFloat(v)))
		return out
	case types.Decimal:
		if w := moneyWidth(t); w != 0 {
			return encodeMoney(w, v)
		}
		return encodeDecimal(t, v)
	case types.UUID:
		return encodeGUID(v)
	case types.Time:
		return encodeTime(t, v)
	case types.Bytes:
		if t.MaxLen < 0 {
			return encodePLPBytes(v)
		}
		return encodeVarbinary(v)
	default:
		if nvarcharIsMax(t) {
			return encodePLPString(v)
		}
		return encodeNVarchar(v)
	}
}

// encodePLPBytes encodes varbinary(max) as PLP, as encodePLPString does for nvarchar(max).
func encodePLPBytes(v any) []byte {
	b, ok := v.([]byte)
	if !ok {
		return []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF} // PLP_NULL
	}
	out := make([]byte, 8, 8+len(b)+len(b)/(1<<20)*4+8)
	binary.LittleEndian.PutUint64(out[0:8], uint64(len(b)))
	const chunk = 1 << 20
	for off := 0; off < len(b); off += chunk {
		end := min(off+chunk, len(b))
		var cl [4]byte
		binary.LittleEndian.PutUint32(cl[:], uint32(end-off))
		out = append(out, cl[:]...)
		out = append(out, b[off:end]...)
	}
	return append(out, 0, 0, 0, 0)
}

func encodeVarbinary(v any) []byte {
	b, ok := v.([]byte)
	if !ok {
		return []byte{0xFF, 0xFF}
	}
	out := make([]byte, 2, 2+len(b))
	binary.LittleEndian.PutUint16(out[0:2], uint16(len(b)))
	return append(out, b...)
}

// moneyWidth is the bytes of a MONEYN value: 8 for a money and 4 for a smallmoney, 0 for any other type.
func moneyWidth(t types.Type) int {
	switch strings.ToLower(t.Name) {
	case "money":
		return 8
	case "smallmoney":
		return 4
	}
	return 0
}

// encodeMoney writes a money as its high 32 bits then its low 32 bits, each little-endian, and a smallmoney as 32 bits, of the amount in units of 0.0001; an amount the type cannot hold is NULL.
func encodeMoney(width int, v any) []byte {
	var r *big.Rat
	switch x := v.(type) {
	case nil:
		return []byte{0}
	case sqlvalue.Decimal:
		r = new(big.Rat).SetFrac(x.Unscaled(), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(x.Scale())), nil))
	default:
		f := toFloat(v)
		if r = new(big.Rat).SetFloat64(f); r == nil {
			return []byte{0}
		}
	}
	units := sqlvalue.RoundHalfAway(r, 4)
	if !units.IsInt64() {
		return []byte{0}
	}
	n := units.Int64()
	if width == 4 {
		if n < math.MinInt32 || n > math.MaxInt32 {
			return []byte{0}
		}
		out := make([]byte, 5)
		out[0] = 4
		binary.LittleEndian.PutUint32(out[1:], uint32(int32(n)))
		return out
	}
	out := make([]byte, 9)
	out[0] = 8
	binary.LittleEndian.PutUint32(out[1:], uint32(n>>32))
	binary.LittleEndian.PutUint32(out[5:], uint32(n))
	return out
}

func decStorage(prec int) byte {
	switch {
	case prec <= 9:
		return 5
	case prec <= 19:
		return 9
	case prec <= 28:
		return 13
	default:
		return 17
	}
}

func encodeDecimal(t types.Type, v any) []byte {
	if v == nil {
		return []byte{0}
	}
	prec := t.Precision
	if prec == 0 {
		prec = 18
	}
	if d, ok := v.(sqlvalue.Decimal); ok {
		return encodeExactDecimal(t, prec, d)
	}
	storage := decStorage(prec)
	magSize := int(storage) - 1
	f := toFloat(v)
	sign := byte(1)
	if f < 0 {
		sign = 0
		f = -f
	}
	mag := uint64(math.Round(f * math.Pow(10, float64(t.Scale))))

	out := make([]byte, 0, 1+1+magSize)
	out = append(out, storage, sign)
	var mb [16]byte
	binary.LittleEndian.PutUint64(mb[:8], mag)
	return append(out, mb[:magSize]...)
}

// encodeExactDecimal writes a decimal's own digits at the column's scale, rounded half away from zero; a value the column's precision cannot hold is NULL.
func encodeExactDecimal(t types.Type, prec int, d sqlvalue.Decimal) []byte {
	exact, err := d.Cast(prec, t.Scale)
	if err != nil {
		return []byte{0}
	}
	storage := decStorage(prec)
	magSize := int(storage) - 1
	sign := byte(1)
	if exact.Sign() < 0 {
		sign = 0
	}
	big := exact.Abs().Unscaled().Bytes() // big-endian
	mag := make([]byte, magSize)
	for i := 0; i < len(big) && i < magSize; i++ {
		mag[i] = big[len(big)-1-i]
	}
	return append([]byte{storage, sign}, mag...)
}

func encodeGUID(v any) []byte {
	if v == nil {
		return []byte{0}
	}
	g := guidBytes(fmt.Sprintf("%v", v))
	if g == nil {
		return []byte{0}
	}
	return append([]byte{16}, g...)
}

func guidBytes(s string) []byte {
	s = strings.ReplaceAll(s, "-", "")
	if len(s) != 32 {
		return nil
	}
	var b [16]byte
	for i := 0; i < 16; i++ {
		hi, ok1 := hexVal(s[i*2])
		lo, ok2 := hexVal(s[i*2+1])
		if !ok1 || !ok2 {
			return nil
		}
		b[i] = hi<<4 | lo
	}
	b[0], b[3] = b[3], b[0]
	b[1], b[2] = b[2], b[1]
	b[4], b[5] = b[5], b[4]
	b[6], b[7] = b[7], b[6]
	return b[:]
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func daysSince1(y, m, d int) int {
	a := (14 - m) / 12
	yy := y + 4800 - a
	mm := m + 12*a - 3
	jdn := d + (153*mm+2)/5 + 365*yy + yy/4 - yy/100 + yy/400 - 32045
	return jdn - 1721426
}

func encodeIntN(v any, size byte) []byte {
	if v == nil {
		return []byte{0}
	}
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(toInt64(v)))
	return append([]byte{size}, b[:size]...)
}

func encodeNVarchar(v any) []byte {
	if v == nil {
		return []byte{0xFF, 0xFF}
	}
	u := utf16.Encode([]rune(fmt.Sprintf("%v", v)))
	out := make([]byte, 2, 2+len(u)*2)
	binary.LittleEndian.PutUint16(out[0:2], uint16(len(u)*2))
	for _, c := range u {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

// encodePLPString encodes nvarchar(max) as PLP: an 8-byte total length, length-prefixed body chunks,
// then a 0-length terminator — carrying values of any size (a full report's text, not just 8000 bytes).
func encodePLPString(v any) []byte {
	if v == nil {
		return []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF} // PLP_NULL
	}
	u := utf16.Encode([]rune(fmt.Sprintf("%v", v)))
	data := make([]byte, len(u)*2)
	for i, c := range u {
		data[2*i] = byte(c)
		data[2*i+1] = byte(c >> 8)
	}
	out := make([]byte, 8, 8+len(data)+len(data)/(1<<20)*4+4)
	binary.LittleEndian.PutUint64(out[0:8], uint64(len(data))) // total length
	const chunk = 1 << 20
	for off := 0; off < len(data); off += chunk {
		end := off + chunk
		if end > len(data) {
			end = len(data)
		}
		var cl [4]byte
		binary.LittleEndian.PutUint32(cl[:], uint32(end-off))
		out = append(out, cl[:]...)
		out = append(out, data[off:end]...)
	}
	return append(out, 0, 0, 0, 0) // PLP terminator
}

func usVarchar(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 2, 2+len(u)*2)
	binary.LittleEndian.PutUint16(out[0:2], uint16(len(u)))
	for _, c := range u {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case sqlvalue.Decimal:
		return int64(x.Float64())
	case int64:
		return x
	case int:
		return int64(x)
	case int32:
		return int64(x)
	case bool:
		if x {
			return 1
		}
	}
	return 0
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case sqlvalue.Decimal:
		return x.Float64()
	case float64:
		return x
	case float32:
		return float64(x)
	case int64:
		return float64(x)
	}
	return 0
}

// fitTextColumns widens a sized text column to the longest of its values (a max past 4000 characters), because a client reads no more than the length it was told; the columns of the caller are not written.
func fitTextColumns(cols []catalog.Column, rows [][]any) []catalog.Column {
	var out []catalog.Column
	for i, c := range cols {
		if c.Type.Kind != types.String || c.Type.MaxLen <= 0 {
			continue
		}
		longest := 0
		for _, row := range rows {
			if s, ok := row[i].(string); ok {
				longest = max(longest, utf16Len(s))
			}
		}
		if longest <= c.Type.MaxLen {
			continue
		}
		if out == nil {
			out = append([]catalog.Column(nil), cols...)
		}
		out[i].Type.MaxLen = longest
		if longest > 4000 {
			out[i].Type.MaxLen = -1
		}
	}
	if out == nil {
		return cols
	}
	return out
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xFFFF {
			n++
		}
	}
	return n
}
