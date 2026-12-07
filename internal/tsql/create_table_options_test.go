// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import "testing"

// The options after the column list of a CREATE TABLE place the table on storage and are read and left (1535); anything else after it is not part of the statement.
func TestACreateTableReadsTheOptionsAfterItsColumnList(t *testing.T) {
	for _, c := range []struct {
		sql string
		ok  bool
	}{
		{"CREATE TABLE #t (a int)", true},
		{"CREATE TABLE #t (a int) ON [PRIMARY]", true},
		{"CREATE TABLE #t (a int) ON \"default\"", true},
		{"CREATE TABLE #t (a int) ON ps (a)", true},
		{"CREATE TABLE #t (a int) ON [PRIMARY] TEXTIMAGE_ON [PRIMARY]", true},
		{"CREATE TABLE #t (a int) FILESTREAM_ON fg", true},
		{"CREATE TABLE #t (a int) WITH (DATA_COMPRESSION = NONE)", true},
		{"CREATE TABLE #t (a int) ON [PRIMARY] WITH (DATA_COMPRESSION = NONE, MEMORY_OPTIMIZED = OFF)", true},
		{"CREATE TABLE #t (a int) AS NODE", true},
		{"CREATE TABLE #t (a int) AS EDGE", true},
		{"CREATE TABLE #t (a int) ON", false},
		{"CREATE TABLE #t (a int) ON (a)", false},
		{"CREATE TABLE #t (a int) WITH c", false},
		{"CREATE TABLE #t (a int) AS x", false},
		{"CREATE TABLE #t (a int) INSERT", false},
		{"CREATE TABLE #t (a int) ON [PRIMARY] WITH (DATA_COMPRESSION = NONE", false},
	} {
		stmt, isWrite, err := ParseWrite(c.sql)
		if !isWrite {
			t.Errorf("%s: not a write", c.sql)
			continue
		}
		if got := err == nil && stmt.CreateTable != nil && stmt.CreateTable.Name == "#t"; got != c.ok {
			t.Errorf("%s: read as a CREATE TABLE of #t = %v (err %v), want %v", c.sql, got, err, c.ok)
		}
	}
}
