// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
)

// The bare keyword CURRENT_TIMESTAMP is the GETDATE call wherever a value is read; the same word in brackets is a column.
func TestCurrentTimestampIsGETDATE(t *testing.T) {
	q, err := Parse("SELECT current_timestamp, CAST(CURRENT_TIMESTAMP AS date), [CURRENT_TIMESTAMP] FROM t WHERE d < CURRENT_TIMESTAMP")
	if err != nil {
		t.Fatal(err)
	}
	if e := q.Select[0].Expr; e == nil || e.Kind != tds.ValFunc || e.Func != "GETDATE" || len(e.Args) != 0 {
		t.Errorf("current_timestamp is %+v, want the GETDATE call", e)
	}
	if e := q.Select[1].Expr; e == nil || e.Kind != tds.ValCast || e.Left.Kind != tds.ValFunc || e.Left.Func != "GETDATE" {
		t.Errorf("CAST(CURRENT_TIMESTAMP AS date) is %+v, want a cast of the GETDATE call", e)
	}
	if q.Select[2].Column != "CURRENT_TIMESTAMP" || q.Select[2].Expr != nil {
		t.Errorf("[CURRENT_TIMESTAMP] is %+v, want a column", q.Select[2])
	}
	if q.Where == nil {
		t.Fatal("no WHERE")
	}
}
