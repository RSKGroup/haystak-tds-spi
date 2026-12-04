// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func timeMixBackend(t *testing.T) tds.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	def := &catalog.Table{Name: "tm", Columns: []catalog.Column{
		{Name: "id", Type: types.Type{Kind: types.Int32}},
		{Name: "t3", Type: types.Type{Kind: types.Time, Name: "time", Scale: 3, ScaleDeclared: true}},
		{Name: "x5", Type: types.Type{Kind: types.Time, Name: "datetime2", Scale: 5, ScaleDeclared: true}},
		{Name: "o2", Type: types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 2, ScaleDeclared: true}},
		{Name: "dd", Type: types.Type{Kind: types.Time, Name: "date"}},
		{Name: "dt", Type: types.Type{Kind: types.Time, Name: "datetime"}},
		{Name: "sm", Type: types.Type{Kind: types.Time, Name: "smalldatetime"}},
	}}
	if err := b.CreateTable(ctx, def); err != nil {
		t.Fatal(err)
	}
	at := func(h, m, s, ns int) time.Time { return time.Date(2026, 3, 6, h, m, s, ns, time.UTC) }
	one := []any{int64(1), time.Date(1900, 1, 1, 10, 30, 15, 123000000, time.UTC), at(16, 25, 13, 123460000), at(16, 25, 13, 120000000).In(time.FixedZone("", 7200)), at(0, 0, 0, 0), at(16, 25, 13, 127000000), at(16, 25, 0, 0)}
	two := []any{int64(2), nil, nil, nil, nil, nil, nil}
	if _, err := b.Insert(ctx, &tds.Insert{Table: "tm", Rows: [][]any{one, two}}); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestABranchSetOfDateTypesAnswersTheHighestTypeAtTheLargestScale(t *testing.T) {
	b := inmem.New()
	cases := []struct {
		expr, name string
		scale      int
	}{
		{"CASE WHEN 1 = 2 THEN CAST('2026-03-06' AS date) ELSE CAST('2026-03-07 10:30:40.123' AS datetime) END", "datetime", 0},
		{"CASE WHEN 1 = 1 THEN CAST('2026-03-06' AS date) ELSE CAST('2026-03-08 10:30:40.1234567' AS datetime2(7)) END", "datetime2", 7},
		{"CASE WHEN 1 = 1 THEN CAST('2026-03-06' AS date) ELSE CAST('2026-03-08 10:30:40.12' AS datetime2(2)) END", "datetime2", 2},
		{"CASE WHEN 1 = 1 THEN CAST('2026-03-07 10:30:40.123' AS datetime) ELSE CAST('2026-03-08 10:30:40' AS datetime2(0)) END", "datetime2", 3},
		{"CASE WHEN 1 = 1 THEN CAST('10:30:15.123' AS time(3)) ELSE CAST('2026-03-08 10:30:40' AS datetime2(0)) END", "datetime2", 3},
		{"COALESCE(CAST(NULL AS time(3)), CAST('10:30:15.1234567' AS time))", "time", 7},
		{"COALESCE(CAST(NULL AS time(0)), CAST('10:30:15.12' AS time(2)))", "time", 2},
		{"COALESCE(CAST(NULL AS datetime2(3)), CAST('2026-03-09 10:30:40.12 +02:00' AS datetimeoffset(2)))", "datetimeoffset", 3},
		{"COALESCE(CAST(NULL AS datetime), CAST('2026-03-09 10:30:40.12 +02:00' AS datetimeoffset(2)))", "datetimeoffset", 3},
		{"COALESCE(CAST(NULL AS smalldatetime), CAST('2026-03-07 10:30:40.123' AS datetime))", "datetime", 0},
		{"COALESCE(CAST(NULL AS time), CAST('2026-03-07 10:30:40.123' AS smalldatetime))", "smalldatetime", 0},
		{"CHOOSE(1, CAST('10:30:15' AS time(0)), CAST('2026-03-06 10:00' AS datetime2(3)))", "datetime2", 3},
		{"ISNULL(CAST(NULL AS datetime2(3)), CAST('2026-03-08 10:30:40.1234567' AS datetime2(7)))", "datetime2", 3},
		{"ISNULL(CAST(NULL AS date), CAST('2026-03-07 10:30:40.123' AS datetime))", "date", 0},
		{"ISNULL(CAST(NULL AS smalldatetime), CAST('2026-03-07 10:30:40.123' AS datetime))", "smalldatetime", 0},
		{"CAST('10:30:15' AS time) UNION SELECT CAST('2026-03-07 10:30:40.123' AS datetime)", "datetime", 0},
		{"CAST('2026-03-06' AS date) UNION SELECT CAST('2026-03-08 10:30:40.12' AS datetime2(2))", "datetime2", 2},
	}
	for _, c := range cases {
		_, cols, err := runAllRows(b, "SELECT "+c.expr)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		got := cols[0]
		if got.Kind != types.Time || !strings.EqualFold(got.Name, c.name) || (c.scale > 0 && got.Scale != c.scale) {
			t.Errorf("%s: type %q scale %d, want %s scale %d", c.expr, got.Name, got.Scale, c.name, c.scale)
		}
	}
}

func TestABranchSetOfDateTypesAnswersTheValueReadAsTheResultType(t *testing.T) {
	b := inmem.New()
	cases := []struct{ expr, want string }{
		{"CASE WHEN 1 = 1 THEN CAST('2026-03-07 10:30:40.123' AS datetime) ELSE CAST('2026-03-08 10:30:40' AS datetime2(7)) END", "2026-03-07 10:30:40.1233333"},
		{"CASE WHEN 1 = 1 THEN CAST('2026-03-07 10:30:40.127' AS datetime) ELSE CAST('2026-03-08 10:30:40' AS datetime2(7)) END", "2026-03-07 10:30:40.1266667"},
		{"CASE WHEN 1 = 1 THEN CAST('2026-03-07 10:30:40.123' AS datetime) ELSE CAST('2026-03-08 10:30:40' AS datetime2(5)) END", "2026-03-07 10:30:40.12333"},
		{"CASE WHEN 1 = 1 THEN CAST('2026-03-07 10:30:40.123' AS datetime) ELSE CAST('2026-03-08 10:30:40' AS datetime2(3)) END", "2026-03-07 10:30:40.123"},
		{"COALESCE(CAST(NULL AS datetime), CAST('2026-03-08' AS date))", "2026-03-08 00:00:00.000"},
		{"COALESCE(CAST(NULL AS date), CAST('2026-03-08 10:30:40.123' AS datetime))", "2026-03-08 10:30:40.123"},
		{"COALESCE(CAST(NULL AS time), CAST('2026-03-08 10:30:40.123' AS datetime))", "2026-03-08 10:30:40.123"},
		{"COALESCE(CAST(NULL AS datetime), CAST('10:30:15.1234567' AS time))", "1900-01-01 10:30:15.123"},
		{"COALESCE(CAST(NULL AS smalldatetime), CAST('10:30:45' AS time))", "1900-01-01 10:31:00.000"},
		{"COALESCE(CAST(NULL AS datetimeoffset(2)), CAST('2026-03-08 10:30:40.123' AS datetime))", "2026-03-08 10:30:40.123 +00:00"},
		{"ISNULL(CAST(NULL AS date), CAST('2026-03-08 10:30:40.123' AS datetime))", "2026-03-08"},
		{"ISNULL(CAST(NULL AS datetime2(2)), CAST('2026-03-08 10:30:40.1234567' AS datetime2(7)))", "2026-03-08 10:30:40.12"},
		{"ISNULL(CAST(NULL AS time(1)), CAST('10:30:40.19' AS time(2)))", "10:30:40.2"},
	}
	for _, c := range cases {
		rows, cols, err := runAllRows(b, "SELECT CONVERT(varchar(40), "+c.expr+", 121)")
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if got, _ := rows[0][0].(string); got != c.want {
			t.Errorf("%s: got %q (%v), want %q", c.expr, rows[0][0], cols[0].Kind, c.want)
		}
	}
}

func TestATimeBesideADateIsError206AndOnlyAHigherTypeReadsBoth(t *testing.T) {
	b := inmem.New()
	clash := "Operand type clash: time is incompatible with date"
	cases := []struct{ expr, want string }{
		{"CASE WHEN 1 = 1 THEN CAST('10:30' AS time) ELSE CAST('2026-03-06' AS date) END", clash},
		{"CASE WHEN 1 = 1 THEN CAST('2026-03-06' AS date) ELSE CAST('10:30' AS time) END", clash},
		{"CASE WHEN 1 = 1 THEN CAST('10:30' AS time) WHEN 1 = 2 THEN CAST('2026-03-06' AS date) ELSE NULL END", clash},
		{"COALESCE(CAST('2026-03-06' AS date), CAST('10:30' AS time))", clash},
		{"IIF(1 = 1, CAST('10:30' AS time), CAST('2026-03-06' AS date))", clash},
		{"CHOOSE(1, CAST('10:30' AS time), CAST('2026-03-06' AS date))", clash},
		{"ISNULL(CAST('10:30' AS time), CAST('2026-03-06' AS date))", "Operand type clash: date is incompatible with time"},
		{"ISNULL(CAST('2026-03-06' AS date), CAST('10:30' AS time))", clash},
		{"CAST('10:30' AS time) UNION SELECT CAST('2026-03-06' AS date)", clash},
		{"CAST('2026-03-06' AS date) UNION SELECT CAST('10:30' AS time)", clash},
		{"COALESCE(CAST('10:30' AS time), CAST('2026-03-06' AS date), CAST('2026-03-06 10:00' AS datetime))", ""},
		{"CAST('10:30' AS time) UNION SELECT CAST('2026-03-06' AS date) UNION SELECT CAST('2026-03-06 10:00' AS datetime)", ""},
		{"CASE WHEN 1 = 1 THEN CAST('10:30' AS time) WHEN 1 = 2 THEN CAST('2026-03-06' AS date) ELSE CAST('2026-03-06 10:00' AS smalldatetime) END", ""},
		{"ISNULL(CAST('10:30' AS time), CAST('2026-03-06 10:00' AS datetime))", ""},
	}
	for _, c := range cases {
		_, _, err := runAllRows(b, "SELECT "+c.expr)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.expr, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want %s", c.expr, err, c.want)
		}
	}
}

func TestADateAnIsnullCannotHoldIsError242AndOneThatFitsIsRead(t *testing.T) {
	b := inmem.New()
	cases := []struct{ expr, want string }{
		{"ISNULL(CAST(NULL AS datetime), CAST('0500-01-01' AS datetime2))", "The conversion of a datetime2 data type to a datetime data type resulted in an out-of-range value."},
		{"ISNULL(CAST(NULL AS smalldatetime), CAST('2090-01-01' AS datetime2))", "The conversion of a datetime2 data type to a smalldatetime data type resulted in an out-of-range value."},
		{"CASE WHEN 1 = 1 THEN CAST('0001-01-01' AS date) ELSE CAST('2026-01-01' AS datetime) END", "The conversion of a date data type to a datetime data type resulted in an out-of-range value."},
	}
	for _, c := range cases {
		_, _, err := runAllRows(b, "SELECT "+c.expr)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %s", c.expr, err, c.want)
		}
	}
}

func TestAStoredTimeColumnBesideAnotherIsReadAsTheHighestType(t *testing.T) {
	b := timeMixBackend(t)
	cases := []struct {
		sql, name string
		scale     int
		want      string
	}{
		{"SELECT CASE WHEN id = 1 THEN dt ELSE x5 END FROM tm WHERE id = 1", "datetime2", 5, "2026-03-06 16:25:13.12667"},
		{"SELECT CASE WHEN id = 1 THEN dd ELSE dt END FROM tm WHERE id = 1", "datetime", 0, "2026-03-06 00:00:00.000"},
		{"SELECT CASE WHEN id = 1 THEN t3 ELSE x5 END FROM tm WHERE id = 1", "datetime2", 5, "1900-01-01 10:30:15.12300"},
		{"SELECT COALESCE(sm, dt) FROM tm WHERE id = 1", "datetime", 0, "2026-03-06 16:25:00.000"},
		{"SELECT COALESCE(x5, o2) FROM tm WHERE id = 1", "datetimeoffset", 5, "2026-03-06 16:25:13.12346 +00:00"},
		{"SELECT ISNULL(dd, dt) FROM tm WHERE id = 1", "date", 0, "2026-03-06"},
		{"SELECT ISNULL(x5, dt) FROM tm WHERE id = 1", "datetime2", 5, "2026-03-06 16:25:13.12346"},
		{"SELECT ISNULL(dd, dt) FROM tm WHERE id = 2", "date", 0, ""},
		{"SELECT COALESCE(x5, dt) FROM tm WHERE id = 2", "datetime2", 5, ""},
		{"SELECT x5 FROM tm WHERE id = 1 UNION SELECT dt FROM tm WHERE id = 1", "datetime2", 5, "2026-03-06 16:25:13.12346"},
	}
	for _, c := range cases {
		rows, cols, err := runAllRows(b, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if cols[0].Kind != types.Time || !strings.EqualFold(cols[0].Name, c.name) || (c.scale > 0 && cols[0].Scale != c.scale) {
			t.Errorf("%s: type %q scale %d, want %s %d", c.sql, cols[0].Name, cols[0].Scale, c.name, c.scale)
		}
		got := ""
		if v, ok := rows[0][0].(time.Time); ok {
			got = v.Format("2006-01-02 15:04:05.0000000")
			if c.scale > 0 {
				got = v.Format("2006-01-02 15:04:05." + strings.Repeat("0", c.scale))
			}
			if c.name == "datetime" || c.name == "smalldatetime" {
				got = v.Format("2006-01-02 15:04:05.000")
			}
			if c.name == "date" {
				got = v.Format("2006-01-02")
			}
			if c.name == "datetimeoffset" {
				got += " " + v.Format("-07:00")
			}
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.sql, got, c.want)
		}
	}
}

func TestAStoredTimeBesideADateIsError206(t *testing.T) {
	b := timeMixBackend(t)
	for _, sql := range []string{
		"SELECT CASE WHEN id = 1 THEN t3 ELSE dd END FROM tm",
		"SELECT COALESCE(dd, t3) FROM tm",
		"SELECT t3 FROM tm UNION SELECT dd FROM tm",
	} {
		_, _, err := runAllRows(b, sql)
		if err == nil || !strings.Contains(err.Error(), "Operand type clash: time is incompatible with date") {
			t.Errorf("%s: got %v", sql, err)
		}
	}
	if _, _, err := runAllRows(b, "SELECT ISNULL(t3, dd) FROM tm"); err == nil || !strings.Contains(err.Error(), "Operand type clash: date is incompatible with time") {
		t.Errorf("ISNULL(t3, dd): got %v", err)
	}
}

func TestAStoredTimeBesideATextIsComparedAsTheColumnType(t *testing.T) {
	b := timeMixBackend(t)
	e241 := "Conversion failed when converting date and/or time from character string."
	cases := []struct{ where, want string }{
		{"dd = '2026-03-06 10:00:00'", "1"},
		{"dd = '2026-03-06T10:00:00Z'", "1"},
		{"dd < '2026-03-06T10:00:00'", ""},
		{"dd <= '2026-03-06T10:00:00'", "1"},
		{"dd <> '2026-03-06 10:00:00'", ""},
		{"'2026-03-06 10:00:00' = dd", "1"},
		{"dd BETWEEN '2026-03-06 09:00' AND '2026-03-06 10:00'", "1"},
		{"dd IN ('2026-03-06 10:00:00')", "1"},
		{"dd NOT IN ('2026-03-06 10:00:00')", ""},
		{"dd = 'abc'", e241},
		{"id = -1 AND dd = 'abc'", e241},
		{"dd IN ('2026-03-06', 'abc')", e241},
		{"dd >= 'Z2026-03-06T10:00:00'", e241},
		{"dt = '2026-03-06 16:25:13.127'", "1"},
		{"dt = '2026-03-06 16:25:13.1233333'", e241},
		{"dt > '2026-03-06 16:25:13.126'", ""},
		{"dt >= '2026-03-06 16:25:13.126'", "1"},
		{"x5 = '2026-03-06 16:25:13.12346'", "1"},
		{"x5 = '2026-03-06 16:25:13.123'", ""},
		{"sm = '2026-03-06 16:25:29'", "1"},
		{"sm = '2026-03-06 16:25:30'", ""},
		{"sm = 'x'", "Conversion failed when converting character string to smalldatetime data type."},
		{"t3 = '10:30:15.123'", "1"},
		{"t3 = '10:30:15.1234'", ""},
		{"o2 = '2026-03-06 16:25:13.12 +00:00'", "1"},
		{"o2 = '2026-03-06 16:25:13.123 +00:00'", ""},
	}
	for _, c := range cases {
		rows, _, err := runAllRows(b, "SELECT id FROM tm WHERE "+c.where+" ORDER BY id")
		got := ""
		switch {
		case err != nil:
			got = err.Error()
		case len(rows) > 0:
			got = fmt.Sprint(rows[0][0])
		}
		if got != c.want {
			t.Errorf("WHERE %s: got %q, want %q", c.where, got, c.want)
		}
	}
}

func TestATextConstantBesideADateInAnInIsReadOnlyUpToTheFirstMatch(t *testing.T) {
	b := inmem.New()
	for sql, want := range map[string]string{
		"SELECT CASE WHEN CAST('2026-03-06' AS date) IN ('2026-03-06 10:00', 'x') THEN 'in' ELSE 'out' END": "in",
		"SELECT CASE WHEN CAST('2026-03-06' AS date) IN ('x', '2026-03-06 10:00') THEN 'in' ELSE 'out' END": "Conversion failed when converting date and/or time from character string.",
	} {
		rows, _, err := runAllRows(b, sql)
		got := ""
		if err != nil {
			got = err.Error()
		} else {
			got = fmt.Sprint(rows[0][0])
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", sql, got, want)
		}
	}
}

func TestADerivedTableTakesItsColumnNamesFromTheAliasList(t *testing.T) {
	b := inmem.New()
	cases := []struct{ sql, want string }{
		{"SELECT x FROM (SELECT 1 AS a) t(x)", "[1]"},
		{"SELECT x, y FROM (SELECT 1 AS a, 2 AS b) t(x, y)", "[1 2]"},
		{"SELECT t.x FROM (SELECT 1 AS a) AS t (x)", "[1]"},
		{"SELECT x FROM (VALUES (1)) v(x)", "[1]"},
		{"SELECT x FROM (SELECT 1 AS a, 2 AS b) t(x)", "'t' has more columns than were specified in the column list."},
		{"SELECT x FROM (SELECT 1 AS a) t(x, y)", "'t' has fewer columns than were specified in the column list."},
	}
	for _, c := range cases {
		rows, _, err := runAllRows(b, c.sql)
		got := ""
		if err != nil {
			got = err.Error()
		} else {
			got = fmt.Sprint(rows[0])
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.sql, got, c.want)
		}
	}
}

func TestAUnionOfDateTypesReadsEachArmAsTheHighest(t *testing.T) {
	b := timeMixBackend(t)
	cases := []struct {
		sql, name string
		scale     int
		want      []string
	}{
		{"SELECT dt FROM tm WHERE id = 1 UNION ALL SELECT x5 FROM tm WHERE id = 1", "datetime2", 5, []string{"2026-03-06 16:25:13.12667", "2026-03-06 16:25:13.12346"}},
		{"SELECT t3 FROM tm WHERE id = 1 UNION ALL SELECT dt FROM tm WHERE id = 1", "datetime", 0, []string{"1900-01-01 10:30:15.123", "2026-03-06 16:25:13.127"}},
		{"SELECT dd FROM tm WHERE id = 1 UNION ALL SELECT o2 FROM tm WHERE id = 1", "datetimeoffset", 2, []string{"2026-03-06 00:00:00.00 +00:00", "2026-03-06 18:25:13.12 +02:00"}},
		{"SELECT sm FROM tm WHERE id = 1 UNION ALL SELECT x5 FROM tm WHERE id = 1", "datetime2", 5, []string{"2026-03-06 16:25:00.00000", "2026-03-06 16:25:13.12346"}},
		{"SELECT o2 FROM tm WHERE id = 1 UNION ALL SELECT CAST('2026-03-06 16:25:13.1234567 +00:00' AS datetimeoffset(7))", "datetimeoffset", 7, []string{"2026-03-06 18:25:13.1200000 +02:00", "2026-03-06 16:25:13.1234567 +00:00"}},
	}
	for _, c := range cases {
		rows, cols, err := runAllRows(b, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if !strings.EqualFold(cols[0].Name, c.name) || (c.scale > 0 && cols[0].Scale != c.scale) {
			t.Errorf("%s: type %q scale %d, want %s %d", c.sql, cols[0].Name, cols[0].Scale, c.name, c.scale)
		}
		for i, w := range c.want {
			v, _ := rows[i][0].(time.Time)
			layout := "2006-01-02 15:04:05"
			if c.scale > 0 {
				layout += "." + strings.Repeat("0", c.scale)
			}
			if c.name == "datetime" {
				layout = "2006-01-02 15:04:05.000"
			}
			if c.name == "datetimeoffset" {
				layout += " -07:00"
			}
			if got := v.Format(layout); got != w {
				t.Errorf("%s row %d: got %q, want %q", c.sql, i, got, w)
			}
		}
	}
}
