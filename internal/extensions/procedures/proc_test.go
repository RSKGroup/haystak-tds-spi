// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package procedures

import "testing"

func TestParseProcHeadDefaults(t *testing.T) {
	name, ps := parseProcHead("CREATE PROCEDURE dbo.p @a int = 0, @b varchar(10) = 'x, y' OUTPUT, @c decimal(10,2), @d int = -1 OUT, @e nvarchar(5) = N'a=b'")
	if name != "p" || len(ps) != 5 {
		t.Fatalf("name %q params %+v", name, ps)
	}
	want := []struct {
		name, typ, def string
		out            bool
	}{
		{"@a", "int", "0", false}, {"@b", "varchar(10)", "'x, y'", true}, {"@c", "decimal(10,2)", "", false},
		{"@d", "int", "-1", true}, {"@e", "nvarchar(5)", "N'a=b'", false},
	}
	for i, w := range want {
		g := ps[i]
		if g.Name != w.name || g.Type != w.typ || g.Default != w.def || g.Output != w.out {
			t.Errorf("param %d = %+v, want %+v", i, g, w)
		}
	}
}
