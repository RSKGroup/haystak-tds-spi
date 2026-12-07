// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"testing"
)

func TestTheResetBitOfTheFirstPacketMarksTheMessage(t *testing.T) {
	payload := bytes.Repeat([]byte("ab"), 100)
	for _, c := range []struct {
		name   string
		reset  bool
		packet int
	}{{"one packet, no bit", false, 4096}, {"one packet, bit", true, 4096}, {"several packets, bit", true, headerSize + 32}, {"several packets, no bit", false, headerSize + 32}} {
		var buf bytes.Buffer
		if err := WriteMessage(&buf, Message{Type: PacketSQLBatch, Payload: payload, Reset: c.reset}, c.packet); err != nil {
			t.Fatal(err)
		}
		raw := buf.Bytes()
		for at, first := 0, true; at < len(raw); first = false {
			size := int(raw[at+2])<<8 | int(raw[at+3])
			if got := raw[at+1]&statusReset != 0; got != (c.reset && first) {
				t.Errorf("%s: packet at %d carries the bit %v", c.name, at, got)
			}
			at += size
		}
		out, err := ReadMessage(&buf)
		if err != nil {
			t.Fatal(err)
		}
		if out.Reset != c.reset || !bytes.Equal(out.Payload, payload) {
			t.Errorf("%s: read back reset %v with %d bytes", c.name, out.Reset, len(out.Payload))
		}
	}
}

func TestTheResetAcknowledgementIsTheEnvChangeSQLServerSends(t *testing.T) {
	if got, want := EnvChangeResetAck(), []byte{0xE3, 0x03, 0x00, 0x12, 0x00, 0x00}; !bytes.Equal(got, want) {
		t.Errorf("acknowledgement % x, want % x", got, want)
	}
}
