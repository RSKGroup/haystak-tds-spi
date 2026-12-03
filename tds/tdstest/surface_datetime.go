// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import "github.com/RSKGroup/haystak-tds-spi/tds/types"

var datetimeCases = []Case{
	{Element: "func:YEAR", SQL: "SELECT YEAR(DATEFROMPARTS(2024,3,15))", Want: []any{2024}},
	{Element: "func:MONTH", SQL: "SELECT MONTH(DATEFROMPARTS(2024,3,15))", Want: []any{3}},
	{Element: "func:DAY", SQL: "SELECT DAY(DATEFROMPARTS(2024,3,15))", Want: []any{15}},
	{Element: "func:GETDATE", SQL: "SELECT GETDATE()", Want: []any{P(notNull)}},
	{Element: "func:GETUTCDATE", SQL: "SELECT GETUTCDATE()", Want: []any{P(notNull)}},
	{Element: "func:SYSDATETIME", SQL: "SELECT SYSDATETIME()", Want: []any{P(notNull)}},
	{Element: "func:SYSUTCDATETIME", SQL: "SELECT SYSUTCDATETIME()", Want: []any{P(notNull)}},
	{Element: "func:SYSDATETIMEOFFSET", SQL: "SELECT SYSDATETIMEOFFSET()", Want: []any{P(notNull)}},
	{Element: "func:CURRENT_TIMESTAMP", SQL: "SELECT CURRENT_TIMESTAMP", Want: []any{P(notNull)}},
	{Element: "func:DATEADD", Name: "DATEADD", SQL: "SELECT DATEADD(day,1,DATEFROMPARTS(2024,1,15))", Want: []any{contains("2024-01-16")}},
	{Element: "func:DATEADD", Name: "DATEADD/month-clamp", SQL: "SELECT DATEADD(month,1,DATEFROMPARTS(2024,1,31))", Want: []any{contains("2024-02-29")}},
	{Element: "func:DATEDIFF", SQL: "SELECT DATEDIFF(day,DATEFROMPARTS(2024,1,1),DATEFROMPARTS(2024,1,15))", Want: []any{14}},
	{Element: "func:DATEDIFF_BIG", SQL: "SELECT DATEDIFF_BIG(day,DATEFROMPARTS(2024,1,1),DATEFROMPARTS(2024,1,15))", Want: []any{14}},
	{Element: "func:DATEPART", SQL: "SELECT DATEPART(month,DATEFROMPARTS(2024,3,15))", Want: []any{3}},
	{Element: "func:DATENAME", SQL: "SELECT DATENAME(month,DATEFROMPARTS(2024,3,15))", Want: []any{"March"}},
	{Element: "func:DATETRUNC", SQL: "SELECT DATETRUNC(month,DATEFROMPARTS(2024,3,15))", Want: []any{contains("2024-03-01")}},
	{Element: "func:EOMONTH", SQL: "SELECT EOMONTH(DATEFROMPARTS(2024,2,10))", Want: []any{contains("2024-02-29")}},
	{Element: "func:ISDATE", SQL: "SELECT ISDATE('2024-01-01')", Want: []any{1}},
	{Element: "func:DATEFROMPARTS", SQL: "SELECT DATEFROMPARTS(2024,2,29)", Want: []any{contains("2024-02-29")}},
	{Element: "func:DATETIMEFROMPARTS", SQL: "SELECT DATETIMEFROMPARTS(2024,1,1,1,1,1,0)", Want: []any{contains("2024-01-01 01:01:01")}},
	{Element: "func:TODATETIMEOFFSET", SQL: "SELECT FORMAT(TODATETIMEOFFSET(DATETIMEFROMPARTS(2024,1,1,9,0,0,0), '+05:00'), 'HH')", Want: []any{"09"}},
	{Element: "func:DATEADD", Name: "DATEADD/type-of-a-date", SQL: "SELECT DATEADD(day,1,DATEFROMPARTS(2024,1,15))", Check: wantType(types.Time, "date")},
	{Element: "func:DATEADD", Name: "DATEADD/type-of-a-datetime", SQL: "SELECT DATEADD(day,1,CAST('2024-01-15 10:00' AS datetime))", Check: wantType(types.Time, "datetime")},
	{Element: "func:DATEADD", Name: "DATEADD/type-of-a-datetime2", SQL: "SELECT DATEADD(day,1,CAST('2024-01-15 10:00' AS datetime2))", Check: wantType(types.Time, "datetime2")},
	{Element: "func:DATEADD", Name: "DATEADD/type-of-a-text", SQL: "SELECT DATEADD(day,1,'2024-01-15')", Check: wantType(types.Time, "datetime")},
	{Element: "func:DATETRUNC", Name: "DATETRUNC/type-of-a-date", SQL: "SELECT DATETRUNC(month,DATEFROMPARTS(2024,3,15))", Check: wantType(types.Time, "date")},
	{Element: "func:DATETRUNC", Name: "DATETRUNC/type-of-a-datetime", SQL: "SELECT DATETRUNC(day,CAST('2024-01-15 10:00' AS datetime))", Check: wantType(types.Time, "datetime")},
	{Element: "func:DATETRUNC", Name: "DATETRUNC/type-of-a-text", SQL: "SELECT DATETRUNC(day,'2024-01-15 10:00')", Check: wantType(types.Time, "datetime2")},
	{Element: "func:EOMONTH", Name: "EOMONTH/type", SQL: "SELECT EOMONTH(CAST('2024-02-10 10:00' AS datetime))", Check: wantType(types.Time, "date")},
	{Element: "func:DATEFROMPARTS", Name: "DATEFROMPARTS/type", SQL: "SELECT DATEFROMPARTS(2024,2,29)", Check: wantType(types.Time, "date")},
	{Element: "func:DATEPART", Name: "DATEPART/type", SQL: "SELECT DATEPART(month,DATEFROMPARTS(2024,3,15))", Check: wantType(types.Int32, "")},
	{Element: "func:DATEDIFF", Name: "DATEDIFF/type", SQL: "SELECT DATEDIFF(day,DATEFROMPARTS(2024,1,1),DATEFROMPARTS(2024,1,15))", Check: wantType(types.Int64, "")},
	{Element: "func:DATEDIFF_BIG", Name: "DATEDIFF_BIG/type", SQL: "SELECT DATEDIFF_BIG(day,DATEFROMPARTS(2024,1,1),DATEFROMPARTS(2024,1,15))", Check: wantType(types.Int64, "")},
	{Element: "func:DATETIMEFROMPARTS", Name: "DATETIMEFROMPARTS/type", SQL: "SELECT DATETIMEFROMPARTS(2024,1,1,1,1,1,0)", Check: wantType(types.Time, "datetime")},
	{Element: "func:TODATETIMEOFFSET", Name: "TODATETIMEOFFSET/type", SQL: "SELECT TODATETIMEOFFSET(DATETIMEFROMPARTS(2024,1,1,9,0,0,0), '+05:00')", Check: wantType(types.Time, "datetimeoffset")},
	{Element: "func:TODATETIMEOFFSET", Name: "TODATETIMEOFFSET/text", SQL: "SELECT CAST(TODATETIMEOFFSET('2024-01-02 03:04:05', '+05:00') AS varchar(40))", Want: []any{"2024-01-02 03:04:05.0000000 +05:00"}},
	{Element: "func:SWITCHOFFSET", Name: "SWITCHOFFSET/type", SQL: "SELECT SWITCHOFFSET(TODATETIMEOFFSET(DATETIMEFROMPARTS(2024,1,1,12,0,0,0), '+00:00'), '+05:00')", Check: wantType(types.Time, "datetimeoffset")},
	{Element: "func:SWITCHOFFSET", Name: "SWITCHOFFSET/text", SQL: "SELECT CAST(SWITCHOFFSET('2024-01-02 03:04:05 +00:00', '+05:00') AS varchar(40))", Want: []any{"2024-01-02 08:04:05.0000000 +05:00"}},
	{Element: "func:SYSDATETIMEOFFSET", Name: "SYSDATETIMEOFFSET/type", SQL: "SELECT SYSDATETIMEOFFSET()", Check: wantType(types.Time, "datetimeoffset")},
	{Element: "func:SWITCHOFFSET", SQL: "SELECT FORMAT(SWITCHOFFSET(TODATETIMEOFFSET(DATETIMEFROMPARTS(2024,1,1,12,0,0,0), '+00:00'), '+05:00'), 'HH')", Want: []any{"17"}},
}
