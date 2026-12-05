// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

type namedDatabases struct {
	odbcBackend
	names []string
}

func (b namedDatabases) Databases(context.Context) ([]string, error) { return b.names, nil }

func (b namedDatabases) DescribeDatabase(ctx context.Context, _ string) (catalog.Schema, error) {
	return b.Describe(ctx)
}

// sp_tables with the qualifier % and an empty owner and name lists the databases of the server, one row each with the other columns NULL, in order of name.
func TestSpTablesListsTheDatabases(t *testing.T) {
	b := namedDatabases{newOdbcBackend(t), []string{"tempdb", "testdb", "master", "msdb", "Zeta", "alpha"}}
	ctx := engine.WithDatabase(context.Background(), "testdb")
	rows, err := queryRowsCtx(ctx, b, "EXEC sp_tables @table_name = N'', @table_owner = N'', @table_qualifier = N'%'")
	if err != nil {
		t.Fatal(err)
	}
	want := "alpha|NULL|NULL|NULL|NULL ; master|NULL|NULL|NULL|NULL ; msdb|NULL|NULL|NULL|NULL ; tempdb|NULL|NULL|NULL|NULL ; testdb|NULL|NULL|NULL|NULL ; Zeta|NULL|NULL|NULL|NULL"
	if got := rowText(rows); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if got := strings.Count(rowText(rows), "NULL|NULL|NULL|NULL"); got != 6 {
		t.Errorf("%d rows, want 6", got)
	}
}

func queryRowsCtx(ctx context.Context, b tds.Backend, sql string) ([][]any, error) {
	rs, err := engine.Query(ctx, b, sql)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var rows [][]any
	for rs.Next() {
		v, verr := rs.Values()
		if verr != nil {
			return rows, verr
		}
		rows = append(rows, v)
	}
	return rows, rs.Err()
}
