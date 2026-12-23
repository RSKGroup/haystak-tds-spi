// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import "testing"

// A date or time parameter that stands by itself as an item of a select list is written as the type it is declared, so the column the statement answers has that type; a parameter anywhere else keeps the plain literal.
func TestADateParameterOfASelectListIsWrittenAsItsDeclaredType(t *testing.T) {
	ts := []RPCParam{{Name: "@p1", Value: sqlLit("'2026-12-21T10:11:12.345'")}}
	d := []RPCParam{{Name: "@p1", Value: sqlLit("'2026-12-21'")}}
	tm := []RPCParam{{Name: "@p1", Value: sqlLit("'10:11:12.345'")}}
	for _, k := range []struct {
		name, stmt, decls string
		values            []RPCParam
		want              string
	}{
		{"datetime2 with a scale", "SELECT @p1", "@p1 datetime2(3)", ts, "SELECT CAST('2026-12-21T10:11:12.345' AS datetime2(3))"},
		{"datetime2 without a scale", "select @p1", "@p1 datetime2", ts, "select CAST('2026-12-21T10:11:12.345' AS datetime2)"},
		{"datetime", "SELECT @p1", "@p1 datetime", ts, "SELECT CAST('2026-12-21T10:11:12.345' AS datetime)"},
		{"smalldatetime", "SELECT @p1", "@p1 smalldatetime", ts, "SELECT CAST('2026-12-21T10:11:12.345' AS smalldatetime)"},
		{"datetimeoffset", "SELECT @p1", "@p1 datetimeoffset(7)", []RPCParam{{Name: "@p1", Value: sqlLit("'2026-12-21T10:11:12.345-05:00'")}}, "SELECT CAST('2026-12-21T10:11:12.345-05:00' AS datetimeoffset(7))"},
		{"date", "SELECT @p1", "@p1 date", d, "SELECT CAST('2026-12-21' AS date)"},
		{"time", "SELECT @p1", "@p1 time(3)", tm, "SELECT CAST('10:11:12.345' AS time(3))"},
		{"the type in upper case", "SELECT @p1", "@p1 DATETIME2(7)", ts, "SELECT CAST('2026-12-21T10:11:12.345' AS DATETIME2(7))"},
		{"a null", "SELECT @p1", "@p1 datetime2(7)", []RPCParam{{Name: "@p1"}}, "SELECT CAST(NULL AS datetime2(7))"},
		{"a value without a name", "SELECT @a", "@a date", []RPCParam{{Value: sqlLit("'2026-12-21'")}}, "SELECT CAST('2026-12-21' AS date)"},
		{"a name in another case", "SELECT @P1", "@p1 date", d, "SELECT CAST('2026-12-21' AS date)"},
		{"a declared name in upper case", "SELECT @P1", "@P1 date", []RPCParam{{Name: "@P1", Value: sqlLit("'2026-12-21'")}}, "SELECT CAST('2026-12-21' AS date)"},
		{"a WITH that reads", "WITH w AS (SELECT 1 AS n) SELECT @p1 FROM w", "@p1 date", d, "WITH w AS (SELECT 1 AS n) SELECT CAST('2026-12-21' AS date) FROM w"},
		{"a test in a WHERE stays a literal", "SELECT id FROM W WHERE d > @p1", "@p1 date", d, "SELECT id FROM W WHERE d > '2026-12-21'"},
		{"an item and a test", "SELECT @p1 FROM W WHERE d > @p1", "@p1 date", d, "SELECT CAST('2026-12-21' AS date) FROM W WHERE d > '2026-12-21'"},
		{"an item named with AS", "SELECT @p1 AS asof, id FROM W", "@p1 date", d, "SELECT CAST('2026-12-21' AS date) AS asof, id FROM W"},
		{"an item after a column", "SELECT id, @p1 FROM W", "@p1 date", d, "SELECT id, CAST('2026-12-21' AS date) FROM W"},
		{"a sum is no item by itself", "SELECT @p1 + 1", "@p1 date", d, "SELECT '2026-12-21' + 1"},
		{"a parameter inside a call", "SELECT ISNULL(@p1, 0)", "@p1 date", d, "SELECT ISNULL('2026-12-21', 0)"},
		{"a parameter in a CASE", "SELECT CASE WHEN @p1 > @p2 THEN 1 ELSE 0 END", "@p1 date, @p2 date", []RPCParam{{Name: "@p1", Value: sqlLit("'2026-12-22'")}, {Name: "@p2", Value: sqlLit("'2026-12-21'")}}, "SELECT CASE WHEN '2026-12-22' > '2026-12-21' THEN 1 ELSE 0 END"},
		{"a test as an item", "SELECT @p1 = @p1", "@p1 date", d, "SELECT '2026-12-21' = '2026-12-21'"},
		{"one date of two parameters", "SELECT @p1, @p2", "@p1 date, @p2 int", []RPCParam{{Name: "@p1", Value: sqlLit("'2026-12-21'")}, {Name: "@p2", Value: int64(4)}}, "SELECT CAST('2026-12-21' AS date), 4"},
		{"a type with a default", "SELECT @p1", "@p1 date = NULL", d, "SELECT CAST('2026-12-21' AS date)"},
		{"a text parameter", "SELECT @p1", "@p1 nvarchar(40)", []RPCParam{{Name: "@p1", Value: "2026-12-21"}}, "SELECT '2026-12-21'"},
		{"a number parameter", "SELECT @p1", "@p1 decimal(10,2)", []RPCParam{{Name: "@p1", Value: sqlLit("12.50")}}, "SELECT 12.50"},
		{"a text that names UPDATE only in a string", "SELECT 'UPDATE', @p1", "@p1 date", d, "SELECT 'UPDATE', CAST('2026-12-21' AS date)"},
		{"a column named update", "SELECT [update], @p1 FROM W", "@p1 date", d, "SELECT [update], CAST('2026-12-21' AS date) FROM W"},
	} {
		if got := expandParams(k.stmt, k.decls, k.values); got != k.want {
			t.Errorf("%s\n  got  %q\n  want %q", k.name, got, k.want)
		}
		if got, missing, _ := BindParams(k.stmt, k.decls, k.values); got != k.want || missing != "" {
			t.Errorf("%s through BindParams\n  got  %q (missing %q)\n  want %q", k.name, got, missing, k.want)
		}
	}
}

func TestADateParameterOfAWriteOrACallKeepsItsLiteral(t *testing.T) {
	d := []RPCParam{{Name: "@p1", Value: sqlLit("'2026-12-21'")}}
	for _, k := range []struct{ name, stmt, want string }{
		{"an insert", "INSERT INTO W (d) VALUES (@p1)", "INSERT INTO W (d) VALUES ('2026-12-21')"},
		{"an update", "UPDATE W SET d = @p1", "UPDATE W SET d = '2026-12-21'"},
		{"an update with a where", "UPDATE W SET n = 1 WHERE d = @p1", "UPDATE W SET n = 1 WHERE d = '2026-12-21'"},
		{"a delete", "DELETE FROM W WHERE d = @p1", "DELETE FROM W WHERE d = '2026-12-21'"},
		{"a merge", "MERGE W USING S ON W.d = @p1 WHEN MATCHED THEN DELETE;", "MERGE W USING S ON W.d = '2026-12-21' WHEN MATCHED THEN DELETE;"},
		{"a procedure", "EXEC p @p1", "EXEC p '2026-12-21'"},
		{"a procedure written out", "EXECUTE p @p1", "EXECUTE p '2026-12-21'"},
		{"a declare", "DECLARE @v date = @p1; SELECT @v", "DECLARE @v date = '2026-12-21'; SELECT @v"},
		{"a read after a write", "INSERT INTO W (d) VALUES (@p1); SELECT @p1", "INSERT INTO W (d) VALUES ('2026-12-21'); SELECT '2026-12-21'"},
		{"a write after a read", "SELECT @p1; DELETE FROM W", "SELECT '2026-12-21'; DELETE FROM W"},
		{"a set", "SET @v = @p1", "SET @v = '2026-12-21'"},
		{"a select that assigns by a procedure", "SELECT x FROM W WHERE d = @p1; EXEC q", "SELECT x FROM W WHERE d = '2026-12-21'; EXEC q"},
	} {
		if got := expandParams(k.stmt, "@p1 date", d); got != k.want {
			t.Errorf("%s\n  got  %q\n  want %q", k.name, got, k.want)
		}
		if got, _, _ := BindParams(k.stmt, "@p1 date", d); got != k.want {
			t.Errorf("%s through BindParams\n  got  %q\n  want %q", k.name, got, k.want)
		}
	}
}

func TestTheTypeAParameterIsDeclaredAs(t *testing.T) {
	for _, k := range []struct{ decls, want string }{
		{"@a datetime2(3)", "datetime2(3)"},
		{"@a numeric(10,2) = 5", "numeric(10,2)"},
		{"@a date=NULL", "date"},
		{"@a datetime2(7) OUTPUT", "datetime2(7)"},
		{"@a nvarchar(max) out", "nvarchar(max)"},
		{"@a int READONLY", "int"},
		{"@a", ""},
	} {
		ps := declaredParams(k.decls)
		if len(ps) != 1 || ps[0].typ != k.want {
			t.Errorf("%q: got %+v want type %q", k.decls, ps, k.want)
		}
	}
	for typ, want := range map[string]bool{"date": true, "TIME(3)": true, "datetime": true, "smalldatetime": true, "datetime2(7)": true, "DateTimeOffset(7)": true, "datetimeoffset": true, "int": false, "nvarchar(4000)": false, "": false, "datetimex": false} {
		if got := temporalType(typ); got != want {
			t.Errorf("temporalType(%q) = %v, want %v", typ, got, want)
		}
	}
}
