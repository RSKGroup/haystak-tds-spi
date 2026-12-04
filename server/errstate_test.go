// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
)

// The class and the state of an error are the ones SQL Server 2022 sent with the same number and text.
func TestAnErrorGoesOutUnderTheClassAndStateSQLServerGivesIt(t *testing.T) {
	for _, c := range oracleErrors {
		class, state := classState(nil, c.number, c.msg)
		if class != c.class || state != c.state {
			t.Errorf("Msg %d %q: class %d state %d, want class %d state %d", c.number, c.msg, class, state, c.class, c.state)
		}
	}
}

type stated struct{ n, s int }

func (e stated) Error() string   { return "stated" }
func (e stated) SQLNumber() int  { return e.n }
func (e stated) SQLState() uint8 { return uint8(e.s) }

// An error that names its own state is sent under it, wrapped or not, and the state sits in the ERROR token before the class.
func TestAnErrorThatNamesItsStateIsSentUnderIt(t *testing.T) {
	sent := func(err error) (state, class byte) {
		out := errorResponse(err)
		return out[7], out[8]
	}
	if s, c := sent(stated{9810, 5}); s != 5 || c != 16 {
		t.Errorf("state %d class %d, want 5 and 16", s, c)
	}
	if s, c := sent(fmt.Errorf("batch: %w", stated{155, 0})); s != 0 || c != 15 {
		t.Errorf("a wrapped error: state %d class %d, want 0 and 15", s, c)
	}
	if s, c := sent(errors.New("plain")); s != 1 || c != 16 {
		t.Errorf("a plain error: state %d class %d, want 1 and 16", s, c)
	}
	if got := binary.LittleEndian.Uint32(errorResponse(numbered{102})[3:7]); got != 102 {
		t.Errorf("number %d, want 102", got)
	}
}
