// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

func init() {
	languageCases = append(languageCases, dropIfExistsCases...)
}

// DROP <object> IF EXISTS of an object that is not there answers nothing, as SQL Server 2022 does (1509).
var dropIfExistsCases = []Case{
	{Name: "DROP TABLE IF EXISTS/missing", SQL: "DROP TABLE IF EXISTS dbo.zz_surface_none", Check: exactRows(0)},
	{Name: "DROP TABLE IF EXISTS/bracketed", SQL: "DROP TABLE IF EXISTS [dbo].[zz_surface_none]", Check: exactRows(0)},
	{Name: "DROP TABLE IF EXISTS/temporary", SQL: "DROP TABLE IF EXISTS #zz_surface_none", Check: exactRows(0)},
	{Name: "DROP TABLE IF EXISTS/two names", SQL: "DROP TABLE IF EXISTS dbo.zz_surface_a, dbo.zz_surface_b", Check: exactRows(0)},
	{Name: "DROP VIEW IF EXISTS/missing", SQL: "DROP VIEW IF EXISTS dbo.zz_surface_none", Check: exactRows(0)},
	{Name: "DROP PROCEDURE IF EXISTS/missing", SQL: "DROP PROCEDURE IF EXISTS dbo.zz_surface_none", Check: exactRows(0)},
	{Name: "DROP FUNCTION IF EXISTS/missing", SQL: "DROP FUNCTION IF EXISTS dbo.zz_surface_none", Check: exactRows(0)},
	{Name: "DROP INDEX IF EXISTS/missing", SQL: "DROP INDEX IF EXISTS zz_surface_none ON dbo.zz_surface_none", Check: exactRows(0)},
	{Name: "DROP SCHEMA IF EXISTS/missing", SQL: "DROP SCHEMA IF EXISTS zz_surface_none", Check: exactRows(0)},
	{Name: "DROP DATABASE IF EXISTS/missing", SQL: "DROP DATABASE IF EXISTS zz_surface_none", Check: exactRows(0)},
	{Name: "DROP IF EXISTS/in a script", SQL: "DROP TABLE IF EXISTS dbo.zz_surface_none; DROP VIEW IF EXISTS dbo.zz_surface_none SELECT 7 AS a", Want: []any{int64(7)}},
	{Name: "DROP IF EXISTS/under an IF", SQL: "IF 1 = 1 DROP PROCEDURE IF EXISTS [dbo].[zz_surface_none]; SELECT 8 AS a", Want: []any{int64(8)}},
}
