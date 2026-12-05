// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// sys.index_columns carries the nine columns of SQL Server 2022, so the SSMS index-columns query that reads partition_ordinal is run, and each answer is SQL Server 2022's over the same table.
func TestSysIndexColumnsIsSqlServers(t *testing.T) {
	b := typedBackend{inmem.New()}
	for _, c := range []struct{ sql, rows, err string }{
		{`SELECT index_id, index_column_id, column_id, key_ordinal, partition_ordinal, CAST(is_descending_key AS int), CAST(is_included_column AS int), column_store_order_ordinal FROM sys.index_columns WHERE object_id = OBJECT_ID('tt') ORDER BY index_id, index_column_id`, "1|1|1|1|0|0|0|0 ; 2|1|19|1|0|0|0|0 ; 2|2|25|2|0|0|0|0", ""},
		{`SELECT i.name, ic.key_ordinal, c.name FROM sys.indexes i INNER JOIN sys.index_columns ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id INNER JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id WHERE i.object_id = OBJECT_ID('tt') AND ic.partition_ordinal = 0 AND ic.is_included_column = 0 ORDER BY i.index_id, ic.key_ordinal`, "PK_tt|1|c_int ; ix_tt_dec|1|c_dec ; ix_tt_dec|2|c_v", ""},
		{`SELECT clmns.name AS [Name], ic.key_ordinal AS [ID], CAST(ic.is_descending_key AS bit) AS [Descending], CAST(ic.is_included_column AS bit) AS [IsIncluded], ISNULL(baset.name, N'') AS [DataType], CAST(clmns.precision AS int) AS [NumericPrecision], CAST(clmns.scale AS int) AS [NumericScale], i.name AS [Index] FROM sys.tables AS tbl INNER JOIN sys.indexes AS i ON (i.index_id > 0 and i.is_hypothetical = 0) AND (i.object_id=tbl.object_id) INNER JOIN sys.index_columns AS ic ON (ic.column_id > 0 and (ic.key_ordinal > 0 or ic.partition_ordinal = 0 or ic.is_included_column != 0)) AND (ic.index_id=CAST(i.index_id AS int) AND ic.object_id=i.object_id) INNER JOIN sys.columns AS clmns ON clmns.object_id = ic.object_id and clmns.column_id = ic.column_id LEFT OUTER JOIN sys.types AS baset ON (baset.user_type_id = clmns.system_type_id and baset.user_type_id = baset.system_type_id) or ((baset.system_type_id = clmns.system_type_id) and (baset.user_type_id = clmns.user_type_id) and (baset.is_user_defined = 0) and (baset.is_assembly_type = 1)) WHERE (tbl.name=N'tt' and SCHEMA_NAME(tbl.schema_id)=N'dbo') ORDER BY i.index_id, ic.index_column_id`, "c_int|1|false|false|int|10|0|PK_tt ; c_dec|1|false|false|decimal|12|3|ix_tt_dec ; c_v|2|false|false|varchar|0|0|ix_tt_dec", ""},
		{`SELECT COUNT(*) FROM sys.index_columns WHERE object_id = OBJECT_ID('tt') AND partition_ordinal = 0`, "3", ""},
	} {
		rows, err := queryRows(b, c.sql)
		got := ""
		if err != nil {
			got = sqlErrorText(err)
		}
		if rowText(rows) != c.rows || got != c.err {
			t.Errorf("%s\n got rows %q error %q\nwant rows %q error %q", c.sql, rowText(rows), got, c.rows, c.err)
		}
	}
}

// The columns of sys.index_columns are in SQL Server's order and of its types.
func TestTheColumnsOfSysIndexColumnsAreOfSqlServersTypes(t *testing.T) {
	rs, err := engine.Query(context.Background(), typedBackend{inmem.New()}, "SELECT * FROM sys.index_columns")
	if err != nil {
		t.Fatal(err)
	}
	cols := rs.Columns()
	rs.Close()
	want := []struct {
		name string
		kind types.Kind
		null bool
	}{
		{"object_id", types.Int32, false}, {"index_id", types.Int32, false}, {"index_column_id", types.Int32, false}, {"column_id", types.Int32, false},
		{"key_ordinal", types.Int8, false}, {"partition_ordinal", types.Int8, false}, {"is_descending_key", types.Bool, true},
		{"is_included_column", types.Bool, true}, {"column_store_order_ordinal", types.Int8, false},
	}
	if len(cols) != len(want) {
		t.Fatalf("%d columns, want %d", len(cols), len(want))
	}
	for i, w := range want {
		if cols[i].Name != w.name || cols[i].Type.Kind != w.kind || cols[i].Type.Nullable != w.null {
			t.Errorf("column %d: got %s kind %v nullable %v, want %s kind %v nullable %v", i+1, cols[i].Name, cols[i].Type.Kind, cols[i].Type.Nullable, w.name, w.kind, w.null)
		}
	}
}
