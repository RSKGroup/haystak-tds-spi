// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"math"
	"testing"
)

// A real keeps seven significant digits and a double fifteen, as SQL Server 2022 writes them.
func TestFormatReadsARealAtSevenDigits(t *testing.T) {
	cases := []struct {
		arg  any
		f    string
		want any
	}{
		{float32(1234.5678), "N7", "1,234.5680000"},
		{float32(0.1), "N10", "0.1000000000"},
		{float64(1234.5678), "N7", "1,234.5678000"},
		{math.NaN(), "N2", nil},
		{math.Inf(1), "N2", nil},
		{math.Inf(-1), "N2", nil},
		{"abc", "N2", nil},
	}
	for _, c := range cases {
		if got := registry["FORMAT"]([]any{c.arg, c.f}); got != c.want {
			t.Errorf("FORMAT(%v, %q) = %#v, want %#v", c.arg, c.f, got, c.want)
		}
	}
}

// The digits fill the placeholders from the right across the text between them, as SQL Server writes them.
func TestFormatSpreadsDigitsOverPlaceholdersSeparatedByText(t *testing.T) {
	for _, c := range []struct {
		arg  any
		f    string
		want string
	}{
		{int64(1234), "0x0", "123x4"},
		{int64(1234), "(###) ###-####", "() -1234"},
		{int64(1234), "0-0", "123-4"},
		{float64(1234.5), "0x0", "123x5"},
		{int64(0), "0x0", "0x0"},
		{int64(-1234), "0x0;(0x0)", "(123x4)"},
	} {
		if got := registry["FORMAT"]([]any{c.arg, c.f}); got != c.want {
			t.Errorf("FORMAT(%v, %q) = %#v, want %q", c.arg, c.f, got, c.want)
		}
	}
}
