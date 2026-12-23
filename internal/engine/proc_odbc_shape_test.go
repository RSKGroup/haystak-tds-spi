// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// The result sets of the ODBC catalog procedures have the columns SQL Server 2022 describes for them, in its order, of its types, and a column it does not allow NULL in does not.
func TestTheColumnsOfTheOdbcProceduresAreSqlServers(t *testing.T) {
	kinds := map[string]types.Kind{"nvarchar": types.String, "varchar": types.String, "char": types.String, "int": types.Int32, "smallint": types.Int16, "tinyint": types.Int8}
	b := newOdbcBackend(t)
	ctx := engine.WithDatabase(context.Background(), "testdb")
	for _, c := range []struct{ sql, want string }{
		{`EXEC sp_tables @table_name = N'tc'`, "TABLE_QUALIFIER:nvarchar:1,TABLE_OWNER:nvarchar:1,TABLE_NAME:nvarchar:1,TABLE_TYPE:varchar:1,REMARKS:varchar:1"},
		{`EXEC sp_columns N'tc'`, "TABLE_QUALIFIER:nvarchar:1,TABLE_OWNER:nvarchar:1,TABLE_NAME:nvarchar:1,COLUMN_NAME:nvarchar:1,DATA_TYPE:smallint:1,TYPE_NAME:nvarchar:1,PRECISION:int:1,LENGTH:int:1,SCALE:smallint:1,RADIX:smallint:1,NULLABLE:smallint:1,REMARKS:varchar:1,COLUMN_DEF:nvarchar:1,SQL_DATA_TYPE:smallint:1,SQL_DATETIME_SUB:smallint:1,CHAR_OCTET_LENGTH:int:1,ORDINAL_POSITION:int:1,IS_NULLABLE:varchar:1,SS_DATA_TYPE:tinyint:1"},
		{`EXEC sp_columns_90 N'tc'`, "TABLE_QUALIFIER:nvarchar:1,TABLE_OWNER:nvarchar:1,TABLE_NAME:nvarchar:1,COLUMN_NAME:nvarchar:1,DATA_TYPE:smallint:1,TYPE_NAME:nvarchar:1,PRECISION:int:1,LENGTH:int:1,SCALE:smallint:1,RADIX:smallint:1,NULLABLE:smallint:1,REMARKS:varchar:1,COLUMN_DEF:nvarchar:1,SQL_DATA_TYPE:smallint:1,SQL_DATETIME_SUB:smallint:1,CHAR_OCTET_LENGTH:int:1,ORDINAL_POSITION:int:1,IS_NULLABLE:varchar:1,SS_UDT_CATALOG_NAME:nvarchar:1,SS_UDT_SCHEMA_NAME:nvarchar:1,SS_UDT_ASSEMBLY_TYPE_NAME:nvarchar:1,SS_XML_SCHEMACOLLECTION_CATALOG_NAME:nvarchar:1,SS_XML_SCHEMACOLLECTION_SCHEMA_NAME:nvarchar:1,SS_XML_SCHEMACOLLECTION_NAME:nvarchar:1,SS_DATA_TYPE:tinyint:1"},
		{`EXEC sp_columns_100 N'tc'`, "TABLE_QUALIFIER:nvarchar:1,TABLE_OWNER:nvarchar:1,TABLE_NAME:nvarchar:1,COLUMN_NAME:nvarchar:1,DATA_TYPE:smallint:1,TYPE_NAME:nvarchar:1,PRECISION:int:1,LENGTH:int:1,SCALE:smallint:1,RADIX:smallint:1,NULLABLE:smallint:1,REMARKS:varchar:1,COLUMN_DEF:nvarchar:1,SQL_DATA_TYPE:smallint:1,SQL_DATETIME_SUB:smallint:1,CHAR_OCTET_LENGTH:int:1,ORDINAL_POSITION:int:1,IS_NULLABLE:varchar:1,SS_IS_SPARSE:smallint:1,SS_IS_COLUMN_SET:smallint:1,SS_IS_COMPUTED:smallint:1,SS_IS_IDENTITY:smallint:1,SS_UDT_CATALOG_NAME:nvarchar:1,SS_UDT_SCHEMA_NAME:nvarchar:1,SS_UDT_ASSEMBLY_TYPE_NAME:nvarchar:1,SS_XML_SCHEMACOLLECTION_CATALOG_NAME:nvarchar:1,SS_XML_SCHEMACOLLECTION_SCHEMA_NAME:nvarchar:1,SS_XML_SCHEMACOLLECTION_NAME:nvarchar:1,SS_DATA_TYPE:tinyint:1"},
		{`EXEC sp_pkeys N'tc'`, "TABLE_QUALIFIER:nvarchar:1,TABLE_OWNER:nvarchar:1,TABLE_NAME:nvarchar:1,COLUMN_NAME:nvarchar:1,KEY_SEQ:smallint:1,PK_NAME:nvarchar:1"},
		{`EXEC sp_fkeys @fktable_name = N'tc'`, "PKTABLE_QUALIFIER:nvarchar:1,PKTABLE_OWNER:nvarchar:1,PKTABLE_NAME:nvarchar:1,PKCOLUMN_NAME:nvarchar:1,FKTABLE_QUALIFIER:nvarchar:1,FKTABLE_OWNER:nvarchar:1,FKTABLE_NAME:nvarchar:1,FKCOLUMN_NAME:nvarchar:1,KEY_SEQ:smallint:0,UPDATE_RULE:smallint:1,DELETE_RULE:smallint:1,FK_NAME:nvarchar:1,PK_NAME:nvarchar:1,DEFERRABILITY:smallint:1"},
		{`EXEC sp_special_columns N'tp'`, "SCOPE:smallint:1,COLUMN_NAME:nvarchar:1,DATA_TYPE:smallint:1,TYPE_NAME:nvarchar:1,PRECISION:int:1,LENGTH:int:1,SCALE:smallint:1,PSEUDO_COLUMN:smallint:1"},
		{`EXEC sp_stored_procedures @sp_name = N'pp'`, "PROCEDURE_QUALIFIER:nvarchar:1,PROCEDURE_OWNER:nvarchar:1,PROCEDURE_NAME:nvarchar:1,NUM_INPUT_PARAMS:int:1,NUM_OUTPUT_PARAMS:int:1,NUM_RESULT_SETS:int:1,REMARKS:varchar:1,PROCEDURE_TYPE:smallint:1"},
		{`EXEC sp_sproc_columns @procedure_name = N'pp'`, "PROCEDURE_QUALIFIER:nvarchar:1,PROCEDURE_OWNER:nvarchar:1,PROCEDURE_NAME:nvarchar:1,COLUMN_NAME:nvarchar:1,COLUMN_TYPE:smallint:1,DATA_TYPE:smallint:1,TYPE_NAME:nvarchar:1,PRECISION:int:1,LENGTH:int:1,SCALE:smallint:1,RADIX:smallint:1,NULLABLE:smallint:1,REMARKS:varchar:1,COLUMN_DEF:nvarchar:1,SQL_DATA_TYPE:smallint:1,SQL_DATETIME_SUB:smallint:1,CHAR_OCTET_LENGTH:int:1,ORDINAL_POSITION:int:1,IS_NULLABLE:varchar:1,SS_DATA_TYPE:tinyint:1"},
		{`EXEC sp_sproc_columns_100 @procedure_name = N'pp'`, "PROCEDURE_QUALIFIER:nvarchar:1,PROCEDURE_OWNER:nvarchar:1,PROCEDURE_NAME:nvarchar:1,COLUMN_NAME:nvarchar:1,COLUMN_TYPE:smallint:1,DATA_TYPE:smallint:1,TYPE_NAME:nvarchar:1,PRECISION:int:1,LENGTH:int:1,SCALE:smallint:1,RADIX:smallint:1,NULLABLE:smallint:1,REMARKS:varchar:1,COLUMN_DEF:nvarchar:1,SQL_DATA_TYPE:smallint:1,SQL_DATETIME_SUB:smallint:1,CHAR_OCTET_LENGTH:int:1,ORDINAL_POSITION:int:1,IS_NULLABLE:varchar:1,SS_TYPE_CATALOG_NAME:nvarchar:1,SS_TYPE_SCHEMA_NAME:nvarchar:1,SS_UDT_CATALOG_NAME:nvarchar:1,SS_UDT_SCHEMA_NAME:nvarchar:1,SS_UDT_ASSEMBLY_TYPE_NAME:nvarchar:1,SS_XML_SCHEMACOLLECTION_CATALOG_NAME:nvarchar:1,SS_XML_SCHEMACOLLECTION_SCHEMA_NAME:nvarchar:1,SS_XML_SCHEMACOLLECTION_NAME:nvarchar:1,SS_DATA_TYPE:tinyint:1"},
		{`EXEC sp_table_privileges N'tp'`, "TABLE_QUALIFIER:nvarchar:1,TABLE_OWNER:nvarchar:1,TABLE_NAME:nvarchar:1,GRANTOR:nvarchar:1,GRANTEE:nvarchar:1,PRIVILEGE:varchar:1,IS_GRANTABLE:varchar:1"},
		{`EXEC sp_column_privileges N'tp'`, "TABLE_QUALIFIER:nvarchar:1,TABLE_OWNER:nvarchar:1,TABLE_NAME:nvarchar:1,COLUMN_NAME:nvarchar:1,GRANTOR:nvarchar:1,GRANTEE:nvarchar:1,PRIVILEGE:varchar:1,IS_GRANTABLE:varchar:1"},
		{`EXEC sp_databases`, "DATABASE_NAME:nvarchar:1,DATABASE_SIZE:int:1,REMARKS:varchar:1"},
		{`EXEC sp_statistics N'sa'`, "TABLE_QUALIFIER:nvarchar:1,TABLE_OWNER:nvarchar:1,TABLE_NAME:nvarchar:0,NON_UNIQUE:smallint:1,INDEX_QUALIFIER:nvarchar:1,INDEX_NAME:nvarchar:1,TYPE:smallint:0,SEQ_IN_INDEX:smallint:1,COLUMN_NAME:nvarchar:1,COLLATION:char:1,CARDINALITY:int:1,PAGES:int:1,FILTER_CONDITION:varchar:1"},
	} {
		rs, err := engine.Query(ctx, b, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if rs == nil {
			t.Errorf("%s answered no result set", c.sql)
			continue
		}
		var got, exp []string
		for _, col := range rs.Columns() {
			n := "0"
			if col.Type.Nullable {
				n = "1"
			}
			got = append(got, col.Name+":"+kindName(col.Type.Kind)+":"+n)
		}
		for _, col := range strings.Split(c.want, ",") {
			f := strings.Split(col, ":")
			exp = append(exp, f[0]+":"+kindName(kinds[f[1]])+":"+f[2])
		}
		rows := 0
		for rs.Next() {
			rows++
			vals, _ := rs.Values()
			for i, v := range vals {
				if _, isInt := v.(int64); v != nil && !isInt && rs.Columns()[i].Type.Kind != types.String {
					t.Errorf("%s column %s is of kind %v and holds %T", c.sql, rs.Columns()[i].Name, rs.Columns()[i].Type.Kind, v)
				}
			}
		}
		rs.Close()
		if rows == 0 {
			t.Errorf("%s answered no row to check the values of", c.sql)
		}
		if strings.Join(got, ",") != strings.Join(exp, ",") {
			t.Errorf("%s columns\n got %s\nwant %s", c.sql, strings.Join(got, ","), strings.Join(exp, ","))
		}
	}
}
