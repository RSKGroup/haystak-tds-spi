// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

func init() {
	languageCases = append(languageCases, roleMemberCases...)
	languageCases = append(languageCases, principalCases...)
	stringCases = append(stringCases, unitCases...)
	languageCases = append(languageCases, identityCases...)
	systemCases = append(systemCases, serverPropertyCases...)
}

// db_owner holds dbo in every database, as SQL Server lists it (1578).
var roleMemberCases = []Case{
	{Name: "role members/db_owner holds dbo", SQL: "SELECT role_principal_id, member_principal_id FROM sys.database_role_members WHERE role_principal_id = 16384", Want: []any{int64(16384), int64(1)}},
}

// DATABASE_PRINCIPAL_ID, sp_helprole and sp_helpuser answer from the principals the catalog views list (1577).
var principalCases = []Case{
	{Element: "func:DATABASE_PRINCIPAL_ID", SQL: "SELECT DATABASE_PRINCIPAL_ID()", Want: []any{5}},
	{Name: "principals/id of a fixed role", SQL: "SELECT DATABASE_PRINCIPAL_ID('db_datareader'), DATABASE_PRINCIPAL_ID('public'), DATABASE_PRINCIPAL_ID('DBO')", Want: []any{16390, 0, 1}},
	{Name: "principals/id of a name that is none", SQL: "SELECT DATABASE_PRINCIPAL_ID('zzz_surface_none')", Want: []any{P(isNull)}},
	{Element: "proc:sp_helprole", SQL: "EXEC sp_helprole", Check: checks(wantCols("RoleName", "RoleId", "IsAppRole"), atLeastRows(10))},
	{Name: "principals/sp_helprole of one role", SQL: "EXEC sp_helprole 'db_owner'", Want: []any{"db_owner", 16384, 0}},
	{Element: "proc:sp_helpuser", SQL: "EXEC sp_helpuser", Check: checks(wantCols("UserName", "RoleName", "LoginName", "DefDBName", "DefSchemaName", "UserID", "SID"), atLeastRows(4))},
	{Name: "principals/sp_helpuser of dbo", SQL: "EXEC sp_helpuser 'dbo'", Want: []any{"dbo", "db_owner", "sa", "master", "dbo", "1         ", P(func(v any) bool { b, ok := v.([]byte); return ok && len(b) == 1 && b[0] == 1 })}},
	{Name: "principals/sp_helpuser of a role", SQL: "EXEC sp_helpuser 'db_owner'", Want: []any{"db_owner", 16384, "dbo", 1}},
	{Name: "principals/sp_helpuser of a name that is none", SQL: "EXEC sp_helpuser 'zzz_surface_none'", WantError: "is not a user, role, or aliased login"},
}

// A character above U+FFFF is two UTF-16 units to LEN and to every position, and PATINDEX ends where its pattern ends, reads [^set] and lets % and _ take a line break (SQL Server 2022).
var unitCases = []Case{
	{Name: "string/units: LEN, CHARINDEX and PATINDEX count an emoji as two", SQL: "SELECT LEN(N'a\U0001F600b'), CHARINDEX(N'b', N'a\U0001F600b'), PATINDEX(N'%b', N'a\U0001F600b')", Want: []any{4, 4, 4}},
	{Name: "string/units: SUBSTRING at the position CHARINDEX gives", SQL: "SELECT SUBSTRING(N'a\U0001F600b', CHARINDEX(N'b', N'a\U0001F600b'), 1), LEFT(N'a\U0001F600b', 3), RIGHT(N'a\U0001F600b', 3)", Want: []any{"b", "a\U0001F600", "\U0001F600b"}},
	{Name: "string/units: STUFF counts an emoji as two", SQL: "SELECT STUFF(N'a\U0001F600b', 2, 2, N'X'), STUFF(N'a\U0001F600b', 5, 1, N'X')", Want: []any{"aXb", P(isNull)}},
	{Name: "string/units: PATINDEX ends where its pattern ends", SQL: "SELECT PATINDEX('%ab', 'abx'), PATINDEX('ab', 'abc'), PATINDEX('%[^0-9]%', '123a45'), PATINDEX('%a%b%', 'a' + CHAR(10) + 'b')", Want: []any{0, 0, 4, 1}},
}

// SYSTEM_USER, CURRENT_USER, SESSION_USER and USER are functions in any expression, beside another select item, in a filter and in a CASE (SQL Server 2022 reads them there); the cases keep to what the identity does not change.
var identityCases = []Case{
	{Name: "identity/keywords beside another item", SQL: "SELECT 1 AS n, SIGN(LEN(SYSTEM_USER)), SIGN(LEN(CURRENT_USER)), SIGN(LEN(SESSION_USER)), SIGN(LEN(USER))", Want: []any{1, 1, 1, 1, 1}},
	{Name: "identity/keywords in a CASE and a filter", SQL: "SELECT CASE WHEN SYSTEM_USER IS NOT NULL THEN 'y' ELSE 'n' END, (SELECT COUNT(*) FROM (SELECT 1 AS a) t WHERE USER = CURRENT_USER)", Want: []any{"y", 1}},
}

// SERVERPROPERTY answers the properties a connecting tool reads and NULL for a name it does not know, however the name is written (SQL Server 2022).
var serverPropertyCases = []Case{
	{Name: "SERVERPROPERTY/ProductMajorVersion and ProductMinorVersion", SQL: "SELECT SERVERPROPERTY('ProductMajorVersion'), SERVERPROPERTY('ProductMinorVersion')", Want: []any{"16", "0"}},
	{Name: "SERVERPROPERTY/ProductMajorVersion as the only item", SQL: "SELECT SERVERPROPERTY('ProductMajorVersion')", Want: []any{"16"}},
	{Name: "SERVERPROPERTY/a name it does not know is NULL", SQL: "SELECT SERVERPROPERTY('zzz_surface_none'), SERVERPROPERTY(NULL), SERVERPROPERTY('')", Want: []any{P(isNull), P(isNull), P(isNull)}},
	{Name: "SERVERPROPERTY/a name it does not know is NULL as the only item", SQL: "SELECT SERVERPROPERTY('zzz_surface_none')", Want: []any{P(isNull)}},
	{Name: "SERVERPROPERTY/the name as N'...' or with spaces after it", SQL: "SELECT SERVERPROPERTY(N'Edition'), SERVERPROPERTY('Edition  '), SERVERPROPERTY('edition')", Want: []any{"Developer Edition (64-bit)", "Developer Edition (64-bit)", "Developer Edition (64-bit)"}},
	{Name: "SERVERPROPERTY/the name as N'...' as the only item", SQL: "SELECT SERVERPROPERTY(N'EngineEdition')", Want: []any{3}},
	{Name: "SERVERPROPERTY/LicenseType and LCID", SQL: "SELECT SERVERPROPERTY('LicenseType'), SERVERPROPERTY('LCID')", Want: []any{"DISABLED", 1033}},
}
