// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

func init() {
	languageCases = append(languageCases, roleMemberCases...)
	languageCases = append(languageCases, principalCases...)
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
