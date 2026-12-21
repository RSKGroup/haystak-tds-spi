// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"encoding/binary"
	"net"
	"testing"
	"unicode/utf16"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
)

func startGateway(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	s := &Server{Backend: inmem.New()}
	go func() { _ = s.Serve(ln) }()
	return ln.Addr().String()
}

// sendMessage writes one message as a single packet, with the reset-connection bit when asked, and reads the answer.
func sendMessage(t *testing.T, c net.Conn, typ wire.PacketType, body []byte, reset bool) []byte {
	t.Helper()
	status := byte(0x01)
	if reset {
		status |= 0x08
	}
	hdr := []byte{byte(typ), status, 0, 0, 0, 0, 1, 0}
	binary.BigEndian.PutUint16(hdr[2:4], uint16(len(hdr)+len(body)))
	if _, err := c.Write(append(hdr, body...)); err != nil {
		t.Fatal(err)
	}
	msg, err := wire.ReadMessage(c)
	if err != nil {
		t.Fatal(err)
	}
	return msg.Payload
}

func sendBatch(t *testing.T, c net.Conn, sql string, reset bool) []byte {
	t.Helper()
	body := binary.LittleEndian.AppendUint32(nil, 4)
	for _, u := range utf16.Encode([]rune(sql)) {
		body = binary.LittleEndian.AppendUint16(body, u)
	}
	return sendMessage(t, c, wire.PacketSQLBatch, body, reset)
}

// sendExecuteSQL sends sp_executesql of one statement as an RPC.
func sendExecuteSQL(t *testing.T, c net.Conn, stmt string, reset bool) []byte {
	t.Helper()
	param := func(val string) []byte {
		b := []byte{0, 0, 0xE7, 0x40, 0x1F, 0, 0, 0, 0, 0}
		u := utf16.Encode([]rune(val))
		b = binary.LittleEndian.AppendUint16(b, uint16(len(u)*2))
		for _, c := range u {
			b = binary.LittleEndian.AppendUint16(b, c)
		}
		return b
	}
	body := append([]byte{4, 0, 0, 0, 0xFF, 0xFF, 0x0A, 0, 0, 0}, param(stmt)...)
	return sendMessage(t, c, wire.PacketRPC, append(body, param("")...), reset)
}

// decodeAnswer reads a response: whether it led with the reset acknowledgement, then the error number when it failed, otherwise the integer of the first row of a one-column result and the count of rows.
func decodeAnswer(p []byte) (acked bool, number uint32, value int64, rows int) {
	if len(p) >= 6 && p[0] == 0xE3 && p[3] == 18 { // ENVCHANGE of type RESETCONNECTION
		acked, p = true, p[6:]
	}
	for len(p) >= 13 && p[0] == 0xFD { // the counts of the statements before the one that reads
		p = p[13:]
	}
	if len(p) > 0 && p[0] == 0xAA {
		return acked, binary.LittleEndian.Uint32(p[3:7]), 0, 0
	}
	if len(p) == 0 || p[0] != 0x81 || p[1] != 1 {
		return acked, 0, 0, 0
	}
	at := 3 + 4 + 2 + 2 // the token, the count, the user type, the flags, the type and its width
	fixed := fixedWidthOfType[p[3+4+2]]
	if fixed != 0 {
		at-- // a fixed type has no width after it
	}
	at += 1 + 2*int(p[at])
	for ; at < len(p) && p[at] == 0xD1; rows++ {
		start, n := at+2, int(p[at+1])
		if fixed != 0 {
			start, n = at+1, fixed
		}
		var v int64
		for i := n - 1; i >= 0; i-- {
			v = v<<8 | int64(p[start+i])
		}
		if rows == 0 {
			value = v
		}
		at = start + n
	}
	return acked, 0, value, rows
}

// answerOf is what a batch answers: the error number when it fails, otherwise the integer of the first row of a one-column result.
func answerOf(t *testing.T, c net.Conn, sql string, reset bool) (number uint32, value int64) {
	t.Helper()
	_, number, value, _ = decodeAnswer(sendBatch(t, c, sql, reset))
	return number, value
}

// A temporary table made in one batch is there for the next batch of its connection and for no other connection.
func TestATemporaryTableOutlivesItsBatchAndBelongsToItsConnection(t *testing.T) {
	addr := startGateway(t)
	one := signIn(t, addr, "ada", "pw")
	defer one.Close()
	two := signIn(t, addr, "alan", "pw")
	defer two.Close()
	if n, _ := answerOf(t, one, "CREATE TABLE #t (a int); INSERT #t VALUES (1), (2)", false); n != 0 {
		t.Fatalf("CREATE TABLE answered Msg %d", n)
	}
	if n, v := answerOf(t, one, "SELECT COUNT(*) FROM #t", false); n != 0 || v != 2 {
		t.Errorf("the next batch of the connection read Msg %d, count %d; want its 2 rows", n, v)
	}
	if n, _ := answerOf(t, two, "SELECT COUNT(*) FROM #t", false); n != 208 {
		t.Errorf("another connection read Msg %d; want Msg 208", n)
	}
	if n, _ := answerOf(t, two, "CREATE TABLE #t (a int); INSERT #t VALUES (7)", false); n != 0 {
		t.Errorf("another connection could not make a #t of its own: Msg %d", n)
	}
	if _, v := answerOf(t, two, "SELECT COUNT(*) FROM #t", false); v != 1 {
		t.Errorf("the other connection's #t holds %d rows, want its 1", v)
	}
	if _, v := answerOf(t, one, "SELECT COUNT(*) FROM #t", false); v != 2 {
		t.Errorf("the first connection's #t holds %d rows after the other's insert, want 2", v)
	}
	if n, _ := answerOf(t, one, "CREATE TABLE #t (a int)", false); n != 2714 {
		t.Errorf("a second CREATE TABLE #t answered Msg %d, want 2714", n)
	}
	if n, _ := answerOf(t, one, "DROP TABLE #t", false); n != 0 {
		t.Errorf("DROP TABLE #t answered Msg %d", n)
	}
	if n, _ := answerOf(t, one, "DROP TABLE #t", false); n != 3701 {
		t.Errorf("DROP TABLE of a table that is gone answered Msg %d, want 3701", n)
	}
}

// A table variable is gone when its batch ends.
func TestATableVariableDoesNotOutliveItsBatch(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	if _, v := answerOf(t, c, "DECLARE @t TABLE (a int); INSERT @t VALUES (1); SELECT COUNT(*) FROM @t", false); v != 1 {
		t.Errorf("the batch read %d rows of its own table variable, want 1", v)
	}
	if n, _ := answerOf(t, c, "SELECT COUNT(*) FROM @t", false); n != 1087 {
		t.Errorf("the next batch read Msg %d, want 1087", n)
	}
	if _, v := answerOf(t, c, "DECLARE @t TABLE (a int); SELECT COUNT(*) FROM @t", false); v != 0 {
		t.Errorf("a table variable of the next batch starts with %d rows, want 0", v)
	}
}
