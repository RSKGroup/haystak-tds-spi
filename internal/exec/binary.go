// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"bytes"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A binary and a varbinary are a []byte whose static type names them (types.Type.Name "binary" or "varbinary" on a Bytes, MaxLen the bytes, -1 for max); a hex literal is the varbinary of its bytes, so it reads as a number only where SQL Server converts it to one, right-aligned in the width of the number.

// binaryMax is the MaxLen of a varbinary(max).
const binaryMax = -1

const maxBinary = 8000

func isBytes(t types.Type) bool { return t.Kind == types.Bytes }

// binaryTypeName is "binary" for a fixed binary, "varbinary(max)" for a max one and "varbinary" for any other binary type.
func binaryTypeName(t types.Type) string {
	if strings.EqualFold(t.Name, "binary") {
		return "binary"
	}
	if t.MaxLen == binaryMax {
		return "varbinary(max)"
	}
	return "varbinary"
}

func binaryOf(name string, n int) types.Type {
	return types.Type{Kind: types.Bytes, Name: name, MaxLen: n}
}

// binaryLiteralType is the type of a hex literal: a varbinary of its bytes, of 1 for 0x.
func binaryLiteralType(b []byte) types.Type { return binaryOf("varbinary", max(len(b), 1)) }

// binaryWidth is the bytes a binary type holds at most: 8000 where its source gave no length, binaryMax for max.
func binaryWidth(t types.Type) int {
	switch {
	case t.MaxLen < 0:
		return binaryMax
	case t.MaxLen == 0:
		return maxBinary
	}
	return t.MaxLen
}

// binaryConcatType is the type of a + b for two binaries: a binary only when both are, as long as both together up to 8000 bytes, else max.
func binaryConcatType(a, b types.Type) types.Type {
	name := "varbinary"
	if binaryTypeName(a) == "binary" && binaryTypeName(b) == "binary" {
		name = "binary"
	}
	wa, wb := binaryWidth(a), binaryWidth(b)
	if wa < 0 || wb < 0 {
		return binaryOf(name, binaryMax)
	}
	return binaryOf(name, min(wa+wb, maxBinary))
}

// binaryBinaryType is the type of a op b where one side is a binary: the binary of both joined for a + of two, the type of a whole number beside one (the binary is read in its width), a bit under & | ^, a datetime under + and -, and for a + of a NULL with no type a binary one byte longer; false for any other pair, which is an error or has another rule.
func binaryBinaryType(op string, l, r *tds.ValueExpr, lt, rt types.Type) (types.Type, bool) {
	lb, rb := isBytes(lt), isBytes(rt)
	switch {
	case lb && rb:
		if op == "+" {
			return binaryConcatType(lt, rt), true
		}
		return types.Type{}, false
	case !lb && !rb:
		return types.Type{}, false
	}
	bt, other, oe := lt, rt, r
	if rb {
		bt, other, oe = rt, lt, l
	}
	switch {
	case isNullLiteral(oe):
		if op == "+" {
			if w := binaryWidth(bt); w >= 0 {
				return binaryOf("varbinary", min(w+1, maxBinary)), true
			}
			return binaryOf("varbinary", binaryMax), true
		}
	case wholeKind(other.Kind):
		return types.Type{Kind: other.Kind}, true
	case other.Kind == types.Bool && (op == "&" || op == "|" || op == "^"):
		return types.Type{Kind: types.Bool}, true
	case other.Kind == types.Time && legacyTime(timeTypeName(other)) && (op == "+" || op == "-"):
		return other, true
	}
	return types.Type{}, false
}

func wholeKind(k types.Kind) bool {
	switch k {
	case types.Int8, types.Int16, types.Int32, types.Int64:
		return true
	}
	return false
}

// binaryTail is the last n bytes of b as the unsigned number they spell, b read as if it had zero bytes in front.
func binaryTail(b []byte, n int) uint64 {
	if len(b) > n {
		b = b[len(b)-n:]
	}
	var u uint64
	for _, c := range b {
		u = u<<8 | uint64(c)
	}
	return u
}

// binaryWhole is a binary read as the whole number type of a class: its last bytes, as many as the type is wide, a tinyint unsigned and the others in two's complement.
func binaryWhole(b []byte, c wholeClass) int64 {
	switch c {
	case wcTiny:
		return int64(binaryTail(b, 1))
	case wcSmall:
		return int64(int16(binaryTail(b, 2)))
	case wcInt:
		return int64(int32(binaryTail(b, 4)))
	}
	return int64(binaryTail(b, 8))
}

// binaryBit is a binary read as a bit: its last byte is not 0.
func binaryBit(b []byte) bool { return len(b) > 0 && b[len(b)-1] != 0 }

// binaryMoneyUnits is a binary as units of 0.0001 of a money (its last 8 bytes) or a smallmoney (its last 4), in two's complement.
func binaryMoneyUnits(b []byte, small bool) *big.Int {
	if small {
		return big.NewInt(int64(int32(binaryTail(b, 4))))
	}
	return big.NewInt(int64(binaryTail(b, 8)))
}

// binaryCompare orders two binaries by their bytes, the shorter read with zero bytes after it.
func binaryCompare(a, b []byte) int {
	n := min(len(a), len(b))
	if c := bytes.Compare(a[:n], b[:n]); c != 0 {
		return c
	}
	for _, x := range a[n:] {
		if x != 0 {
			return 1
		}
	}
	for _, x := range b[n:] {
		if x != 0 {
			return -1
		}
	}
	return 0
}

// cmpBinary orders a binary against the value beside it as SQL Server converts one to the other: a binary against a binary by its padded bytes, against a whole number as that number (an int where the number fits one, else a bigint), against a bit as a bit and against a text as the text its bytes spell; handled is false when neither side is a binary, and ok false for a pair SQL Server refuses or this does not read.
func cmpBinary(a, b any) (c int, ok, handled bool) {
	ab, aok := a.([]byte)
	bb, bok := b.([]byte)
	switch {
	case aok && bok:
		return binaryCompare(ab, bb), true, true
	case aok:
		c, ok = cmpBinaryWith(ab, b)
		return c, ok, true
	case bok:
		c, ok = cmpBinaryWith(bb, a)
		return -c, ok, true
	}
	return 0, false, false
}

// binaryWholeOperands reads a binary beside a whole-number operand as that operand's own type, a smallint from 2 bytes and a bigint from 8 with zero bytes in front, where the values alone tell only an int from a bigint; any other pair is returned as it was.
func binaryWholeOperands(env *Env, p *tds.Predicate, l, r any) (any, any) {
	var rt types.Type
	switch x := p.Value.(type) {
	case *tds.ValueExpr:
		rt = env.wholeSide(x, "")
	case tds.ColRef:
		rt = env.wholeSide(nil, x.Name)
	default:
		rt = rightTypeOf(env, p)
	}
	return binaryWholeBy(l, r, env.wholeSide(p.LeftExpr, p.Column), rt)
}

// wholeSide is the type of one side of a comparison with a binary; SQL Server reads a tinyint or a smallint that is a constant as an int.
func (e *Env) wholeSide(ve *tds.ValueExpr, col string) types.Type {
	t := e.predType(ve, col)
	if (t.Kind == types.Int16 || t.Kind == types.Int8) && ve != nil && isConst(ve) {
		t.Kind = types.Int32
	}
	return t
}

// binaryWholeBy is binaryWholeOperands for two values and the types they were evaluated from.
func binaryWholeBy(l, r any, lt, rt types.Type) (any, any) {
	lb, lBin := l.([]byte)
	rb, rBin := r.([]byte)
	switch {
	case lBin && !rBin:
		if class, ok := classOfKind(rt.Kind); ok {
			return binaryWhole(lb, class), r
		}
	case rBin && !lBin:
		if class, ok := classOfKind(lt.Kind); ok {
			return l, binaryWhole(rb, class)
		}
	}
	return l, r
}

// binaryWholeList reads the binaries of an IN list beside a whole-number operand as that operand's own type.
func binaryWholeList(env *Env, p *tds.Predicate, v any, list []any) []any {
	class, ok := classOfKind(env.wholeSide(p.LeftExpr, p.Column).Kind)
	if !ok {
		return list
	}
	var out []any
	for i, item := range list {
		b, isBin := item.([]byte)
		if !isBin {
			continue
		}
		if out == nil {
			out = slices.Clone(list)
		}
		out[i] = binaryWhole(b, class)
	}
	if out == nil {
		return list
	}
	return out
}

func cmpBinaryWith(b []byte, other any) (int, bool) {
	switch o := other.(type) {
	case int64:
		class := wcInt
		if o < math.MinInt32 || o > math.MaxInt32 {
			class = wcBig
		}
		return cmpInt(binaryWhole(b, class), o), true
	case int:
		return cmpBinaryWith(b, int64(o))
	case bool:
		return cmpBool(binaryBit(b), o), true
	case string:
		return fold.Compare(binaryText(b, false), o), true
	}
	return 0, false
}

// binaryText is the text a binary spells: a varchar of one character a byte in the code page 1252, an nvarchar of one character for each two bytes, the last byte of an odd count with a zero after it.
func binaryText(b []byte, national bool) string {
	if !national {
		var sb strings.Builder
		for _, c := range b {
			s, _ := sqlvalue.Char(int64(c))
			sb.WriteString(s)
		}
		return sb.String()
	}
	units := make([]rune, 0, (len(b)+1)/2)
	for i := 0; i < len(b); i += 2 {
		u := rune(b[i])
		if i+1 < len(b) {
			u |= rune(b[i+1]) << 8
		}
		units = append(units, u)
	}
	return string(units)
}

// textBinary is the bytes a text is stored as: one byte a character in the code page 1252 for a varchar (a character it has no byte for is a ?), two bytes in little-endian for each UTF-16 unit of an nvarchar.
func textBinary(s string, national bool) []byte {
	if national {
		out := make([]byte, 0, len(s)*2)
		for _, u := range utf16.Encode([]rune(s)) {
			out = append(out, byte(u), byte(u>>8))
		}
		return out
	}
	out := make([]byte, 0, len(s))
	for _, r := range s {
		out = append(out, codePage1252Byte(r))
	}
	return out
}

var cp1252Bytes = func() map[rune]byte {
	m := map[rune]byte{}
	for c := int64(128); c < 160; c++ {
		s, _ := sqlvalue.Char(c)
		for _, r := range s {
			m[r] = byte(c)
		}
	}
	return m
}()

func codePage1252Byte(r rune) byte {
	switch {
	case r < 128 || (r >= 160 && r < 256):
		return byte(r)
	}
	if b, ok := cp1252Bytes[r]; ok {
		return b
	}
	return '?'
}

// binaryClash is the error SQL Server raises from the types of a binary and the operand beside it, before any row is read; nil where the operands are not such a pair or the engine cannot tell the type of the other one.
func binaryClash(ve *tds.ValueExpr, env *Env) error {
	if ve.Kind == tds.ValFunc {
		return binaryFuncClash(ve, env)
	}
	if ve.Kind != tds.ValBinary || ve.Left == nil || ve.Right == nil || !binaryOp(ve.Op) {
		return nil
	}
	lt, rt := env.typeOf(ve.Left), env.typeOf(ve.Right)
	lb, rb := isBytes(lt), isBytes(rt)
	if !lb && !rb {
		return nil
	}
	binLeft, bt, side, st := lb, lt, ve.Right, rt
	if !lb {
		bt, side, st = rt, ve.Left, lt
	}
	fam, name, ok := partnerFamily(side, st, env)
	if !ok {
		return nil
	}
	return partnerError(ve.Op, binLeft, binaryTypeName(bt), fam, name)
}

func binaryOp(op string) bool {
	switch op {
	case "+", "-", "*", "/", "%", "&", "|", "^":
		return true
	}
	return false
}

type family int

const (
	famWhole family = iota + 1
	famBit
	famNumeric
	famFloat
	famMoney
	famText
	famDatetime
	famOther
	famBinary
	famNull
)

// partnerFamily is the kind of operand that stands beside a binary and its name in SQL Server's messages, from the type of a literal, a column or a cast, which the engine can be sure of; false for any other expression.
func partnerFamily(ve *tds.ValueExpr, t types.Type, env *Env) (family, string, bool) {
	if isNullLiteral(ve) {
		return famNull, "NULL", true
	}
	switch ve.Kind {
	case tds.ValLit, tds.ValCol, tds.ValCast:
	default:
		return 0, "", false
	}
	switch {
	case isBytes(t):
		return famBinary, binaryTypeName(t), true
	case wholeKind(t.Kind):
		return famWhole, "", true
	case t.Kind == types.Bool:
		return famBit, "bit", true
	case moneyName(t) != "":
		return famMoney, moneyName(t), true
	case t.Kind == types.Decimal:
		if ve.Kind == tds.ValLit || namesNumeric(ve) {
			return famNumeric, "numeric", true
		}
		return famNumeric, "decimal", true
	case t.Kind == types.Float64:
		if n := floatOperandName(ve, env); n != "" {
			return famFloat, n, true
		}
		return famFloat, "float", true
	case t.Kind == types.UUID, ve.Kind == tds.ValCast && strings.EqualFold(ve.Cast, "UNIQUEIDENTIFIER"):
		return famOther, "uniqueidentifier", true
	case t.Kind == types.String:
		return famText, textOperandName(ve, env), true
	case t.Kind == types.Time:
		name, _ := temporalType(ve, env)
		switch name {
		case "datetime":
			return famDatetime, name, true
		case "date", "time", "datetime2", "datetimeoffset":
			return famOther, name, true
		}
	}
	return 0, "", false
}

// textOperandName is the SQL type of a text operand: the type its cast or column names, else a varchar, or an nvarchar for a national text.
func textOperandName(ve *tds.ValueExpr, env *Env) string {
	if n, ok := plainOperandName(ve, env); ok && n != "bit" && n != "uniqueidentifier" && !strings.Contains(n, "binary") {
		return n
	}
	if env.nationalOf(ve) {
		return "nvarchar"
	}
	return "varchar"
}

func binaryVerb(op string) string {
	switch op {
	case "+":
		return "add"
	case "-":
		return "subtract"
	case "*":
		return "multiply"
	case "/":
		return "divide"
	case "%":
		return "modulo"
	}
	return "'" + op + "'"
}

// partnerError is the error of a op b where one side is a binary of type bname and the other of a family and name: nil where SQL Server answers.
func partnerError(op string, binLeft bool, bname string, fam family, name string) error {
	left, right := bname, name
	if !binLeft {
		left, right = name, bname
	}
	clash := &sqlError{402, "The data types " + left + " and " + right + " are incompatible in the " + binaryVerb(op) + " operator."}
	invalid := &sqlError{8117, "Operand data type " + left + " is invalid for " + binaryVerb(op) + " operator."}
	arith := op == "+" || op == "-" || op == "*" || op == "/"
	product := op == "*" || op == "/"
	switch fam {
	case famWhole, famMoney:
		if fam == famMoney && !arith {
			return clash
		}
		return nil
	case famBit:
		switch {
		case op == "&" || op == "|" || op == "^":
			return nil
		case product:
			return invalid
		}
		return clash
	case famNumeric:
		if arith {
			return &sqlError{8114, "Error converting data type varbinary to numeric."}
		}
		return clash
	case famFloat:
		if arith {
			return &sqlError{206, "Operand type clash: varbinary is incompatible with " + name}
		}
		return clash
	case famDatetime:
		switch {
		case op == "+" || op == "-":
			return nil
		case product:
			return invalid
		}
		return clash
	case famBinary:
		switch {
		case op == "+":
			return nil
		case product:
			return invalid
		}
		return clash
	case famNull:
		if op == "+" {
			return nil
		}
		return clash
	}
	if product {
		return invalid
	}
	return clash
}

// binaryArithmetic is a op b where one value is a binary: a + of two joins them, a whole number beside one reads it in its own width and answers in that type, a bit beside one is a bit under & | ^, a datetime beside one is moved by it, and any other pair is the error SQL Server raises; ok is false where neither value is a binary, and a NULL beside a binary is NULL.
func binaryArithmetic(ve *tds.ValueExpr, l, r any, env *Env) (any, bool, error) {
	lb, lok := l.([]byte)
	rb, rok := r.([]byte)
	if !lok && !rok {
		return nil, false, nil
	}
	if !binaryOp(ve.Op) {
		return nil, false, nil
	}
	if l == nil || r == nil {
		return nil, true, nil
	}
	if lok && rok {
		if err := partnerError(ve.Op, true, binaryTypeName(env.typeOf(ve.Left)), famBinary, binaryTypeName(env.typeOf(ve.Right))); err != nil {
			return nil, true, err
		}
		return append(append(make([]byte, 0, len(lb)+len(rb)), lb...), rb...), true, nil
	}
	bin, other, side, binLeft := lb, r, ve.Right, true
	if !lok {
		bin, other, side, binLeft = rb, l, ve.Left, false
	}
	bname := binaryTypeName(env.typeOf(ve.Left))
	if !binLeft {
		bname = binaryTypeName(env.typeOf(ve.Right))
	}
	fail := func(fam family, name string) (any, bool, error) {
		return nil, true, partnerError(ve.Op, binLeft, bname, fam, name)
	}
	switch o := other.(type) {
	case int64:
		return binaryWholeOp(ve.Op, bin, binLeft, o, env.classOf(side))
	case bool:
		if err := partnerError(ve.Op, binLeft, bname, famBit, "bit"); err != nil {
			return nil, true, err
		}
		a, b := binaryBit(bin), o
		if !binLeft {
			a, b = b, a
		}
		switch ve.Op {
		case "&":
			return a && b, true, nil
		case "|":
			return a || b, true, nil
		}
		return a != b, true, nil
	case sqlvalue.Decimal:
		name := "decimal"
		if side.Kind == tds.ValLit {
			name = "numeric"
		}
		return fail(famNumeric, name)
	case float64:
		name := floatOperandName(side, env)
		if name == "" {
			name = "float"
		}
		return fail(famFloat, name)
	case string:
		if env.typeOf(side).Kind == types.UUID {
			return fail(famOther, "uniqueidentifier")
		}
		return fail(famText, textOperandName(side, env))
	case time.Time:
		name, _ := temporalType(side, env)
		if name != "datetime" && name != "smalldatetime" {
			return fail(famOther, name)
		}
		if err := partnerError(ve.Op, binLeft, bname, famDatetime, name); err != nil {
			return nil, true, err
		}
		if name == "smalldatetime" {
			out, err := binarySmalldatetimeOp(ve.Op, bin, binLeft, o)
			return out, true, err
		}
		out, err := binaryDatetimeOp(ve.Op, bin, binLeft, o)
		return out, true, err
	}
	return nil, false, nil
}

// binaryWholeOp is a op b for a binary and a whole number of the class its type has: the binary is read in that width, and the answer is in that type, 8115 where it does not fit.
func binaryWholeOp(op string, bin []byte, binLeft bool, n int64, class wholeClass) (any, bool, error) {
	a, b := binaryWhole(bin, class), n
	if !binLeft {
		a, b = b, a
	}
	switch op {
	case "&":
		return a & b, true, nil
	case "|":
		return a | b, true, nil
	case "^":
		return a ^ b, true, nil
	}
	out, err := wholeOp(op, a, b)
	if err != nil {
		return nil, true, err
	}
	if bounds := wholeBounds[class]; out < bounds[0] || out > bounds[1] || (op == "%" && b == -1 && a == bounds[0]) {
		return nil, true, overflowOf(class)
	}
	return out, true, nil
}

const datetimeTicksPerDay = 86400 * 300

// binaryDatetimeDays is a binary read as a datetime, in days: its last 8 bytes, the first 4 the days since 1900-01-01 and the last 4 the 1/300 s of the day; error 210 where the ticks pass a day or the days leave the years 1753 to 9999.
func binaryDatetimeDays(b []byte) (days int64, ticks int64, err error) {
	days = int64(int32(binaryTail(b, 8) >> 32))
	ticks = int64(binaryTail(b, 4))
	if ticks >= datetimeTicksPerDay || days < -53690 || days > 2958463 {
		return 0, 0, errBinaryDatetime
	}
	return days, ticks, nil
}

var errBinaryDatetime error = &sqlError{210, "Conversion failed when converting datetime from binary/varbinary string."}

// binaryDatetimeOp is a datetime moved by a binary under + and -: the binary read as a datetime counts its days and ticks; the datetime taken from the binary is the date of the binary's own days.
func binaryDatetimeOp(op string, bin []byte, binLeft bool, t time.Time) (any, error) {
	days, ticks, err := binaryDatetimeDays(bin)
	if err != nil {
		return nil, err
	}
	n := float64(days) + float64(ticks)/datetimeTicksPerDay
	var out time.Time
	switch {
	case op == "+":
		out, err = sqlvalue.AddDays(t, n)
	case !binLeft:
		out, err = sqlvalue.AddDays(t, -n)
	default:
		sinceDays, sinceTicks := datetimeParts(t)
		since := float64(sinceDays) + float64(sinceTicks)/datetimeTicksPerDay
		out, err = sqlvalue.AddDays(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC), n-since)
	}
	if err != nil {
		return nil, overflowExpression("datetime")
	}
	return out, nil
}

// binarySmalldatetimeOp is a smalldatetime moved by a binary under + and -: the binary read as a smalldatetime counts its days and minutes; error 8115 where the answer leaves 1900-01-01 to 2079-06-06.
func binarySmalldatetimeOp(op string, bin []byte, binLeft bool, t time.Time) (any, error) {
	u := binaryTail(bin, 4)
	days, minutes := int64(u>>16), int64(u&0xFFFF)
	if minutes >= 1440 {
		return nil, errBinaryDatetime
	}
	step := time.Duration(days)*24*time.Hour + time.Duration(minutes)*time.Minute
	base := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	var out time.Time
	switch {
	case op == "+":
		out = t.Add(step)
	case !binLeft:
		out = t.Add(-step)
	default:
		out = base.Add(step - t.Sub(base))
	}
	if out.Before(base) || out.After(time.Date(2079, 6, 6, 23, 59, 0, 0, time.UTC)) {
		return nil, overflowExpression("smalldatetime")
	}
	return out, nil
}

// binarySubstring is SUBSTRING of a binary: the bytes from start (1 is the first) for length, cut to what there is; a length below 0 is error 536.
func binarySubstring(b []byte, start, length int64) ([]byte, error) {
	if length < 0 {
		return nil, &sqlError{536, "Invalid length parameter passed to the substring function."}
	}
	from, to := start, start+length
	if from < 1 {
		from = 1
	}
	if to > int64(len(b))+1 {
		to = int64(len(b)) + 1
	}
	if to <= from {
		return []byte{}, nil
	}
	return append([]byte(nil), b[from-1:to-1]...), nil
}

// binaryTextArgError is error 8116 for a binary in a place SQL Server takes no binary: the first argument of STRING_ESCAPE and the second of PATINDEX.
func binaryTextArgError(fn string, i int, t types.Type) error {
	if (fn == "STRING_ESCAPE" && i == 0) || (fn == "PATINDEX" && i == 1) {
		return &sqlError{8116, "Argument data type " + binaryTypeName(t) + " is invalid for argument " + strconv.Itoa(i+1) + " of " + strings.ToLower(fn) + " function."}
	}
	return nil
}

// binaryFunc is SUBSTRING of a binary, which answers the bytes, NULLIF with a binary beside it, and DATALENGTH, the bytes a value of its type takes; ok is false for any other call. The arguments are already evaluated.
func binaryFunc(ve *tds.ValueExpr, args []any, env *Env) (any, bool, error) {
	if ve.Func == "DATALENGTH" && len(args) == 1 && len(ve.Args) == 1 {
		return dataLength(ve.Args[0], args[0], env), true, nil
	}
	if ve.Func == "NULLIF" && len(args) == 2 {
		if args[0] == nil || args[1] == nil {
			return args[0], true, nil
		}
		_, aBin := args[0].([]byte)
		_, bBin := args[1].([]byte)
		if !aBin && !bBin {
			return nil, false, nil
		}
		a, b := args[0], args[1]
		if len(ve.Args) == 2 {
			a, b = binaryWholeBy(a, b, env.wholeSide(ve.Args[0], ""), env.wholeSide(ve.Args[1], ""))
			a, b = binaryNationalValues(a, b, isNationalType(env.typeOf(ve.Args[0])), isNationalType(env.typeOf(ve.Args[1])))
		}
		if c, ok := compareCS(a, b, false, false); ok && c == 0 {
			return nil, true, nil
		}
		return args[0], true, nil
	}
	if ve.Func != "SUBSTRING" || len(args) != 3 {
		return nil, false, nil
	}
	b, isBin := args[0].([]byte)
	if !isBin {
		return nil, false, nil
	}
	start, sok := toInt(args[1])
	length, lok := toInt(args[2])
	if args[1] == nil || args[2] == nil || !sok || !lok {
		return nil, true, nil
	}
	out, err := binarySubstring(b, start, length)
	return out, true, err
}

// binarySubstringType is the type of SUBSTRING of a binary: a varbinary as long as the length asked for when that is a literal and shorter than the binary, at least 1, else as long as the binary.
func binarySubstringType(at types.Type, length *tds.ValueExpr) types.Type {
	w := binaryWidth(at)
	if w < 0 {
		return binaryOf("varbinary", binaryMax)
	}
	if n, ok := literalValue(length); ok && n >= 0 {
		w = min(w, int(n))
	}
	return binaryOf("varbinary", max(w, 1))
}

// binaryUnionType is the type two binaries are joined in, by a UNION, a VALUES or a CASE: a binary only when both are, as long as the longer.
func binaryUnionType(a, b types.Type) types.Type {
	name := "varbinary"
	if binaryTypeName(a) == "binary" && binaryTypeName(b) == "binary" {
		name = "binary"
	}
	wa, wb := binaryWidth(a), binaryWidth(b)
	if wa < 0 || wb < 0 {
		return binaryOf(name, binaryMax)
	}
	return binaryOf(name, max(wa, wb))
}

// binaryValuesType is the type of a column of a VALUES constructor whose first value that is not NULL is a binary: a varbinary as long as the longest of them.
func binaryValuesType(data [][]any, i int) types.Type {
	n := 1
	for _, r := range data {
		if i < len(r) {
			if b, ok := r[i].([]byte); ok {
				n = max(n, len(b))
			}
		}
	}
	return binaryOf("varbinary", n)
}

// binaryChosen is the value a CASE, COALESCE or ISNULL of a binary type answers: a binary as it is, a whole number as the bytes of its type, cut or padded to the type.
func binaryChosen(v any, typ types.Type, branch *tds.ValueExpr, env *Env) any {
	switch x := v.(type) {
	case []byte:
		return fitLeft(x, typ)
	case int64:
		class := wcInt
		if branch != nil {
			class = env.classOf(branch)
		}
		return fitRight(wholeBytes(x, class), typ)
	}
	return v
}

// binaryUnion is the type of column j of the arms of a set operation when every arm gives a binary there: the longest of them.
func binaryUnion(armCols [][]catalog.Column, j int) (types.Type, bool) {
	var out types.Type
	for a, cols := range armCols {
		if j >= len(cols) || !isBytes(cols[j].Type) {
			return types.Type{}, false
		}
		if a == 0 {
			out = cols[j].Type
		} else {
			out = binaryUnionType(out, cols[j].Type)
		}
	}
	return out, true
}

// dataLength is DATALENGTH: the bytes a value takes in its type, a whole number by the width of its type, a decimal by its precision, a text by its code page or two for each UTF-16 unit, a time by its type and scale; NULL for NULL.
func dataLength(arg *tds.ValueExpr, v any, env *Env) any {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		return int64(len(x))
	case bool:
		return int64(1)
	case int64:
		switch env.classOf(arg) {
		case wcTiny:
			return int64(1)
		case wcSmall:
			return int64(2)
		case wcInt:
			return int64(4)
		}
		return int64(8)
	case float64:
		if floatOperandName(arg, env) == "real" {
			return int64(4)
		}
		return int64(8)
	case sqlvalue.Decimal:
		switch moneyName(env.typeOf(arg)) {
		case "money":
			return int64(8)
		case "smallmoney":
			return int64(4)
		}
		return int64(1 + max(4, (len(new(big.Int).Abs(x.Unscaled()).Bytes())+3)/4*4))
	case time.Time:
		name, scale := temporalType(arg, env)
		return timeBytes(name, scale)
	case string:
		if uuidOperandOf(env, arg, "") {
			return int64(16)
		}
		return int64(len(textBinary(x, env.nationalOf(arg))))
	}
	return nil
}

// timeBytes is the bytes of a time type: a datetime 8, a smalldatetime 4, a date 3, and for a time its scale decides 3, 4 or 5, a datetime2 3 more and a datetimeoffset 2 more than that.
func timeBytes(name string, scale int) int64 {
	base := int64(5)
	switch {
	case scale <= 2:
		base = 3
	case scale <= 4:
		base = 4
	}
	switch name {
	case "datetime":
		return 8
	case "smalldatetime":
		return 4
	case "date":
		return 3
	case "time":
		return base
	case "datetimeoffset":
		return base + 5
	}
	return base + 3
}

// floatFuncs are the functions that read a number as a float and so refuse a binary with error 206 naming it and a float.
var floatFuncs = map[string]bool{
	"ABS": true, "CEILING": true, "FLOOR": true, "SIGN": true, "SQRT": true, "SQUARE": true, "POWER": true, "LOG": true, "LOG10": true,
	"EXP": true, "SIN": true, "COS": true, "TAN": true, "COT": true, "ASIN": true, "ACOS": true, "ATAN": true, "ATN2": true,
	"DEGREES": true, "RADIANS": true,
}

// wholeArgFuncs are the arguments (by position) of a function that SQL Server will not read from a binary, which are error 8116 for it.
var wholeArgFuncs = map[string][]int{
	"ROUND": {1, 2}, "STR": {1, 2}, "SUBSTRING": {1, 2}, "STUFF": {1, 2}, "FORMAT": {0, 1}, "DATEADD": {1}, "CHARINDEX": {2},
}

// binaryFuncClash is the error SQL Server raises at compile for a binary where a function takes none: a number the function reads as a float is 206, an argument it takes no binary for is 8116, and a text searched for in a binary's place is 257.
func binaryFuncClash(ve *tds.ValueExpr, env *Env) error {
	fn := ve.Func
	bin := func(i int) (types.Type, bool) {
		if i >= len(ve.Args) {
			return types.Type{}, false
		}
		t := env.typeOf(ve.Args[i])
		return t, isBytes(t)
	}
	for i := range ve.Args {
		t, ok := bin(i)
		if !ok {
			continue
		}
		if slices.Contains(wholeArgFuncs[fn], i) {
			return &sqlError{8116, "Argument data type " + binaryTypeName(t) + " is invalid for argument " + strconv.Itoa(i+1) + " of " + strings.ToLower(fn) + " function."}
		}
		if floatFuncs[fn] || ((fn == "ROUND" || fn == "STR") && i == 0) {
			return &sqlError{206, "Operand type clash: " + binaryTypeName(t) + " is incompatible with float"}
		}
	}
	if fn == "CHARINDEX" && len(ve.Args) >= 2 {
		if t, ok := bin(0); ok {
			if fam, name, ok := partnerFamily(ve.Args[1], env.typeOf(ve.Args[1]), env); ok && fam == famText {
				return &sqlError{257, "Implicit conversion from data type " + name + " to " + binaryTypeName(t) + " is not allowed. Use the CONVERT function to run this query."}
			}
		}
	}
	return nil
}

func compareVerb(op tds.Op) string {
	switch op {
	case tds.OpEq:
		return "equal to"
	case tds.OpNe:
		return "not equal to"
	case tds.OpLt:
		return "less than"
	case tds.OpLe:
		return "less than or equal to"
	case tds.OpGt:
		return "greater than"
	case tds.OpGe:
		return "greater than or equal to"
	}
	return ""
}

// binaryPredClash is the error SQL Server raises from a comparison of a binary with a decimal (8114), a float (206) or a date or time other than a datetime (402), which no value of either could avoid; nil for any other pair, which this reads by the values.
func binaryPredClash(p *tds.Predicate, env *Env) error {
	verb := compareVerb(p.Op)
	right, ok := p.Value.(*tds.ValueExpr)
	if verb == "" || !ok {
		return nil
	}
	left := p.LeftExpr
	if left == nil {
		if p.Column == "" {
			return nil
		}
		left = &tds.ValueExpr{Kind: tds.ValCol, Col: p.Column}
	}
	lt, rt := env.typeOf(left), env.typeOf(right)
	lb, rb := isBytes(lt), isBytes(rt)
	if lb == rb {
		return nil
	}
	bt, side, st := lt, right, rt
	if rb {
		bt, side, st = rt, left, lt
	}
	fam, name, ok := partnerFamily(side, st, env)
	if !ok {
		return nil
	}
	bname := binaryTypeName(bt)
	switch fam {
	case famNumeric:
		return &sqlError{8114, "Error converting data type " + bname + " to numeric."}
	case famFloat:
		return &sqlError{206, "Operand type clash: " + bname + " is incompatible with " + name}
	case famOther:
		if name != "uniqueidentifier" {
			l, r := bname, name
			if rb {
				l, r = name, bname
			}
			return &sqlError{402, "The data types " + l + " and " + r + " are incompatible in the " + verb + " operator."}
		}
	}
	return nil
}
