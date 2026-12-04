// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"errors"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
)

// An error whose state SQL Server takes from the value (not the message) carries it: a money or a smallmoney past a smallint or a tinyint, a decimal text of a sign alone, and a decimal that passes 38 digits once it is read at the new scale.
func TestAnOverflowCarriesTheStateSQLServerSendsWithIt(t *testing.T) {
	b := inmem.New()
	for _, c := range []struct {
		sql   string
		state uint8
	}{
		{"SELECT CAST(CAST(40000 AS money) AS smallint)", 7},
		{"SELECT CAST(CAST(40000 AS smallmoney) AS smallint)", 5},
		{"SELECT CAST(CAST(300.5 AS money) AS tinyint)", 11},
		{"SELECT CAST('+' AS decimal(5,2))", 6},
		{"SELECT CAST('-' AS decimal(5,2))", 6},
		{"SELECT CAST(CAST(1e30 AS numeric(38,0)) AS decimal(38,10))", 6},
		{"SELECT CAST(CAST(99999999999999999999999999999 AS numeric(38,0)) AS decimal(38,10))", 6},
		{"SELECT CAST(CAST(99999999999999999999 AS numeric(38,0)) AS numeric(12,2))", 0},
		{"SELECT CAST(CAST(300000.5 AS numeric(10,1)) AS numeric(5,2))", 0},
	} {
		_, _, err := runAllRows(b, c.sql)
		if err == nil {
			t.Errorf("%s: no error", c.sql)
			continue
		}
		var s interface{ SQLState() uint8 }
		got := uint8(0)
		if errors.As(err, &s) {
			got = s.SQLState()
		}
		if got != c.state {
			t.Errorf("%s: state %d (%v), want %d", c.sql, got, err, c.state)
		}
	}
}
