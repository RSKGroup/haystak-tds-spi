// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package functions

import "strings"

func init() {
	register("SYSTEM_USER", haystakUser)
	register("CURRENT_USER", haystakUser)
	register("SESSION_USER", haystakUser)
	register("USER", haystakUser)
	register("USER_NAME", userName)
	register("SUSER_NAME", suserName)
	register("SUSER_SNAME", suserSname)
	register("ORIGINAL_LOGIN", haystakUser)
	register("HOST_NAME", func([]any) any { return "haystak-tds-spi" })
	register("APP_NAME", func([]any) any { return "haystak-tds-spi" })
	register("CONTEXT_INFO", func([]any) any { return nil })    // no session context_info set
	register("SESSION_CONTEXT", func([]any) any { return nil }) // no session keys set
	register("HAS_PERMS_BY_NAME", func([]any) any { return int64(1) })
	register("USER_ID", func(a []any) any {
		if len(a) == 0 || a[0] == nil {
			return int64(1)
		}
		if n := argStr(a, 0); strings.EqualFold(n, "dbo") || strings.EqualFold(n, "haystak") {
			return int64(1)
		}
		return nil
	})
	register("SUSER_ID", func(a []any) any {
		if len(a) == 0 || a[0] == nil {
			return int64(1)
		}
		return nil
	})
	// roles aren't modeled: everyone is in public, every other role is unknown -> NULL.
	register("IS_MEMBER", isPublicMember)
	register("IS_SRVROLEMEMBER", isPublicMember)
	register("IS_ROLEMEMBER", isPublicMember)
}

func haystakUser([]any) any { return "haystak" }

var databaseUsers = map[int64]string{
	0: "public", 1: "dbo", 2: "guest", 3: "INFORMATION_SCHEMA", 4: "sys", 5: "haystak",
	16384: "db_owner", 16385: "db_accessadmin", 16386: "db_securityadmin", 16387: "db_ddladmin",
	16389: "db_backupoperator", 16390: "db_datareader", 16391: "db_datawriter", 16392: "db_denydatareader", 16393: "db_denydatawriter",
}

var serverLogins = map[int64]string{1: "sa", 2: "public"}

func userName(a []any) any {
	if len(a) == 0 {
		return "haystak"
	}
	if id, ok := argInt(a, 0); ok {
		if n, ok := databaseUsers[id]; ok {
			return n
		}
	}
	return nil
}

func suserName(a []any) any {
	if len(a) == 0 {
		return "haystak"
	}
	if id, ok := argInt(a, 0); ok {
		if n, ok := serverLogins[id]; ok {
			return n
		}
	}
	return nil
}

func suserSname(a []any) any {
	if len(a) == 0 {
		return "haystak"
	}
	if b, ok := a[0].([]byte); ok && len(b) == 1 {
		if n, ok := serverLogins[int64(b[0])]; ok {
			return n
		}
	}
	return nil
}

func isPublicMember(a []any) any {
	if strings.EqualFold(argStr(a, 0), "public") {
		return int64(1)
	}
	return nil
}
