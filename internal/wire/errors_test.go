// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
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

// A recursive WITH that runs past its limit stops after the rows it sent: the rows, then an ERROR token for the error, then one DONE with the error bit that counts the rows.
func TestBuildRowsThenErrorsSendsTheRowsBeforeTheError(t *testing.T) {
	cols := []catalog.Column{{Name: "n", Type: types.Type{Kind: types.Int32}}}
	out := BuildRowsThenErrors(cols, [][]any{{int32(1)}, {int32(2)}}, []ErrorToken{{Number: 530, Msg: "stop"}})
	rest := out[len(colMetadata(cols)):]
	rows := 0
	for len(rest) > 0 && rest[0] == tokenRow {
		rows++
		rest = rest[1+5:]
	}
	if rows != 2 {
		t.Fatalf("%d ROW tokens before the error, want 2", rows)
	}
	if len(rest) == 0 || rest[0] != tokenError || binary.LittleEndian.Uint32(rest[3:7]) != 530 {
		t.Fatalf("after the rows: % x, want the ERROR token of Msg 530", rest)
	}
	size := int(binary.LittleEndian.Uint16(rest[1:3]))
	rest = rest[3+size:]
	if len(rest) != 13 || rest[0] != tokenDone {
		t.Fatalf("after the error: % x, want one DONE", rest)
	}
	if status := binary.LittleEndian.Uint16(rest[1:3]); status&0x0002 == 0 || status&DoneCount == 0 {
		t.Errorf("DONE status %#x lacks the error bit or the count bit", status)
	}
	if n := binary.LittleEndian.Uint64(rest[5:13]); n != 2 {
		t.Errorf("DONE counts %d rows, want 2", n)
	}
}
