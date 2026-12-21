// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

var legacyViews = map[string]bool{"sysobjects": true, "syscolumns": true, "sysindexes": true, "sysusers": true, "systypes": true, "sysdatabases": true}

func legacyViewName(schema, table string) bool {
	return (schema == "" || strings.EqualFold(schema, "dbo")) && legacyViews[strings.ToLower(table)]
}

// readLegacyViews reads each bare or dbo-written legacy compatibility view of q as the sys view of its name, unless the database holds an object of that name or a WITH of the statement is named so.
func readLegacyViews(ctx context.Context, b tds.Backend, q *tds.Query) {
	if q.Table != "" && legacyViewOf(ctx, b, q, q.Database, q.Schema, q.Written, q.Table) {
		q.Schema = "sys"
	}
	for i := range q.Joins {
		j := &q.Joins[i]
		if j.Table != "" && legacyViewOf(ctx, b, q, j.Database, j.Schema, j.Written, j.Table) {
			j.Schema = "sys"
		}
	}
}

func legacyViewOf(ctx context.Context, b tds.Backend, q *tds.Query, database, schema, written, table string) bool {
	if !legacyViewName(schema, table) {
		return false
	}
	if !qualified(schema, written, table) {
		for name := range q.CTEs {
			if strings.EqualFold(name, table) {
				return false
			}
		}
	}
	if database == "" {
		database = currentDB(ctx)
	}
	return kindOf(WithDatabase(ctx, database), b, table) == ""
}
