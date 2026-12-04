// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// SQL Server sends one ERROR token for each error of a statement and a single DONE with the error bit after the last.
func TestBuildErrorsWritesATokenForEachErrorAndOneDone(t *testing.T) {
	out := BuildErrors([]ErrorToken{{Number: 108, Msg: "first"}, {Number: 104, Msg: "second"}, {Number: 207, Msg: "third"}})
	var numbers []uint32
	for len(out) > 0 && out[0] == tokenError {
		size := int(binary.LittleEndian.Uint16(out[1:3]))
		numbers = append(numbers, binary.LittleEndian.Uint32(out[3:7]))
		out = out[3+size:]
	}
	if len(numbers) != 3 || numbers[0] != 108 || numbers[1] != 104 || numbers[2] != 207 {
		t.Errorf("error numbers %v, want [108 104 207]", numbers)
	}
	if len(out) == 0 || out[0] != tokenDone {
		t.Fatalf("after the errors: % x, want one DONE", out)
	}
	if status := binary.LittleEndian.Uint16(out[1:3]); status&0x0002 == 0 {
		t.Errorf("DONE status %#x lacks the error bit", status)
	}
}

func TestBuildErrorNumberIsOneTokenOfBuildErrors(t *testing.T) {
	if !bytes.Equal(BuildErrorNumber(206, "x"), BuildErrors([]ErrorToken{{Number: 206, Msg: "x"}})) {
		t.Error("BuildErrorNumber differs from BuildErrors with one error")
	}
}
