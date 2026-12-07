// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sysviews

import (
	"fmt"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// A table that holds large objects has the rows of any other table in sysindexes: its heap row or its clustered key, and the indexes; SQL Server 2022 lists no indid 255 row for it (1539).
// The rows are the oracle's for a table with a varchar(max), an image and a text column and a row of data in each.
func TestSysindexesListsNoLargeObjectRow(t *testing.T) {
	col := func(name, decl string, null bool) catalog.Column {
		ty := systypes.FromDeclared(decl)
		ty.Nullable = null
		return catalog.Column{Name: name, Type: ty}
	}
	cols := []catalog.Column{col("id", "int", false), col("a", "varchar(20)", true), col("b", "int", true), col("doc", "varchar(max)", true), col("img", "image", true), col("tx", "text", true)}
	schema := catalog.Schema{Tables: []catalog.Table{
		{Name: "st1", Columns: cols, Indexes: []catalog.Index{{Name: "PK_st1", Columns: []string{"id"}, Unique: true, Primary: true, Clustered: true}, {Name: "IX_st1_b", Columns: []string{"b"}}}},
		{Name: "st2", Columns: cols, Indexes: []catalog.Index{{Name: "IX_st2_b", Columns: []string{"b"}}}},
	}}
	ic, rows := sysindexesRows(schema)
	byID := map[int64]string{oid("st1"): "st1", oid("st2"): "st2"}
	var got []string
	for _, r := range rows {
		m := map[string]any{}
		for i, c := range ic {
			m[c.Name] = r[i]
		}
		n := m["name"]
		if n == nil {
			n = "-"
		}
		got = append(got, fmt.Sprint(byID[m["id"].(int64)], "|", n, "|", m["indid"], "|", m["status"], "|", m["minlen"], "|", m["keycnt"], "|", m["xmaxlen"], "|", m["maxirow"]))
	}
	want := []string{"st1|PK_st1|1|2066|12|1|2648|15", "st1|IX_st1_b|2|0|9|2|12|18", "st2|-|0|0|12|0|2648|0", "st2|IX_st2_b|2|0|13|2|16|22"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("sysindexes of the large-object tables = %v, want %v", got, want)
	}
}
