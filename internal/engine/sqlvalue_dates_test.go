// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

// Each expectation is SQL Server 2022's answer to the same expression.
var sqlServerDateScalars = []struct{ expr, want string }{
	{"DATEPART(week, CAST('2026-01-01' AS date))", "1"},
	{"DATEPART(week, CAST('2026-12-31' AS date))", "53"},
	{"DATEPART(week, CAST('2024-12-29' AS date))", "53"},
	{"DATEPART(week, CAST('2023-01-01' AS date))", "1"},
	{"DATEPART(weekday, CAST('2026-12-06' AS date))", "1"},
	{"DATEPART(dayofyear, CAST('2024-12-31' AS date))", "366"},
	{"DATEPART(quarter, CAST('2026-05-31' AS date))", "2"},
	{"DATEPART(ms, CAST('2026-12-01 15:04:05.123' AS datetime2(3)))", "123"},
	{"DATEPART(microsecond, CAST('2026-12-01 15:04:05.123456' AS datetime2(6)))", "123456"},
	{"DATEPART(nanosecond, CAST('2026-12-01 15:04:05.1234567' AS datetime2(7)))", "123456700"},
	{"DATEDIFF(week, '2026-12-05', '2026-12-06')", "1"},
	{"DATEDIFF(week, '2026-12-05', '2026-12-12')", "1"},
	{"DATEDIFF(week, '2026-12-06', '2026-12-12')", "0"},
	{"DATEDIFF(week, '2026-12-13', '2026-12-06')", "-1"},
	{"DATEDIFF(quarter, '2026-03-31', '2026-04-01')", "1"},
	{"DATEDIFF(ms, CAST('2026-12-01 15:04:05.123' AS datetime2(3)), CAST('2026-12-01 15:04:06.456' AS datetime2(3)))", "1333"},
	{"DATEDIFF(hour, '2026-12-01 23:59:59', '2026-12-02 00:00:01')", "1"},
	{"DATEDIFF(second, '2026-12-01 23:59:59.9', '2026-12-02 00:00:00.1')", "1"},
	{"DATEDIFF(day, '2026-12-02 23:59:59', '2026-12-01 00:00:01')", "-1"},
	{"DATEDIFF(weekday, '2026-12-01', '2026-12-08')", "7"},
	{"DATEDIFF(dayofyear, '2026-12-01', '2026-12-08')", "7"},
	{"CONVERT(varchar(10), DATEADD(week, 1, CAST('2026-12-01' AS date)), 23)", "2026-12-08"},
	{"CONVERT(varchar(10), DATEADD(month, 1, CAST('2026-01-31' AS date)), 23)", "2026-02-28"},
	{"CONVERT(varchar(10), DATEADD(month, -1, CAST('2026-03-31' AS date)), 23)", "2026-02-28"},
	{"CONVERT(varchar(10), DATEADD(year, 1, CAST('2024-02-29' AS date)), 23)", "2025-02-28"},
	{"CONVERT(varchar(10), DATEADD(quarter, 1, CAST('2026-11-30' AS date)), 23)", "2027-02-28"},
	{"CONVERT(varchar(10), DATEADD(weekday, 3, CAST('2026-12-01' AS date)), 23)", "2026-12-04"},
	{"CONVERT(varchar(10), DATEADD(w, 1, CAST('2026-12-01' AS date)), 23)", "2026-12-02"},
	{"DATEPART(ms, DATEADD(ms, 1500, CAST('2026-12-01 15:04:05.123' AS datetime2(3))))", "623"},
	{"CONVERT(varchar(20), DATEADD(hour, 2000000, CAST('2026-01-01' AS datetime2)), 120)", "2254-02-28 08:00:00"},
	{"CONVERT(varchar(20), DATEADD(second, 86400, CAST('2026-12-01' AS datetime2)), 120)", "2026-12-02 00:00:00"},
}

func TestDateFunctionsAnswerAsSQLServerDoes(t *testing.T) {
	for _, c := range sqlServerDateScalars {
		rows := qry(t, "SELECT "+c.expr)
		got := "NULL"
		if v := rows[0][0]; v != nil {
			got = cell(v)
		}
		if got != c.want {
			t.Errorf("%s = %q, want %q", c.expr, got, c.want)
		}
	}
}
