// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
)

const varianceOverflow = "8115 Arithmetic overflow error converting expression to data type float."

func floatValues(vals ...string) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = "(CAST(" + v + " AS float))"
	}
	return "(VALUES " + strings.Join(parts, ",") + ") AS v(x)"
}

// STDEV, STDEVP, VAR and VARP are error 8115 where the sum, the sum of squares or the square of the sum passes a float, as the sum of floats is, in an aggregate and over a window.
func TestAVarianceThatPassesAFloatIsError8115(t *testing.T) {
	var cases []serverCase
	for _, fn := range []string{"STDEV", "STDEVP", "VAR", "VARP"} {
		for _, vals := range [][]string{
			{"1e308", "-1e308"}, {"1e200", "-1e200"}, {"1e200", "1e200"}, {"1e154", "-1e154"}, {"1e160", "1e160"},
			{"1e300", "1e300", "1e300"}, {"1e307", "1e307", "1e307", "1e307"}, {"1e308", "0"}, {"1.7e308", "-1.7e308"}, {"1e154", "1e154", "-1e154"},
		} {
			cases = append(cases,
				serverCase{"SELECT " + fn + "(x) FROM " + floatValues(vals...), "", []string{varianceOverflow}},
				serverCase{"SELECT " + fn + "(x) OVER () FROM " + floatValues(vals...), "", []string{varianceOverflow}},
			)
		}
		hundred := make([]string, 100)
		for i := range hundred {
			hundred[i] = "1.2e153"
		}
		cases = append(cases, serverCase{"SELECT " + fn + "(x) FROM " + floatValues(hundred...), "", []string{varianceOverflow}})
	}
	checkServerCases(t, cases)
}

func TestAVarianceThatStaysInAFloatIsAnswered(t *testing.T) {
	ten := make([]string, 10)
	for i := range ten {
		ten[i] = "1e153"
	}
	checkServerCases(t, []serverCase{
		{"SELECT VAR(x) FROM " + floatValues("1e150", "2e150", "3e150"), "1.0000000000000006e+300", nil},
		{"SELECT VARP(x) FROM " + floatValues("1e150", "2e150", "3e150"), "6.666666666666671e+299", nil},
		{"SELECT VAR(x) FROM " + floatValues(ten...), "0", nil},
		{"SELECT STDEV(x) FROM " + floatValues("1e100", "1e101"), "6.3639610306789266e+100", nil},
		{"SELECT VAR(x) FROM " + floatValues("1e100", "1e101"), "4.049999999999999e+201", nil},
		{"SELECT VAR(x) FROM " + floatValues("5", "5.0000001"), "0", nil},
	})
}
