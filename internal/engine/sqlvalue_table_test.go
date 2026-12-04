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
	"a real divided by money":              "a real is carried as a double, so a real beside a number keeps a double's digits where SQL Server keeps a real's",
	"a real divided by smallmoney":         "a real is carried as a double, so a real beside a number keeps a double's digits where SQL Server keeps a real's",
	"money plus a uniqueidentifier is 402": "a uniqueidentifier is typed as text, so a money beside it reads it as an amount where SQL Server stops with the type clash",
	"money in a list of money":             "an IN list holds literals only in the gateway's parser, so a CAST in it is refused where SQL Server evaluates it",
	"money compared with a date is 402":    "a comparison of a number with a date is not refused, where SQL Server stops with the type clash",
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
