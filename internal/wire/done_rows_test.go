// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"encoding/hex"
	"testing"
)

// The DONE of a statement that wrote rows names its command and carries the count, as SQL Server 2022 sends it: a JDBC driver reads the count of an update only from a DONE that names INSERT, UPDATE, DELETE or SELECT INTO (2066). The bytes are the oracle's.
func TestADoneOfAStatementThatWroteNamesItsCommand(t *testing.T) {
	for _, c := range []struct {
		name string
		n    uint64
		cmd  uint16
		more bool
		want string
	}{
		{"INSERT of one row", 1, 195, false, "fd1000c3000100000000000000"},
		{"INSERT of one row, a statement follows", 1, 195, true, "fd1100c3000100000000000000"},
		{"UPDATE of one row", 1, 197, false, "fd1000c5000100000000000000"},
		{"DELETE of two rows", 2, 196, false, "fd1000c4000200000000000000"},
		{"SELECT INTO of two rows", 2, 194, false, "fd1000c2000200000000000000"},
		{"a statement that names none", 3, 0, true, "fd110000000300000000000000"},
	} {
		if got := hex.EncodeToString(DoneRows(c.n, c.cmd, c.more)); got != c.want {
			t.Errorf("%s: DONE %s, want %s", c.name, got, c.want)
		}
	}
}
