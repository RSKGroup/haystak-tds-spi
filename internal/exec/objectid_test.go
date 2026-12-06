// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

func TestCatalogObjectIDReadsTheNameAndTheType(t *testing.T) {
	sc := ObjectScope{
		DB:     "alpha",
		System: func(schema, name string) bool { return name == "tables" || name == "TABLES" },
		Temp:   func(name string) bool { return name == "#t" },
		Schema: catalog.Schema{Tables: []catalog.Table{
			{Name: "a1", Catalog: "alpha"}, {Name: "b1", Catalog: "beta"}, {Name: "shared"},
		}},
		Routine: []*tds.Routine{
			{Name: "scalar", Kind: tds.RoutineFunc}, {Name: "proc1", Kind: tds.RoutineProc},
		},
	}
	f := CatalogObjectID(sc)
	for _, c := range []struct {
		name, typ string
		hasType   bool
		want      bool
	}{
		{"a1", "", false, true}, {"b1", "", false, false}, {"shared", "", false, true},
		{"a1", "U", true, true}, {"a1", "", true, false}, {"a1", "V", true, false},
		{"scalar", "FN", true, true}, {"scalar", "IF", true, true}, {"scalar", "TF", true, true}, {"scalar", "P", true, false},
		{"proc1", "P", true, true}, {"proc1", "FN", true, false}, {"proc1", "IF", true, false},
		{"sys.tables", "", false, true}, {"sys.tables", "V", true, true}, {"sys.tables", "S", true, true},
		{"sys.tables", "U", true, false}, {"sys.tables", "", true, false}, {"sys.tables", "P", true, false},
		{"tempdb..#t", "", false, true}, {"tempdb..#t", "U", true, true}, {"tempdb..#t", "V", true, false}, {"tempdb..#t", "", true, false},
		{"tempdb..#x", "", false, false}, {"tempdb..t", "", false, false},
		{"alpha.dbo.a1", "", false, true}, {"beta.dbo.a1", "", false, false}, {"dbo.a1", "", false, true}, {"other.a1", "", false, false},
		{"a.b.c.d", "", false, false}, {"[a1", "", false, false}, {"", "", false, false},
	} {
		id, ok := f(c.name, c.typ, c.hasType)
		if ok != c.want {
			t.Errorf("OBJECT_ID(%q, %q type %v) found %v, want %v", c.name, c.typ, c.hasType, ok, c.want)
		}
		if ok && c.name == "a1" && id != functions.ObjectID("a1") {
			t.Errorf("OBJECT_ID(a1) = %d", id)
		}
	}
	if id, _ := f("tempdb..#t", "", false); id != -functions.ObjectID("#t") {
		t.Errorf("a temporary table id is %d, want the negated hash", id)
	}
}

func TestObjectIDOfNullArguments(t *testing.T) {
	f := func(name, typ string, hasType bool) (int64, bool) { return 7, true }
	if objectIDOf([]any{nil}, f) != nil || objectIDOf([]any{"x", nil}, f) != nil {
		t.Error("a NULL argument must answer NULL")
	}
	if objectIDOf([]any{"x"}, f) != int64(7) {
		t.Error("one argument must reach the resolver")
	}
}
