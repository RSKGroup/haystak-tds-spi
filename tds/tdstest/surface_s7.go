// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

func init() {
	languageCases = append(languageCases, legacyColumnCases...)
	languageCases = append(languageCases, fixedRoleCases...)
}

// The four compatibility views carry the columns SQL Server 2022 lists, in its order (1537), and the rows of the table shapes every backend has.
var legacyColumnCases = []Case{
	{Name: "legacy columns/sysobjects", SQL: "SELECT * FROM sysobjects", Check: wantNames("name", "id", "xtype", "uid", "info", "status", "base_schema_ver", "replinfo", "parent_obj", "crdate", "ftcatid", "schema_ver", "stats_schema_ver", "type", "userstat", "sysstat", "indexdel", "refdate", "version", "deltrig", "instrig", "updtrig", "seltrig", "category", "cache")},
	{Name: "legacy columns/syscolumns", SQL: "SELECT * FROM syscolumns", Check: wantNames("name", "id", "xtype", "typestat", "xusertype", "length", "xprec", "xscale", "colid", "xoffset", "bitpos", "reserved", "colstat", "cdefault", "domain", "number", "colorder", "autoval", "offset", "collationid", "language", "status", "type", "usertype", "printfmt", "prec", "scale", "iscomputed", "isoutparam", "isnullable", "collation", "tdscollation")},
	{Name: "legacy columns/sysindexes", SQL: "SELECT * FROM sysindexes", Check: wantNames("id", "status", "first", "indid", "root", "minlen", "keycnt", "groupid", "dpages", "reserved", "used", "rowcnt", "rowmodctr", "reserved3", "reserved4", "xmaxlen", "maxirow", "OrigFillFactor", "StatVersion", "reserved2", "FirstIAM", "impid", "lockflags", "pgmodctr", "keys", "name", "statblob", "maxlen", "rows")},
	{Name: "legacy columns/sysusers", SQL: "SELECT * FROM sysusers", Check: wantNames("uid", "status", "name", "sid", "roles", "createdate", "updatedate", "altuid", "password", "gid", "environ", "hasdbaccess", "islogin", "isntname", "isntgroup", "isntuser", "issqluser", "isaliased", "issqlrole", "isapprole")},
	{Name: "legacy columns/a user table is sysstat 3", SQL: "SELECT COUNT(*) AS n FROM sysobjects WHERE xtype = 'U' AND sysstat <> 3", Want: []any{int64(0)}},
	{Name: "legacy columns/every table has an indid 0 or 1 row", SQL: "SELECT COUNT(*) AS n FROM sysobjects o WHERE o.xtype = 'U' AND NOT EXISTS (SELECT 1 FROM sysindexes i WHERE i.id = o.id AND i.indid < 2)", Want: []any{int64(0)}},
	{Name: "legacy columns/no indid 255 row", SQL: "SELECT COUNT(*) AS n FROM sysindexes WHERE indid = 255", Want: []any{int64(0)}},
	{Name: "legacy columns/a column has its type code", SQL: "SELECT COUNT(*) AS n FROM syscolumns WHERE type IS NULL OR usertype IS NULL OR status IS NULL", Want: []any{int64(0)}},
}

// The nine fixed database roles are listed with the ids, the sids and the columns SQL Server 2022 gives them (1538).
var fixedRoleCases = []Case{
	{Name: "fixed roles/database_principals columns", SQL: "SELECT * FROM sys.database_principals", Check: wantNames("name", "principal_id", "type", "type_desc", "default_schema_name", "create_date", "modify_date", "owning_principal_id", "sid", "is_fixed_role", "authentication_type", "authentication_type_desc", "default_language_name", "default_language_lcid", "allow_encrypted_value_modifications", "tenant_id")},
	{Name: "fixed roles/nine in id order", SQL: "SELECT name FROM sys.database_principals WHERE is_fixed_role = 1 ORDER BY principal_id", Check: firstCol("db_owner", "db_accessadmin", "db_securityadmin", "db_ddladmin", "db_backupoperator", "db_datareader", "db_datawriter", "db_denydatareader", "db_denydatawriter")},
	{Name: "fixed roles/ids", SQL: "SELECT principal_id FROM sys.database_principals WHERE name IN ('db_owner', 'db_securityadmin', 'db_backupoperator', 'db_denydatawriter') ORDER BY principal_id", Check: firstCol("16384", "16386", "16389", "16393")},
	{Name: "fixed roles/type and owner", SQL: "SELECT type, type_desc, owning_principal_id, authentication_type_desc FROM sys.database_principals WHERE name = 'db_datareader'", Want: []any{"R", "DATABASE_ROLE", int64(1), "NONE"}},
	{Name: "fixed roles/sid", SQL: "SELECT CONVERT(varchar(80), sid, 1) AS s FROM sys.database_principals WHERE name = 'db_owner'", Want: []any{"0x01050000000000090400000000000000000000000000000000400000"}},
	{Name: "fixed roles/public", SQL: "SELECT type_desc, owning_principal_id, CAST(is_fixed_role AS int) AS f FROM sys.database_principals WHERE name = 'public'", Want: []any{"DATABASE_ROLE", int64(1), int64(0)}},
	{Name: "fixed roles/sysusers", SQL: "SELECT COUNT(*) AS n FROM sysusers WHERE uid >= 16384", Want: []any{int64(9)}},
	{Name: "fixed roles/sysusers role flags", SQL: "SELECT altuid, gid, issqlrole, hasdbaccess FROM sysusers WHERE name = 'db_ddladmin'", Want: []any{int64(1), int64(16387), int64(1), int64(0)}},
}
