// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// indexBackend holds the tables the answers of SQL Server 2022 below were read over: a heap, a table whose key is declared as an index, one that gives it as PrimaryKey only, a clustered index beside three others, heaps with indexes, and a clustered index made last.
func indexBackend(t *testing.T) *inmem.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	i32, vc := types.Type{Kind: types.Int32, Name: "int"}, types.Type{Kind: types.String, Name: "varchar", MaxLen: 10, Nullable: true}
	col := func(n string, ty types.Type) catalog.Column { return catalog.Column{Name: n, Type: ty} }
	ix := func(name string, unique, primary, clustered bool, cols ...string) catalog.Index {
		return catalog.Index{Name: name, Columns: cols, Unique: unique, Primary: primary, Clustered: clustered}
	}
	tables := []catalog.Table{
		{Name: "ip_heap", Columns: []catalog.Column{col("a", i32), col("b", vc)}},
		{Name: "ip_pk", Columns: []catalog.Column{col("a", i32), col("b", vc)}, Indexes: []catalog.Index{ix("PK__ip_pk__3BD0198E50A09854", true, true, true, "a")}},
		{Name: "ip_pkonly", Columns: []catalog.Column{col("a", i32), col("b", vc)}, PrimaryKey: []string{"a"}},
		{Name: "ip_mix", Columns: []catalog.Column{col("a", i32), col("b", vc), col("c", i32)}, Indexes: []catalog.Index{
			ix("ix_mix_c", true, false, true, "a"), ix("ix_mix_n", false, false, false, "b"), ix("ix_mix_u", true, false, false, "c", "b"), ix("ix_mix_d", false, false, false, "c"),
		}},
		{Name: "ip_np", Columns: []catalog.Column{col("a", i32), col("b", i32)}, Indexes: []catalog.Index{ix("ix_np", false, false, false, "a"), ix("ix_np2", false, false, false, "b")}},
		{Name: "ip_order", Columns: []catalog.Column{col("a", i32), col("b", i32)}, Indexes: []catalog.Index{
			ix("ix_o1", false, false, false, "a"), ix("ix_o2", false, false, false, "b"), ix("ix_o3", false, false, true, "a", "b"),
		}},
	}
	for i := range tables {
		if err := b.CreateTable(ctx, &tables[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.PutRoutine(ctx, &tds.Routine{Schema: "dbo", Name: "nv1", Kind: tds.RoutineView, Body: "SELECT a FROM ip_heap"}); err != nil {
		t.Fatal(err)
	}
	return b
}

// INDEXPROPERTY and OBJECTPROPERTY(id, 'TableHasIndex') answer as SQL Server does over a key given as an index or as PrimaryKey only, a heap, and indexes numbered as sysindexes numbers them (1579); every answer was read from SQL Server 2022 over the same tables.
func TestIndexPropertyAnswersAsSQLServerDoes(t *testing.T) {
	raw, err := os.ReadFile("testdata/indexproperty_oracle.txt")
	if err != nil {
		t.Fatal(err)
	}
	b := indexBackend(t)
	n := 0
	for _, block := range strings.Split(string(raw), "<<<\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		head, want, _ := strings.Cut(strings.TrimPrefix(block, ">>> "), "\n")
		n++
		if got := nullabilityText(b, head); got != strings.TrimRight(want, "\n") {
			t.Errorf("%s\n got:\n%s\nwant:\n%s", head, got, want)
		}
	}
	if n < 12 {
		t.Fatalf("read %d statements of the SQL Server answers, want at least 12", n)
	}
}
