// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package format_test

import (
	"math"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue/format"
)

// Each answer is SQL Server 2022's for FORMAT of a number in the default culture.
func TestNumberWritesAsFormatDoes(t *testing.T) {
	dec := func(text string) sqlvalue.Decimal {
		d, ok := sqlvalue.ParseDecimal(text)
		if !ok {
			t.Fatalf("not a decimal: %s", text)
		}
		return d
	}
	for _, c := range []struct {
		v    any
		f    string
		want string
	}{
		{dec("1234.5"), "C", "$1,234.50"},
		{dec("1234.5"), "P", "123,450.00%"},
		{dec("1234.5"), "E", "1.234500E+003"},
		{dec("1234.5"), "#,##0.00", "1,234.50"},
		{dec("1234.5"), "N100", "N11235"},
		{dec("1234.5"), "N2", "1,234.50"},
		{int64(255), "X", "FF"},
		{format.Whole{V: -1, Bits: 16}, "X", "FFFF"},
		{format.Whole{V: -1, Bits: 64}, "X", "FFFFFFFFFFFFFFFF"},
		{float64(1234.5678), "N7", "1,234.5678000"},
		{float32(1234.5678), "N7", "1,234.5680000"},
		{int64(5), "000", "005"},
	} {
		got, ok := format.Number(c.v, c.f)
		if !ok || got != c.want {
			t.Errorf("Number(%v, %q) = %q, %v; want %q", c.v, c.f, got, ok, c.want)
		}
	}
}

// A value that is no number, and a pattern .NET refuses, are not written.
func TestNumberRefusesWhatFormatAnswersNull(t *testing.T) {
	for _, c := range []struct {
		v any
		f string
	}{
		{"1234", "N0"},
		{true, "N0"},
		{time.Now(), "N0"},
		{nil, "N0"},
		{math.NaN(), "N2"},
		{math.Inf(1), "N2"},
	} {
		if got, ok := format.Number(c.v, c.f); ok {
			t.Errorf("Number(%v, %q) = %q, want no answer", c.v, c.f, got)
		}
	}
}
