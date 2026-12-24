// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"context"
	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"unicode/utf16"
)

// slowWriter writes a record every few milliseconds and looks at its context before each one, as a backend that writes in batches does.
type slowWriter struct {
	*inmem.Backend
	written  atomic.Int64
	reached  chan struct{}
	finished chan struct{}
	once     sync.Once
	sawStop  atomic.Bool
}

func newSlowWriter() *slowWriter {
	return &slowWriter{Backend: inmem.New(), reached: make(chan struct{}), finished: make(chan struct{})}
}

func (s *slowWriter) WriteKey(context.Context, string, string, string) (string, error) {
	return "id", nil
}

func (s *slowWriter) Insert(ctx context.Context, in *tds.Insert) (tds.Result, error) {
	return s.work(ctx, len(in.Rows))
}

func (s *slowWriter) UpdateKeys(ctx context.Context, _ *tds.Update, keys tds.Rows) (tds.Result, error) {
	return s.work(ctx, int(drain(keys)))
}

func (s *slowWriter) DeleteKeys(ctx context.Context, _ *tds.Delete, keys tds.Rows) (tds.Result, error) {
	return s.work(ctx, int(drain(keys)))
}

func (s *slowWriter) work(ctx context.Context, n int) (tds.Result, error) {
	defer func() { s.once.Do(func() { close(s.finished) }) }()
	for i := 0; i < n; i++ {
		if ctx.Err() != nil {
			s.sawStop.Store(true)
			return tds.Result{RowsAffected: int64(i)}, fmt.Errorf("the statement was canceled: %d of %d records were written and are not undone", i, n)
		}
		if s.written.Add(1) == 3 {
			close(s.reached)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return tds.Result{RowsAffected: int64(n)}, nil
}

func startSlowGateway(t *testing.T, b tds.Backend) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	s := &Server{Backend: b}
	go func() { _ = s.Serve(ln) }()
	return ln.Addr().String()
}

func sendOnly(t *testing.T, c net.Conn, typ wire.PacketType, body []byte) {
	t.Helper()
	hdr := []byte{byte(typ), 0x01, 0, 0, 0, 0, 1, 0}
	binary.BigEndian.PutUint16(hdr[2:4], uint16(len(hdr)+len(body)))
	if _, err := c.Write(append(hdr, body...)); err != nil {
		t.Fatal(err)
	}
}

func batchBody(sql string) []byte {
	body := binary.LittleEndian.AppendUint32(nil, 4)
	for _, u := range utf16.Encode([]rune(sql)) {
		body = binary.LittleEndian.AppendUint16(body, u)
	}
	return body
}

func insertOf(n int) string {
	vals := make([]string, n)
	for i := range vals {
		vals[i] = fmt.Sprintf("(%d, 'w')", 100+i)
	}
	return "INSERT INTO users (id, name) VALUES " + strings.Join(vals, ", ")
}

func readMessage(t *testing.T, c net.Conn) wire.Message {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(20 * time.Second)) // a message that never comes fails the test and does not hang it
	m, err := wire.ReadMessage(c)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAnAttentionWhileAWriteRunsStopsTheWriteAndIsAnsweredAtOnce(t *testing.T) {
	b := newSlowWriter()
	c := signIn(t, startSlowGateway(t, b), "ada", "pw")
	defer c.Close()
	sendOnly(t, c, wire.PacketSQLBatch, batchBody(insertOf(100)))
	<-b.reached
	sendOnly(t, c, wire.PacketAttention, nil)

	first := readMessage(t, c).Payload
	if len(first) < 3 || first[0] != 0xAB {
		t.Fatalf("the answer began with %x, want the message of the write that stopped", first)
	}
	end := 3 + int(binary.LittleEndian.Uint16(first[1:3]))
	if !strings.Contains(string(utf16Text(first[:end])), "records were written") {
		t.Errorf("the message of the write was %q, want how many records it had written", utf16Text(first[:end]))
	}
	if got := txTokens(t, first[end:]); len(got) != 1 || got[0] != "DONE 0x0002 cmd 0" {
		t.Fatalf("the statement ended with %v, want the error bit and no error of its own, as SQL Server ends it", got)
	}
	if got := txTokens(t, readMessage(t, c).Payload); len(got) != 1 || got[0] != "DONE 0x0020 cmd 0" {
		t.Fatalf("the next message was %v, want the acknowledgement of the cancel", got)
	}
	at := b.written.Load()
	if at >= 100 || !b.sawStop.Load() {
		t.Fatalf("%d of 100 records were written and the backend saw its context stopped: %v", at, b.sawStop.Load())
	}
	time.Sleep(150 * time.Millisecond)
	if after := b.written.Load(); after != at {
		t.Errorf("the count went on from %d to %d after the answer", at, after)
	}
	if _, _, v, _ := decodeAnswer(sendBatch(t, c, "SELECT 7", false)); v != 7 {
		t.Errorf("the connection did not answer the next statement after the cancel: %d", v)
	}
}

func TestAConnectionThatClosesWhileAWriteRunsStopsTheWrite(t *testing.T) {
	b := newSlowWriter()
	c := signIn(t, startSlowGateway(t, b), "ada", "pw")
	sendOnly(t, c, wire.PacketSQLBatch, batchBody(insertOf(100)))
	<-b.reached
	c.Close()
	<-b.finished
	if !b.sawStop.Load() || b.written.Load() >= 100 {
		t.Errorf("%d of 100 records were written; the backend saw its context stopped: %v", b.written.Load(), b.sawStop.Load())
	}
}

func TestAnUpdateAndADeleteAreStoppedByAnAttentionToo(t *testing.T) {
	for _, stmt := range []string{"UPDATE users SET name = 'x'", "DELETE FROM users"} {
		b := newSlowWriter()
		c := signIn(t, startSlowGateway(t, keyedSlow{b, 200}), "ada", "pw")
		sendOnly(t, c, wire.PacketSQLBatch, batchBody(stmt))
		<-b.reached
		sendOnly(t, c, wire.PacketAttention, nil)
		readMessage(t, c)
		if !b.sawStop.Load() || b.written.Load() >= 200 {
			t.Errorf("%s: %d of 200 records were written; the backend saw its context stopped: %v", stmt, b.written.Load(), b.sawStop.Load())
		}
		c.Close()
	}
}

// plainSlow takes an UPDATE or a DELETE whole, as a backend with no keys of its own does.
type plainSlow struct {
	*inmem.Backend
	slow *slowWriter
	n    int
}

func (p plainSlow) Update(ctx context.Context, _ *tds.Update) (tds.Result, error) {
	return p.slow.work(ctx, p.n)
}

func (p plainSlow) Delete(ctx context.Context, _ *tds.Delete) (tds.Result, error) {
	return p.slow.work(ctx, p.n)
}

func TestAnUpdateAndADeleteOfABackendWithoutKeysAreStoppedByAnAttention(t *testing.T) {
	for _, stmt := range []string{"UPDATE users SET name = 'x'", "DELETE FROM users"} {
		b := newSlowWriter()
		c := signIn(t, startSlowGateway(t, plainSlow{inmem.New(), b, 200}), "ada", "pw")
		sendOnly(t, c, wire.PacketSQLBatch, batchBody(stmt))
		<-b.reached
		sendOnly(t, c, wire.PacketAttention, nil)
		readMessage(t, c)
		if !b.sawStop.Load() || b.written.Load() >= 200 {
			t.Errorf("%s: %d of 200 records were written; the backend saw its context stopped: %v", stmt, b.written.Load(), b.sawStop.Load())
		}
		c.Close()
	}
}

// keyedSlow hands an UPDATE or a DELETE a number of keys, whatever the table holds.
type keyedSlow struct {
	*slowWriter
	keys int
}

func (k keyedSlow) UpdateKeys(ctx context.Context, _ *tds.Update, _ tds.Rows) (tds.Result, error) {
	return k.work(ctx, k.keys)
}

func (k keyedSlow) DeleteKeys(ctx context.Context, _ *tds.Delete, _ tds.Rows) (tds.Result, error) {
	return k.work(ctx, k.keys)
}

func TestAMessageSentWhileAWriteRunsIsAnsweredAfterIt(t *testing.T) {
	b := newSlowWriter()
	c := signIn(t, startSlowGateway(t, b), "ada", "pw")
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(15 * time.Second)) // a message lost for good would otherwise be waited for forever
	sendOnly(t, c, wire.PacketSQLBatch, batchBody(insertOf(10)))
	<-b.reached
	sendOnly(t, c, wire.PacketSQLBatch, batchBody("SELECT 9"))
	first := txTokens(t, readMessage(t, c).Payload)
	if len(first) != 1 || !strings.HasPrefix(first[0], "DONE") {
		t.Fatalf("the insert answered %v, want its count", first)
	}
	if _, _, v, _ := decodeAnswer(readMessage(t, c).Payload); v != 9 {
		t.Errorf("the statement sent while the write ran answered %d, want 9", v)
	}
	if b.written.Load() != 10 {
		t.Errorf("%d of 10 records were written", b.written.Load())
	}
}

func TestAnAttentionAfterAReadIsAnsweredAfterTheRead(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	sendOnly(t, c, wire.PacketSQLBatch, batchBody("SELECT 5"))
	sendOnly(t, c, wire.PacketAttention, nil)
	if _, _, v, _ := decodeAnswer(readMessage(t, c).Payload); v != 5 {
		t.Errorf("the read answered %d, want 5", v)
	}
	if ack := txTokens(t, readMessage(t, c).Payload); len(ack) != 1 || ack[0] != "DONE 0x0020 cmd 0" {
		t.Errorf("after the read came %v, want the acknowledgement", ack)
	}
}

// utf16Text is the text of a token that holds UTF-16 text, with the zero bytes left out.
func utf16Text(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte{0}, nil)
}
