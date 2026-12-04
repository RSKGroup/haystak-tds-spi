// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package fold

import "testing"

// SQL Server groups a binary with the binary that is the same bytes and then zero bytes.
func TestABinaryGroupsWithItselfAndZeroBytes(t *testing.T) {
	same := [][]byte{{0x10}, {0x10, 0}, {0x10, 0, 0}}
	for _, b := range same[1:] {
		if RowKey([]any{b}, nil) != RowKey([]any{same[0]}, nil) {
			t.Errorf("% x does not group with 0x10", b)
		}
	}
	if RowKey([]any{[]byte{0x10}}, nil) == RowKey([]any{[]byte{0x10, 1}}, nil) {
		t.Errorf("0x1001 groups with 0x10")
	}
	if RowKey([]any{[]byte{}}, nil) != RowKey([]any{[]byte{0}}, nil) {
		t.Errorf("0x does not group with 0x00")
	}
	if RowKey([]any{[]byte{0, 0x10}}, nil) == RowKey([]any{[]byte{0x10}}, nil) {
		t.Errorf("zero bytes in front are dropped")
	}
}
