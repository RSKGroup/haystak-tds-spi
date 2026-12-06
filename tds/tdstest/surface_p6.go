// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import "github.com/RSKGroup/haystak-tds-spi/tds/types"

func init() {
	metadataCases = append(metadataCases, objectIDSurfaceCases...)
	procCases = append(procCases, describeSurfaceCases...)
}

// The surface cases of release 1.9.40.6's catalog, procedure and function units.
var objectIDSurfaceCases = []Case{
	{Element: "func:OBJECT_ID", Name: "OBJECT_ID/a-missing-name-is-NULL", SQL: "SELECT OBJECT_ID('dbo.zz_surface_none')", Want: []any{nil}},
	{Element: "func:OBJECT_ID", Name: "OBJECT_ID/a-missing-name-with-a-type-is-NULL", SQL: "SELECT OBJECT_ID('zz_surface_none', 'U')", Want: []any{nil}},
	{Element: "func:OBJECT_ID", Name: "OBJECT_ID/is-an-int", SQL: "SELECT OBJECT_ID('dbo.zz_surface_none')", Check: wantType(types.Int32, "")},
	{Element: "func:OBJECT_ID", Name: "OBJECT_ID/a-NULL-name-is-NULL", SQL: "SELECT OBJECT_ID(NULL)", Want: []any{nil}},
	{Element: "func:OBJECT_ID", Name: "OBJECT_ID/a-system-view-is-found", SQL: "SELECT CASE WHEN OBJECT_ID('sys.tables') IS NULL THEN 0 ELSE 1 END", Want: []any{1}},
	{Element: "func:DB_ID", Name: "DB_ID/is-a-smallint", SQL: "SELECT DB_ID('master')", Check: wantType(types.Int16, "")},
	{Element: "func:SCHEMA_ID", Name: "SCHEMA_ID/is-an-int", SQL: "SELECT SCHEMA_ID('dbo')", Check: wantType(types.Int32, "")},
	{Element: "func:TYPE_ID", Name: "TYPE_ID/is-an-int", SQL: "SELECT TYPE_ID('int')", Check: wantType(types.Int32, "")},
	{Element: "func:HAS_PERMS_BY_NAME", Name: "HAS_PERMS_BY_NAME/is-an-int", SQL: "SELECT HAS_PERMS_BY_NAME('x','OBJECT','SELECT')", Check: wantType(types.Int32, "")},
	{Element: "func:OBJECTPROPERTY", Name: "OBJECTPROPERTY/is-an-int", SQL: "SELECT OBJECTPROPERTY(OBJECT_ID('dbo.zz_surface_none'), 'IsUserTable')", Check: wantType(types.Int32, "")},
}

var describeSurfaceCases = []Case{
	{Element: "proc:sp_columns_100", Name: "sp_columns_100/columns", SQL: "EXEC sp_columns_100 'zzz_surface_none'", Check: checks(wantCols("TABLE_NAME", "COLUMN_NAME", "DATA_TYPE", "SS_IS_SPARSE", "SS_IS_IDENTITY", "SS_DATA_TYPE"), exactRows(0))},
	{Element: "proc:sp_describe_first_result_set", Name: "sp_describe_first_result_set/one-row-a-column", SQL: "EXEC sp_describe_first_result_set N'SELECT 1 AS a, 2 AS b'", Check: checks(wantCols("column_ordinal", "name", "system_type_name", "tds_type_id"), exactRows(2))},
	{Element: "proc:sp_describe_first_result_set", Name: "sp_describe_first_result_set/no-result-set", SQL: "EXEC sp_describe_first_result_set N'SET NOCOUNT ON'", Check: exactRows(0)},
	{Name: "FMTONLY/a-select-sends-no-row", SQL: "SET FMTONLY ON; SELECT 1 AS a; SET FMTONLY OFF", Check: checks(wantCols("a"), exactRows(0))},
}
