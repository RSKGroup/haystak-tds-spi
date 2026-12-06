// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// unknownSchemas is Msg 208 for each table of a block written behind a name that is no schema here; the name of a database stays readable, as the backend has always read a two-part [database].table.
func unknownSchemas(ctx context.Context, b tds.Backend, q *tds.Query) error {
	var errs []error
	note := func(database, schema, table, written string) {
		if schema == "" || strings.EqualFold(schema, "dbo") || isSystemSchema(schema) || isTempName(table) || isDatabaseName(ctx, b, schema, database) {
			return
		}
		errs = append(errs, exec.InvalidObjectError(written))
	}
	note(q.Database, q.Schema, q.Table, q.Written)
	for _, j := range q.Joins {
		note(j.Database, j.Schema, j.Table, j.Written)
	}
	return exec.ErrorList(errs)
}

// isDatabaseName is whether the name is the database the table is read from, one of the four system databases or a database the backend lists (no for a backend that cannot list them, yes where the list cannot be read).
func isDatabaseName(ctx context.Context, b tds.Backend, name, current string) bool {
	if strings.EqualFold(name, current) {
		return true
	}
	switch strings.ToLower(name) {
	case "master", "model", "msdb", "tempdb":
		return true
	}
	dbs, err := databaseNames(ctx, b)
	if err != nil {
		return true
	}
	for _, d := range dbs {
		if strings.EqualFold(d, name) {
			return true
		}
	}
	return false
}
