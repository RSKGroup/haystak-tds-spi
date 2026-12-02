// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import "testing"

func TestISOWeekInTheGateway(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT DATEPART(iso_week, CAST('2026-03-06' AS date))", "[[10]]"},
		{"SELECT DATEPART(isowk, '2024-12-29')", "[[52]]"},
		{"SELECT DATEPART(isoww, '2026-01-01')", "[[1]]"},
		{"SELECT DATENAME(iso_week, '2026-03-06')", "[[10]]"},
		{"SELECT CONVERT(varchar(23), DATETRUNC(iso_week, CAST('2026-03-06 16:25:13.123' AS datetime2(3))), 121)", "[[2026-03-02 00:00:00.000]]"},
		{"SELECT CONVERT(varchar(23), DATETRUNC(iso_week, CAST('2026-03-08' AS date)), 121)", "[[2026-03-02]]"},
		{"SELECT CONVERT(varchar(23), DATETRUNC(iso_week, CAST('2026-03-02' AS date)), 121)", "[[2026-03-02]]"},
		{"SELECT CONVERT(varchar(23), DATETRUNC(week, CAST('2026-03-06' AS date)), 121)", "[[2026-03-01]]"},
		{"SELECT DATEADD(iso_week, 1, '2026-03-06')", "[[<nil>]]"},
		{"SELECT DATEDIFF(iso_week, '2026-03-06', '2026-03-13')", "[[<nil>]]"},
		{"SELECT made FROM items WHERE DATEPART(iso_week, made) = 24", "[[2026-06-10 00:00:00 +0000 UTC]]"},
	}
	for _, c := range cases {
		if got := cell(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %s, want %s", c.sql, got, c.want)
		}
	}
}
