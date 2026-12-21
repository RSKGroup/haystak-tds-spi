// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
)

// messageTokens names the tokens of a response: a message with its number, state and class, a DONE with its status and, for a message, its command, and the others as txTokens does.
func messageTokens(t *testing.T, p []byte) []string {
	t.Helper()
	var out []string
	fixed := 0 // the bytes of a value of the column, where it is a fixed type
	for len(p) > 0 {
		switch p[0] {
		case 0xAB:
			out = append(out, fmt.Sprintf("INFO %d s%d c%d", binary.LittleEndian.Uint32(p[3:7]), p[7], p[8]))
			p = p[3+int(binary.LittleEndian.Uint16(p[1:3])):]
		case 0xAA:
			out = append(out, fmt.Sprintf("ERROR %d", binary.LittleEndian.Uint32(p[3:7])))
			p = p[3+int(binary.LittleEndian.Uint16(p[1:3])):]
		case 0xFD:
			cmd := binary.LittleEndian.Uint16(p[3:5])
			if cmd == 246 || cmd == 247 {
				out = append(out, fmt.Sprintf("DONE %#04x cmd %d", binary.LittleEndian.Uint16(p[1:3]), cmd))
			} else {
				out = append(out, fmt.Sprintf("DONE %#04x", binary.LittleEndian.Uint16(p[1:3])))
			}
			p = p[13:]
		case 0x81:
			out = append(out, "COLMETADATA")
			typeLen := 2
			if fixed = fixedWidthOfType[p[3+4+2]]; fixed != 0 {
				typeLen = 1
			}
			p = p[3+4+2+typeLen+1+2*int(p[3+4+2+typeLen]):]
		case 0xD1:
			out = append(out, "ROW")
			if fixed != 0 {
				p = p[1+fixed:]
			} else {
				p = p[2+int(p[1]):]
			}
		default:
			t.Fatalf("token %#x in the response", p[0])
		}
	}
	return out
}

// What a client reads for a PRINT and a RAISERROR, as the capture of SQL Server 2022 shows it: the message, then a DONE of the command of the statement (247 for PRINT, 246 for RAISERROR) with the more bit where anything follows (1580).
func TestAMessageIsFollowedByTheDoneOfItsStatement(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	for _, tc := range []struct {
		sql  string
		want []string
	}{
		{"PRINT 'a'", []string{"INFO 0 s1 c0", "DONE 0x0000 cmd 247"}},
		{"PRINT 'a'; PRINT 'b'", []string{"INFO 0 s1 c0", "DONE 0x0001 cmd 247", "INFO 0 s1 c0", "DONE 0x0000 cmd 247"}},
		{"SELECT 1 AS a; PRINT 'x'; SELECT 2 AS b", []string{"COLMETADATA", "ROW", "DONE 0x0011", "INFO 0 s1 c0", "DONE 0x0001 cmd 247", "COLMETADATA", "ROW", "DONE 0x0010"}},
		{"SELECT 1 AS a; PRINT 'x'", []string{"COLMETADATA", "ROW", "DONE 0x0011", "INFO 0 s1 c0", "DONE 0x0000 cmd 247"}},
		{"RAISERROR('r', 10, 1); SELECT 1 AS a", []string{"INFO 50000 s1 c0", "DONE 0x0001 cmd 246", "COLMETADATA", "ROW", "DONE 0x0010"}},
		{"RAISERROR('r', 5, 3) WITH NOWAIT", []string{"INFO 50000 s3 c5", "DONE 0x0000 cmd 246"}},
		{"RAISERROR('r', 0, 0)", []string{"INFO 50000 s0 c0", "DONE 0x0000 cmd 246"}},
		{"PRINT 'a'; RAISERROR('e', 16, 1)", []string{"INFO 0 s1 c0", "DONE 0x0001 cmd 247", "ERROR 50000", "DONE 0x0002"}},
		{"RAISERROR('e', 16, 1); PRINT 'a'", []string{"ERROR 50000", "DONE 0x0003", "INFO 0 s1 c0", "DONE 0x0000 cmd 247"}},
	} {
		got := messageTokens(t, sendBatch(t, c, tc.sql, false))
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s\n got %v\nwant %v", tc.sql, got, tc.want)
		}
	}
}

// A message with no command of its own (the ones sp_helpconstraint sends) is left to the DONE that ends the batch; one with a command is closed by its DONE and the batch ends with it (1580).
func TestAMessageWithACommandNeedsNoDoneAfterIt(t *testing.T) {
	m := engine.Info{Number: 0, State: 1, Message: "a", Command: 247}
	token := wire.BuildInfo(wire.InfoToken{Msg: "a", State: 1})
	got, err := buildResponse([]engine.Result{{Info: &m}}, "")
	if err != nil {
		t.Fatal(err)
	}
	want := append(append([]byte(nil), token...), wire.DoneCommand(247, false)...)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the response is\n% x\nwant\n% x", got, want)
	}
}
