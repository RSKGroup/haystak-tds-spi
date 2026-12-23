// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
)

// txTokens names the tokens of a response: the transaction ENVCHANGEs with their type, the DONEs with their status and command, the errors with their number.
func txTokens(t *testing.T, p []byte) []string {
	t.Helper()
	var out []string
	fixed := 0 // the bytes of a value of the column, where it is a fixed type
	for len(p) > 0 {
		switch p[0] {
		case 0xE3:
			out = append(out, fmt.Sprintf("ENV %d", p[3]))
			p = p[3+int(binary.LittleEndian.Uint16(p[1:3])):]
		case 0xAA:
			out = append(out, fmt.Sprintf("ERROR %d", binary.LittleEndian.Uint32(p[3:7])))
			p = p[3+int(binary.LittleEndian.Uint16(p[1:3])):]
		case 0xFD:
			out = append(out, fmt.Sprintf("DONE %#04x cmd %d", binary.LittleEndian.Uint16(p[1:3]), binary.LittleEndian.Uint16(p[3:5])))
			p = p[13:]
		case 0x81:
			out = append(out, "COLMETADATA")
			typeLen := 2
			if fixed = fixedWidthOfType[p[3+4+2]]; fixed != 0 {
				typeLen = 1
			}
			p = p[3+4+2+typeLen+1+2*int(p[3+4+2+typeLen]):]
		case 0xD1:
			out = append(out, "ROW")
			if fixed != 0 {
				p = p[1+fixed:]
			} else {
				p = p[2+int(p[1]):]
			}
		default:
			t.Fatalf("token %#x in the response", p[0])
		}
	}
	return out
}

// tmRequest is the transaction manager request a driver sends: the headers with the descriptor it holds, the type and, for a begin, the isolation level.
func tmRequest(descriptor uint64, typ uint16, tail ...byte) []byte {
	d := wire.TxDescriptor(descriptor)
	if descriptor == 0 {
		d = [8]byte{}
	}
	p := binary.LittleEndian.AppendUint32(nil, 22)
	p = binary.LittleEndian.AppendUint32(p, 18)
	p = binary.LittleEndian.AppendUint16(p, 2)
	p = append(p, d[:]...)
	p = binary.LittleEndian.AppendUint32(p, 1)
	p = binary.LittleEndian.AppendUint16(p, typ)
	return append(p, tail...)
}

func sendTM(t *testing.T, c net.Conn, descriptor uint64, typ uint16, tail ...byte) []byte {
	t.Helper()
	return sendMessage(t, c, wire.PacketTransactionManager, tmRequest(descriptor, typ, tail...), false)
}

// What a client reads for a transaction statement, as the capture of SQL Server 2022 shows it: the first begin and the commit that ends it send an ENVCHANGE with the 8 bytes the client keeps, a nested one only its DONE, and an error that rolls the transaction back an ENVCHANGE before the DONE (1582).
func TestATransactionStatementIsAnsweredWithTheTokensSQLServerSends(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	cases := []struct {
		sql  string
		want []string
	}{
		{"BEGIN TRAN", []string{"ENV 8", "DONE 0x0000 cmd 212"}},
		{"BEGIN TRAN; SELECT @@TRANCOUNT AS a", []string{"DONE 0x0001 cmd 212", "COLMETADATA", "ROW", "DONE 0x0010 cmd 0"}},
		{"SAVE TRAN s1", []string{"DONE 0x0000 cmd 214"}},
		{"ROLLBACK TRAN s1; COMMIT; COMMIT", []string{"DONE 0x0001 cmd 210", "DONE 0x0001 cmd 213", "ENV 9", "DONE 0x0000 cmd 213"}},
		{"BEGIN TRAN; SELECT 1 AS a; COMMIT", []string{"ENV 8", "DONE 0x0001 cmd 212", "COLMETADATA", "ROW", "DONE 0x0011 cmd 0", "ENV 9", "DONE 0x0000 cmd 213"}},
		{"BEGIN TRAN; BEGIN TRAN; ROLLBACK", []string{"ENV 8", "DONE 0x0001 cmd 212", "DONE 0x0001 cmd 212", "ENV 10", "DONE 0x0000 cmd 210"}},
		{"COMMIT", []string{"ERROR 3902", "DONE 0x0002 cmd 0"}},
		{"SET XACT_ABORT ON; BEGIN TRAN; SELECT 1/0", []string{"ENV 8", "DONE 0x0001 cmd 212", "ERROR 8134", "ENV 10", "DONE 0x0002 cmd 0"}},
		{"SELECT @@TRANCOUNT AS a", []string{"COLMETADATA", "ROW", "DONE 0x0010 cmd 0"}},
		{"BEGIN TRAN; BEGIN TRY SELECT 1/0 END TRY BEGIN CATCH SELECT 1 AS a END CATCH", []string{"ENV 8", "DONE 0x0001 cmd 212", "COLMETADATA", "ROW", "DONE 0x0011 cmd 0", "ERROR 3998", "ENV 10", "DONE 0x0002 cmd 0"}},
		{"BEGIN TRAN; SELECT CAST('x' AS int)", []string{"ENV 8", "DONE 0x0001 cmd 212", "ERROR 245", "ENV 10", "DONE 0x0002 cmd 0"}},
	}
	for _, c2 := range cases {
		got := txTokens(t, sendBatch(t, c, c2.sql, false))
		// the command of a DONE that carries rows or an error is not asserted: only the transaction statements name theirs
		for i := range got {
			if strings.HasPrefix(got[i], "DONE") && !strings.Contains(got[i], "cmd 21") {
				got[i] = got[i][:strings.Index(got[i], " cmd")] + " cmd 0"
			}
		}
		if !reflect.DeepEqual(got, c2.want) {
			t.Errorf("%s\n got %v\nwant %v", c2.sql, got, c2.want)
		}
	}
}

// A driver begins, commits, rolls back and saves with the transaction manager request, not a batch; SQL Server answers each with the ENVCHANGE of the transaction and a DONE of command 253 (the bytes of the capture), and the transaction is the one a batch sees (1582).
func TestATransactionManagerRequestIsAnswered(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	done := "fd0000fd00" + "0000000000000000"
	for _, step := range []struct {
		name string
		got  []byte
		want string
	}{
		{"begin", sendTM(t, c, 0, wire.TMBegin, 0, 0), "e30b0008" + "08" + "0100000035000000" + "00" + done},
		{"the batch sees it", nil, ""},
		{"nested begin by batch", nil, ""},
		{"commit", sendTM(t, c, 1, wire.TMCommit, 0, 0), "e30b0009" + "00" + "08" + "0100000035000000" + done},
		{"begin again", sendTM(t, c, 0, wire.TMBegin, 0, 0), "e30b0008" + "08" + "0200000035000000" + "00" + done},
		{"save", sendTM(t, c, 2, wire.TMSave, 2, 's', 0, '1', 0), done},
		{"rollback", sendTM(t, c, 2, wire.TMRollback, 0, 0), "e30b000a" + "00" + "08" + "0200000035000000" + done},
	} {
		if step.got == nil {
			continue
		}
		if want, _ := hex.DecodeString(step.want); !bytes.Equal(step.got, want) {
			t.Errorf("%s: %x, want %x", step.name, step.got, want)
		}
	}
	// the same transaction as a batch sees
	sendTM(t, c, 0, wire.TMBegin, 0, 0)
	if _, _, v, _ := decodeAnswer(sendBatch(t, c, "SELECT @@TRANCOUNT AS n", false)); v != 1 {
		t.Errorf("@@TRANCOUNT after the begin request is %d, want 1", v)
	}
	if got := txTokens(t, sendBatch(t, c, "BEGIN TRAN", false)); !reflect.DeepEqual(got, []string{"DONE 0x0000 cmd 212"}) {
		t.Errorf("a BEGIN TRAN inside the driver's transaction sends only its DONE: %v", got)
	}
	sendTM(t, c, 3, wire.TMCommit, 0, 0)
	if _, _, v, _ := decodeAnswer(sendBatch(t, c, "SELECT @@TRANCOUNT AS n", false)); v != 1 {
		t.Errorf("@@TRANCOUNT after one commit request is %d, want 1", v)
	}
	if got := txTokens(t, sendTM(t, c, 3, wire.TMRollback, 0, 0)); !reflect.DeepEqual(got, []string{"ENV 10", "DONE 0x0000 cmd 253"}) {
		t.Errorf("rollback request: %v", got)
	}
	if got := txTokens(t, sendTM(t, c, 3, wire.TMCommit, 0, 0)); !reflect.DeepEqual(got, []string{"ERROR 3902", "DONE 0x0002 cmd 0"}) {
		t.Errorf("a commit request with no transaction open is Msg 3902: %v", got)
	}
	sendTM(t, c, 0, wire.TMBegin, 0, 0)
	for _, bad := range [][]byte{tmRequest(4, 99, 0), []byte{1, 2, 3}} {
		if got := txTokens(t, sendMessage(t, c, wire.PacketTransactionManager, bad, false)); len(got) == 0 || !strings.HasPrefix(got[0], "ERROR") {
			t.Errorf("a request the gateway does not know is answered, with an error: %v", got)
		}
	}
	if _, _, v, _ := decodeAnswer(sendBatch(t, c, "SELECT @@TRANCOUNT AS n", false)); v != 1 {
		t.Errorf("@@TRANCOUNT after the requests the gateway does not know is %d, want 1", v)
	}
}

// A connection that is reset with a transaction open starts clean: the pool hands it out again with its count 0 (1582).
func TestAResetEndsTheOpenTransaction(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	sendBatch(t, c, "CREATE TABLE #r (a int); INSERT #r VALUES (1); BEGIN TRAN; INSERT #r VALUES (2)", false)
	if _, _, v, _ := decodeAnswer(sendBatch(t, c, "SELECT @@TRANCOUNT AS n", false)); v != 1 {
		t.Fatalf("@@TRANCOUNT is %d, want 1", v)
	}
	if _, _, v, _ := decodeAnswer(sendBatch(t, c, "SELECT @@TRANCOUNT AS n", true)); v != 0 {
		t.Errorf("@@TRANCOUNT after the reset is %d, want 0", v)
	}
}

// A set that fails as its rows are read, in a transaction the error rolls back, is sent with its rows, the error and the ENVCHANGE that tells the client the transaction is over (1582).
func TestARowErrorThatRollsTheTransactionBackTellsTheClient(t *testing.T) {
	fail := exec.AfterRows(numbered{n: 245})
	rows := func(err error) engine.Result {
		return engine.Result{Rows: &rowsThenFail{rows: [][]any{{int32(1)}}, err: err}, Rolled: 4}
	}
	out, err := buildBatchResponse([]engine.Result{rows(fail)}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := txTokens(t, out), []string{"COLMETADATA", "ROW", "ERROR 245", "ENV 10", "DONE 0x0012 cmd 0"}; !reflect.DeepEqual(got, want) {
		t.Errorf("rows then the error: got %v, want %v", got, want)
	}
	if _, err = buildBatchResponse([]engine.Result{rows(numbered{n: 245})}, "", nil); engine.RolledBack(err) != 4 {
		t.Errorf("the error of a set that fails with no rows sent says the transaction %d was rolled back, want 4", engine.RolledBack(err))
	}
	if got, want := txTokens(t, errorResponse(engine.MarkRolledBack(numbered{n: 245}, 4))), []string{"ERROR 245", "ENV 10", "DONE 0x0002 cmd 0"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the error that ended the batch: got %v, want %v", got, want)
	}
}
