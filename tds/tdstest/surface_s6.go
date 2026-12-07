// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

func init() {
	languageCases = append(languageCases, dropIfExistsCases...)
	languageCases = append(languageCases, dropPlainCases...)
	languageCases = append(languageCases, legacyViewCases...)
	languageCases = append(languageCases, execDynamicCases...)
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

// The plain DROP of a name that is not there is Msg 3701, as SQL Server 2022 raises it, and a TRY block catches it under that number (1536).
var dropPlainCases = []Case{
	{Name: "DROP TABLE/missing is 3701", SQL: "DROP TABLE zz_surface_none", WantError: "Cannot drop the table 'zz_surface_none', because it does not exist or you do not have permission."},
	{Name: "DROP TABLE/bracketed dbo name is 3701", SQL: "DROP TABLE [dbo].[zz_surface_none]", WantError: "Cannot drop the table 'dbo.zz_surface_none', because it does not exist or you do not have permission."},
	{Name: "DROP TABLE/temporary is 3701", SQL: "DROP TABLE #zz_surface_none", WantError: "Cannot drop the table '#zz_surface_none', because it does not exist or you do not have permission."},
	{Name: "DROP TABLE/two missing names is 3701", SQL: "DROP TABLE zz_surface_a, zz_surface_b", WantError: "Cannot drop the table 'zz_surface_a', because it does not exist or you do not have permission."},
	{Name: "DROP VIEW/missing is 3701", SQL: "DROP VIEW zz_surface_none", WantError: "Cannot drop the view 'zz_surface_none', because it does not exist or you do not have permission."},
	{Name: "DROP PROCEDURE/missing is 3701", SQL: "DROP PROCEDURE dbo.zz_surface_none", WantError: "Cannot drop the procedure 'dbo.zz_surface_none', because it does not exist or you do not have permission."},
	{Name: "DROP FUNCTION/missing is 3701", SQL: "DROP FUNCTION zz_surface_none", WantError: "Cannot drop the function 'zz_surface_none', because it does not exist or you do not have permission."},
	{Name: "DROP TABLE/a TRY block reads 3701", SQL: "BEGIN TRY DROP TABLE zz_surface_none END TRY BEGIN CATCH SELECT ERROR_NUMBER() AS n END CATCH", Want: []any{int64(3701)}},
	{Name: "DROP TABLE/a TRY block reads severity 11 state 5", SQL: "BEGIN TRY DROP TABLE zz_surface_none END TRY BEGIN CATCH SELECT ERROR_SEVERITY() * 10 + ERROR_STATE() AS n END CATCH", Want: []any{int64(115)}},
}

// The legacy compatibility views read by their bare and dbo names (1510).
var legacyViewCases = []Case{
	{Name: "legacy view/sysobjects bare", SQL: "SELECT * FROM sysobjects", Check: wantCols("name", "id", "xtype", "type")},
	{Name: "legacy view/syscolumns dbo", SQL: "SELECT * FROM dbo.syscolumns", Check: wantCols("name", "id", "colid", "xtype", "xusertype")},
	{Name: "legacy view/sysindexes bracketed", SQL: "SELECT * FROM [dbo].[sysindexes]", Check: wantCols("id", "name", "indid")},
	{Name: "legacy view/sysusers bare", SQL: "SELECT * FROM sysusers", Check: checks(wantCols("uid", "name"), atLeastRows(1))},
	{Name: "legacy view/systypes bare", SQL: "SELECT COUNT(*) AS n FROM systypes", Want: []any{int64(34)}},
	{Name: "legacy view/IF EXISTS missing", SQL: "IF EXISTS (SELECT * FROM sysobjects WHERE name = 'zz_surface_none' AND xtype = 'U') SELECT 1 AS a ELSE SELECT 2 AS a", Want: []any{int64(2)}},
	{Name: "legacy view/IF NOT EXISTS missing", SQL: "IF NOT EXISTS (SELECT * FROM dbo.sysobjects WHERE name = 'zz_surface_none' AND type = 'U') SELECT 1 AS a ELSE SELECT 2 AS a", Want: []any{int64(1)}},
	{Name: "legacy view/syscolumns of a missing table", SQL: "SELECT COUNT(*) AS n FROM syscolumns WHERE id = OBJECT_ID('dbo.zz_surface_none')", Want: []any{int64(0)}},
}

// EXEC of text kept in a variable or built with +, and sp_executesql over a variable (1511).
var execDynamicCases = []Case{
	{Name: "EXEC dynamic/N literal", SQL: "EXEC (N'SELECT 1 AS a')", Want: []any{int64(1)}},
	{Name: "EXEC dynamic/nvarchar variable", SQL: "DECLARE @s nvarchar(50) = N'SELECT 7 AS a'; EXEC (@s)", Want: []any{int64(7)}},
	{Name: "EXEC dynamic/two variables", SQL: "DECLARE @a nvarchar(20) = N'SELECT ', @b nvarchar(20) = N'5 AS a'; EXEC (@a + @b)", Want: []any{int64(5)}},
	{Name: "EXEC dynamic/built with QUOTENAME", SQL: "DECLARE @s nvarchar(100); SET @s = N'SELECT ' + QUOTENAME(N'x', '''') + N' AS a'; EXEC (@s)", Want: []any{"x"}},
	{Name: "sp_executesql/concatenation in a variable", SQL: "DECLARE @s nvarchar(100) = N'SELECT ' + N'4 AS a'; EXEC sp_executesql @s", Want: []any{int64(4)}},
	{Name: "sp_executesql/parameter from a variable", SQL: "DECLARE @v int = 41; EXEC sp_executesql N'SELECT @x + 1 AS a', N'@x int', @x = @v", Want: []any{int64(42)}},
}
