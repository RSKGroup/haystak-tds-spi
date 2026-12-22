// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/batch"
)

const procIDExecuteSQL = 10

// RPC procedure ids a request names instead of a procedure name.
const (
	ProcPrepare   = 11
	ProcExecute   = 12
	ProcPrepExec  = 13
	ProcUnprepare = 15
)

// specialProcs are the names of the procedure ids a request can send in place of a name.
var specialProcs = map[uint16]string{1: "sp_cursor", 2: "sp_cursoropen", 3: "sp_cursorprepare", 4: "sp_cursorexecute", 5: "sp_cursorprepexec", 6: "sp_cursorunprepare", 7: "sp_cursorfetch", 8: "sp_cursoroption", 9: "sp_cursorclose", 10: "sp_executesql", 11: "sp_prepare", 12: "sp_execute", 13: "sp_prepexec", 14: "sp_prepexecrpc", 15: "sp_unprepare"}

// RPCParam is one parameter of an RPC request: its name, its value (nil for NULL) and whether the client wants it back as an output.
type RPCParam struct {
	Name   string
	Value  any
	Output bool
}

// RPCCall is a decoded RPC request: the procedure it names, by id or by name, and its parameters; Err says why the parameters stop where they do.
type RPCCall struct {
	ProcID uint16
	Proc   string
	Params []RPCParam
	Err    string
}

// ParseRPC reads the first call of an RPC request; ok is false when the header does not read.
func ParseRPC(payload []byte) (call RPCCall, ok bool) {
	calls, ok := ParseRPCs(payload)
	if !ok {
		return call, false
	}
	return calls[0], true
}

// ParseRPCs reads every call of an RPC request: a driver sends the calls of a batch in one message, each after a flag byte (0x80 or 0xFF).
func ParseRPCs(payload []byte) (calls []RPCCall, ok bool) {
	body := payload
	if len(payload) >= 4 {
		total := int(binary.LittleEndian.Uint32(payload[0:4]))
		if total >= 4 && total <= len(payload) {
			body = payload[total:]
		}
	}
	r := &cur{b: body}
	for {
		call, ok := r.call()
		if !ok {
			return calls, len(calls) > 0
		}
		calls = append(calls, call)
		if call.Err != "" || r.remaining() == 0 {
			return calls, true
		}
		r.pos++ // the flag byte that comes before the next call
	}
}

func isBatchFlag(b byte) bool { return b == 0x80 || b == 0xFF }

// call reads one call: the procedure, the option flags and the parameters up to the end of the message or the flag of the next call.
func (c *cur) call() (call RPCCall, ok bool) {
	nameLen, ok := c.u16()
	if !ok {
		return call, false
	}
	if nameLen == 0xFFFF {
		pid, ok := c.u16()
		if !ok {
			return call, false
		}
		call.ProcID, call.Proc = pid, specialProcs[pid]
		if call.Proc == "" {
			call.Proc = fmt.Sprintf("procedure %d", pid)
		}
	} else {
		call.Proc = c.ucs2n(int(nameLen))
	}
	if call.Proc == "" {
		return call, false
	}
	if _, ok := c.u16(); !ok { // OptionFlags
		return call, false
	}
	for c.remaining() > 0 && !isBatchFlag(c.b[c.pos]) {
		p, why := c.param(len(call.Params) + 1)
		if why != "" {
			call.Err = why
			break
		}
		call.Params = append(call.Params, p)
	}
	return call, true
}

// DecodeRPC parses an RPC request and, for sp_executesql, returns the parameter-expanded SQL
// (values substituted as literals). Returns ok=false for any RPC form we don't expand.
func DecodeRPC(payload []byte) (string, bool) {
	call, ok := ParseRPC(payload)
	if !ok {
		return "", false
	}
	return call.SQL()
}

// SQL is the batch the engine runs for an sp_executesql call, with its values written into the statement, or for a call of a procedure by name the EXEC of it; ok is false for a call of neither kind.
func (c RPCCall) SQL() (string, bool) {
	if c.ProcID != 0 && c.ProcID != procIDExecuteSQL {
		return "", false
	}
	if c.ProcID == procIDExecuteSQL || strings.EqualFold(c.Proc, "sp_executesql") {
		if len(c.Params) == 0 {
			return "", false
		}
		stmt, _ := c.Params[0].Value.(string)
		if stmt == "" {
			return "", false
		}
		decls := ""
		var values []RPCParam
		if len(c.Params) >= 2 {
			decls, _ = c.Params[1].Value.(string)
			values = c.Params[2:]
		}
		return expandParams(stmt, decls, values), true
	}
	return rebuildExec(c.Proc, c.Params), true
}

// rebuildExec turns a named-proc RPC into the equivalent `EXEC proc args` batch for the engine.
func rebuildExec(proc string, params []RPCParam) string {
	var sb strings.Builder
	sb.WriteString("EXEC ")
	sb.WriteString(proc)
	for i, p := range params {
		if i == 0 {
			sb.WriteString(" ")
		} else {
			sb.WriteString(", ")
		}
		if p.Name != "" {
			sb.WriteString(p.Name)
			sb.WriteString(" = ")
		}
		sb.WriteString(sqlLiteral(p.Value))
	}
	return sb.String()
}

type cur struct {
	b   []byte
	pos int
}

func (c *cur) remaining() int { return len(c.b) - c.pos }

func (c *cur) byte() (byte, bool) {
	if c.pos >= len(c.b) {
		return 0, false
	}
	v := c.b[c.pos]
	c.pos++
	return v, true
}

func (c *cur) u16() (uint16, bool) {
	if c.pos+2 > len(c.b) {
		return 0, false
	}
	v := binary.LittleEndian.Uint16(c.b[c.pos:])
	c.pos += 2
	return v, true
}

func (c *cur) take(n int) ([]byte, bool) {
	if n < 0 || c.pos+n > len(c.b) {
		return nil, false
	}
	v := c.b[c.pos : c.pos+n]
	c.pos += n
	return v, true
}

func (c *cur) ucs2n(chars int) string {
	b, ok := c.take(chars * 2)
	if !ok {
		return ""
	}
	return ucs2(b)
}

// param reads one parameter, the nth of its request; a non-empty reason says why it cannot be read.
func (c *cur) param(n int) (RPCParam, string) {
	nlen, ok := c.byte()
	if !ok {
		return RPCParam{}, "the request ends inside a parameter"
	}
	name := c.ucs2n(int(nlen))
	status, ok := c.byte()
	if !ok {
		return RPCParam{}, "the request ends inside a parameter"
	}
	tok := byte(0)
	if c.pos < len(c.b) {
		tok = c.b[c.pos]
	}
	val, ok := c.typeValue()
	if !ok {
		return RPCParam{}, fmt.Sprintf("Parameter %d (\"%s\"): Data type 0x%02X is not supported or its value does not read.", n, name, tok)
	}
	return RPCParam{Name: name, Value: val, Output: status&1 != 0}, ""
}

// typeValue reads a TYPE_INFO + value, returning a Go value (nil for NULL).
func (c *cur) typeValue() (any, bool) {
	tok, ok := c.byte()
	if !ok {
		return nil, false
	}
	switch tok {
	case typeINTN:
		return c.varInt()
	case typeBITN:
		if _, ok := c.byte(); !ok {
			return nil, false
		}
		raw, ok := c.lenPrefixed1()
		if !ok {
			return nil, false
		}
		if raw == nil {
			return nil, true
		}
		return raw[0] != 0, true
	case typeFLTN:
		if _, ok := c.byte(); !ok {
			return nil, false
		}
		raw, ok := c.lenPrefixed1()
		if !ok {
			return nil, false
		}
		switch len(raw) {
		case 8:
			return math.Float64frombits(binary.LittleEndian.Uint64(raw)), true
		case 4:
			return float64(math.Float32frombits(binary.LittleEndian.Uint32(raw))), true
		}
		return nil, true
	case typeNVARCHAR, typeNCHAR:
		maxlen, ok := c.u16()
		if !ok {
			return nil, false
		}
		if _, ok := c.take(5); !ok { // collation
			return nil, false
		}
		if maxlen == 0xFFFF {
			return c.plpString()
		}
		vlen, ok := c.u16()
		if !ok {
			return nil, false
		}
		if vlen == 0xFFFF {
			return nil, true
		}
		raw, ok := c.take(int(vlen))
		if !ok {
			return nil, false
		}
		return ucs2(raw), true
	case typeNTEXT, typeTEXT:
		if _, ok := c.take(4); !ok { // LONGLEN declared max length
			return nil, false
		}
		if _, ok := c.take(5); !ok { // collation (TEXT and NTEXT both carry it)
			return nil, false
		}
		dlen, ok := c.u32()
		if !ok {
			return nil, false
		}
		if dlen == 0xFFFFFFFF { // NULL
			return nil, true
		}
		raw, ok := c.take(int(dlen))
		if !ok {
			return nil, false
		}
		if tok == typeNTEXT {
			return ucs2(raw), true
		}
		return string(raw), true
	}
	v, known, ok := c.moreValue(tok)
	return v, known && ok
}

func (c *cur) u32() (uint32, bool) {
	if c.pos+4 > len(c.b) {
		return 0, false
	}
	v := binary.LittleEndian.Uint32(c.b[c.pos:])
	c.pos += 4
	return v, true
}

func (c *cur) varInt() (any, bool) {
	if _, ok := c.byte(); !ok { // declared max len
		return nil, false
	}
	raw, ok := c.lenPrefixed1()
	if !ok {
		return nil, false
	}
	if raw == nil {
		return nil, true
	}
	if len(raw) == 1 {
		return int64(raw[0]), true // a one-byte integer is a tinyint, which has no sign
	}
	return leInt(raw), true
}

// lenPrefixed1 reads a 1-byte length then that many bytes; len 0 → nil (NULL).
func (c *cur) lenPrefixed1() ([]byte, bool) {
	n, ok := c.byte()
	if !ok {
		return nil, false
	}
	if n == 0 {
		return nil, true
	}
	return c.take(int(n))
}

func (c *cur) plpString() (any, bool) {
	hdr, ok := c.take(8)
	if !ok {
		return nil, false
	}
	if binary.LittleEndian.Uint64(hdr) == 0xFFFFFFFFFFFFFFFF { // PLP_NULL
		return nil, true
	}
	var buf []byte
	for {
		lb, ok := c.take(4)
		if !ok {
			return nil, false
		}
		n := binary.LittleEndian.Uint32(lb)
		if n == 0 {
			break
		}
		chunk, ok := c.take(int(n))
		if !ok {
			return nil, false
		}
		buf = append(buf, chunk...)
	}
	return ucs2(buf), true
}

func leInt(b []byte) int64 {
	var u uint64
	for i := len(b) - 1; i >= 0; i-- {
		u = u<<8 | uint64(b[i])
	}
	bits := len(b) * 8
	if bits < 64 && u&(1<<uint(bits-1)) != 0 {
		u |= ^uint64(0) << uint(bits)
	}
	return int64(u)
}

func expandParams(stmt, decls string, values []RPCParam) string {
	vars, _, _ := bindVars(decls, values)
	return batch.Substitute(typedSelectItems(stmt, decls), vars)
}

// typedSelectItems writes a date or time parameter that stands by itself as an item of a select list as the type it is declared, so the column the statement answers has that type and a driver reads a date and not a text; a parameter anywhere else, and every parameter of a statement that writes or calls, stays the plain value, which keeps a date in a WHERE a literal a backend can push.
func typedSelectItems(stmt, decls string) string {
	types := map[string]string{}
	for _, d := range declaredParams(decls) {
		if temporalType(d.typ) {
			types[strings.ToLower(strings.TrimPrefix(d.name, "@"))] = d.typ
		}
	}
	if len(types) == 0 || !batch.ReadsOnly(stmt) {
		return stmt
	}
	return batch.CastSelectItems(stmt, types)
}

// bindVars gives each value the declared parameter it is for, by its name or by its place; given is the names that got a value and extra says a value had no parameter to go to.
func bindVars(decls string, values []RPCParam) (vars map[string]string, given map[string]bool, extra bool) {
	names := declaredNames(decls)
	vars, given = map[string]string{}, map[string]bool{}
	for i, p := range values {
		key := p.Name
		if key == "" && i < len(names) {
			key = names[i]
		}
		if key == "" {
			extra = true
			continue
		}
		key = strings.ToLower(strings.TrimPrefix(key, "@"))
		vars[key] = sqlLiteral(p.Value)
		given[key] = true
	}
	return vars, given, extra
}

// BindParams writes values into stmt for the parameters decls declares; missing is the first declared parameter that has no value and no default, and extra says a value had no parameter to go to.
func BindParams(stmt, decls string, values []RPCParam) (sql, missing string, extra bool) {
	vars, given, extra := bindVars(decls, values)
	for _, d := range declaredParams(decls) {
		if !given[strings.ToLower(strings.TrimPrefix(d.name, "@"))] && !d.hasDefault {
			missing = d.name
			break
		}
	}
	return batch.Substitute(typedSelectItems(stmt, decls), vars), missing, extra
}

// NullValues is one NULL for each parameter decls declares, to read the columns of a statement before it has values.
func NullValues(decls string) []RPCParam {
	var out []RPCParam
	for _, n := range declaredNames(decls) {
		out = append(out, RPCParam{Name: n})
	}
	return out
}

type declParam struct {
	name       string
	typ        string // the type as the list writes it: datetime2(3)
	hasDefault bool
}

// temporalType is whether a declared type is one of the date and time types, which a text value does not carry.
func temporalType(typ string) bool {
	base, _, _ := strings.Cut(typ, "(")
	switch strings.ToLower(strings.TrimSpace(base)) {
	case "date", "time", "datetime", "smalldatetime", "datetime2", "datetimeoffset":
		return true
	}
	return false
}

// declaredParams reads the names of a parameter list such as "@a int, @b numeric(10,2) = 5", and which of them have a default.
func declaredParams(decls string) []declParam {
	var out []declParam
	depth, start := 0, 0
	add := func(part string) {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) > 0 && strings.HasPrefix(fields[0], "@") {
			out = append(out, declParam{name: fields[0], typ: declaredType(fields[1:]), hasDefault: strings.Contains(part, "=")})
		}
	}
	for i, r := range decls {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				add(decls[start:i])
				start = i + 1
			}
		}
	}
	add(decls[start:])
	return out
}

// declaredType is the type words of a parameter's declaration up to a default or OUTPUT: datetime2(3).
func declaredType(words []string) string {
	var typ []string
	for _, w := range words {
		if strings.HasPrefix(w, "=") || strings.EqualFold(w, "OUT") || strings.EqualFold(w, "OUTPUT") || strings.EqualFold(w, "READONLY") {
			break
		}
		if i := strings.IndexByte(w, '='); i > 0 {
			typ = append(typ, w[:i])
			break
		}
		typ = append(typ, w)
	}
	return strings.Join(typ, " ")
}

func declaredNames(decls string) []string {
	var names []string
	for _, d := range declaredParams(decls) {
		names = append(names, d.name)
	}
	return names
}

func sqlLiteral(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	case sqlLit:
		return string(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case bool:
		if x {
			return "1"
		}
		return "0"
	}
	return "NULL"
}

// RPCDiag explains why DecodeRPC declined a payload: proc, each param's name/type token, where it stopped.
func RPCDiag(payload []byte) string {
	body, hdr := payload, 0
	if len(payload) >= 4 {
		if total := int(binary.LittleEndian.Uint32(payload[0:4])); total >= 4 && total <= len(payload) {
			body, hdr = payload[total:], total
		}
	}
	r := &cur{b: body}
	var sb strings.Builder
	head := body
	if len(head) > 32 {
		head = head[:32]
	}
	fmt.Fprintf(&sb, "hdr=%d body=%d head=%x ", hdr, len(body), head)
	nameLen, ok := r.u16()
	if !ok {
		return sb.String() + "stop=nameLen"
	}
	if nameLen == 0xFFFF {
		pid, _ := r.u16()
		fmt.Fprintf(&sb, "procid=%d ", pid)
	} else {
		fmt.Fprintf(&sb, "procname=%q ", r.ucs2n(int(nameLen)))
	}
	if _, ok := r.u16(); !ok {
		return sb.String() + "stop=optflags"
	}
	for i := 0; r.remaining() > 0; i++ {
		nlen, ok := r.byte()
		if !ok {
			fmt.Fprintf(&sb, "stop=p%d-nlen", i)
			break
		}
		name := r.ucs2n(int(nlen))
		if _, ok := r.byte(); !ok {
			fmt.Fprintf(&sb, "stop=p%d-status", i)
			break
		}
		tok := byte(0)
		if r.pos < len(r.b) {
			tok = r.b[r.pos]
		}
		val, ok := r.typeValue()
		if !ok {
			fmt.Fprintf(&sb, "stop=p%d{name=%q tok=0x%02X}", i, name, tok)
			break
		}
		if s, isStr := val.(string); isStr {
			pre := s
			if len(pre) > 300 {
				pre = pre[:300]
			}
			fmt.Fprintf(&sb, "p%d{name=%q tok=0x%02X strlen=%d text=%q} ", i, name, tok, len(s), pre)
		} else {
			fmt.Fprintf(&sb, "p%d{name=%q tok=0x%02X val=%v} ", i, name, tok, val)
		}
	}
	return sb.String()
}
