// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package server

// fixedWidthOfType is the bytes of a value of the fixed types SQL Server sends a column that is never NULL as (tinyint, bit, smallint, int, bigint), with no length byte before it.
var fixedWidthOfType = map[byte]int{0x30: 1, 0x32: 1, 0x34: 2, 0x38: 4, 0x7F: 8}
