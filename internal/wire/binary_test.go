// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestABinaryColumnIsBIGBINARYAndAVarbinaryColumnIsBIGVARBINARY(t *testing.T) {
	for _, c := range []struct {
		name string
		col  types.Type
		want []byte
	}{
		{"binary(4)", types.Type{Kind: types.Bytes, Name: "binary", MaxLen: 4}, []byte{0xAD, 4, 0}},
		{"varbinary(4)", types.Type{Kind: types.Bytes, Name: "varbinary", MaxLen: 4}, []byte{0xA5, 4, 0}},
		{"varbinary(8000)", types.Type{Kind: types.Bytes, Name: "varbinary", MaxLen: 8000}, []byte{0xA5, 0x40, 0x1F}},
		{"a binary of no length", types.Type{Kind: types.Bytes}, []byte{0xA5, 0x40, 0x1F}},
		{"varbinary(max)", types.Type{Kind: types.Bytes, Name: "varbinary", MaxLen: -1}, []byte{0xA5, 0xFF, 0xFF}},
	} {
		if got := typeInfo(c.col); !bytes.Equal(got, c.want) {
			t.Errorf("%s: % x, want % x", c.name, got, c.want)
		}
	}
}

func TestABinaryValueIsWrittenWithItsLength(t *testing.T) {
	short := types.Type{Kind: types.Bytes, Name: "varbinary", MaxLen: 4}
	for _, c := range []struct {
		name string
		v    any
		want []byte
	}{
		{"two bytes", []byte{1, 2}, []byte{2, 0, 1, 2}},
		{"no bytes", []byte{}, []byte{0, 0}},
		{"NULL", nil, []byte{0xFF, 0xFF}},
	} {
		if got := encodeValue(short, c.v); !bytes.Equal(got, c.want) {
			t.Errorf("%s: % x, want % x", c.name, got, c.want)
		}
	}
}

func TestAVarbinaryMaxValueIsWrittenAsPLP(t *testing.T) {
	max := types.Type{Kind: types.Bytes, Name: "varbinary", MaxLen: -1}
	for _, c := range []struct {
		name string
		v    any
		want []byte
	}{
		{"three bytes", []byte{1, 2, 3}, []byte{3, 0, 0, 0, 0, 0, 0, 0, 3, 0, 0, 0, 1, 2, 3, 0, 0, 0, 0}},
		{"no bytes", []byte{}, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{"NULL", nil, []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}},
	} {
		if got := encodeValue(max, c.v); !bytes.Equal(got, c.want) {
			t.Errorf("%s: % x, want % x", c.name, got, c.want)
		}
	}
	big := bytes.Repeat([]byte{7}, 1<<20+5)
	got := encodeValue(max, big)
	if want := 8 + 4 + 1<<20 + 4 + 5 + 4; len(got) != want {
		t.Fatalf("a value of two chunks is %d bytes, want %d", len(got), want)
	}
	if !bytes.Equal(got[8:12], []byte{0, 0, 0x10, 0}) || !bytes.Equal(got[12+1<<20:12+1<<20+4], []byte{5, 0, 0, 0}) {
		t.Errorf("chunk lengths % x and % x, want 1048576 and 5", got[8:12], got[12+1<<20:12+1<<20+4])
	}
}
