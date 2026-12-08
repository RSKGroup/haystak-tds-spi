// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

func init() {
	languageCases = append(languageCases, roleMemberCases...)
}

// db_owner holds dbo in every database, as SQL Server lists it (1578).
var roleMemberCases = []Case{
	{Name: "role members/db_owner holds dbo", SQL: "SELECT role_principal_id, member_principal_id FROM sys.database_role_members WHERE role_principal_id = 16384", Want: []any{int64(16384), int64(1)}},
}
