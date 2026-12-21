// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import (
	"context"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// Query runs a batch against b as a client signed in as the principal in ctx whose current database is database ("" for none), and returns the columns and every row of the last result set.
func Query(ctx context.Context, b tds.Backend, database, sql string) ([]catalog.Column, [][]any, error) {
	if database != "" {
		ctx = engine.WithDatabase(ctx, database)
	}
	rs, err := engine.Query(ctx, b, sql)
	if err != nil || rs == nil {
		return nil, nil, err
	}
	defer rs.Close()
	var data [][]any
	for rs.Next() {
		v, err := rs.Values()
		if err != nil {
			return nil, nil, err
		}
		data = append(data, v)
	}
	return rs.Columns(), data, rs.Err()
}
