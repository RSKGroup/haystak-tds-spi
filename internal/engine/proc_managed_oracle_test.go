// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// sp_columns_managed, sp_indexes_managed and sp_indexcolumns_managed, the procedures ADO.NET's GetSchema reads its Columns, Indexes and IndexColumns collections from, answer the rows SQL Server 2022 answers over the same tables: the columns as INFORMATION_SCHEMA.COLUMNS gives them with the three flags, the names of the first read as LIKE patterns and of the other two as names, and the errors a call earns; the order of the columns of sp_columns_managed within a table is by nullability and then by position, where SQL Server's is by nullability alone.
func TestManagedSchemaProceduresAreSqlServers(t *testing.T) {
	raw, err := os.ReadFile("testdata/managed_oracle.txt")
	if err != nil {
		t.Fatal(err)
	}
	var cases []discoveryCase
	for _, block := range strings.Split(string(raw), "<<<\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		head, body, _ := strings.Cut(strings.TrimPrefix(block, ">>> "), "\n")
		body = strings.TrimRight(body, "\n")
		if msg, ok := strings.CutPrefix(body, "error: "); ok {
			cases = append(cases, discoveryCase{head, "", msg})
			continue
		}
		cases = append(cases, discoveryCase{head, body, ""})
	}
	if len(cases) < 200 {
		t.Fatalf("read %d calls of SQL Server's answers, want at least 200", len(cases))
	}
	runOdbcCases(t, cases)
}

// The columns of the three procedures are the types SQL Server 2022 declares for them, in its order.
func TestManagedSchemaProceduresDeclareSqlServersColumns(t *testing.T) {
	const name = "constraint_catalog nvarchar(128) null|constraint_schema nvarchar(128) null|constraint_name nvarchar(128) null|table_catalog nvarchar(128) null|table_schema nvarchar(128) null|table_name nvarchar(128) not null|"
	want := map[string]string{
		"EXEC sys.sp_columns_managed NULL, NULL, N'sa', NULL, 0":         "TABLE_CATALOG nvarchar(128) null|TABLE_SCHEMA nvarchar(128) null|TABLE_NAME nvarchar(128) not null|COLUMN_NAME nvarchar(128) null|ORDINAL_POSITION int null|COLUMN_DEFAULT nvarchar(4000) null|IS_NULLABLE varchar(3) null|DATA_TYPE nvarchar(128) null|CHARACTER_MAXIMUM_LENGTH int null|CHARACTER_OCTET_LENGTH int null|NUMERIC_PRECISION tinyint null|NUMERIC_PRECISION_RADIX smallint null|NUMERIC_SCALE int null|DATETIME_PRECISION smallint null|CHARACTER_SET_CATALOG nvarchar(128) null|CHARACTER_SET_SCHEMA nvarchar(128) null|CHARACTER_SET_NAME nvarchar(128) null|COLLATION_CATALOG nvarchar(128) null|IS_SPARSE bit null|IS_COLUMN_SET bit null|IS_FILESTREAM bit not null",
		"EXEC sys.sp_indexes_managed NULL, NULL, N'sa', NULL":            name + "index_name nvarchar(128) null|type_desc nvarchar(60) null",
		"EXEC sys.sp_indexcolumns_managed NULL, NULL, N'sa', NULL, NULL": name + "column_name nvarchar(128) null|ordinal_position int null|KeyType tinyint not null|index_name nvarchar(128) null",
	}
	s := engine.NewSession(newOdbcBackend(t), "testdb")
	for sql, w := range want {
		got := shapes(t, s, sql)
		if len(got) != 1 {
			t.Fatalf("%s: %d result sets", sql, len(got))
		}
		var have []string
		for _, c := range got[0].cols {
			null, size := "not null", ""
			if c.Type.Nullable {
				null = "null"
			}
			if c.Type.MaxLen > 0 {
				size = "(" + strconv.Itoa(c.Type.MaxLen) + ")"
			}
			have = append(have, c.Name+" "+systypes.Name(c.Type)+size+" "+null)
		}
		if g := strings.Join(have, "|"); g != w {
			t.Errorf("%s\n got %s\nwant %s", sql, g, w)
		}
	}
}

// A table's catalog is the name the backend lists its database by, whatever case the session named the database in: SQL Server answers with the name the database was created with, and the three procedures give the same name.
func TestManagedSchemaProceduresNameTheCatalogAsTheBackendListsIt(t *testing.T) {
	p := newPerDatabase(t)
	table := catalog.Table{Name: "OnlyIx", Columns: []catalog.Column{intCol("id", false)}, PrimaryKey: []string{"id"}}
	if err := p.dbs["Ops"].CreateTable(context.Background(), &table); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ sql, want string }{
		{"EXEC sys.sp_columns_managed NULL, NULL, N'D', NULL, 0", "Ops|dbo|D|Id|1|NULL|NO|int|NULL|NULL|10|10|0|NULL|NULL|NULL|NULL|NULL|0|0|0 ; Ops|dbo|D|tag|2|NULL|NO|nvarchar|255|510|NULL|NULL|NULL|NULL|NULL|NULL|UNICODE|NULL|0|0|0"},
		{"EXEC sys.sp_columns_managed N'oPS', NULL, N'D', N'Id', 0", "Ops|dbo|D|Id|1|NULL|NO|int|NULL|NULL|10|10|0|NULL|NULL|NULL|NULL|NULL|0|0|0"},
		{"EXEC sys.sp_columns_managed N'sales', NULL, N'D', NULL, 0", ""},
		{"EXEC sys.sp_indexes_managed NULL, NULL, N'OnlyIx', NULL", "Ops|dbo|PK_OnlyIx|Ops|dbo|OnlyIx|PK_OnlyIx|CLUSTERED"},
		{"EXEC sys.sp_indexes_managed N'oPS', NULL, N'OnlyIx', NULL", "Ops|dbo|PK_OnlyIx|Ops|dbo|OnlyIx|PK_OnlyIx|CLUSTERED"},
		{"EXEC sys.sp_indexes_managed N'sales', NULL, N'OnlyIx', NULL", ""},
		{"EXEC sys.sp_indexcolumns_managed NULL, NULL, N'OnlyIx', NULL, NULL", "Ops|dbo|PK_OnlyIx|Ops|dbo|OnlyIx|id|1|56|PK_OnlyIx"},
		{"EXEC sys.sp_indexcolumns_managed N'sales', NULL, N'OnlyIx', NULL, NULL", ""},
	} {
		if got := bitsAsNumbers(inDatabase(t, p, "ops", c.sql)); got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.sql, got, c.want)
		}
	}
}
