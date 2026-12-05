// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"strings"
	"testing"
)

// Each want is SQL Server 2022's answer: the decimals are cut until the number fits the width, a whole part that does not fit is stars, and 17 significant digits are read.
func TestSTRShortensTheDecimalsToTheWidthAndFillsAWholePartThatDoesNotFitWithStars(t *testing.T) {
	cases := []struct {
		f      float64
		length int64
		dec    int64
		want   string
	}{
		{1234.5678, 8, 2, " 1234.57"},
		{1234.5678, 5, 2, " 1235"},
		{1234.5678, 4, 2, "1235"},
		{1234.5678, 3, 2, "***"},
		{99.96, 5, 1, "100.0"},
		{99.96, 4, 1, "****"},
		{-99.96, 5, 1, "*****"},
		{-9.5, 5, 3, "-9.50"},
		{-0.4, 5, 0, "   -0"},
		{0.4, 1, 0, "0"},
		{2.675, 8, 2, "    2.67"},
		{0.5, 3, 0, "  1"},
		{-0.5, 3, 0, " -1"},
		{0.1, 30, 16, "            0.1000000000000000"},
		{0.1, 30, 17, "            0.1000000000000000"},
		{1e15 / 3, 30, 16, "333333333333333.31000000000000"},
		{123456789.123456789, 20, 9, " 123456789.123456790"},
		{5e9, 12, 3, "5000000000.0"},
		{1e20, 8, 0, "********"},
		{1e20, 21, 0, "100000000000000000000"},
		{1.5, 8, 2147483647, "1.500000"},
	}
	for _, c := range cases {
		if got := registry["STR"]([]any{c.f, c.length, c.dec}); got != c.want {
			t.Errorf("STR(%v, %d, %d) = %#v, want %#v", c.f, c.length, c.dec, got, c.want)
		}
	}
}

func TestSTRAnswersNullForALengthOrDecimalsOutOfRangeAndTakesNullDecimalsAsZero(t *testing.T) {
	cases := []struct {
		args []any
		want any
	}{
		{[]any{1.5, int64(0), int64(2)}, nil},
		{[]any{1.5, int64(-1), int64(2)}, nil},
		{[]any{1.5, int64(8001), int64(2)}, nil},
		{[]any{1.5, int64(8), int64(-1)}, nil},
		{[]any{1.5, nil, int64(2)}, nil},
		{[]any{nil, int64(8), int64(2)}, nil},
		{[]any{1.5, int64(8), nil}, "       2"},
		{[]any{1.5}, "         2"},
	}
	for _, c := range cases {
		if got := registry["STR"](c.args); got != c.want {
			t.Errorf("STR(%v) = %#v, want %#v", c.args, got, c.want)
		}
	}
}

func TestSTRReadsSeventeenDigitsOfAFloatTheWidthOf8000AndTheDecimalsOfMaxInt(t *testing.T) {
	got, _ := registry["STR"]([]any{1e300, int64(400), int64(0)}).(string)
	if len(got) != 400 || !strings.HasPrefix(got, strings.Repeat(" ", 99)+"1000000000000000100") {
		t.Errorf("STR(1e300, 400, 0) = %q", got)
	}
	if got, _ := registry["STR"]([]any{1e300, int64(8000), int64(0)}).(string); len(got) != 8000 || got[:7999-300] != strings.Repeat(" ", 7999-300) {
		t.Errorf("STR(1e300, 8000, 0) has %d characters", len(got))
	}
}
