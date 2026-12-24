// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"errors"
	"net"
	"os"
	"sync"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
)

// connWatch listens to a client's connection while a statement that writes runs. A client sends nothing but an attention packet until the statement is answered, so the only message to expect is the cancel; a closed connection ends the listening too. A message of any other kind, which a client has no right to send yet, is held for the loop to take in its turn.
type connWatch struct {
	conn net.Conn

	mu        sync.Mutex
	stopped   chan struct{}
	closeOnce sync.Once
	attention bool
	gone      error
	acked     bool
	said      string
	held      []wire.Message
	running   bool
	over      chan struct{}
}

func newConnWatch(conn net.Conn) *connWatch {
	return &connWatch{conn: conn, stopped: make(chan struct{})}
}

func (w *connWatch) stop() { w.closeOnce.Do(func() { close(w.stopped) }) }

// Watch starts the listening if it is not on, and answers the channel that closes once the client has canceled or gone.
func (w *connWatch) Watch() (<-chan struct{}, func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.running && w.gone == nil {
		w.running, w.over = true, make(chan struct{})
		go w.listen(w.over)
	}
	return w.stopped, w.end
}

func (w *connWatch) listen(over chan struct{}) {
	defer close(over)
	for {
		msg, err := wire.ReadMessage(w.conn)
		w.mu.Lock()
		switch {
		case err != nil && errors.Is(err, os.ErrDeadlineExceeded):
			w.mu.Unlock()
			return
		case err != nil:
			w.gone = err
			w.mu.Unlock()
			w.stop()
			return
		case msg.Type == wire.PacketAttention:
			w.attention = true
			w.mu.Unlock()
			w.stop()
		default:
			w.held = append(w.held, msg)
			w.mu.Unlock()
		}
	}
}

// end stops the listening so that the loop reads the connection again; it leaves the connection as it found it.
func (w *connWatch) end() {
	w.mu.Lock()
	over, running := w.over, w.running
	w.mu.Unlock()
	if !running {
		return
	}
	_ = w.conn.SetReadDeadline(time.Now())
	<-over
	w.mu.Lock()
	w.running = false
	gone := w.gone != nil
	w.mu.Unlock()
	if !gone {
		_ = w.conn.SetReadDeadline(time.Time{})
	}
}

// finish ends the listening and hands the loop what it heard: whether an attention came (to be acknowledged after the answer), the messages held, and the error that closed the connection.
func (w *connWatch) finish() (attention bool, held []wire.Message, gone error) {
	w.end()
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.attention, w.held, w.gone
}

// canceled is whether the client's cancel has been heard, which ends the listening so that nothing it sent later is lost; the answer to the statement is then the acknowledgement of the cancel, and finish is told it was sent.
func (w *connWatch) canceled() bool {
	w.end()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.attention {
		w.acked = true
	}
	return w.attention
}

func (w *connWatch) acknowledged() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.acked
}

// Said keeps what the write that was running said when it ended.
func (w *connWatch) Said(msg string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.said = msg
}

func (w *connWatch) report() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.said
}
