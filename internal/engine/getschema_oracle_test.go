// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/internal/wire"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// declaredColumns is the columns of a result as SQL Server describes them: the name, the type with its size and whether it allows NULL.
func declaredColumns(cols []catalog.Column) string {
	var out []string
	for _, c := range cols {
		null, size := "not null", ""
		if c.Type.Nullable {
			null = "null"
		}
		if c.Type.MaxLen > 0 {
			size = "(" + strconv.Itoa(c.Type.MaxLen) + ")"
		}
		out = append(out, c.Name+" "+systypes.Name(c.Type)+size+" "+null)
	}
	return strings.Join(out, "|")
}

// Each answer is SQL Server 2022's for the same statement over databases of its own made read-only and read-write, a system database and a user one, but for the ids of the databases the backend lists and the folder of the files, which a gateway does not have.
func TestSysdatabasesIsSqlServers(t *testing.T) {
	b := newModes()
	got := modeRows(t, b, "b420rw", "SELECT name, dbid, status, status2, CONVERT(varchar(10), sid, 1), mode, category, cmptlevel, filename, version, reserved, CASE WHEN crdate IS NULL THEN 'none' ELSE 'date' END FROM sys.sysdatabases ORDER BY dbid")
	want := strings.Join([]string{
		"master|1|65544|1090520064|0x01|0|0|160|master.mdf|957|1900-01-01|date",
		"tempdb|2|65544|1090520064|0x01|0|0|160|tempdb.mdf|957|1900-01-01|date",
		"model|3|65536|1090519040|0x01|0|0|160|model.mdf|957|1900-01-01|date",
		"msdb|4|65544|1627390976|0x01|0|0|160|MSDBData.mdf|957|1900-01-01|date",
		"b420ro|5|1073808384|1627389952|0x01|0|0|160|b420ro.mdf|957|1900-01-01|date",
		"b420rw|6|65536|1627389952|0x01|0|0|160|b420rw.mdf|957|1900-01-01|date",
	}, " ; ")
	if got != want {
		t.Errorf("sys.sysdatabases\n got %s\nwant %s", got, want)
	}
}

func TestSysdatabasesDeclaresSqlServersColumns(t *testing.T) {
	const want = "name nvarchar(128) not null|dbid smallint null|sid varbinary(85) null|mode smallint null|status int null|status2 int null|crdate datetime not null|reserved datetime null|category int null|cmptlevel tinyint not null|filename nvarchar(260) null|version smallint null"
	got := shapes(t, engine.NewSession(newModes(), "b420rw"), "SELECT * FROM sys.sysdatabases")
	if len(got) != 1 {
		t.Fatalf("%d result sets", len(got))
	}
	if have := declaredColumns(got[0].cols); have != want {
		t.Errorf("sys.sysdatabases\n got %s\nwant %s", have, want)
	}
}

// The database ADO.NET's GetSchema("Databases") reads, however the view is written: bare, as the dbo's, or in master.
func TestSysdatabasesIsReadByEveryNameSQLServerReadsItBy(t *testing.T) {
	b := newModes()
	for _, from := range []string{"sysdatabases", "dbo.sysdatabases", "master..sysdatabases", "master.dbo.sysdatabases", "sys.sysdatabases"} {
		if got := modeRows(t, b, "b420rw", "SELECT name FROM "+from+" WHERE name IN ('master', 'b420ro') ORDER BY dbid"); got != "master ; b420ro" {
			t.Errorf("%s answers %q", from, got)
		}
	}
}

// The three statements Microsoft.Data.SqlClient sends for GetSchema("Databases"), ("DataTypes") and ("Users"), run as the gateway runs them: the first as the call of sp_executesql it is, with the name it passes on under its own name.
func TestTheGetSchemaStatementsOfSqlClientRun(t *testing.T) {
	const (
		databases = "IF OBJECT_ID('master..sysdatabases') IS NULL EXEC sp_executesql N'select name as database_name, dbid, crdate as create_date from sysdatabases where (name = @Name or (@Name is null))',N'@Name NVARCHAR(128)',@Name=@Name ELSE EXEC sp_executesql N'select name as database_name, dbid, crdate as create_date from master..sysdatabases where (name = @Name or (@Name is null))',N'@Name NVARCHAR(128)',@Name=@Name"
		users     = "select uid, name as user_name, createdate, updatedate from sysusers where (name = @Name or (@Name is null))"
		datatypes = "select assemblies.name, types.assembly_class, ASSEMBLYPROPERTY(assemblies.name, 'VersionMajor') as version_major, ASSEMBLYPROPERTY(assemblies.name, 'VersionMinor') as version_minor, ASSEMBLYPROPERTY(assemblies.name, 'VersionBuild') as version_build, ASSEMBLYPROPERTY(assemblies.name, 'VersionRevision') as version_revision, ASSEMBLYPROPERTY(assemblies.name, 'CultureInfo') as culture_info, ASSEMBLYPROPERTY(assemblies.name, 'PublicKey') as public_key, is_nullable, is_fixed_length, max_length from sys.assemblies as assemblies  join sys.assembly_types as types on assemblies.assembly_id = types.assembly_id "
	)
	run := func(stmt string, params ...wire.RPCParam) ([]catalog.Column, string) {
		t.Helper()
		sql := stmt
		if len(params) > 0 {
			var missing string
			var extra bool
			if sql, missing, extra = wire.BindParams(stmt, "@Name nvarchar(4000)", params); missing != "" || extra {
				t.Fatalf("the parameters do not fit: missing %q, extra %v", missing, extra)
			}
		}
		got := shapes(t, engine.NewSession(newModes(), "b420rw"), sql)
		if len(got) != 1 {
			t.Fatalf("%s: %d result sets", stmt, len(got))
		}
		return got[0].cols, rowText(got[0].rows)
	}

	cols, rows := run(databases, wire.RPCParam{Name: "@Name"})
	if want := "database_name nvarchar(128) not null|dbid smallint null|create_date datetime not null"; declaredColumns(cols) != want {
		t.Errorf("Databases has the columns %s, want %s", declaredColumns(cols), want)
	}
	if want := "master|1|2024-01-01 ; tempdb|2|2024-01-01 ; model|3|2024-01-01 ; msdb|4|2024-01-01 ; b420ro|5|2024-01-01 ; b420rw|6|2024-01-01"; rows != want {
		t.Errorf("Databases\n got %s\nwant %s", rows, want)
	}
	if _, rows = run(databases, wire.RPCParam{Name: "@Name", Value: "b420ro"}); rows != "b420ro|5|2024-01-01" {
		t.Errorf("Databases of one name: %s", rows)
	}

	cols, rows = run(datatypes)
	if want := "name nvarchar(128) not null|assembly_class nvarchar(128) null|version_major int null|version_minor int null|version_build int null|version_revision int null|culture_info nvarchar(255) null|public_key varbinary(8000) null|is_nullable bit null|is_fixed_length bit null|max_length smallint not null"; declaredColumns(cols) != want {
		t.Errorf("DataTypes has the columns %s, want %s", declaredColumns(cols), want)
	}
	if want := "Microsoft.SqlServer.Types|Microsoft.SqlServer.Types.SqlHierarchyId|16|0|0|0|NULL|[137 132 93 205 128 128 204 145]|true|false|892 ; Microsoft.SqlServer.Types|Microsoft.SqlServer.Types.SqlGeometry|16|0|0|0|NULL|[137 132 93 205 128 128 204 145]|true|false|-1 ; Microsoft.SqlServer.Types|Microsoft.SqlServer.Types.SqlGeography|16|0|0|0|NULL|[137 132 93 205 128 128 204 145]|true|false|-1"; rows != want {
		t.Errorf("DataTypes\n got %s\nwant %s", rows, want)
	}

	cols, _ = run(users, wire.RPCParam{Name: "@Name"})
	if want := "uid smallint null|user_name nvarchar(128) not null|createdate datetime not null|updatedate datetime not null"; declaredColumns(cols) != want {
		t.Errorf("Users has the columns %s, want %s", declaredColumns(cols), want)
	}
}

// The assembly every database holds and the three types it holds, as SQL Server 2022 lists them (the dates of the assembly are the ones of the database).
func TestTheSystemAssemblyAndItsTypesAreSqlServers(t *testing.T) {
	const clr = "microsoft.sqlserver.types, version=16.0.0.0, culture=neutral, publickeytoken=89845dcd8080cc91, processorarchitecture=msil"
	const qualified = ", Microsoft.SqlServer.Types, Version=11.0.0.0, Culture=neutral, PublicKeyToken=89845dcd8080cc91"
	s := engine.NewSession(newModes(), "b420rw")
	for _, c := range []struct{ sql, want string }{
		{"SELECT name, principal_id, assembly_id, clr_name, permission_set, permission_set_desc, is_visible, is_user_defined, CASE WHEN create_date IS NULL OR modify_date IS NULL THEN 'none' ELSE 'dates' END FROM sys.assemblies",
			"Microsoft.SqlServer.Types|4|1|" + clr + "|3|UNSAFE_ACCESS|true|false|dates"},
		{"SELECT name, system_type_id, user_type_id, schema_id, principal_id, max_length, precision, scale, collation_name, is_nullable, is_user_defined, is_assembly_type, default_object_id, rule_object_id, assembly_id, assembly_class, is_binary_ordered, is_fixed_length, prog_id, assembly_qualified_name, is_table_type FROM sys.assembly_types ORDER BY user_type_id",
			"hierarchyid|240|128|4|NULL|892|0|0|NULL|true|false|true|0|0|1|Microsoft.SqlServer.Types.SqlHierarchyId|true|false|NULL|Microsoft.SqlServer.Types.SqlHierarchyId" + qualified + "|false" +
				" ; geometry|240|129|4|NULL|-1|0|0|NULL|true|false|true|0|0|1|Microsoft.SqlServer.Types.SqlGeometry|false|false|NULL|Microsoft.SqlServer.Types.SqlGeometry" + qualified + "|false" +
				" ; geography|240|130|4|NULL|-1|0|0|NULL|true|false|true|0|0|1|Microsoft.SqlServer.Types.SqlGeography|false|false|NULL|Microsoft.SqlServer.Types.SqlGeography" + qualified + "|false"},
	} {
		got := shapes(t, s, c.sql)
		if len(got) != 1 {
			t.Fatalf("%s: %d result sets", c.sql, len(got))
		}
		if g := rowText(got[0].rows); g != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, g, c.want)
		}
	}
	for sql, want := range map[string]string{
		"SELECT * FROM sys.assemblies":     "name nvarchar(128) not null|principal_id int null|assembly_id int not null|clr_name nvarchar(4000) null|permission_set tinyint null|permission_set_desc nvarchar(60) null|is_visible bit not null|create_date datetime not null|modify_date datetime not null|is_user_defined bit null",
		"SELECT * FROM sys.assembly_types": "name nvarchar(128) not null|system_type_id tinyint not null|user_type_id int not null|schema_id int not null|principal_id int null|max_length smallint not null|precision tinyint not null|scale tinyint not null|collation_name nvarchar(128) null|is_nullable bit null|is_user_defined bit not null|is_assembly_type bit not null|default_object_id int not null|rule_object_id int not null|assembly_id int not null|assembly_class nvarchar(128) null|is_binary_ordered bit null|is_fixed_length bit null|prog_id nvarchar(40) null|assembly_qualified_name nvarchar(4000) null|is_table_type bit not null",
	} {
		got := shapes(t, s, sql)
		if len(got) != 1 {
			t.Fatalf("%s: %d result sets", sql, len(got))
		}
		if have := declaredColumns(got[0].cols); have != want {
			t.Errorf("%s\n got %s\nwant %s", sql, have, want)
		}
	}
}

// ASSEMBLYPROPERTY answers for the system assembly as SQL Server 2022 does: the property and the assembly are read in any case and without the spaces after them, and an assembly, a property or a NULL it does not know is NULL.
func TestAssemblyPropertyIsSqlServers(t *testing.T) {
	const clr = "microsoft.sqlserver.types, version=16.0.0.0, culture=neutral, publickeytoken=89845dcd8080cc91, processorarchitecture=msil"
	s := engine.NewSession(newModes(), "b420rw")
	const a = "'Microsoft.SqlServer.Types'"
	for _, c := range []struct{ sql, want string }{
		{"SELECT ASSEMBLYPROPERTY(" + a + ", 'VersionMajor'), ASSEMBLYPROPERTY(" + a + ", 'VersionMinor'), ASSEMBLYPROPERTY(" + a + ", 'VersionBuild'), ASSEMBLYPROPERTY(" + a + ", 'VersionRevision')", "16|0|0|0"},
		{"SELECT ASSEMBLYPROPERTY(" + a + ", 'CultureInfo'), ASSEMBLYPROPERTY(" + a + ", 'PermissionSet'), ASSEMBLYPROPERTY(" + a + ", 'IsVisible')", "NULL|NULL|NULL"},
		{"SELECT ASSEMBLYPROPERTY(" + a + ", 'PublicKey')", "[137 132 93 205 128 128 204 145]"},
		{"SELECT ASSEMBLYPROPERTY(" + a + ", 'CLRName'), ASSEMBLYPROPERTY(" + a + ", 'SimpleName'), ASSEMBLYPROPERTY(" + a + ", 'Architecture')", clr + "|Microsoft.SqlServer.Types|msil"},
		{"SELECT ASSEMBLYPROPERTY(" + a + ", 'MvID')", "DB3C8DDE-5516-4782-8DC2-D90FD30E7EEB"},
		{"SELECT ASSEMBLYPROPERTY(" + a + ", 'versionmajor'), ASSEMBLYPROPERTY(" + a + ", 'VersionMajor  '), ASSEMBLYPROPERTY(N'microsoft.sqlserver.TYPES', N'VersionMajor'), ASSEMBLYPROPERTY('Microsoft.SqlServer.Types ', 'VersionMajor')", "16|16|16|16"},
		{"SELECT ASSEMBLYPROPERTY('nope', 'VersionMajor'), ASSEMBLYPROPERTY(" + a + ", 'nope'), ASSEMBLYPROPERTY(NULL, 'VersionMajor'), ASSEMBLYPROPERTY(" + a + ", NULL)", "NULL|NULL|NULL|NULL"},
	} {
		if got := rowText(shapes(t, s, c.sql)[0].rows); got != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.sql, got, c.want)
		}
	}
	for sql, want := range map[string]string{
		"SELECT ASSEMBLYPROPERTY(" + a + ", 'VersionMajor') AS v":   "v int",
		"SELECT ASSEMBLYPROPERTY(" + a + ", 'PublicKey') AS v":      "v varbinary(8000)",
		"SELECT ASSEMBLYPROPERTY(" + a + ", 'MvID') AS v":           "v uniqueidentifier",
		"SELECT ASSEMBLYPROPERTY(" + a + ", 'CLRName') AS v":        "v nvarchar(255)",
		"SELECT ASSEMBLYPROPERTY(" + a + ", 'versionbuild  ') AS v": "v int",
	} {
		cols := shapes(t, s, sql)[0].cols
		if have := strings.Join(strings.Fields(declaredColumns(cols)), " "); !strings.HasPrefix(have, want) {
			t.Errorf("%s is %s, want %s", sql, have, want)
		}
	}
	for _, sql := range []string{"SELECT ASSEMBLYPROPERTY('x')", "SELECT ASSEMBLYPROPERTY()", "SELECT ASSEMBLYPROPERTY('x', 'y', 'z')"} {
		_, _, err := s.ExecBatch(context.Background(), sql)
		if err == nil || sqlErrorText(err) != "174 The assemblyproperty function requires 2 argument(s)." {
			t.Errorf("%s: %v", sql, err)
		}
	}
}
