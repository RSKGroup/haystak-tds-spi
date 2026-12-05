// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import (
	"sort"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

func init() {
	register("DB_ID", func(a []any) any { return dbIDOf(argStr(a, 0)) })
	register("HAS_DBACCESS", func(a []any) any { return int64(1) })
	register("SCHEMA_NAME", func(a []any) any { return "dbo" })
	register("SCHEMA_ID", func(a []any) any { return int64(1) })
	register("OBJECT_ID", func(a []any) any {
		if s := argStr(a, 0); s != "" {
			return ObjectID(s)
		}
		return nil
	})
	register("OBJECT_SCHEMA_NAME", func(a []any) any { return "dbo" })
	register("TYPE_NAME", func(a []any) any {
		if id, ok := argInt(a, 0); ok {
			if n, ok := sysTypeNames[id]; ok {
				return n
			}
		}
		return nil
	})
	register("TYPE_ID", func(a []any) any {
		if id, ok := typeIDByName[strings.ToLower(argStr(a, 0))]; ok {
			return id
		}
		return nil
	})
	register("STATS_DATE", func([]any) any { return nil }) // no statistics maintained
	register("FN_SYSPOLICY_IS_AUTOMATION_ENABLED", func([]any) any { return int64(0) })
	register("COLLATIONPROPERTY", func(a []any) any {
		switch strings.ToUpper(argStr(a, 1)) {
		case "CODEPAGE":
			return int64(1252)
		case "LCID":
			return int64(1033)
		case "COMPARISONSTYLE":
			return int64(196609)
		case "VERSION":
			return int64(2)
		}
		return nil
	})
}

// ObjectID maps an object name (bare, schema-qualified, or bracketed) to the stable id SQL Server
// exposes as object_id — the value sys.* views emit, so OBJECT_ID('x') joins them and OBJECT_NAME reverses it.
func ObjectID(name string) int64 { return dbIDOf(bareName(name)) + 100000 }

// DBID maps a database name to its database_id (the value DB_ID returns and sys.databases reports).
func DBID(name string) int64 { return dbIDOf(name) }

// DBIDForList gives SQL-Server-like ids: 1-4 for system DBs, then 5,6,7… to user DBs by sorted name.
func DBIDForList(name string, dbs []string) int64 {
	switch strings.ToLower(name) {
	case "master":
		return 1
	case "tempdb":
		return 2
	case "model":
		return 3
	case "msdb":
		return 4
	}
	users := make([]string, 0, len(dbs))
	for _, d := range dbs {
		switch strings.ToLower(d) {
		case "master", "tempdb", "model", "msdb":
		default:
			users = append(users, d)
		}
	}
	sort.Strings(users)
	for i, d := range users {
		if strings.EqualFold(d, name) {
			return int64(5 + i)
		}
	}
	return dbIDOf(name)
}

func bareName(s string) string {
	s = strings.Trim(s, "[]\"`")
	if i := strings.LastIndexByte(s, '.'); i >= 0 {
		s = s[i+1:]
	}
	return strings.Trim(s, "[]\"`")
}

func argInt(a []any, i int) (int64, bool) {
	if i >= len(a) {
		return 0, false
	}
	switch v := a[i].(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	case float64:
		return int64(v), true
	case sqlvalue.Decimal:
		return int64(v.Float64()), true
	case []byte:
		var n uint32
		for _, b := range v[max(len(v)-4, 0):] {
			n = n<<8 | uint32(b)
		}
		if len(v) >= 4 {
			return int64(int32(n)), true
		}
		return int64(n), true
	}
	return 0, false
}

// sysTypeNames reverses system_type_id → type name for TYPE_NAME (SQL Server's fixed system type ids).
var sysTypeNames = map[int64]string{
	34: "image", 35: "text", 36: "uniqueidentifier", 40: "date", 41: "time", 42: "datetime2", 43: "datetimeoffset",
	48: "tinyint", 52: "smallint", 56: "int", 58: "smalldatetime", 59: "real", 60: "money", 61: "datetime",
	62: "float", 98: "sql_variant", 99: "ntext", 104: "bit", 106: "decimal", 108: "numeric",
	122: "smallmoney", 127: "bigint", 165: "varbinary", 167: "varchar", 173: "binary",
	175: "char", 231: "nvarchar", 239: "nchar", 241: "xml",
}

// typeIDByName reverses sysTypeNames for TYPE_ID (name -> system_type_id).
var typeIDByName = func() map[string]int64 {
	m := make(map[string]int64, len(sysTypeNames))
	for id, name := range sysTypeNames {
		m[name] = id
	}
	return m
}()

// dbIDOf maps a database name to a stable non-zero id (system dbs keep their canonical ids).
func dbIDOf(name string) int64 {
	switch strings.ToLower(name) {
	case "master":
		return 1
	case "tempdb":
		return 2
	case "model":
		return 3
	case "msdb":
		return 4
	case "":
		return 0
	}
	var h int64
	for _, c := range name {
		h = h*31 + int64(c)
	}
	if h < 0 {
		h = -h
	}
	return h%30000 + 5
}
