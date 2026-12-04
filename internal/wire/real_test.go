// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"math"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var realCol = types.Type{Kind: types.Float64, Name: "real", Nullable: true}

func TestARealColumnIsFLTNOfFourBytes(t *testing.T) {
	if got, want := typeInfo(realCol), []byte{0x6D, 4}; !bytes.Equal(got, want) {
		t.Errorf("real % x, want % x", got, want)
	}
	if got, want := typeInfo(types.Type{Kind: types.Float64}), []byte{0x6D, 8}; !bytes.Equal(got, want) {
		t.Errorf("float % x, want % x", got, want)
	}
}

func TestARealIsWrittenAsItsFloat32(t *testing.T) {
	for _, c := range []struct {
		name string
		v    float64
		want []byte
	}{
		{"zero", 0, []byte{4, 0, 0, 0, 0}},
		{"one", 1, []byte{4, 0, 0, 0x80, 0x3F}},
		{"a tenth", float64(float32(0.1)), []byte{4, 0xCD, 0xCC, 0xCC, 0x3D}},
		{"a tenth as the double it was written", 0.1, []byte{4, 0xCD, 0xCC, 0xCC, 0x3D}},
		{"minus two", -2, []byte{4, 0, 0, 0, 0xC0}},
		{"the largest real", math.MaxFloat32, []byte{4, 0xFF, 0xFF, 0x7F, 0x7F}},
	} {
		if got := encodeValue(realCol, c.v); !bytes.Equal(got, c.want) {
			t.Errorf("%s: % x, want % x", c.name, got, c.want)
		}
	}
}

func TestANullRealIsAZeroLength(t *testing.T) {
	if got := encodeValue(realCol, nil); !bytes.Equal(got, []byte{0}) {
		t.Errorf("% x, want a NULL", got)
	}
}

func TestAFloatIsStillEightBytes(t *testing.T) {
	got := encodeValue(types.Type{Kind: types.Float64}, 0.1)
	if want := []byte{8, 0x9A, 0x99, 0x99, 0x99, 0x99, 0x99, 0xB9, 0x3F}; !bytes.Equal(got, want) {
		t.Errorf("% x, want % x", got, want)
	}
}
