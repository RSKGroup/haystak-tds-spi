// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import "testing"

func TestAColumnNameIsFoundOnlyAsAWholeWord(t *testing.T) {
	for _, c := range []struct {
		s, name string
		want    bool
	}{
		{"b", "b", true},
		{"B", "b", true},
		{"t.b", "b", true},
		{"[b c]", "b c", true},
		{"ab b", "b", true},
		{"ab", "b", false},
		{"ba", "b", false},
		{"b_c", "b", false},
		{"c_b", "b", false},
		{"b2", "b", false},
		{"2b", "b", false},
		{"", "b", false},
	} {
		if got := hasWord(c.s, c.name); got != c.want {
			t.Errorf("hasWord(%q, %q) = %v, want %v", c.s, c.name, got, c.want)
		}
	}
}
