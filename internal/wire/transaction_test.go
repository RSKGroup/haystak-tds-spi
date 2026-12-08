// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The requests are the bytes a driver sends SQL Server for BeginTx, Commit, Rollback and a savepoint, as the capture of 2022 holds them.
func TestATransactionManagerRequestIsRead(t *testing.T) {
	for _, c := range []struct {
		name, payload string
		want          TMRequest
	}{
		{"begin", "1600000012000000020000000000000000000100000005000000", TMRequest{Type: TMBegin}},
		{"commit", "1600000012000000020003000000350000000100000007000000", TMRequest{Type: TMCommit}},
		{"rollback", "1600000012000000020004000000350000000100000008000000", TMRequest{Type: TMRollback}},
		{"save", "1600000012000000020000000000000000000100000009000273003100", TMRequest{Type: TMSave, Name: "s1"}},
		{"begin named", "160000001200000002000000000000000000010000000500000274003100", TMRequest{Type: TMBegin, Name: "t1"}},
		{"begin with an isolation level", "1600000012000000020000000000000000000100000005000200", TMRequest{Type: TMBegin, Isolation: 2}},
	} {
		got, ok := DecodeTMRequest(unhex(t, c.payload))
		if !ok || got != c.want {
			t.Errorf("%s: %+v %v, want %+v", c.name, got, ok, c.want)
		}
	}
	const header = "1600000012000000020000000000000000000100" + "0000" // the 22 bytes of the headers
	for _, short := range []string{"", "16000000", "160000001200000002000000000000000000010000000500", "00000000", "00000000" + "0900", header, header + "09", header + "090005" + "7300", "ff000000" + header[8:] + "0900"} {
		if _, ok := DecodeTMRequest(unhex(t, short)); ok {
			t.Errorf("%q is no request", short)
		}
	}
}

// The tokens are the bytes SQL Server 2022 sent for the first transaction of a connection (the capture): the client keeps the 8 bytes for the headers of its next messages.
func TestATransactionIsAnnouncedAsSQLServerAnnouncesIt(t *testing.T) {
	d := TxDescriptor(1)
	if hex.EncodeToString(d[:]) != "0100000035000000" {
		t.Errorf("descriptor %x", d)
	}
	for _, c := range []struct {
		name string
		got  []byte
		want string
	}{
		{"begin", EnvChangeBeginTran(d), "e30b00" + "08" + "08" + "0100000035000000" + "00"},
		{"commit", EnvChangeCommitTran(d), "e30b00" + "09" + "00" + "08" + "0100000035000000"},
		{"rollback", EnvChangeRollbackTran(d), "e30b00" + "0a" + "00" + "08" + "0100000035000000"},
		{"begin done", DoneCommand(CmdBegin, false), "fd0000d400" + "0000000000000000"},
		{"commit done, more follows", DoneCommand(CmdCommit, true), "fd0100d500" + "0000000000000000"},
		{"rollback done", DoneCommand(CmdRollback, false), "fd0000d200" + "0000000000000000"},
		{"save done", DoneCommand(CmdSave, false), "fd0000d600" + "0000000000000000"},
		{"request done", DoneCommand(CmdTM, false), "fd0000fd00" + "0000000000000000"},
	} {
		if want := unhex(t, c.want); !bytes.Equal(c.got, want) {
			t.Errorf("%s: %x, want %x", c.name, c.got, want)
		}
	}
}
