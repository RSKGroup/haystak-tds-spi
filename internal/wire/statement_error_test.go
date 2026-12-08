// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"encoding/binary"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func lastDone(t *testing.T, b []byte) (status uint16, count uint64) {
	t.Helper()
	d := b[len(b)-13:]
	if d[0] != tokenDone {
		t.Fatalf("the response ends in %#x, want DONE", d[0])
	}
	return binary.LittleEndian.Uint16(d[1:3]), binary.LittleEndian.Uint64(d[5:13])
}

// The DONE of a statement that failed and that the batch goes on after says the error bit and the more bit (1563).
func TestTheDoneOfAFailedStatementSaysMoreFollows(t *testing.T) {
	errs := []ErrorToken{{Number: 8134, State: 1, Class: 16, Msg: "Divide by zero error encountered."}}
	if st, _ := lastDone(t, BuildErrors(errs)); st != 0x0002 {
		t.Errorf("an error that ends the batch: DONE status %#x, want 0x0002", st)
	}
	if st, _ := lastDone(t, BuildErrorsMore(errs, true)); st != 0x0003 {
		t.Errorf("an error the batch goes on after: DONE status %#x, want 0x0003", st)
	}
	if st, _ := lastDone(t, BuildErrorsMore(errs, false)); st != 0x0002 {
		t.Errorf("the last statement's error: DONE status %#x, want 0x0002", st)
	}
	cols := []catalog.Column{{Name: "a", Type: types.Type{Kind: types.Int32}}}
	rows := [][]any{{int64(1)}, {int64(2)}}
	if st, n := lastDone(t, BuildRowsThenErrorsMore(cols, rows, errs, true)); st != 0x0013 || n != 2 {
		t.Errorf("rows then an error the batch goes on after: DONE status %#x count %d, want 0x0013 and 2", st, n)
	}
	if st, n := lastDone(t, BuildRowsThenErrors(cols, rows, errs)); st != 0x0012 || n != 2 {
		t.Errorf("rows then an error that ends the batch: DONE status %#x count %d, want 0x0012 and 2", st, n)
	}
}
