// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// A session on a system database sees none of the gateway's tables and views under dbo, in sp_tables and in sp_columns, and still sees the catalog views.
func TestSpTablesAndSpColumnsAnswerNoStoredObjectInASystemDatabase(t *testing.T) {
	b := newOdbcBackend(t)
	ctx := engine.WithDatabase(context.Background(), "master")
	for _, c := range []struct{ sql, want string }{
		{`EXEC sp_tables @table_name = N'tc'`, ""},
		{`EXEC sp_tables @table_name = N'vs'`, ""},
		{`EXEC sp_columns N'tc'`, ""},
		{`EXEC sp_columns N'vs'`, ""},
		{`EXEC sp_tables @table_name = N'columns', @table_owner = N'sys'`, "master|sys|columns|VIEW|NULL"},
		{`EXEC sp_tables @table_name = N'COLUMNS', @table_owner = N'INFORMATION_SCHEMA'`, "master|INFORMATION_SCHEMA|COLUMNS|VIEW|NULL"},
	} {
		rows, err := queryRowsCtx(ctx, b, c.sql)
		if err != nil {
			t.Errorf("%s: %v", c.sql, err)
			continue
		}
		if got := rowText(rows); got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.sql, got, c.want)
		}
	}
}
