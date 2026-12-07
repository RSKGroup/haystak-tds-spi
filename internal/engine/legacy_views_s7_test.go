// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"fmt"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// The query a SQL Server 2000 tool scripts a table's columns with reads prec, scale, the identity bit of status and cdefault; the answers are SQL Server 2022's over the same table (1537).
func TestLegacyTableScriptingQuery(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	got := legacyRows(t, s, "SELECT c.name, t.name AS typename, c.length, c.prec, c.scale, c.isnullable, CASE WHEN c.cdefault = 0 THEN 0 ELSE 1 END AS hasdefault, CASE WHEN c.status & 0x80 = 0x80 THEN 1 ELSE 0 END AS isidentity, c.colstat, c.iscomputed FROM syscolumns c JOIN systypes t ON c.xusertype = t.xusertype WHERE c.id = OBJECT_ID('dbo.products') ORDER BY c.colid")
	want := "[[product_id int 4 10 0 0 0 1 1 0] [sku nvarchar 64 32 <nil> 0 0 0 0 0] [name nvarchar 200 100 <nil> 0 0 0 0 0] [price decimal 9 10 2 0 0 0 0 0] [in_stock bit 1 1 <nil> 0 0 0 0 0] [weight float 8 53 <nil> 1 0 0 0 0] [created datetime2 8 27 7 0 1 0 0 0] [margin decimal 9 12 2 1 0 0 4 1]]"
	if fmt.Sprint(got) != want {
		t.Errorf("the table scripting query reads\n%v\nwant\n%s", got, want)
	}
}

// A heap has its indid 0 row, a table with a key has none, and no table has an indid 255 row, as SQL Server 2022 lists them (1537, 1539).
func TestLegacySysindexesRowsOfTheTables(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	got := legacyRows(t, s, "SELECT o.name, i.name AS ixname, i.indid, i.status, i.keycnt FROM sysobjects o JOIN sysindexes i ON i.id = o.id WHERE o.name IN ('products', 'sales') AND i.indid BETWEEN 0 AND 254 ORDER BY o.name, i.indid")
	if want := "[[products PK_products 1 2066 1] [products UX_products_sku 2 4098 2] [sales <nil> 0 0 0]]"; fmt.Sprint(got) != want {
		t.Errorf("sysindexes reads %v; want %s", got, want)
	}
	if got := legacyRows(t, s, "SELECT COUNT(*) FROM sysindexes WHERE indid = 255"); fmt.Sprint(got) != "[[0]]" {
		t.Errorf("sysindexes lists %v rows of indid 255; SQL Server 2022 lists none", got)
	}
}
