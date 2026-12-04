// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var (
	moneyCol      = types.Type{Kind: types.Decimal, Precision: 19, Scale: 4, Name: "money"}
	smallMoneyCol = types.Type{Kind: types.Decimal, Precision: 10, Scale: 4, Name: "smallmoney"}
)

func TestAMoneyColumnIsMONEYN(t *testing.T) {
	if got, want := typeInfo(moneyCol), []byte{0x6E, 8}; !bytes.Equal(got, want) {
		t.Errorf("money % x, want % x", got, want)
	}
	if got, want := typeInfo(smallMoneyCol), []byte{0x6E, 4}; !bytes.Equal(got, want) {
		t.Errorf("smallmoney % x, want % x", got, want)
	}
}

func TestAMoneyIsWrittenAsItsHighWordThenItsLowWord(t *testing.T) {
	for _, c := range []struct {
		name string
		col  types.Type
		text string
		want []byte
	}{
		{"five", moneyCol, "5.0000", []byte{8, 0, 0, 0, 0, 0x50, 0xC3, 0, 0}},
		{"minus one", moneyCol, "-1.0000", []byte{8, 0xFF, 0xFF, 0xFF, 0xFF, 0xF0, 0xD8, 0xFF, 0xFF}},
		{"the maximum", moneyCol, "922337203685477.5807", []byte{8, 0xFF, 0xFF, 0xFF, 0x7F, 0xFF, 0xFF, 0xFF, 0xFF}},
		{"the minimum", moneyCol, "-922337203685477.5808", []byte{8, 0x00, 0x00, 0x00, 0x80, 0x00, 0x00, 0x00, 0x00}},
		{"a unit", moneyCol, "0.0001", []byte{8, 0, 0, 0, 0, 1, 0, 0, 0}},
		{"past 32 bits", moneyCol, "429496.7296", []byte{8, 1, 0, 0, 0, 0, 0, 0, 0}},
		{"smallmoney five", smallMoneyCol, "5.0000", []byte{4, 0x50, 0xC3, 0, 0}},
		{"smallmoney minus one", smallMoneyCol, "-1.0000", []byte{4, 0xF0, 0xD8, 0xFF, 0xFF}},
		{"smallmoney maximum", smallMoneyCol, "214748.3647", []byte{4, 0xFF, 0xFF, 0xFF, 0x7F}},
		{"smallmoney minimum", smallMoneyCol, "-214748.3648", []byte{4, 0x00, 0x00, 0x00, 0x80}},
	} {
		d, ok := sqlvalue.ParseDecimal(c.text)
		if !ok {
			t.Fatalf("%s: %s is no decimal", c.name, c.text)
		}
		if got := encodeValue(c.col, d); !bytes.Equal(got, c.want) {
			t.Errorf("%s: % x, want % x", c.name, got, c.want)
		}
	}
}

func TestANullMoneyIsLengthZero(t *testing.T) {
	for _, col := range []types.Type{moneyCol, smallMoneyCol} {
		if got := encodeValue(col, nil); !bytes.Equal(got, []byte{0}) {
			t.Errorf("%s: % x, want a NULL", col.Name, got)
		}
	}
}

func TestAnAmountTheColumnCannotHoldIsNull(t *testing.T) {
	d, _ := sqlvalue.ParseDecimal("214748.3648")
	if got := encodeValue(smallMoneyCol, d); !bytes.Equal(got, []byte{0}) {
		t.Errorf("% x, want a NULL", got)
	}
}

func TestAFloatInAMoneyColumnIsRoundedToFourPlaces(t *testing.T) {
	if got, want := encodeValue(moneyCol, 2.5), []byte{8, 0, 0, 0, 0, 0xA8, 0x61, 0, 0}; !bytes.Equal(got, want) {
		t.Errorf("% x, want % x", got, want)
	}
}

func TestADecimalColumnNamedMoneyOnlyByAFloatKindIsStillAFloat(t *testing.T) {
	col := types.Type{Kind: types.Float64, Name: "money"}
	if got, want := typeInfo(col), []byte{0x6D, 8}; !bytes.Equal(got, want) {
		t.Errorf("% x, want % x", got, want)
	}
}
