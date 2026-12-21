// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"encoding/binary"
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
)

func ucs2Bytes(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

// rpcParam is one parameter as a driver writes it: its name, the status byte (1 for an output), the type and the value.
func rpcParam(name string, status byte, typ, val []byte) []byte {
	b := append([]byte{byte(len(utf16.Encode([]rune(name))))}, ucs2Bytes(name)...)
	b = append(b, status)
	b = append(b, typ...)
	return append(b, val...)
}

func pInt(name string, v int32) []byte {
	return rpcParam(name, 0, []byte{0x26, 4}, binary.LittleEndian.AppendUint32([]byte{4}, uint32(v)))
}

func pIntNull(name string, out bool) []byte {
	status := byte(0)
	if out {
		status = 1
	}
	return rpcParam(name, status, []byte{0x26, 4}, []byte{0})
}

func pNVar(name, v string) []byte {
	u := ucs2Bytes(v)
	return rpcParam(name, 0, []byte{0xE7, 0x40, 0x1F, 0x09, 0x04, 0xD0, 0x00, 0x34}, append(binary.LittleEndian.AppendUint16(nil, uint16(len(u))), u...))
}

func pNVarNull(name string) []byte {
	return rpcParam(name, 0, []byte{0xE7, 0x40, 0x1F, 0x09, 0x04, 0xD0, 0x00, 0x34}, []byte{0xFF, 0xFF})
}

// rpcByID is the request that calls a procedure by its id (11 sp_prepare, 12 sp_execute, 13 sp_prepexec, 15 sp_unprepare).
func rpcByID(id uint16, params ...[]byte) []byte {
	b := []byte{4, 0, 0, 0, 0xFF, 0xFF, byte(id), byte(id >> 8), 0, 0}
	for _, p := range params {
		b = append(b, p...)
	}
	return b
}

func sendRPC(t *testing.T, c net.Conn, id uint16, reset bool, params ...[]byte) []string {
	t.Helper()
	return procTokens(t, sendMessage(t, c, wire.PacketRPC, rpcByID(id, params...), reset))
}

// procTokens names the tokens of the answer to a call of a procedure: the columns, the rows, the DONEs with their status, the errors with number, state and procedure, the return status and the returned handle.
func procTokens(t *testing.T, p []byte) []string {
	t.Helper()
	var out, cols []string
	var kinds []byte
	bv := func(at int) (string, int) {
		n := int(p[at])
		return string(utf16.Decode(u16s(p[at+1 : at+1+2*n]))), at + 1 + 2*n
	}
	for len(p) > 0 {
		switch p[0] {
		case 0xE3:
			p = p[3+int(binary.LittleEndian.Uint16(p[1:3])):]
		case 0xAB:
			out = append(out, "INFO")
			p = p[3+int(binary.LittleEndian.Uint16(p[1:3])):]
		case 0xAA:
			n := int(binary.LittleEndian.Uint16(p[1:3]))
			body := p[3 : 3+n]
			ml := int(binary.LittleEndian.Uint16(body[6:8]))
			at := 8 + 2*ml
			_, at2 := bvAt(body, at)
			proc, _ := bvAt(body, at2)
			out = append(out, fmt.Sprintf("ERROR %d state %d proc %q: %s", binary.LittleEndian.Uint32(body[0:4]), body[4], proc, string(utf16.Decode(u16s(body[8:8+2*ml])))))
			p = p[3+n:]
		case 0x81:
			n := int(binary.LittleEndian.Uint16(p[1:3]))
			at := 3
			cols, kinds = nil, nil
			for i := 0; i < n; i++ {
				at += 6
				kind := p[at]
				kinds = append(kinds, kind)
				at++
				switch kind {
				case 0x26, 0x68, 0x6D, 0x24, 0x6E, 0x6F, 0x29, 0x2A, 0x2B:
					at++
				case 0xE7:
					at += 7
				case 0xA5:
					at += 2
				case 0x6A, 0x6C:
					at += 3
				case 0x28, 0x30, 0x32, 0x34, 0x38, 0x7F:
				default:
					t.Fatalf("column type %#x in the answer", kind)
				}
				var name string
				name, at = bv(at)
				cols = append(cols, name)
			}
			out = append(out, "COLMETADATA "+strings.Join(cols, ","))
			p = p[at:]
		case 0xD1:
			at := 1
			var vals []string
			for _, kind := range kinds {
				switch kind {
				case 0x26:
					n := int(p[at])
					var v int64
					for i := n - 1; i >= 0; i-- {
						v = v<<8 | int64(p[at+1+i])
					}
					if n == 0 {
						vals = append(vals, "NULL")
					} else {
						vals = append(vals, fmt.Sprint(v))
					}
					at += 1 + n
				case 0x30, 0x32, 0x34, 0x38, 0x7F:
					var v int64
					for i := fixedWidthOfType[kind] - 1; i >= 0; i-- {
						v = v<<8 | int64(p[at+i])
					}
					vals = append(vals, fmt.Sprint(v))
					at += fixedWidthOfType[kind]
				case 0xE7:
					n := int(binary.LittleEndian.Uint16(p[at:]))
					if n == 0xFFFF {
						vals = append(vals, "NULL")
						at += 2
						break
					}
					vals = append(vals, string(utf16.Decode(u16s(p[at+2:at+2+n]))))
					at += 2 + n
				default:
					t.Fatalf("row value of type %#x in the answer", kind)
				}
			}
			out = append(out, "ROW "+strings.Join(vals, ","))
			p = p[at:]
		case 0xFD, 0xFE, 0xFF:
			name := map[byte]string{0xFD: "DONE", 0xFE: "DONEPROC", 0xFF: "DONEINPROC"}[p[0]]
			out = append(out, fmt.Sprintf("%s %#04x rows %d", name, binary.LittleEndian.Uint16(p[1:3]), binary.LittleEndian.Uint64(p[5:13])))
			p = p[13:]
		case 0x79:
			out = append(out, fmt.Sprintf("RETURNSTATUS %d", int32(binary.LittleEndian.Uint32(p[1:5]))))
			p = p[5:]
		case 0xAC:
			name, at := bv(3)
			at += 1 + 4 + 2 + 2 // the status, the user type, the flags, the type and its width
			v := "NULL"
			if p[at] == 4 {
				v = fmt.Sprint(int32(binary.LittleEndian.Uint32(p[at+1:])))
				at += 5
			} else {
				at++
			}
			out = append(out, fmt.Sprintf("RETURNVALUE %q %s", name, v))
			p = p[at:]
		default:
			t.Fatalf("token %#x in the answer", p[0])
		}
	}
	return out
}

func u16s(b []byte) []uint16 {
	out := make([]uint16, len(b)/2)
	for i := range out {
		out[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return out
}

func bvAt(b []byte, at int) (string, int) {
	n := int(b[at])
	return string(utf16.Decode(u16s(b[at+1 : at+1+2*n]))), at + 1 + 2*n
}

func prepSession(t *testing.T) net.Conn {
	t.Helper()
	c := signIn(t, startGateway(t), "ada", "pw")
	t.Cleanup(func() { c.Close() })
	for _, sql := range []string{"CREATE TABLE #t (id int, nm varchar(10))", "INSERT #t VALUES (1, 'ann'), (2, 'bob'), (3, 'cy')"} {
		if n, _ := answerOf(t, c, sql, false); n != 0 {
			t.Fatalf("%s answered Msg %d", sql, n)
		}
	}
	return c
}

func check(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s\n got %q\nwant %q", what, got, want)
	}
}

// A statement a driver sends with values by sp_prepexec runs with them bound and the handle comes back as the output parameter; a later sp_execute of the handle runs it again with new values, and sp_unprepare ends it. The tokens are the ones a capture of SQL Server 2022 shows (1: DONEINPROC with the rows, RETURNSTATUS, RETURNVALUE, DONEPROC), and before the fix every one of these calls answered an empty success.
func TestAPreparedStatementRunsWithItsValuesAndTheHandleComesBack(t *testing.T) {
	c := prepSession(t)
	check(t, "sp_prepexec", sendRPC(t, c, 13, false, pIntNull("", true), pNVar("", "@P1 int"), pNVar("", "select id, nm from #t where id = @P1"), pInt("", 2)),
		[]string{"COLMETADATA id,nm", "ROW 2,bob", "DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", `RETURNVALUE "" 1`, "DONEPROC 0x0000 rows 0"})
	check(t, "sp_execute", sendRPC(t, c, 12, false, pInt("", 1), pInt("", 3)),
		[]string{"COLMETADATA id,nm", "ROW 3,cy", "DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", "DONEPROC 0x0000 rows 0"})
	check(t, "sp_execute with a value that matches nothing", sendRPC(t, c, 12, false, pInt("", 1), pInt("", 9)),
		[]string{"COLMETADATA id,nm", "DONEINPROC 0x0011 rows 0", "RETURNSTATUS 0", "DONEPROC 0x0000 rows 0"})
	check(t, "sp_unprepare", sendRPC(t, c, 15, false, pInt("", 1)), []string{"RETURNSTATUS 0", "DONEPROC 0x0000 rows 0"})
	check(t, "sp_execute of the handle that is gone", sendRPC(t, c, 12, false, pInt("", 1), pInt("", 3)),
		[]string{`ERROR 8179 state 4 proc "sp_execute": Could not find prepared statement with handle 1.`, "RETURNSTATUS 8179", "DONEPROC 0x0002 rows 0"})
	check(t, "sp_unprepare of the handle that is gone", sendRPC(t, c, 15, false, pInt("", 1)),
		[]string{`ERROR 8179 state 8 proc "sp_unprepare": Could not find prepared statement with handle 1.`, "RETURNSTATUS 8179", "DONEPROC 0x0002 rows 0"})
}

// A string value and a name given with the value are bound as SQL Server binds them: a value goes to the parameter its name says, whatever its place, and a statement without a result answers its count.
func TestAPreparedStatementBindsValuesByNameAndRunsAWrite(t *testing.T) {
	c := prepSession(t)
	check(t, "sp_prepexec by name", sendRPC(t, c, 13, false, pIntNull("", true), pNVar("", "@a int, @b nvarchar(10)"), pNVar("", "select id from #t where nm = @b and id > @a"), pNVar("@b", "cy"), pInt("@a", 1)),
		[]string{"COLMETADATA id", "ROW 3", "DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", `RETURNVALUE "" 1`, "DONEPROC 0x0000 rows 0"})
	check(t, "sp_prepare of a write", sendRPC(t, c, 11, false, pIntNull("", true), pNVar("", "@a int, @b nvarchar(10)"), pNVar("", "insert #t values (@a, @b)"), pInt("", 0)),
		[]string{"RETURNSTATUS 0", `RETURNVALUE "" 2`, "DONEPROC 0x0000 rows 0"})
	if _, v := answerOf(t, c, "SELECT COUNT(*) FROM #t", false); v != 3 {
		t.Fatalf("sp_prepare ran the statement: %d rows", v)
	}
	check(t, "sp_execute of the write", sendRPC(t, c, 12, false, pInt("", 2), pInt("", 4), pNVar("", "di")),
		[]string{"DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", "DONEPROC 0x0000 rows 0"})
	if _, v := answerOf(t, c, "SELECT COUNT(*) FROM #t", false); v != 4 {
		t.Fatalf("sp_execute left %d rows, want 4", v)
	}
	check(t, "sp_execute by name, values in the other order", sendRPC(t, c, 12, false, pInt("", 2), pNVar("@b", "ed"), pInt("@a", 5)),
		[]string{"DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", "DONEPROC 0x0000 rows 0"})
	if _, v := answerOf(t, c, "SELECT COUNT(*) FROM #t WHERE id = 5 AND nm = 'ed'", false); v != 1 {
		t.Fatalf("the value of @a went to @b")
	}
}

// A call that passes the handle it holds prepares again in its place: the old handle is gone and the new one is the next number, as on SQL Server (a capture of ODBC Driver 18 sends each sp_prepexec with the handle of the one before).
func TestAPrepareThatPassesAHandleItHoldsReplacesIt(t *testing.T) {
	c := prepSession(t)
	stmt := func(h int32) []string {
		return sendRPC(t, c, 13, false, pInt("", h), pNVar("", "@P1 int"), pNVar("", "select id from #t where id = @P1"), pInt("", 1))
	}
	check(t, "first", stmt(0), []string{"COLMETADATA id", "ROW 1", "DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", `RETURNVALUE "" 1`, "DONEPROC 0x0000 rows 0"})
	check(t, "again with the handle it holds", stmt(1), []string{"COLMETADATA id", "ROW 1", "DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", `RETURNVALUE "" 2`, "DONEPROC 0x0000 rows 0"})
	check(t, "the old handle", sendRPC(t, c, 12, false, pInt("", 1), pInt("", 1)),
		[]string{`ERROR 8179 state 4 proc "sp_execute": Could not find prepared statement with handle 1.`, "RETURNSTATUS 8179", "DONEPROC 0x0002 rows 0"})
	check(t, "the new handle", sendRPC(t, c, 12, false, pInt("", 2), pInt("", 1)),
		[]string{"COLMETADATA id", "ROW 1", "DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", "DONEPROC 0x0000 rows 0"})
}

// sp_prepare with the metadata option answers the columns of the statement and no row, and the statement is not run.
func TestAPrepareWithTheMetadataOptionAnswersTheColumnsAndNoRow(t *testing.T) {
	c := prepSession(t)
	check(t, "options 1", sendRPC(t, c, 11, false, pIntNull("", true), pNVar("", "@P1 int"), pNVar("", "select id, nm from #t where id = @P1"), pInt("", 1)),
		[]string{"COLMETADATA id,nm", "DONEINPROC 0x0011 rows 0", "RETURNSTATUS 0", `RETURNVALUE "" 1`, "DONEPROC 0x0000 rows 0"})
	check(t, "the format only setting is off again", sendRPC(t, c, 12, false, pInt("", 1), pInt("", 1)),
		[]string{"COLMETADATA id,nm", "ROW 1,ann", "DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", "DONEPROC 0x0000 rows 0"})
	if _, v := answerOf(t, c, "SELECT COUNT(*) FROM #t", false); v != 3 {
		t.Fatalf("a batch after it reads %d rows, want 3", v)
	}
}

// The errors of a prepared call are the ones SQL Server answers, with its numbers, states and texts: a missing value (8178), too many values (8144), a missing statement (214), the parameters of the call left out (201) and a statement that does not compile (its error, then 8180 and no handle).
func TestAPreparedCallThatFailsAnswersWhatSQLServerAnswers(t *testing.T) {
	c := prepSession(t)
	missing := "ERROR 8178 state 1 proc \"\": The parameterized query '(@p int)select @p as x' expects the parameter '@p', which was not supplied."
	check(t, "a value left out", sendRPC(t, c, 13, false, pIntNull("", true), pNVar("", "@p int"), pNVar("", "select @p as x")),
		[]string{missing, "RETURNSTATUS 8178", `RETURNVALUE "" NULL`, "DONEPROC 0x0002 rows 0"})
	check(t, "sp_execute with a value left out", append(sendRPC(t, c, 11, false, pIntNull("", true), pNVar("", "@p int"), pNVar("", "select @p as x"), pInt("", 0)), sendRPC(t, c, 12, false, pInt("", 1))...),
		[]string{"RETURNSTATUS 0", `RETURNVALUE "" 1`, "DONEPROC 0x0000 rows 0", missing, "RETURNSTATUS 8178", "DONEPROC 0x0002 rows 0"})
	check(t, "sp_execute with too many values", sendRPC(t, c, 12, false, pInt("", 1), pInt("", 1), pInt("", 2)),
		[]string{"ERROR 8144 state 2 proc \"\": Procedure or function  has too many arguments specified.", "RETURNSTATUS 8144", "DONEPROC 0x0002 rows 0"})
	check(t, "no statement", sendRPC(t, c, 13, false, pIntNull("", true), pNVar("", "@p int"), pNVarNull(""), pInt("", 1)),
		[]string{`ERROR 214 state 2 proc "sp_prepexec": Procedure expects parameter '@statement' of type 'ntext/nchar/nvarchar'.`, "RETURNSTATUS 214", "DONEPROC 0x0002 rows 0"})
	check(t, "sp_prepexec without its params", sendRPC(t, c, 13, false, pIntNull("", true)),
		[]string{`ERROR 201 state 11 proc "sp_prepexec": Procedure or function 'sp_prepexec' expects parameter '@params', which was not supplied.`, "RETURNSTATUS 201", "DONEPROC 0x0002 rows 0"})
	check(t, "sp_execute without a handle", sendRPC(t, c, 12, false),
		[]string{`ERROR 201 state 12 proc "sp_execute": Procedure or function 'sp_execute' expects parameter '@handle', which was not supplied.`, "RETURNSTATUS 201", "DONEPROC 0x0002 rows 0"})
	check(t, "sp_unprepare without a handle", sendRPC(t, c, 15, false),
		[]string{`ERROR 201 state 13 proc "sp_unprepare": Procedure or function 'sp_unprepare/sp_cursorunprepare' expects parameter '@handle', which was not supplied.`, "RETURNSTATUS 201", "DONEPROC 0x0002 rows 0"})
	check(t, "a table that is not there", sendRPC(t, c, 13, false, pIntNull("", true), pNVar("", "@p int"), pNVar("", "select id from nosuch where id = @p"), pInt("", 1)),
		[]string{`ERROR 208 state 1 proc "": Invalid object name 'nosuch'.`, `ERROR 8180 state 1 proc "sp_prepexec": Statement(s) could not be prepared.`, "RETURNSTATUS 8180", `RETURNVALUE "" NULL`, "DONEPROC 0x0002 rows 0"})
}

// A statement that fails as it runs still has its handle (SQL Server answers the error, then the return status of the error and the handle).
func TestAPreparedStatementThatFailsWhileRunningKeepsItsHandle(t *testing.T) {
	c := prepSession(t)
	got := sendRPC(t, c, 13, false, pIntNull("", true), pNVar("", "@p int"), pNVar("", "select id / @p from #t"), pInt("", 0))
	check(t, "the error", got, []string{`ERROR 8134 state 1 proc "": Divide by zero error encountered.`, "DONEINPROC 0x0003 rows 0", "RETURNSTATUS 8134", `RETURNVALUE "" 1`, "DONEPROC 0x0000 rows 0"})
	check(t, "the handle holds", sendRPC(t, c, 12, false, pInt("", 1), pInt("", 1)),
		[]string{"COLMETADATA ", "ROW 1", "ROW 2", "ROW 3", "DONEINPROC 0x0011 rows 3", "RETURNSTATUS 0", "DONEPROC 0x0000 rows 0"})
}

// An RPC the server cannot run is answered with an error and the connection goes on: a cursor call (sp_cursoropen), a procedure id that is none, a request that does not read, and a parameter of a type the server does not read. Before the fix each answered an empty success, which a client reads as no rows.
func TestAnRPCTheServerCannotRunIsAnError(t *testing.T) {
	c := prepSession(t)
	for _, k := range []struct {
		what string
		body []byte
		want string
	}{
		{"sp_cursoropen", rpcByID(2, pNVar("", "select 1")), "ERROR 0 state 1 proc \"\": The remote procedure call sp_cursoropen is not supported by this server."},
		{"an id that is none", rpcByID(99), "ERROR 0 state 1 proc \"\": The remote procedure call procedure 99 is not supported by this server."},
		{"a request that does not read", []byte{0x01, 0x00}, "ERROR 0 state 1 proc \"\": The incoming tabular data stream (TDS) remote procedure call (RPC) protocol stream is incorrect."},
		{"a sql_variant value of sp_executesql", rpcByID(10, pNVar("", "select @p"), pNVar("", "@p sql_variant"), rpcParam("@p", 0, []byte{0x62, 8}, []byte{1, 2, 3})), "ERROR 0 state 1 proc \"\": Parameter 3 (\"@p\"): Data type 0x62 is not supported or its value does not read."},
		{"a sql_variant value", rpcByID(13, pIntNull("", true), pNVar("", ""), pNVar("", "select @p"), rpcParam("@p", 0, []byte{0x62, 8}, []byte{1, 2, 3})), "ERROR 0 state 1 proc \"\": Parameter 4 (\"@p\"): Data type 0x62 is not supported or its value does not read."},
	} {
		check(t, k.what, procTokens(t, sendMessage(t, c, wire.PacketRPC, k.body, false)), []string{k.want, "RETURNSTATUS 1", "DONEPROC 0x0002 rows 0"})
	}
	if _, v := answerOf(t, c, "SELECT COUNT(*) FROM #t", false); v != 3 {
		t.Errorf("the connection did not go on after the errors: %d rows", v)
	}
}

// rpcBatch is the message a driver sends for a batch of calls: the headers once, then each call after a flag byte (JDBC writes 0xFF, others 0x80).
func rpcBatch(flag byte, calls ...[]byte) []byte {
	b := rpcByID(0)[:4]
	for i, c := range calls {
		if i > 0 {
			b = append(b, flag)
		}
		b = append(b, c...)
	}
	return b
}

func callByID(id uint16, params ...[]byte) []byte { return rpcByID(id, params...)[4:] }

// The calls a driver sends in one message (JDBC's executeBatch of a prepared statement) are each run, in order, and each answered as a call of a procedure, every one but the last with the bit that says another follows. A call that fails does not stop the ones after it.
func TestTheCallsOfOneMessageAreRunInOrderAndEachAnswered(t *testing.T) {
	ins := func(h int32, id int32, name string) []byte {
		return callByID(13, pInt("", h), pNVar("", "@a int, @b nvarchar(10)"), pNVar("", "insert #t values (@a, @b)"), pInt("", id), pNVar("", name))
	}
	for _, flag := range []byte{0xFF, 0x80} {
		c := prepSession(t)
		got := procTokens(t, sendMessage(t, c, wire.PacketRPC, rpcBatch(flag, ins(0, 10, "x"), ins(0, 11, "y"), ins(0, 12, "z")), false))
		check(t, fmt.Sprintf("three inserts, flag %#x", flag), got, []string{
			"DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", `RETURNVALUE "" 1`, "DONEPROC 0x0081 rows 0",
			"DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", `RETURNVALUE "" 2`, "DONEPROC 0x0081 rows 0",
			"DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", `RETURNVALUE "" 3`, "DONEPROC 0x0000 rows 0"})
		if _, v := answerOf(t, c, "SELECT COUNT(*) FROM #t", false); v != 6 {
			t.Errorf("the three inserts left %d rows, want 6", v)
		}
	}
	c := prepSession(t)
	msg := rpcBatch(0xFF,
		callByID(10, pNVar("", "insert #t values (@a, 'e')"), pNVar("", "@a int"), pInt("", 20)),
		callByID(12, pInt("", 99)),
		callByID(10, pNVar("", "select count(*) as n from #t"), pNVar("", "")))
	check(t, "a call that fails between two that run", procTokens(t, sendMessage(t, c, wire.PacketRPC, msg, false)), []string{
		"DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", "DONEPROC 0x0081 rows 0",
		`ERROR 8179 state 4 proc "sp_execute": Could not find prepared statement with handle 99.`, "RETURNSTATUS 8179", "DONEPROC 0x0083 rows 0",
		"COLMETADATA n", "ROW 4", "DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", "DONEPROC 0x0000 rows 0"})
	if n, _ := answerOf(t, c, "CREATE TABLE nocons (a int)", false); n != 0 {
		t.Fatalf("CREATE TABLE answered Msg %d", n)
	}
	msg = rpcBatch(0xFF,
		callByID(10, pNVar("", "set nocount on"), pNVar("", "")),
		callByID(10, pNVar("", "raiserror('m', 10, 1)"), pNVar("", "")),
		callByName("sp_helpconstraint", pNVar("@objname", "nocons")),
		callByID(10, pNVar("", "select 1 as one"), pNVar("", "")))
	check(t, "a call with no result, a message, a call that ends in messages and a result", procTokens(t, sendMessage(t, c, wire.PacketRPC, msg, false)), []string{
		"RETURNSTATUS 0", "DONEPROC 0x0081 rows 0",
		"INFO", "DONEINPROC 0x0001 rows 0", "RETURNSTATUS 0", "DONEPROC 0x0081 rows 0",
		"COLMETADATA Object Name", "ROW nocons", "DONEINPROC 0x0001 rows 1", "INFO", "INFO", "INFO", "INFO", "RETURNSTATUS 0", "DONEPROC 0x0081 rows 0",
		"COLMETADATA one", "ROW 1", "DONEINPROC 0x0001 rows 1", "RETURNSTATUS 0", "DONEPROC 0x0000 rows 0"})
}

// callByName is the call of a procedure by its name.
func callByName(name string, params ...[]byte) []byte {
	b := binary.LittleEndian.AppendUint16(nil, uint16(len(utf16.Encode([]rune(name)))))
	b = append(b, ucs2Bytes(name)...)
	b = append(b, 0, 0)
	for _, p := range params {
		b = append(b, p...)
	}
	return b
}

// The prepared statements belong to the connection that made them, and the reset bit a pooled connection carries ends them.
func TestPreparedStatementsBelongToTheirConnectionAndEndWithAReset(t *testing.T) {
	addr := startGateway(t)
	one := signIn(t, addr, "ada", "pw")
	defer one.Close()
	two := signIn(t, addr, "alan", "pw")
	defer two.Close()
	prepare := func(c net.Conn, reset bool) []string {
		return sendRPC(t, c, 13, reset, pIntNull("", true), pNVar("", ""), pNVar("", "select 1 as one"))
	}
	check(t, "prepare", prepare(one, false), []string{"COLMETADATA one", "ROW 1", "DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", `RETURNVALUE "" 1`, "DONEPROC 0x0000 rows 0"})
	check(t, "another connection", sendRPC(t, two, 12, false, pInt("", 1)), []string{`ERROR 8179 state 4 proc "sp_execute": Could not find prepared statement with handle 1.`, "RETURNSTATUS 8179", "DONEPROC 0x0002 rows 0"})
	if got := sendRPC(t, one, 12, true, pInt("", 1)); !reflect.DeepEqual(got[len(got)-3:], []string{"ERROR 8179 state 4 proc \"sp_execute\": Could not find prepared statement with handle 1.", "RETURNSTATUS 8179", "DONEPROC 0x0002 rows 0"}) {
		t.Errorf("after a reset the handle is still there: %q", got)
	}
}

// A connection holds only so many prepared statements; past it a prepare is refused and the handles it holds still work.
func TestAConnectionCannotHoldMorePreparedStatementsThanTheLimit(t *testing.T) {
	old := maxPrepared
	maxPrepared = 2
	t.Cleanup(func() { maxPrepared = old })
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	prepare := func() []string {
		return sendRPC(t, c, 11, false, pIntNull("", true), pNVar("", ""), pNVar("", "select 1 as one"), pInt("", 0))
	}
	check(t, "first", prepare(), []string{"RETURNSTATUS 0", `RETURNVALUE "" 1`, "DONEPROC 0x0000 rows 0"})
	check(t, "second", prepare(), []string{"RETURNSTATUS 0", `RETURNVALUE "" 2`, "DONEPROC 0x0000 rows 0"})
	got := prepare()
	if len(got) != 4 || !strings.Contains(got[0], "too many prepared statements") || got[2] != `RETURNVALUE "" NULL` {
		t.Errorf("the third prepare answered %q", got)
	}
	check(t, "unprepare one", sendRPC(t, c, 15, false, pInt("", 1)), []string{"RETURNSTATUS 0", "DONEPROC 0x0000 rows 0"})
	check(t, "room again", prepare(), []string{"RETURNSTATUS 0", `RETURNVALUE "" 3`, "DONEPROC 0x0000 rows 0"})
}

func le(n uint64, size int) []byte {
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(n >> (8 * i))
	}
	return b
}

func tdsParam(name string, typ []byte, val ...[]byte) []byte {
	var v []byte
	for _, x := range val {
		v = append(v, x...)
	}
	return rpcParam(name, 0, typ, v)
}

// The values a driver sends besides integers and strings are bound as the SQL literal of the value: each of these comes from a type a driver writes (ODBC Driver 18, the JDBC driver and Microsoft.Data.SqlClient send them as these types), and each finds the one row that holds it.
func TestPreparedValuesOfEveryTypeADriverSendsFindTheirRow(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	for _, sql := range []string{
		"CREATE TABLE #v (id int, d decimal(10,2), g uniqueidentifier, m datetime2(7), dd date, b varbinary(8), f float, fl bit, big bigint, mon money, v varchar(10), tm time(3), dt datetime, o datetimeoffset(2))",
		"INSERT #v VALUES (1, 12.50, '12345678-1234-5678-1234-567812345678', '2026-12-21T10:11:12.3456789', '2026-12-21', 0x0102, 1.5, 1, 9000000000, 12.5, 'o''brien', '10:11:12.345', '2026-12-21T10:11:12.347', '2026-12-21T10:11:12.34+00:00')",
		"INSERT #v VALUES (2, -3.25, '00000000-0000-0000-0000-000000000001', '2000-01-01T00:00:00', '2000-01-01', 0x, -2.5, 0, -1, -0.01, 'x', '00:00:01', '1900-01-01T00:00:00', '2000-01-01T00:00:00+00:00')",
	} {
		if n, _ := answerOf(t, c, sql, false); n != 0 {
			t.Fatalf("%s: Msg %d", sql, n)
		}
	}
	num := func(prec, scale byte, neg bool, mag uint64) []byte {
		sign := byte(1)
		if neg {
			sign = 0
		}
		return tdsParam("", []byte{0x6C, 17, prec, scale}, []byte{17, sign}, le(mag, 16))
	}
	days := func(base time.Time, y int, m time.Month, d int) uint64 {
		return uint64((time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() - base.Unix()) / 86400)
	}
	since1 := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	since1900 := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, k := range []struct {
		name   string
		column string
		param  []byte
		id     string
	}{
		{"numeric 12.50", "d", num(4, 2, false, 1250), "1"},
		{"decimal -3.25", "d", tdsParam("", []byte{0x6A, 17, 10, 2}, []byte{5, 0}, le(325, 4)), "2"},
		{"uniqueidentifier", "g", tdsParam("", []byte{0x24, 16}, []byte{16}, []byte{0x78, 0x56, 0x34, 0x12, 0x34, 0x12, 0x78, 0x56, 0x12, 0x34, 0x56, 0x78, 0x12, 0x34, 0x56, 0x78}), "1"},
		{"datetime2(7)", "m", tdsParam("", []byte{0x2A, 7}, []byte{8}, le(36672*1e7+3456789, 5), le(days(since1, 2026, 12, 21), 3)), "1"},
		{"date", "dd", tdsParam("", []byte{0x28}, []byte{3}, le(days(since1, 2026, 12, 21), 3)), "1"},
		{"varbinary", "b", tdsParam("", []byte{0xA5, 8, 0}, le(2, 2), []byte{1, 2}), "1"},
		{"varbinary empty", "b", tdsParam("", []byte{0xA5, 8, 0}, le(0, 2)), "2"},
		{"float", "f", tdsParam("", []byte{0x6D, 8}, []byte{8}, le(0x3FF8000000000000, 8)), "1"},
		{"bit", "fl", tdsParam("", []byte{0x68, 1}, []byte{1, 1}), "1"},
		{"bigint", "big", tdsParam("", []byte{0x26, 8}, []byte{8}, le(9000000000, 8)), "1"},
		{"negative bigint", "big", tdsParam("", []byte{0x26, 8}, []byte{8}, le(^uint64(0), 8)), "2"},
		{"money", "mon", tdsParam("", []byte{0x6E, 8}, []byte{8}, le(0, 4), le(125000, 4)), "1"},
		{"varchar", "v", tdsParam("", []byte{0xA7, 20, 0, 0x09, 0x04, 0xD0, 0x00, 0x34}, le(7, 2), []byte("o'brien")), "1"},
		{"time(3)", "tm", tdsParam("", []byte{0x29, 3}, []byte{4}, le(1000, 4)), "2"},
		{"datetime", "dt", tdsParam("", []byte{0x6F, 8}, []byte{8}, le(days(since1900, 2026, 12, 21), 4), le(36672*300+104, 4)), "1"},
		{"datetimeoffset(2)", "o", tdsParam("", []byte{0x2B, 2}, []byte{8}, le(3667234, 3), le(days(since1, 2026, 12, 21), 3), le(uint64(0xFFFF&-300), 2)), "1"},
	} {
		got := sendRPC(t, c, 13, false, pIntNull("", true), pNVar("", "@P1 int"), pNVar("", "select id from #v where "+k.column+" = @P1"), k.param)
		check(t, k.name, got, []string{"COLMETADATA id", "ROW " + k.id, "DONEINPROC 0x0011 rows 1", "RETURNSTATUS 0", fmt.Sprintf(`RETURNVALUE "" %d`, i+1), "DONEPROC 0x0000 rows 0"})
	}
}
