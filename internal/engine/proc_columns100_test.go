// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"fmt"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// sp_columns_100 answers the date and time types as the ODBC structs they bind to, in the codes of ODBC 2 and 3 (1506); the rows are SQL Server 2022's for date, time(3), datetime2(5) and datetimeoffset(2).
func TestColumns100DateTimeTypes(t *testing.T) {
	for _, c := range []struct {
		typ  types.Type
		v3   bool
		want string
	}{
		{types.Type{Kind: types.Time, Name: "date"}, false, "{9 date 10 6 0 <nil> 9 1 <nil>}"},
		{types.Type{Kind: types.Time, Name: "date"}, true, "{91 date 10 6 0 <nil> 9 1 <nil>}"},
		{types.Type{Kind: types.Time, Name: "time", Scale: 3, ScaleDeclared: true}, false, "{-154 time 12 12 3 <nil> -154 0 <nil>}"},
		{types.Type{Kind: types.Time, Name: "time", Scale: 3, ScaleDeclared: true}, true, "{-154 time 12 12 3 <nil> -154 0 <nil>}"},
		{types.Type{Kind: types.Time, Name: "datetime2", Scale: 5, ScaleDeclared: true}, false, "{11 datetime2 25 16 5 <nil> 9 3 <nil>}"},
		{types.Type{Kind: types.Time, Name: "datetime2", Scale: 5, ScaleDeclared: true}, true, "{93 datetime2 25 16 5 <nil> 9 3 <nil>}"},
		{types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 2, ScaleDeclared: true}, false, "{-155 datetimeoffset 29 20 2 <nil> -155 0 <nil>}"},
		{types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 2, ScaleDeclared: true}, true, "{-155 datetimeoffset 29 20 2 <nil> -155 0 <nil>}"},
	} {
		got := odbcColumn(c.typ, systypes.Name(c.typ), c.v3, true, true)
		if s := fmt.Sprint(got); s != c.want {
			t.Errorf("%s v3=%v: %s, want %s", c.typ.Name, c.v3, s, c.want)
		}
	}
	for _, name := range []string{"date", "time", "datetime2", "datetimeoffset"} {
		typ := types.Type{Kind: types.Time, Name: name}
		if got := odbcColumn(typ, name, true, true, false); got.dataType != -9 {
			t.Errorf("sp_columns_90 reads %s as text: %v", name, got.dataType)
		}
	}
}

func TestWhatADescribingRunDoesNotRun(t *testing.T) {
	for sql, want := range map[string]bool{
		"INSERT t VALUES (1)": true, "update t set a = 1": true, "DELETE t": true, "MERGE t USING s ON 1 = 1 WHEN MATCHED THEN DELETE;": true,
		"TRUNCATE TABLE t": true, "CREATE TABLE #t (a int)": true, "ALTER TABLE t ADD b int": true, "DROP TABLE t": true,
		"-- c\nINSERT t VALUES (1)": true, "/* c */ UPDATE t SET a = 1": true,
		"SELECT 1": false, "WITH x AS (SELECT 1 AS a) SELECT a FROM x": false, "EXEC sp_tables": false, "(SELECT 1)": false, "SET NOCOUNT ON": false, "DECLARE @v int": false,
	} {
		if got := writesUnderDescribe(sql); got != want {
			t.Errorf("writesUnderDescribe(%q) = %v, want %v", sql, got, want)
		}
	}
}

func TestDescribeHelpers(t *testing.T) {
	if got := bindDescribeParams("SELECT @p, @pp, @P2 FROM t WHERE a = @p", "@p int, @pp varchar(3)"); got != "SELECT CAST(NULL AS int), CAST(NULL AS varchar(3)), @P2 FROM t WHERE a = CAST(NULL AS int)" {
		t.Errorf("bindDescribeParams: %s", got)
	}
	for _, c := range []struct {
		n        string
		size     int64
		nullable bool
		id, ln   int64
	}{
		{"nvarchar", -1, true, 231, 65535}, {"varchar", 50, true, 167, 50}, {"int", 4, false, 56, 4}, {"int", 4, true, 38, 4},
		{"bigint", 8, false, 127, 8}, {"datetime", 8, true, 111, 8}, {"datetime", 8, false, 61, 8}, {"bit", 1, true, 104, 1}, {"bit", 1, false, 50, 1},
		{"money", 8, true, 110, 8}, {"float", 8, false, 62, 8}, {"decimal", 9, true, 106, 17}, {"numeric", 5, true, 108, 17},
		{"date", 3, true, 40, 3}, {"time", 4, true, 41, 4}, {"datetime2", 6, true, 42, 6}, {"datetimeoffset", 8, true, 43, 8},
		{"uniqueidentifier", 16, true, 36, 16}, {"timestamp", 8, false, 173, 8}, {"varbinary", -1, true, 165, 65535},
	} {
		if id, ln := tdsTypeOf(c.n, c.size, c.nullable); id != c.id || ln != c.ln {
			t.Errorf("tdsTypeOf(%s, %d, %v) = %d, %d, want %d, %d", c.n, c.size, c.nullable, id, ln, c.id, c.ln)
		}
	}
}
