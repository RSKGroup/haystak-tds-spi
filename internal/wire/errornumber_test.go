// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"encoding/binary"
	"testing"
)

// The ERROR token carries the number it is given, 0 for BuildError, so a client reading Msg 8169 sees SQL Server's number.
func TestBuildErrorNumberWritesTheNumber(t *testing.T) {
	if n := binary.LittleEndian.Uint32(BuildErrorNumber(8169, "x")[3:7]); n != 8169 {
		t.Errorf("error number %d, want 8169", n)
	}
	if n := binary.LittleEndian.Uint32(BuildError("x")[3:7]); n != 0 {
		t.Errorf("BuildError number %d, want 0", n)
	}
	if got := BuildErrorNumber(206, "same text"); len(got) != len(BuildError("same text")) {
		t.Errorf("a numbered token is %d bytes, a plain one %d", len(got), len(BuildError("same text")))
	}
}
