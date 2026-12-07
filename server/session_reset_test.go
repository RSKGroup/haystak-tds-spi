// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
)

// A message that carries the reset-connection bit starts the session again before it runs, and its answer says so.
func TestAMessageWithTheResetBitStartsTheSessionAgain(t *testing.T) {
	addr := startGateway(t)
	one := signIn(t, addr, "ada", "pw")
	defer one.Close()
	two := signIn(t, addr, "alan", "pw")
	defer two.Close()
	for _, sql := range []string{"CREATE TABLE #t (a int); INSERT #t VALUES (1)", "SET ROWCOUNT 1", "SET ANSI_WARNINGS OFF", "SET ARITHABORT OFF"} {
		if n, _ := answerOf(t, one, sql, false); n != 0 {
			t.Fatalf("%s answered Msg %d", sql, n)
		}
	}
	if _, v := answerOf(t, two, "CREATE TABLE #t (a int); INSERT #t VALUES (2), (3)", false); v != 0 {
		t.Fatal("the second connection could not make its table")
	}
	acked, n, _, rows := decodeAnswer(sendBatch(t, one, "SELECT a FROM (VALUES (1), (2), (3)) v(a)", false))
	if acked || n != 0 || rows != 1 {
		t.Fatalf("before the reset: acknowledged %v, Msg %d, %d rows; want no acknowledgement and 1 row (ROWCOUNT 1)", acked, n, rows)
	}
	if n, _ := answerOf(t, one, "SELECT 1/0", false); n != 0 {
		t.Fatalf("with both options off a divide by zero answered Msg %d, want NULL", n)
	}
	acked, n, _, rows = decodeAnswer(sendBatch(t, one, "SELECT a FROM (VALUES (1), (2), (3)) v(a)", true))
	if !acked || n != 0 || rows != 3 {
		t.Errorf("a reset batch: acknowledged %v, Msg %d, %d rows; want the acknowledgement and 3 rows (ROWCOUNT cleared)", acked, n, rows)
	}
	if n, _ := answerOf(t, one, "SELECT 1/0", false); n != 8134 {
		t.Errorf("after the reset a divide by zero answered Msg %d, want 8134 (ANSI_WARNINGS back on)", n)
	}
	if n, _ := answerOf(t, one, "SELECT COUNT(*) FROM #t", false); n != 208 {
		t.Errorf("the table of the connection after a reset read Msg %d, want Msg 208", n)
	}
	if _, v := answerOf(t, two, "SELECT COUNT(*) FROM #t", false); v != 2 {
		t.Errorf("the other connection's table holds %d rows after the first one's reset, want 2", v)
	}
	if acked, _, _, _ := decodeAnswer(sendBatch(t, one, "SELECT 1", false)); acked {
		t.Error("a message without the bit was acknowledged as a reset")
	}
}

// The batch that carries the bit runs in the new session, so it may make the table the old one held.
func TestTheBatchThatCarriesTheResetBitRunsInTheNewSession(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	if n, _ := answerOf(t, c, "CREATE TABLE #t (a int); INSERT #t VALUES (1)", false); n != 0 {
		t.Fatalf("CREATE TABLE answered Msg %d", n)
	}
	if n, _ := answerOf(t, c, "CREATE TABLE #t (a int)", false); n != 2714 {
		t.Fatalf("a second CREATE TABLE answered Msg %d, want 2714", n)
	}
	acked, n, v, _ := decodeAnswer(sendBatch(t, c, "CREATE TABLE #t (a int); INSERT #t VALUES (7); SELECT COUNT(*) FROM #t", true))
	if !acked || n != 0 || v != 1 {
		t.Errorf("the reset batch: acknowledged %v, Msg %d, count %d; want its own table of 1 row", acked, n, v)
	}
	acked, n, _, _ = decodeAnswer(sendBatch(t, c, "SELECT COUNT(*) FROM #nothere", true))
	if !acked || n != 208 {
		t.Errorf("a reset batch that fails: acknowledged %v, Msg %d; want the acknowledgement and Msg 208", acked, n)
	}
}

// An RPC carries the bit as a batch does; a message of any other kind does not reset the session.
func TestTheResetBitOfAnRPCResetsAndTheBitOfAnAttentionDoesNot(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	if n, _ := answerOf(t, c, "CREATE TABLE #t (a int); INSERT #t VALUES (1)", false); n != 0 {
		t.Fatalf("CREATE TABLE answered Msg %d", n)
	}
	if _, v := func() (uint32, int64) {
		_, n, v, _ := decodeAnswer(sendExecuteSQL(t, c, "SELECT COUNT(*) FROM #t", false))
		return n, v
	}(); v != 1 {
		t.Fatalf("sp_executesql without the bit read %d rows, want 1", v)
	}
	sendMessage(t, c, wire.PacketAttention, nil, true)
	if _, v := answerOf(t, c, "SELECT COUNT(*) FROM #t", false); v != 1 {
		t.Errorf("an Attention that carried the bit reset the session: %d rows", v)
	}
	acked, n, _, _ := decodeAnswer(sendExecuteSQL(t, c, "SELECT COUNT(*) FROM #t", true))
	if !acked || n != 208 {
		t.Errorf("sp_executesql with the bit: acknowledged %v, Msg %d; want the acknowledgement and Msg 208", acked, n)
	}
}
