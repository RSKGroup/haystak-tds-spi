// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"bytes"
	"testing"
)

func TestNULLIFOfBinariesDoesNotPanicAndComparesTheBytes(t *testing.T) {
	if got, _ := Eval("NULLIF", []any{[]byte{1, 2}, []byte{1, 2}}); got != nil {
		t.Errorf("NULLIF of the same bytes = %v, want NULL", got)
	}
	got, _ := Eval("NULLIF", []any{[]byte{1, 2}, []byte{1, 3}})
	if b, ok := got.([]byte); !ok || !bytes.Equal(b, []byte{1, 2}) {
		t.Errorf("NULLIF of other bytes = %v, want the first", got)
	}
}

func TestDATALENGTHOfABinaryIsItsBytesAndOfNULLIsNULL(t *testing.T) {
	if got, _ := Eval("DATALENGTH", []any{[]byte{1, 2, 3}}); got != int64(3) {
		t.Errorf("DATALENGTH of 3 bytes = %v, want 3", got)
	}
	if got, _ := Eval("DATALENGTH", []any{[]byte{}}); got != int64(0) {
		t.Errorf("DATALENGTH of no bytes = %v, want 0", got)
	}
	if got, _ := Eval("DATALENGTH", []any{nil}); got != nil {
		t.Errorf("DATALENGTH of NULL = %v, want NULL", got)
	}
}

// A binary a function takes as a count is an int: its last 4 bytes, the shorter read as zero-extended.
func TestABinaryIsACountWhereAFunctionTakesAnInt(t *testing.T) {
	for _, c := range []struct {
		name string
		args []any
		want any
	}{
		{"LEFT", []any{"abcd", []byte{2}}, "ab"},
		{"RIGHT", []any{"abcd", []byte{0, 3}}, "bcd"},
		{"REPLICATE", []any{"a", []byte{0, 0, 0, 3}}, "aaa"},
	} {
		if got, _ := Eval(c.name, c.args); got != c.want {
			t.Errorf("%s = %v, want %v", c.name, got, c.want)
		}
	}
}
