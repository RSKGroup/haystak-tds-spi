// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"fmt"
	"strings"
	"testing"
)

func leBytes(n uint64, size int) []byte {
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(n >> (8 * i))
	}
	return b
}

func join(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// oneParam is the request sp_executesql would carry for one parameter of the given type and value bytes: the statement, an empty declaration list and the parameter.
func oneParam(status byte, typ, val []byte) []byte {
	b := join([]byte{0xFF, 0xFF, 0x0A, 0, 0, 0}, bNVarParam("", "select @p"), bNVarParam("", ""))
	b = append(b, 0, status)
	b = append(b, typ...)
	b = append(b, val...)
	return append([]byte{4, 0, 0, 0}, b...)
}

// The value of each parameter type a driver writes is read as the literal the engine takes, NULL as nil, and a type the server does not read is an error that names the parameter.
func TestParameterValuesOfEveryTypeAreRead(t *testing.T) {
	coll := []byte{0x09, 0x04, 0xD0, 0x00, 0x34}
	plp := func(chunks ...[]byte) []byte {
		out := leBytes(0xFFFFFFFFFFFFFFFE, 8)
		for _, c := range chunks {
			out = append(out, leBytes(uint64(len(c)), 4)...)
			out = append(out, c...)
		}
		return append(out, 0, 0, 0, 0)
	}
	for _, k := range []struct {
		name string
		typ  []byte
		val  []byte
		want string
	}{
		{"tinyint is unsigned", []byte{0x26, 1}, []byte{1, 255}, "int64:255"},
		{"smallint is signed", []byte{0x26, 2}, join([]byte{2}, leBytes(0xFFFF, 2)), "int64:-1"},
		{"int NULL", []byte{0x26, 4}, []byte{0}, "<nil>:<nil>"},
		{"bit NULL", []byte{0x68, 1}, []byte{0}, "<nil>:<nil>"},
		{"real", []byte{0x6D, 4}, join([]byte{4}, leBytes(0x3FC00000, 4)), "float64:1.5"},
		{"fixed tinyint", []byte{0x30}, []byte{200}, "int64:200"},
		{"fixed int", []byte{0x38}, leBytes(0xFFFFFFFE, 4), "int64:-2"},
		{"fixed bit", []byte{0x32}, []byte{1}, "bool:true"},
		{"fixed float", []byte{0x3E}, leBytes(0x4004000000000000, 8), "float64:2.5"},
		{"negative decimal", []byte{0x6A, 5, 9, 3}, join([]byte{5, 0}, leBytes(12345, 4)), "wire.sqlLit:-12.345"},
		{"decimal below one", []byte{0x6C, 5, 9, 3}, join([]byte{5, 1}, leBytes(7, 4)), "wire.sqlLit:0.007"},
		{"decimal of scale 0", []byte{0x6C, 5, 9, 0}, join([]byte{5, 1}, leBytes(5, 4)), "wire.sqlLit:5"},
		{"decimal NULL", []byte{0x6C, 17, 38, 2}, []byte{0}, "<nil>:<nil>"},
		{"smallmoney", []byte{0x6E, 4}, join([]byte{4}, leBytes(0xFFFFFFFF, 4)), "wire.sqlLit:-0.0001"},
		{"money", []byte{0x6E, 8}, join([]byte{8}, leBytes(0, 4), leBytes(125000, 4)), "wire.sqlLit:12.5000"},
		{"negative money", []byte{0x6E, 8}, join([]byte{8}, leBytes(0xFFFFFFFF, 4), leBytes(0xFFFFFFFF-124999, 4)), "wire.sqlLit:-12.5000"},
		{"smalldatetime", []byte{0x6F, 4}, join([]byte{4}, leBytes(1, 2), leBytes(61, 2)), "wire.sqlLit:'1900-01-02T01:01:00'"},
		{"datetime", []byte{0x6F, 8}, join([]byte{8}, leBytes(0, 4), leBytes(300*3661+150, 4)), "wire.sqlLit:'1900-01-01T01:01:01.500'"},
		{"datetime NULL", []byte{0x6F, 8}, []byte{0}, "<nil>:<nil>"},
		{"time of scale 0", []byte{0x29, 0}, join([]byte{3}, leBytes(36672, 3)), "wire.sqlLit:'10:11:12'"},
		{"time of scale 3 loses the zeros after its last digit", []byte{0x29, 3}, join([]byte{4}, leBytes(36672*1000+120, 4)), "wire.sqlLit:'10:11:12.12'"},
		{"time of scale 3 with no fraction", []byte{0x29, 3}, join([]byte{4}, leBytes(36672*1000, 4)), "wire.sqlLit:'10:11:12'"},
		{"datetime2 of scale 7 with a fraction of zeros", []byte{0x2A, 7}, join([]byte{8}, leBytes(36672*10000000, 5), leBytes(739000, 3)), "wire.sqlLit:'2024-04-25T10:11:12'"},
		{"time of scale 7", []byte{0x29, 7}, join([]byte{5}, leBytes(36672*10000000+1, 5)), "wire.sqlLit:'10:11:12.0000001'"},
		{"date NULL", []byte{0x28}, []byte{0}, "<nil>:<nil>"},
		{"datetimeoffset west of UTC", []byte{0x2B, 0}, join([]byte{8}, leBytes(36672, 3), leBytes(739000, 3), leBytes(0xFFFF-299, 2)), "wire.sqlLit:'2024-04-25T05:11:12-05:00'"},
		{"datetimeoffset east of UTC", []byte{0x2B, 3}, join([]byte{9}, leBytes(36672*1000+5, 4), leBytes(739000, 3), leBytes(330, 2)), "wire.sqlLit:'2024-04-25T15:41:12.005+05:30'"},
		{"guid NULL", []byte{0x24, 16}, []byte{0}, "<nil>:<nil>"},
		{"binary of 3 bytes", []byte{0xAD, 8, 0}, join(leBytes(3, 2), []byte{0, 0xAB, 0xFF}), "wire.sqlLit:0x00ABFF"},
		{"binary NULL", []byte{0xA5, 8, 0}, []byte{0xFF, 0xFF}, "<nil>:<nil>"},
		{"binary max in chunks", []byte{0xA5, 0xFF, 0xFF}, plp([]byte{1, 2}, []byte{3}), "wire.sqlLit:0x010203"},
		{"binary max NULL", []byte{0xA5, 0xFF, 0xFF}, leBytes(0xFFFFFFFFFFFFFFFF, 8), "<nil>:<nil>"},
		{"varchar as UTF-8", join([]byte{0xA7, 20, 0}, coll), join(leBytes(3, 2), []byte("a\xc3\xa9")), "string:aé"},
		{"varchar of a code page", join([]byte{0xA7, 20, 0}, coll), join(leBytes(2, 2), []byte{'a', 0xE9}), "string:aé"},
		{"varchar max in chunks", join([]byte{0xA7, 0xFF, 0xFF}, coll), plp([]byte("ab"), []byte("c")), "string:abc"},
		{"char", join([]byte{0xAF, 4, 0}, coll), join(leBytes(2, 2), []byte("hi")), "string:hi"},
		{"nchar", join([]byte{0xEF, 8, 0}, coll), join(leBytes(4, 2), []byte{'h', 0, 'i', 0}), "string:hi"},
		{"nvarchar max in chunks", join([]byte{0xE7, 0xFF, 0xFF}, coll), plp([]byte{'h', 0}, []byte{'i', 0}), "string:hi"},
		{"image", []byte{0x22, 4, 0, 0, 0}, join(leBytes(2, 4), []byte{9, 8}), "wire.sqlLit:0x0908"},
		{"image NULL", []byte{0x22, 4, 0, 0, 0}, leBytes(0xFFFFFFFF, 4), "<nil>:<nil>"},
		{"xml", []byte{0xF1, 0}, plp([]byte{'<', 0, 'a', 0, '/', 0, '>', 0}), "string:<a/>"},
	} {
		call, ok := ParseRPC(oneParam(0, k.typ, k.val))
		if !ok || call.Err != "" || len(call.Params) != 3 {
			t.Errorf("%s: ok %v err %q params %d", k.name, ok, call.Err, len(call.Params))
			continue
		}
		if got := fmt.Sprintf("%T:%v", call.Params[2].Value, call.Params[2].Value); got != k.want {
			t.Errorf("%s: got %s, want %s", k.name, got, k.want)
		}
	}
}

func TestAParameterTheServerCannotReadIsAnErrorThatNamesIt(t *testing.T) {
	for _, k := range []struct {
		name     string
		typ, val []byte
		want     string
	}{
		{"sql_variant", []byte{0x62, 8, 0, 0, 0}, []byte{1}, `Parameter 3 (""): Data type 0x62 is not supported`},
		{"a guid of the wrong width", []byte{0x24, 16}, join([]byte{3}, []byte{1, 2, 3}), `Parameter 3 (""): Data type 0x24`},
		{"a value cut short", []byte{0x26, 4}, []byte{4, 1}, `Parameter 3 (""): Data type 0x26`},
		{"xml that names a schema", []byte{0xF1, 1}, join(leBytes(0xFFFFFFFFFFFFFFFE, 8), leBytes(2, 4), []byte{'a', 0}, leBytes(0, 4)), `Parameter 3 (""): Data type 0xF1`},
	} {
		call, ok := ParseRPC(oneParam(0, k.typ, k.val))
		if !ok || !strings.HasPrefix(call.Err, k.want) {
			t.Errorf("%s: ok %v err %q, want it to start %q", k.name, ok, call.Err, k.want)
		}
		if len(call.Params) != 2 {
			t.Errorf("%s: the parameters before it are %d, want 2", k.name, len(call.Params))
		}
	}
}

func TestAnOutputParameterAndTheNamesOfTheSpecialProcedures(t *testing.T) {
	call, _ := ParseRPC(oneParam(1, []byte{0x26, 4}, []byte{0}))
	if !call.Params[2].Output || call.Params[0].Output {
		t.Errorf("output flags: %v %v", call.Params[0].Output, call.Params[2].Output)
	}
	for id, want := range map[byte]string{2: "sp_cursoropen", 9: "sp_cursorclose", 11: "sp_prepare", 12: "sp_execute", 13: "sp_prepexec", 15: "sp_unprepare", 99: "procedure 99"} {
		call, ok := ParseRPC([]byte{4, 0, 0, 0, 0xFF, 0xFF, id, 0, 0, 0})
		if !ok || call.Proc != want || call.ProcID != uint16(id) {
			t.Errorf("proc %d: %q (%v)", id, call.Proc, ok)
		}
	}
	if _, ok := ParseRPC([]byte{4, 0, 0, 0, 0, 0, 0, 0}); ok {
		t.Error("a request with no procedure was read")
	}
}

// BindParams binds a value to the parameter its name or its place gives, says which declared parameter has no value (a default makes a value optional) and whether a value had no parameter; a decimal's brackets do not split the declaration.
func TestBindParamsFindsWhatIsMissingAndWhatIsExtra(t *testing.T) {
	for _, k := range []struct {
		name, stmt, decls string
		values            []RPCParam
		want, missing     string
		extra             bool
	}{
		{"by place", "select @a, @b", "@a int, @b int", []RPCParam{{Value: int64(1)}, {Value: int64(2)}}, "select 1, 2", "", false},
		{"by name, out of order", "select @a, @b", "@a int, @b int", []RPCParam{{Name: "@b", Value: int64(2)}, {Name: "@a", Value: int64(1)}}, "select 1, 2", "", false},
		{"a value left out", "select @a, @b", "@a int, @b int", []RPCParam{{Value: int64(1)}}, "select 1, @b", "@b", false},
		{"a default makes a value optional", "select @a, @b", "@a int, @b int = 5", []RPCParam{{Value: int64(1)}}, "select 1, @b", "", false},
		{"one value too many", "select @a", "@a int", []RPCParam{{Value: int64(1)}, {Value: int64(2)}}, "select 1", "", true},
		{"a decimal's brackets", "select @a, @b", "@a numeric(4,2), @b int", []RPCParam{{Value: sqlLit("1.50")}, {Value: int64(2)}}, "select 1.50, 2", "", false},
		{"no parameters", "select 1", "", nil, "select 1", "", false},
	} {
		got, missing, extra := BindParams(k.stmt, k.decls, k.values)
		if got != k.want || missing != k.missing || extra != k.extra {
			t.Errorf("%s: got %q missing %q extra %v; want %q %q %v", k.name, got, missing, extra, k.want, k.missing, k.extra)
		}
	}
	if n := NullValues("@a int, @b numeric(4,2)"); len(n) != 2 || n[1].Name != "@b" || n[0].Value != nil {
		t.Errorf("NullValues: %v", n)
	}
}

// The tokens that end a call of a procedure are the bytes SQL Server sends (the capture of sp_prepexec: RETURNSTATUS 0, RETURNVALUE of ordinal 0 with the handle as an int output, DONEPROC of command 224).
func TestTheTokensThatEndACallOfAProcedure(t *testing.T) {
	h := int32(7)
	for _, k := range []struct{ name, got, want string }{
		{"return status", fmt.Sprintf("%x", ReturnStatus(0)), "7900000000"},
		{"return status of an error", fmt.Sprintf("%x", ReturnStatus(8180)), "79f41f0000"},
		{"the handle", fmt.Sprintf("%x", ReturnIntValue("", &h)), "ac00000001000000000000260404" + "07000000"},
		{"a NULL handle", fmt.Sprintf("%x", ReturnIntValue("", nil)), "ac000000010000000000002604" + "00"},
		{"done of the call", fmt.Sprintf("%x", DoneProc(0)), "fe0000e0000000000000000000"},
		{"done of the call with an error", fmt.Sprintf("%x", DoneProc(2)), "fe0200e0000000000000000000"},
		{"a call of a batch that goes on", fmt.Sprintf("%x", InRPCBatch(DoneProc(0))), "fe8100e0000000000000000000"},
		{"a call that fails in a batch", fmt.Sprintf("%x", InRPCBatch(DoneProc(2))), "fe8300e0000000000000000000"},
		{"a DONE made a DONEINPROC", fmt.Sprintf("%x", EndInProc(DoneRows(3, 0, true))), "ff110000000300000000000000"},
	} {
		if k.got != k.want {
			t.Errorf("%s\n got %s\nwant %s", k.name, k.got, k.want)
		}
	}
}
