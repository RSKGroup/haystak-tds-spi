// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
)

// A call of sp_executesql that gives the statement and nothing else, as the JDBC driver sends a prepared statement that has no parameter, runs the statement.
func TestAnExecuteSQLCallOfTheStatementAloneRuns(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	u := utf16.Encode([]rune("SELECT 41 + 1"))
	param := []byte{0, 0, 0xE7, 0x40, 0x1F, 0, 0, 0, 0, 0}
	param = binary.LittleEndian.AppendUint16(param, uint16(len(u)*2))
	for _, r := range u {
		param = binary.LittleEndian.AppendUint16(param, r)
	}
	got := sendMessage(t, c, wire.PacketRPC, append([]byte{4, 0, 0, 0, 0xFF, 0xFF, 0x0A, 0, 0, 0}, param...), false)
	if _, n, v, rows := decodeAnswer(got); n != 0 || v != 42 || rows != 1 {
		t.Errorf("Msg %d, value %d, %d rows; want 42 in 1 row (%x)", n, v, rows, got)
	}
}
