// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"bytes"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// A text column cast to a varbinary is the bytes it is stored in: one a character for a varchar, two a character in little-endian for an nvarchar; DATALENGTH counts the same bytes.
func TestATextColumnAsABinaryIsTheBytesItIsStoredIn(t *testing.T) {
	toBinary := func(col string) *tds.ValueExpr {
		return &tds.ValueExpr{Kind: tds.ValCast, Cast: "VARBINARY", CastLen: 16, Left: colOf(col)}
	}
	length := func(col string) *tds.ValueExpr {
		return &tds.ValueExpr{Kind: tds.ValFunc, Func: "DATALENGTH", Args: []*tds.ValueExpr{colOf(col)}}
	}
	cases := []struct {
		name  string
		col   string
		row   []any
		bytes []byte
		size  int64
	}{
		{"a varchar", "t", []any{"AB"}, []byte{0x41, 0x42}, 2},
		{"an nvarchar", "n", []any{nil, "AB"}, []byte{0x41, 0x00, 0x42, 0x00}, 4},
		{"an nvarchar past a byte", "n", []any{nil, "ō"}, []byte{0x4D, 0x01}, 2},
	}
	for _, c := range cases {
		got, err := castRun(toBinary(c.col), c.row)
		if b, _ := got.([]byte); err != nil || !bytes.Equal(b, c.bytes) {
			t.Errorf("%s: CAST gave %#v, %v, want % X", c.name, got, err, c.bytes)
		}
		n, err := castRun(length(c.col), c.row)
		if err != nil || n != c.size {
			t.Errorf("%s: DATALENGTH gave %#v, %v, want %d", c.name, n, err, c.size)
		}
	}
}
