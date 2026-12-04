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

// Known limit: SQL Server spreads the digits over placeholders that literal text separates (123x5 for 1234.5 with 0x0); the gateway answers NULL.
func TestFormatPlaceholdersSeparatedByTextAreAKnownLimit(t *testing.T) {
	for _, f := range []string{"0x0", "(###) ###-####", "0-0"} {
		if got := registry["FORMAT"]([]any{int64(1234), f}); got != nil {
			t.Errorf("FORMAT(1234, %q) = %#v, want NULL", f, got)
		}
	}
}
