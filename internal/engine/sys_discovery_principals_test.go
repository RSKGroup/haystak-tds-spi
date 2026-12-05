// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// The SSMS queries over the schemas and database principals answer what SQL Server 2022 answers.
func TestSsmsDiscoveryOfSchemasAndPrincipalsIsSqlServers(t *testing.T) {
	runDiscoveryCases(t, []discoveryCase{
		{`SELECT dp.name AS [Name], dp.principal_id AS [ID], dp.type AS [Type], dp.type_desc, dp.default_schema_name, CASE WHEN dp.create_date <= GETDATE() AND dp.modify_date >= dp.create_date THEN 1 ELSE 0 END, dp.owning_principal_id, CONVERT(varchar(20), dp.sid, 1) FROM sys.database_principals AS dp WHERE dp.name IN (N'dbo', N'guest', N'sys', N'INFORMATION_SCHEMA') ORDER BY dp.principal_id`, "dbo|1|S|SQL_USER|dbo|1|NULL|0x01 ; guest|2|S|SQL_USER|guest|1|NULL|0x00 ; INFORMATION_SCHEMA|3|S|SQL_USER|NULL|1|NULL|NULL ; sys|4|S|SQL_USER|NULL|1|NULL|NULL", ""},
		{`SELECT s.name AS [Name], s.schema_id AS [ID], ISNULL(USER_NAME(s.principal_id), N'') AS [Owner], CAST(case when s.schema_id < 5 then 1 else 0 end AS bit) AS [IsSystemObject] FROM sys.schemas AS s WHERE s.name = N'dbo' ORDER BY s.name`, "dbo|1|dbo|1", ""},
	})
}
