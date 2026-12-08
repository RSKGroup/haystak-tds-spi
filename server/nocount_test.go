// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"encoding/binary"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// countBits is whether the DONE that closes each result of a batch carries the count bit (the status word is the two bytes after the token, 13 bytes from the end of the response).
func countBits(t *testing.T, res []engine.Result) []bool {
	t.Helper()
	var out []bool
	for _, r := range res {
		resp, err := buildBatchResponse([]engine.Result{r}, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, binary.LittleEndian.Uint16(resp[len(resp)-12:])&0x0010 != 0)
	}
	return out
}

// A set of rows is closed by a DONE that carries the count bit, and by one that does not once SET NOCOUNT ON is in force; a statement that makes or drops a table sends no result and so no count (F19, F22).
func TestTheDoneOfASetOfRowsCarriesTheCountBitUnlessNoCountIsOn(t *testing.T) {
	sess := engine.NewSession(inmem.New(), "")
	for _, c := range []struct {
		sql  string
		want []bool
	}{
		{"SELECT 1 AS a", []bool{true}},
		{"SET NOCOUNT ON", nil},
		{"SELECT 1 AS a", []bool{false}},
		{"SELECT 1 AS a; SELECT 2 AS b", []bool{false, false}},
		{"SET NOCOUNT OFF; SELECT 1 AS a; SELECT 2 AS b", []bool{true, true}},
		{"CREATE TABLE #t (a int)", nil},
		{"SELECT 1 AS a; CREATE TABLE #u (a int); SELECT 2 AS b", []bool{true, true}},
		{"SET NOCOUNT ON; SELECT 1 AS a; SET NOCOUNT OFF; SELECT 2 AS b", []bool{false, true}},
		{"DROP TABLE #t", nil},
	} {
		res, _, err := sess.ExecBatch(context.Background(), c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		got := countBits(t, res)
		if len(got) != len(c.want) {
			t.Errorf("%s: %d results, want %d", c.sql, len(got), len(c.want))
			continue
		}
		for i := range c.want {
			if got[i] != c.want[i] {
				t.Errorf("%s: the DONE of result %d has the count bit %v, want %v", c.sql, i, got[i], c.want[i])
			}
		}
	}
}
