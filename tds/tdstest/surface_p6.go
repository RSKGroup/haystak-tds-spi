// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import "github.com/RSKGroup/haystak-tds-spi/tds/types"

func init() {
	metadataCases = append(metadataCases, objectIDSurfaceCases...)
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
