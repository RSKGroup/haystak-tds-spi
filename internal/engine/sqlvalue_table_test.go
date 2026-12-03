// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue/sqlvaluetest"
)

// gatewayDrift names each case this engine answers differently from SQL Server and why; a case that starts to agree must leave the list.
var gatewayDrift = map[string]string{
	"int literal past int64 as bigint": "a CAST to a whole type answers NULL for a value past its range where SQL Server raises 8115 (the CAST family of 1262's findings)",
	"int literal past int64 as int":    "a CAST to a whole type answers NULL for a value past its range where SQL Server raises 8115 (the CAST family of 1262's findings)",
	"int literal of 20 digits FORMAT":  "FORMAT reads a number through a float64, so digits past 2^53 are lost",
}

func printed(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "1"
		}
		return "0"
	}
	return fmt.Sprintf("%v", v)
}

func TestSharedExpressionTable(t *testing.T) {
	for _, c := range sqlvaluetest.Cases {
		t.Run(c.Name, func(t *testing.T) {
			got, why := "", gatewayDrift[c.Name]
			rs, err := engine.Query(context.Background(), inmem.New(), "SELECT "+c.Expr)
			if err != nil {
				got = "ERROR " + err.Error()
			} else if rows := collect(t, rs); len(rows) != 1 || len(rows[0]) != 1 {
				got = fmt.Sprintf("ROWS %v", rows)
			} else {
				got = printed(rows[0][0])
			}
			switch {
			case why == "" && got != c.Want:
				t.Errorf("%s\n got %q\nwant %q", c.Expr, got, c.Want)
			case why != "" && got == c.Want:
				t.Errorf("%s now answers %q as SQL Server does: remove it from gatewayDrift (%s)", c.Expr, got, why)
			}
		})
	}
}
