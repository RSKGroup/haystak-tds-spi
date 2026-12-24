// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"net"
	"reflect"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// keysOnly takes writes by key and has no transactions of its own.
type keysOnly struct{ *inmem.Backend }

func (keysOnly) WriteKey(context.Context, string, string, string) (string, error) { return "id", nil }

func (keysOnly) UpdateKeys(_ context.Context, _ *tds.Update, keys tds.Rows) (tds.Result, error) {
	return tds.Result{RowsAffected: drain(keys)}, nil
}

func (keysOnly) DeleteKeys(_ context.Context, _ *tds.Delete, keys tds.Rows) (tds.Result, error) {
	return tds.Result{RowsAffected: drain(keys)}, nil
}

func drain(rs tds.Rows) int64 {
	var n int64
	for rs.Next() {
		n++
	}
	return n
}

func startKeyedGateway(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	s := &Server{Backend: keysOnly{inmem.New()}}
	go func() { _ = s.Serve(ln) }()
	return ln.Addr().String()
}

// A rollback after writes the backend cannot undo ends the transaction, as the client is told with the ENVCHANGE, and says in an error that the changes stay; a client that reads the error alone would think the transaction goes on.
func TestARollbackOfWritesThatStayEndsTheTransactionAndSaysSo(t *testing.T) {
	c := signIn(t, startKeyedGateway(t), "ada", "pw")
	defer c.Close()
	got := txTokens(t, sendBatch(t, c, "BEGIN TRAN; UPDATE users SET name = 'x' WHERE id = 1; ROLLBACK", false))
	want := []string{"ENV 8", "DONE 0x0001 cmd 212", "DONE 0x0011 cmd 197", "ERROR 50000", "ENV 10", "DONE 0x0002 cmd 0"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("batch\n got %v\nwant %v", got, want)
	}
	if _, _, v, _ := decodeAnswer(sendBatch(t, c, "SELECT @@TRANCOUNT AS n", false)); v != 0 {
		t.Errorf("@@TRANCOUNT after it is %d, want 0", v)
	}

	sendTM(t, c, 0, wire.TMBegin, 0, 0)
	sendBatch(t, c, "DELETE FROM users WHERE id = 2", false)
	got = txTokens(t, sendTM(t, c, 0, wire.TMRollback, 0, 0))
	want = []string{"ERROR 50000", "ENV 10", "DONE 0x0002 cmd 0"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("transaction request\n got %v\nwant %v", got, want)
	}
	if _, _, v, _ := decodeAnswer(sendBatch(t, c, "SELECT @@TRANCOUNT AS n", false)); v != 0 {
		t.Errorf("@@TRANCOUNT after the request is %d, want 0", v)
	}
}
