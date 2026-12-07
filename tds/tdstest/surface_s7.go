// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

func init() {
	languageCases = append(languageCases, legacyColumnCases...)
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
