// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// STRING_AGG writes a bit as 1 or 0 (1356).
func TestStringAggWritesABitAsOneOrZero(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT STRING_AGG(CAST(id AS bit), ',') FROM T", "1,1,1,1,1,1,1", nil},
		{"SELECT STRING_AGG(CAST(id - 1 AS bit), ',') FROM T", "0,1,1,1,1,1,1", nil},
		{"SELECT g, STRING_AGG(CAST(id - 4 AS bit), '') FROM T GROUP BY g", "a|1110 ; b|111", nil},
		{"SELECT STRING_AGG(CAST(NULL AS bit), ',') FROM T", "NULL", nil},
		{"SELECT STRING_AGG(CAST(id AS bit) + 1, ',') FROM T", "2,2,2,2,2,2,2", nil},
	})
}
