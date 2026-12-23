// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
)

func TestQueryReturnsTheColumnsAndEveryRowOfTheLastSet(t *testing.T) {
	cols, rows, err := Query(context.Background(), inmem.New(), "", "SELECT 1 AS a UNION ALL SELECT 2 ORDER BY a")
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 1 || cols[0].Name != "a" || len(rows) != 2 {
		t.Fatalf("columns %v rows %v", cols, rows)
	}
}

func TestQueryReportsTheStatementsError(t *testing.T) {
	if _, _, err := Query(context.Background(), inmem.New(), "", "SELECT * FROM nosuch_table"); err == nil {
		t.Fatal("a missing table answered no error")
	}
}
