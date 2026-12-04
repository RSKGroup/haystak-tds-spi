// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// TestChecksumAggOfNoValueIsNull: CHECKSUM_AGG over no row or only NULLs is NULL, not 0, as SQL Server 2022 answers it.
func TestChecksumAggOfNoValueIsNull(t *testing.T) {
	checkServerCases(t, []serverCase{
		{"SELECT CHECKSUM_AGG(x) FROM T WHERE id > 100", "NULL", nil},
		{"SELECT CHECKSUM_AGG(x) FROM T WHERE id = 6", "NULL", nil},
		{"SELECT CHECKSUM_AGG(x) FROM T", "40", nil},
		{"SELECT CHECKSUM_AGG(id) FROM T", "0", nil},
		{"SELECT CHECKSUM_AGG(id) FROM T WHERE id > 100", "NULL", nil},
		{"SELECT g, CHECKSUM_AGG(x) FROM T GROUP BY g ORDER BY g", "a|34 ; b|10", nil},
		{"SELECT g, CHECKSUM_AGG(x) FROM T WHERE id = 6 GROUP BY g", "b|NULL", nil},
		{"SELECT CHECKSUM_AGG(x) + 1 FROM T WHERE id > 100", "NULL", nil},
		{"SELECT ISNULL(CHECKSUM_AGG(x), -1) FROM T WHERE id > 100", "-1", nil},
		{"SELECT CHECKSUM_AGG(CAST(x AS int)) FROM T WHERE id = 6", "NULL", nil},
		{"SELECT CHECKSUM_AGG(x * 2) FROM T WHERE id = 6", "NULL", nil},
		{"SELECT CHECKSUM_AGG(x * 2) FROM T WHERE id = 5", "10", nil},
		{"SELECT CHECKSUM_AGG(DISTINCT x) FROM T", "60", nil},
	})
}
