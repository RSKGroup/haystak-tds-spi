// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"strings"
	"testing"
)

const aggDateRows = "(VALUES (1, CAST('2026-03-06' AS date), CAST('2026-03-06 16:25:13.1234' AS datetime2(3)), CAST('2026-03-06 16:25:13.5 +05:00' AS datetimeoffset(2)), CAST('16:25:13.123' AS time(2)), CAST('2026-03-06 16:26' AS smalldatetime), CAST('2026-03-06 16:25:13.123' AS datetime), 'a'), (2, CAST('2025-01-02' AS date), CAST('2025-01-02 03:04:05.678' AS datetime2(3)), CAST('2025-01-02 03:04:05 -03:30' AS datetimeoffset(2)), CAST('03:04:05' AS time(2)), CAST('2025-01-02 03:04' AS smalldatetime), CAST('2025-01-02 03:04:05.007' AS datetime), 'a'), (3, NULL, NULL, NULL, NULL, NULL, NULL, 'b')) AS v(id, d, t2, dto, tm, sdt, dt, g)"

// Each answer is SQL Server 2022's over the same rows: MAX and MIN of a date or time column keep the column's type, so a CAST, a CONVERT or a text function over the aggregate reads the date as its own type and writes it as that type.
var aggregateDateCases = []struct{ sql, want string }{
	{"SELECT CAST(MAX(d) AS varchar(30)) AS a, CAST(MIN(d) AS varchar(30)) AS b FROM T", "2026-03-06|2025-01-02"},
	{"SELECT CONVERT(varchar(30), MAX(d)) AS a, CONVERT(varchar(30), MIN(d), 103) AS b, CONVERT(varchar(30), MAX(d), 101) AS c FROM T", "2026-03-06|02/01/2025|03/06/2026"},
	{"SELECT CAST(MAX(t2) AS varchar(40)) AS a, CAST(MIN(t2) AS varchar(40)) AS b FROM T", "2026-03-06 16:25:13.123|2025-01-02 03:04:05.678"},
	{"SELECT CAST(MAX(dto) AS varchar(40)) AS a, CAST(MIN(dto) AS varchar(40)) AS b FROM T", "2026-03-06 16:25:13.50 +05:00|2025-01-02 03:04:05.00 -03:30"},
	{"SELECT CAST(MAX(tm) AS varchar(40)) AS a, CAST(MIN(tm) AS varchar(40)) AS b FROM T", "16:25:13.12|03:04:05.00"},
	{"SELECT CAST(MAX(sdt) AS varchar(40)) AS a, CAST(MIN(sdt) AS varchar(40)) AS b FROM T", "Mar  6 2026  4:26PM|Jan  2 2025  3:04AM"},
	{"SELECT CAST(MAX(dt) AS varchar(40)) AS a, CAST(MIN(dt) AS varchar(40)) AS b FROM T", "Mar  6 2026  4:25PM|Jan  2 2025  3:04AM"},
	{"SELECT CONVERT(varchar(40), MAX(dto), 127) AS a, CONVERT(varchar(40), MAX(t2), 121) AS b, CONVERT(varchar(40), MAX(d), 23) AS c FROM T", "2026-03-06T11:25:13.50Z|2026-03-06 16:25:13.123|2026-03-06"},
	{"SELECT CAST(DATEADD(day, 1, MAX(d)) AS varchar(30)) AS a, CAST(DATEADD(month, 1, MIN(t2)) AS varchar(40)) AS b FROM T", "2026-03-07|2025-02-02 03:04:05.678"},
	{"SELECT CONCAT('x', MAX(d)) AS a, CONCAT('y', MAX(dto)) AS b, LEFT(MAX(d), 4) AS c FROM T", "x2026-03-06|y2026-03-06 16:25:13.50 +05:00|2026"},
	{"SELECT g, CAST(MAX(d) AS varchar(30)) AS a, CAST(MIN(dto) AS varchar(40)) AS b FROM T GROUP BY g ORDER BY g", "a|2026-03-06|2025-01-02 03:04:05.00 -03:30 ; b|NULL|NULL"},
	{"SELECT CAST(MAX(d) AS varchar(30)) AS a FROM T WHERE id > 99", "NULL"},
	{"SELECT CAST(MAX(d) AS varchar(30)) AS a FROM T HAVING MAX(d) > '2025-06-01'", "2026-03-06"},
	{"SELECT CAST(MAX(d) AS varchar(30)) AS a, DATEDIFF(day, MIN(d), MAX(d)) AS n, DATEPART(year, MAX(dto)) AS y FROM T", "2026-03-06|428|2026"},
	{"SELECT g, CAST(MAX(d) AS varchar(30)) AS a FROM T GROUP BY g HAVING CAST(MAX(d) AS varchar(30)) = '2026-03-06'", "a|2026-03-06"},
	{"SELECT ISNULL(CAST(MAX(d) AS varchar(30)), 'none') AS a FROM T WHERE id = 3", "none"},
	{"SELECT CAST(MAX(CAST(d AS datetime2)) AS varchar(40)) AS a FROM T", "2026-03-06 00:00:00.0000000"},
}

func TestAMinOrMaxOfADateKeepsItsTypeThroughACastOrConvert(t *testing.T) {
	for _, c := range aggregateDateCases {
		rs, err := queryText(strings.ReplaceAll(c.sql, "FROM T", "FROM "+aggDateRows))
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(collect(t, rs)); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
}
