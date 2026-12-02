// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func TestADecimalIsWrittenWithItsOwnDigitsAtTheColumnsScale(t *testing.T) {
	col := types.Type{Kind: types.Decimal, Precision: 10, Scale: 2}
	for _, c := range []struct {
		text string
		want []byte
	}{
		{"2.50", []byte{9, 1, 0xFA, 0, 0, 0, 0, 0, 0, 0}},
		{"-2.50", []byte{9, 0, 0xFA, 0, 0, 0, 0, 0, 0, 0}},
		{"2.345", []byte{9, 1, 0xEB, 0, 0, 0, 0, 0, 0, 0}}, // 2.35: rounded half away from zero to the scale
		{"0", []byte{9, 1, 0, 0, 0, 0, 0, 0, 0, 0}},
		{"12345678.90", []byte{9, 1, 0xD2, 0x02, 0x96, 0x49, 0, 0, 0, 0}}, // 1,234,567,890
	} {
		d, _ := sqlvalue.ParseDecimal(c.text)
		if got := encodeValue(col, d); !bytes.Equal(got, c.want) {
			t.Errorf("%s: % x, want % x", c.text, got, c.want)
		}
	}
}

func TestADecimalWiderThanSixtyFourBitsIsWrittenWhole(t *testing.T) {
	col := types.Type{Kind: types.Decimal, Precision: 38, Scale: 0}
	d, _ := sqlvalue.ParseDecimal("99999999999999999999999999999999999999")
	got := encodeValue(col, d)
	if len(got) != 2+16 || got[0] != 17 || got[1] != 1 {
		t.Fatalf("% x", got)
	}
	if want := []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x3F, 0x22, 0x8A, 0x09, 0x7A, 0xC4, 0x86, 0x5A, 0xA8, 0x4C, 0x3B, 0x4B}; !bytes.Equal(got[2:], want) {
		t.Errorf("magnitude % x, want % x", got[2:], want)
	}
}

func TestADecimalTheColumnCannotHoldIsNull(t *testing.T) {
	col := types.Type{Kind: types.Decimal, Precision: 4, Scale: 2}
	d, _ := sqlvalue.ParseDecimal("123.45")
	if got := encodeValue(col, d); !bytes.Equal(got, []byte{0}) {
		t.Errorf("% x, want a NULL", got)
	}
}

func TestAFloatInADecimalColumnIsWrittenAsBefore(t *testing.T) {
	col := types.Type{Kind: types.Decimal, Precision: 10, Scale: 2}
	if got, want := encodeValue(col, 2.5), []byte{9, 1, 0xFA, 0, 0, 0, 0, 0, 0, 0}; !bytes.Equal(got, want) {
		t.Errorf("% x, want % x", got, want)
	}
}
