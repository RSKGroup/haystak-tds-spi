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

// The INFORMATION_SCHEMA views answer the columns SQL Server 2022 has, in its order and of its types.
func TestTheColumnsOfTheInformationSchemaViewsAreSqlServers(t *testing.T) {
	kinds := map[string]types.Kind{
		"sysname": types.String, "nvarchar": types.String, "varchar": types.String,
		"int": types.Int32, "tinyint": types.Int8, "smallint": types.Int16, "bigint": types.Int64, "datetime": types.Time,
	}
	b := newDiscoveryBackend(t)
	for view, want := range map[string]string{
		"TABLES":                  "TABLE_CATALOG:nvarchar:1,TABLE_SCHEMA:sysname:1,TABLE_NAME:sysname:0,TABLE_TYPE:varchar:1",
		"COLUMNS":                 "TABLE_CATALOG:nvarchar:1,TABLE_SCHEMA:nvarchar:1,TABLE_NAME:sysname:0,COLUMN_NAME:sysname:1,ORDINAL_POSITION:int:1,COLUMN_DEFAULT:nvarchar:1,IS_NULLABLE:varchar:1,DATA_TYPE:nvarchar:1,CHARACTER_MAXIMUM_LENGTH:int:1,CHARACTER_OCTET_LENGTH:int:1,NUMERIC_PRECISION:tinyint:1,NUMERIC_PRECISION_RADIX:smallint:1,NUMERIC_SCALE:int:1,DATETIME_PRECISION:smallint:1,CHARACTER_SET_CATALOG:sysname:1,CHARACTER_SET_SCHEMA:sysname:1,CHARACTER_SET_NAME:sysname:1,COLLATION_CATALOG:sysname:1,COLLATION_SCHEMA:sysname:1,COLLATION_NAME:sysname:1,DOMAIN_CATALOG:sysname:1,DOMAIN_SCHEMA:sysname:1,DOMAIN_NAME:sysname:1",
		"VIEWS":                   "TABLE_CATALOG:nvarchar:1,TABLE_SCHEMA:nvarchar:1,TABLE_NAME:sysname:0,VIEW_DEFINITION:nvarchar:1,CHECK_OPTION:varchar:1,IS_UPDATABLE:varchar:0",
		"ROUTINES":                "SPECIFIC_CATALOG:nvarchar:1,SPECIFIC_SCHEMA:nvarchar:1,SPECIFIC_NAME:sysname:0,ROUTINE_CATALOG:nvarchar:1,ROUTINE_SCHEMA:nvarchar:1,ROUTINE_NAME:sysname:0,ROUTINE_TYPE:nvarchar:1,MODULE_CATALOG:sysname:1,MODULE_SCHEMA:sysname:1,MODULE_NAME:sysname:1,UDT_CATALOG:sysname:1,UDT_SCHEMA:sysname:1,UDT_NAME:sysname:1,DATA_TYPE:sysname:1,CHARACTER_MAXIMUM_LENGTH:int:1,CHARACTER_OCTET_LENGTH:int:1,COLLATION_CATALOG:sysname:1,COLLATION_SCHEMA:sysname:1,COLLATION_NAME:sysname:1,CHARACTER_SET_CATALOG:sysname:1,CHARACTER_SET_SCHEMA:sysname:1,CHARACTER_SET_NAME:sysname:1,NUMERIC_PRECISION:tinyint:1,NUMERIC_PRECISION_RADIX:smallint:1,NUMERIC_SCALE:int:1,DATETIME_PRECISION:smallint:1,INTERVAL_TYPE:nvarchar:1,INTERVAL_PRECISION:smallint:1,TYPE_UDT_CATALOG:sysname:1,TYPE_UDT_SCHEMA:sysname:1,TYPE_UDT_NAME:sysname:1,SCOPE_CATALOG:sysname:1,SCOPE_SCHEMA:sysname:1,SCOPE_NAME:sysname:1,MAXIMUM_CARDINALITY:bigint:1,DTD_IDENTIFIER:sysname:1,ROUTINE_BODY:nvarchar:1,ROUTINE_DEFINITION:nvarchar:1,EXTERNAL_NAME:sysname:1,EXTERNAL_LANGUAGE:nvarchar:1,PARAMETER_STYLE:nvarchar:1,IS_DETERMINISTIC:nvarchar:1,SQL_DATA_ACCESS:nvarchar:1,IS_NULL_CALL:nvarchar:1,SQL_PATH:sysname:1,SCHEMA_LEVEL_ROUTINE:nvarchar:1,MAX_DYNAMIC_RESULT_SETS:smallint:1,IS_USER_DEFINED_CAST:nvarchar:1,IS_IMPLICITLY_INVOCABLE:nvarchar:1,CREATED:datetime:0,LAST_ALTERED:datetime:0",
		"PARAMETERS":              "SPECIFIC_CATALOG:nvarchar:1,SPECIFIC_SCHEMA:nvarchar:1,SPECIFIC_NAME:sysname:0,ORDINAL_POSITION:int:0,PARAMETER_MODE:nvarchar:1,IS_RESULT:nvarchar:1,AS_LOCATOR:nvarchar:1,PARAMETER_NAME:sysname:1,DATA_TYPE:nvarchar:0,CHARACTER_MAXIMUM_LENGTH:int:1,CHARACTER_OCTET_LENGTH:int:1,COLLATION_CATALOG:sysname:1,COLLATION_SCHEMA:sysname:1,COLLATION_NAME:sysname:1,CHARACTER_SET_CATALOG:sysname:1,CHARACTER_SET_SCHEMA:sysname:1,CHARACTER_SET_NAME:sysname:1,NUMERIC_PRECISION:tinyint:1,NUMERIC_PRECISION_RADIX:smallint:1,NUMERIC_SCALE:int:1,DATETIME_PRECISION:smallint:1,INTERVAL_TYPE:nvarchar:1,INTERVAL_PRECISION:smallint:1,USER_DEFINED_TYPE_CATALOG:sysname:1,USER_DEFINED_TYPE_SCHEMA:sysname:1,USER_DEFINED_TYPE_NAME:sysname:1,SCOPE_CATALOG:sysname:1,SCOPE_SCHEMA:sysname:1,SCOPE_NAME:sysname:1",
		"TABLE_CONSTRAINTS":       "CONSTRAINT_CATALOG:nvarchar:1,CONSTRAINT_SCHEMA:nvarchar:1,CONSTRAINT_NAME:sysname:0,TABLE_CATALOG:nvarchar:1,TABLE_SCHEMA:nvarchar:1,TABLE_NAME:sysname:1,CONSTRAINT_TYPE:varchar:1,IS_DEFERRABLE:varchar:0,INITIALLY_DEFERRED:varchar:0",
		"KEY_COLUMN_USAGE":        "CONSTRAINT_CATALOG:nvarchar:1,CONSTRAINT_SCHEMA:nvarchar:1,CONSTRAINT_NAME:sysname:0,TABLE_CATALOG:nvarchar:1,TABLE_SCHEMA:nvarchar:1,TABLE_NAME:sysname:0,COLUMN_NAME:nvarchar:1,ORDINAL_POSITION:int:0",
		"REFERENTIAL_CONSTRAINTS": "CONSTRAINT_CATALOG:nvarchar:1,CONSTRAINT_SCHEMA:nvarchar:1,CONSTRAINT_NAME:sysname:0,UNIQUE_CONSTRAINT_CATALOG:nvarchar:1,UNIQUE_CONSTRAINT_SCHEMA:nvarchar:1,UNIQUE_CONSTRAINT_NAME:sysname:1,MATCH_OPTION:varchar:1,UPDATE_RULE:varchar:1,DELETE_RULE:varchar:1",
		"SCHEMATA":                "CATALOG_NAME:nvarchar:1,SCHEMA_NAME:sysname:0,SCHEMA_OWNER:nvarchar:1,DEFAULT_CHARACTER_SET_CATALOG:sysname:1,DEFAULT_CHARACTER_SET_SCHEMA:sysname:1,DEFAULT_CHARACTER_SET_NAME:sysname:1",
		"CHECK_CONSTRAINTS":       "CONSTRAINT_CATALOG:nvarchar:1,CONSTRAINT_SCHEMA:nvarchar:1,CONSTRAINT_NAME:sysname:0,CHECK_CLAUSE:nvarchar:1",
		"CONSTRAINT_COLUMN_USAGE": "TABLE_CATALOG:nvarchar:1,TABLE_SCHEMA:nvarchar:1,TABLE_NAME:sysname:0,COLUMN_NAME:nvarchar:1,CONSTRAINT_CATALOG:nvarchar:1,CONSTRAINT_SCHEMA:nvarchar:1,CONSTRAINT_NAME:sysname:0",
		"VIEW_TABLE_USAGE":        "VIEW_CATALOG:nvarchar:1,VIEW_SCHEMA:nvarchar:1,VIEW_NAME:sysname:0,TABLE_CATALOG:nvarchar:1,TABLE_SCHEMA:nvarchar:1,TABLE_NAME:sysname:0",
		"VIEW_COLUMN_USAGE":       "VIEW_CATALOG:nvarchar:1,VIEW_SCHEMA:nvarchar:1,VIEW_NAME:sysname:0,TABLE_CATALOG:nvarchar:1,TABLE_SCHEMA:nvarchar:1,TABLE_NAME:sysname:0,COLUMN_NAME:sysname:1",
		"ROUTINE_COLUMNS":         "TABLE_CATALOG:nvarchar:1,TABLE_SCHEMA:nvarchar:1,TABLE_NAME:sysname:0,COLUMN_NAME:sysname:1,ORDINAL_POSITION:int:0,COLUMN_DEFAULT:nvarchar:1,IS_NULLABLE:varchar:1,DATA_TYPE:nvarchar:1,CHARACTER_MAXIMUM_LENGTH:int:1,CHARACTER_OCTET_LENGTH:int:1,NUMERIC_PRECISION:tinyint:1,NUMERIC_PRECISION_RADIX:smallint:1,NUMERIC_SCALE:int:1,DATETIME_PRECISION:smallint:1,CHARACTER_SET_CATALOG:sysname:1,CHARACTER_SET_SCHEMA:sysname:1,CHARACTER_SET_NAME:sysname:1,COLLATION_CATALOG:sysname:1,COLLATION_SCHEMA:sysname:1,COLLATION_NAME:sysname:1,DOMAIN_CATALOG:sysname:1,DOMAIN_SCHEMA:sysname:1,DOMAIN_NAME:sysname:1",
		"CONSTRAINT_TABLE_USAGE":  "TABLE_CATALOG:nvarchar:1,TABLE_SCHEMA:nvarchar:1,TABLE_NAME:sysname:0,CONSTRAINT_CATALOG:nvarchar:1,CONSTRAINT_SCHEMA:nvarchar:1,CONSTRAINT_NAME:sysname:0",
		"DOMAINS":                 "DOMAIN_CATALOG:nvarchar:1,DOMAIN_SCHEMA:nvarchar:1,DOMAIN_NAME:sysname:0,DATA_TYPE:nvarchar:1,CHARACTER_MAXIMUM_LENGTH:int:1,CHARACTER_OCTET_LENGTH:int:1,COLLATION_CATALOG:sysname:1,COLLATION_SCHEMA:sysname:1,COLLATION_NAME:sysname:1,CHARACTER_SET_CATALOG:sysname:1,CHARACTER_SET_SCHEMA:sysname:1,CHARACTER_SET_NAME:sysname:1,NUMERIC_PRECISION:tinyint:1,NUMERIC_PRECISION_RADIX:smallint:1,NUMERIC_SCALE:int:1,DATETIME_PRECISION:smallint:1,DOMAIN_DEFAULT:nvarchar:1",
	} {
		rs, err := engine.Query(context.Background(), b, "SELECT * FROM INFORMATION_SCHEMA."+view)
		if err != nil {
			t.Errorf("INFORMATION_SCHEMA.%s: %v", view, err)
			continue
		}
		cols := rs.Columns()
		rs.Close()
		var got, exp []string
		for _, c := range cols {
			n := "0"
			if c.Type.Nullable {
				n = "1"
			}
			got = append(got, c.Name+":"+kindName(c.Type.Kind)+":"+n)
		}
		for _, c := range strings.Split(want, ",") {
			f := strings.Split(c, ":")
			exp = append(exp, f[0]+":"+kindName(kinds[f[1]])+":"+f[2])
		}
		if strings.Join(got, ",") != strings.Join(exp, ",") {
			t.Errorf("INFORMATION_SCHEMA.%s columns\n got %s\nwant %s", view, strings.Join(got, ","), strings.Join(exp, ","))
		}
	}
}
