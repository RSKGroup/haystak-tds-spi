// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"testing"
)

// tokenKinds names the tokens of a response of one-column integer sets: the sets, the rows, the errors and the DONE of each with its status.
func tokenKinds(t *testing.T, p []byte) []string {
	t.Helper()
	var out []string
	fixed := 0 // the bytes of a value of the column, where it is a fixed type
	for len(p) > 0 {
		switch p[0] {
		case 0xAA, 0xAB, 0xE3:
			name := map[byte]string{0xAA: "ERROR", 0xAB: "INFO", 0xE3: "ENV"}[p[0]]
			if p[0] == 0xAA {
				name = fmt.Sprintf("ERROR %d", binary.LittleEndian.Uint32(p[3:7]))
			}
			out = append(out, name)
			p = p[3+int(binary.LittleEndian.Uint16(p[1:3])):]
		case 0xFD:
			out = append(out, fmt.Sprintf("DONE %#04x", binary.LittleEndian.Uint16(p[1:3])))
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

// A statement that fails in the middle of a batch is sent as its error and a DONE that says more follows; a batch-ending error closes the response (1563).
func TestAStatementErrorInTheMiddleOfABatchIsSentBetweenTheSetsAroundIt(t *testing.T) {
	c := signIn(t, startGateway(t), "ada", "pw")
	defer c.Close()
	cases := []struct {
		sql  string
		want []string
	}{
		{"SELECT 1 AS a; SELECT 1/0; SELECT 2 AS b",
			[]string{"COLMETADATA", "ROW", "DONE 0x0011", "ERROR 8134", "DONE 0x0003", "COLMETADATA", "ROW", "DONE 0x0010"}},
		{"SELECT 1 AS a; SELECT CAST('x' AS int); SELECT 2 AS b",
			[]string{"COLMETADATA", "ROW", "DONE 0x0011", "ERROR 245", "DONE 0x0002"}},
		{"SELECT 1/0; SELECT 1/0",
			[]string{"ERROR 8134", "DONE 0x0003", "ERROR 8134", "DONE 0x0002"}},
		{"SET XACT_ABORT ON; SELECT 1 AS a; SELECT 1/0; SELECT 2 AS b",
			[]string{"COLMETADATA", "ROW", "DONE 0x0011", "ERROR 8134", "DONE 0x0002"}},
		{"SET XACT_ABORT OFF; SELECT 1 AS a; SELECT 1/0; SELECT @@ERROR AS e",
			[]string{"COLMETADATA", "ROW", "DONE 0x0011", "ERROR 8134", "DONE 0x0003", "COLMETADATA", "ROW", "DONE 0x0010"}},
	}
	for _, c2 := range cases {
		if got := tokenKinds(t, sendBatch(t, c, c2.sql, false)); !reflect.DeepEqual(got, c2.want) {
			t.Errorf("%s\n got %v\nwant %v", c2.sql, got, c2.want)
		}
	}
}
