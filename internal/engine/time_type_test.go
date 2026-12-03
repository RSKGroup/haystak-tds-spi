// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// Each name and scale is SQL Server 2022's SQL_VARIANT_PROPERTY BaseType and Scale of the same expression; a date, a datetime and a smalldatetime have no scale to declare.
func TestATimeExpressionHasTheTypeAndScaleSQLServerGivesIt(t *testing.T) {
	cases := []struct {
		expr  string
		name  string
		scale int
	}{
		{"CAST('2026-03-06 16:25:13.1234567' AS datetime2)", "datetime2", 7},
		{"CAST('2026-03-06 16:25:13.1234567' AS datetime2(3))", "datetime2", 3},
		{"CAST('2026-03-06 16:25:13.1234567' AS datetime2(0))", "datetime2", 0},
		{"CAST('16:25:13.1234567' AS time(2))", "time", 2},
		{"CAST('16:25:13.1234567' AS time)", "time", 7},
		{"CAST('2026-03-06 16:25:13.1234567 +05:00' AS datetimeoffset(5))", "datetimeoffset", 5},
		{"CAST('2026-03-06 16:25:13.123' AS datetime)", "datetime", 0},
		{"CAST('2026-03-06 16:25' AS smalldatetime)", "smalldatetime", 0},
		{"CAST('2026-03-06' AS date)", "date", 0},
		{"GETDATE()", "datetime", 0},
		{"GETUTCDATE()", "datetime", 0},
		{"SYSDATETIME()", "datetime2", 7},
		{"SYSUTCDATETIME()", "datetime2", 7},
		{"SYSDATETIMEOFFSET()", "datetimeoffset", 7},
		{"TODATETIMEOFFSET(DATETIMEFROMPARTS(2024,1,2,3,4,5,0), '+05:00')", "datetimeoffset", 3},
		{"TODATETIMEOFFSET(CAST('2024-01-02 03:04:05' AS datetime2(5)), '+05:00')", "datetimeoffset", 5},
		{"TODATETIMEOFFSET('2024-01-02 03:04:05', '+05:00')", "datetimeoffset", 7},
		{"SWITCHOFFSET(SYSDATETIMEOFFSET(), '+05:00')", "datetimeoffset", 7},
		{"SWITCHOFFSET(CAST('2026-03-06 16:25:13.123 +05:00' AS datetimeoffset(2)), '+00:00')", "datetimeoffset", 2},
		{"DATETRUNC(day, '2024-01-02 03:04:05')", "datetime2", 7},
		{"DATEADD(day, 1, CAST('2024-01-02 03:04:05' AS datetime2(4)))", "datetime2", 4},
		{"DATEADD(day, 1, '2024-01-02')", "datetime", 0},
		{"EOMONTH('2024-01-02')", "date", 0},
	}
	for _, c := range cases {
		rs, err := engine.Query(context.Background(), inmem.New(), "SELECT "+c.expr)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		typ := rs.Columns()[0].Type
		collect(t, rs)
		scaled := c.name == "datetime2" || c.name == "time" || c.name == "datetimeoffset"
		if typ.Kind != types.Time || !strings.EqualFold(typ.Name, c.name) || (scaled && typ.Scale != c.scale) {
			t.Errorf("%s: kind %v name %q scale %d, want a time named %q with scale %d", c.expr, typ.Kind, typ.Name, typ.Scale, c.name, c.scale)
		}
	}
}

// A computed datetimeoffset is written at the scale of its source, as SQL Server writes it; each answer is SQL Server 2022's for the same statement.
func TestAComputedDatetimeoffsetKeepsItsSourcesScaleInText(t *testing.T) {
	cases := []struct{ sql, want string }{
		{"SELECT CAST(x AS varchar(40)) FROM (SELECT TODATETIMEOFFSET(DATETIMEFROMPARTS(2024,1,2,3,4,5,123), '+05:00') AS x) v", "[[2024-01-02 03:04:05.123 +05:00]]"},
		{"SELECT CAST(x AS varchar(40)) FROM (SELECT TODATETIMEOFFSET(CAST('2024-01-02 03:04:05.123456' AS datetime2(5)), '-03:30') AS x) v", "[[2024-01-02 03:04:05.12346 -03:30]]"},
		{"SELECT CAST(x AS varchar(40)) FROM (SELECT SWITCHOFFSET(CAST('2024-01-02 03:04:05.123456 +00:00' AS datetimeoffset(2)), '+05:00') AS x) v", "[[2024-01-02 08:04:05.12 +05:00]]"},
		{"SELECT CAST(x AS varchar(40)) FROM (SELECT TODATETIMEOFFSET('2024-01-02 03:04:05', '+05:00') AS x) v", "[[2024-01-02 03:04:05.0000000 +05:00]]"},
		{"SELECT CAST(x AS varchar(40)) FROM (SELECT CAST('2024-01-02 03:04:05.123456 +05:00' AS datetimeoffset(3)) AS x) v", "[[2024-01-02 03:04:05.123 +05:00]]"},
		{"SELECT CAST(TODATETIMEOFFSET(DATETIMEFROMPARTS(2024,1,2,3,4,5,123), '+05:00') AS varchar(40))", "[[2024-01-02 03:04:05.123 +05:00]]"},
		{"SELECT CAST(SWITCHOFFSET(CAST('2024-01-02 03:04:05.123456 +00:00' AS datetimeoffset(2)), '+05:00') AS varchar(40))", "[[2024-01-02 08:04:05.12 +05:00]]"},
	}
	for _, c := range cases {
		if got := cell(qry(t, c.sql)); got != c.want {
			t.Errorf("%s = %s, want %s", c.sql, got, c.want)
		}
	}
}
