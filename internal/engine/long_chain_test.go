// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
	"time"
)

func chainOf(n int, terms ...string) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = terms[i%len(terms)]
	}
	return strings.Join(parts, "+")
}

func timedChain(t *testing.T, limit time.Duration, c serverCase) {
	t.Helper()
	start := time.Now()
	checkServerCases(t, []serverCase{c})
	if d := time.Since(start); d > limit {
		t.Fatalf("%.40s... took %v", c.sql, d)
	}
}

func TestAChainOfAdditionsOfTwelveTermsIsNotSlow(t *testing.T) {
	for _, c := range []serverCase{
		{"SELECT " + chainOf(12, "'a'"), strings.Repeat("a", 12), nil},
		{"SELECT " + chainOf(12, "CHAR(65)"), strings.Repeat("A", 12), nil},
		{"SELECT " + chainOf(12, "1", "'1'"), "12", nil},
	} {
		timedChain(t, 2*time.Second, c)
	}
}

// A chain of + reads in time that grows with its length, not with a power of it: each step types its left side once.
func TestALongChainOfAdditionsIsTypedOncePerStep(t *testing.T) {
	for _, c := range []serverCase{
		{"SELECT " + chainOf(30, "'a'"), strings.Repeat("a", 30), nil},
		{"SELECT " + chainOf(30, "1", "'1'"), "30", nil},
		{"SELECT " + chainOf(30, "CHAR(65)"), strings.Repeat("A", 30), nil},
		{"SELECT " + chainOf(30, "1.5", "'1'"), "37.5", nil},
		{"SELECT " + chainOf(30, "x") + " FROM (VALUES ('ab')) v(x)", strings.Repeat("ab", 30), nil},
		{"SELECT 1 WHERE " + chainOf(30, "'a'") + " = '" + strings.Repeat("a", 30) + "'", "1", nil},
		{"SELECT " + chainOf(30, "CAST(1 AS bit)", "'1'"), "", []string{"402 The data types bit and varchar are incompatible in the add operator."}},
	} {
		timedChain(t, 5*time.Second, c)
	}
}
