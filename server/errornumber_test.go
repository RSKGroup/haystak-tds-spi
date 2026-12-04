// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
)

type numbered struct{ n int }

func (e numbered) Error() string  { return "numbered" }
func (e numbered) SQLNumber() int { return e.n }

// A failed statement whose error names a SQL Server number reaches the client under it, wrapped or not; any other error stays number 0.
func TestAnErrorThatNamesANumberIsSentUnderIt(t *testing.T) {
	num := func(err error) uint32 { return binary.LittleEndian.Uint32(errorResponse(err)[3:7]) }
	if n := num(numbered{8169}); n != 8169 {
		t.Errorf("number %d, want 8169", n)
	}
	if n := num(fmt.Errorf("batch: %w", numbered{206})); n != 206 {
		t.Errorf("a wrapped error's number %d, want 206", n)
	}
	if n := num(errors.New("plain")); n != 0 {
		t.Errorf("a plain error's number %d, want 0", n)
	}
	if n := num(numbered{0}); n != 0 {
		t.Errorf("number 0 stays 0, got %d", n)
	}
}

type followed struct {
	n     int
	after []error
}

func (e followed) Error() string      { return "first" }
func (e followed) SQLNumber() int     { return e.n }
func (e followed) Following() []error { return e.after }

// An error that is followed by others reaches the client as one ERROR token for each, in order, under their own numbers, wrapped or not.
func TestAFollowedErrorIsSentAsEveryTokenInOrder(t *testing.T) {
	numbers := func(out []byte) []uint32 {
		var ns []uint32
		for len(out) > 0 && out[0] == 0xAA {
			size := int(binary.LittleEndian.Uint16(out[1:3]))
			ns = append(ns, binary.LittleEndian.Uint32(out[3:7]))
			out = out[3+size:]
		}
		return ns
	}
	err := fmt.Errorf("stmt: %w", followed{108, []error{numbered{104}, errors.New("plain")}})
	got := numbers(errorResponse(err))
	if len(got) != 3 || got[0] != 108 || got[1] != 104 || got[2] != 0 {
		t.Errorf("tokens %v, want [108 104 0]", got)
	}
	if got := numbers(errorResponse(numbered{207})); len(got) != 1 || got[0] != 207 {
		t.Errorf("an error with no followers: tokens %v, want [207]", got)
	}
}
