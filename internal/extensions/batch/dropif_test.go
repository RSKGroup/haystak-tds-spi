// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"reflect"
	"testing"
)

func TestParseDropIf(t *testing.T) {
	cases := []struct {
		sql  string
		want DropIf
	}{
		{"DROP PROCEDURE IF EXISTS dbo.p", DropIf{Object: "PROCEDURE", Names: []string{"dbo.p"}}},
		{"drop proc if exists [dbo].[p];", DropIf{Object: "PROCEDURE", Names: []string{"[dbo].[p]"}}},
		{"DROP  VIEW\n IF\tEXISTS\r\n v", DropIf{Object: "VIEW", Names: []string{"v"}}},
		{"DROP TABLE /* c */ IF EXISTS -- c\n dbo.t", DropIf{Object: "TABLE", Names: []string{"dbo.t"}}},
		{"DROP TABLE IF EXISTS a, [b,c], dbo.d", DropIf{Object: "TABLE", Names: []string{"a", "[b,c]", "dbo.d"}}},
		{"DROP TABLE IF EXISTS #t", DropIf{Object: "TABLE", Names: []string{"#t"}}},
		{"DROP TABLE IF EXISTS tempdb..#t", DropIf{Object: "TABLE", Names: []string{"tempdb..#t"}}},
		{"DROP INDEX IF EXISTS ix ON dbo.t", DropIf{Object: "INDEX", Names: []string{"ix"}, On: []string{"dbo.t"}}},
		{"DROP INDEX IF EXISTS [ix] ON [dbo].[t] WITH (ONLINE = ON)", DropIf{Object: "INDEX", Names: []string{"[ix]"}, On: []string{"[dbo].[t]"}}},
		{"DROP INDEX IF EXISTS a ON t, b ON u", DropIf{Object: "INDEX", Names: []string{"a", "b"}, On: []string{"t", "u"}}},
		{"DROP DATABASE IF EXISTS d", DropIf{Object: "DATABASE", Names: []string{"d"}}},
		{"DROP SCHEMA IF EXISTS s", DropIf{Object: "SCHEMA", Names: []string{"s"}}},
		{"DROP FUNCTION IF EXISTS dbo.f", DropIf{Object: "FUNCTION", Names: []string{"dbo.f"}}},
	}
	for _, c := range cases {
		got, ok := ParseDropIf(c.sql)
		if !ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("ParseDropIf(%q) = %+v, %v; want %+v", c.sql, got, ok, c.want)
		}
	}
	for _, sql := range []string{
		"DROP TABLE t", "DROP TABLE IF", "DROP TABLE IF EXISTS", "DROP TABLE IF EXISTS ;", "DROP TABLE IF EXISTS a,", "DROP TABLE IF NOT EXISTS a", "IF EXISTS (SELECT 1) DROP TABLE t",
		"SELECT 1", "", "ALTER TABLE t DROP COLUMN IF EXISTS c", "DROP TABLE t IF EXISTS (SELECT 1) SELECT 1",
	} {
		if got, ok := ParseDropIf(sql); ok {
			t.Errorf("ParseDropIf(%q) = %+v, want no", sql, got)
		}
	}
}

// DROP <object> IF EXISTS is one statement: the IF opens no new one, and a statement written after it still does.
func TestSplitKeepsDropIfExistsWhole(t *testing.T) {
	cases := []struct {
		sql  string
		want []string
	}{
		{"DROP TABLE IF EXISTS dbo.t", []string{"DROP TABLE IF EXISTS dbo.t"}},
		{"DROP TABLE IF EXISTS dbo.t; SELECT 1", []string{"DROP TABLE IF EXISTS dbo.t", "SELECT 1"}},
		{"DROP TABLE IF EXISTS dbo.t SELECT 1", []string{"DROP TABLE IF EXISTS dbo.t", "SELECT 1"}},
		{"DROP TABLE IF EXISTS dbo.t DROP VIEW IF EXISTS dbo.v", []string{"DROP TABLE IF EXISTS dbo.t", "DROP VIEW IF EXISTS dbo.v"}},
		{"DROP TABLE dbo.t IF EXISTS (SELECT 1) SELECT 2", []string{"DROP TABLE dbo.t", "IF EXISTS (SELECT 1) SELECT 2"}},
		{"DROP TABLE\nIF EXISTS\n#t\nSELECT 1", []string{"DROP TABLE\nIF EXISTS\n#t", "SELECT 1"}},
		{"DROP TABLE IF 1 = 1 SELECT 2", []string{"DROP TABLE", "IF 1 = 1 SELECT 2"}},
		{"DROP INDEX IF EXISTS ix ON dbo.t SELECT 1", []string{"DROP INDEX IF EXISTS ix ON dbo.t", "SELECT 1"}},
	}
	for _, c := range cases {
		if got := Split(c.sql); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Split(%q) = %q, want %q", c.sql, got, c.want)
		}
	}
}
