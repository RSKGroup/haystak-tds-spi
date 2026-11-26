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
