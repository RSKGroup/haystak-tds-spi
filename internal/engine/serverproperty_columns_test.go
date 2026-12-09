// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A column of SERVERPROPERTY of a name is typed by what the property holds: a number is an int, the full text flag a bit, the resource date a datetime, any other property and a name that is none a text (SQL Server types all of them sql_variant, which the gateway does not model).
func TestAServerPropertyColumnIsTypedByTheValueOfItsName(t *testing.T) {
	rs, err := queryText("SELECT 1 AS n, SERVERPROPERTY('LCID'), SERVERPROPERTY('IsSingleUser'), SERVERPROPERTY('EditionID'), SERVERPROPERTY('IsFullTextInstalled'), SERVERPROPERTY('ResourceLastUpdateDateTime'), SERVERPROPERTY('ProductMajorVersion'), SERVERPROPERTY('zzz'), SERVERPROPERTY('LCID  '), SERVERPROPERTY(N'ProcessID'), SERVERPROPERTY('IsFullTextInstalled  ')")
	if err != nil {
		t.Fatal(err)
	}
	cols := rs.Columns()
	want := []types.Kind{types.Int32, types.Int32, types.Int32, types.Int32, types.Bool, types.Time, types.String, types.String, types.Int32, types.Int32, types.Bool}
	if len(cols) != len(want) {
		t.Fatalf("%d columns, want %d", len(cols), len(want))
	}
	for i, k := range want {
		if cols[i].Type.Kind != k {
			t.Errorf("column %d is %v, want %v", i, cols[i].Type.Kind, k)
		}
	}
}
