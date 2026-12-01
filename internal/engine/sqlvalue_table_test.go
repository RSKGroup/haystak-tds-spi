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
	"read smalldatetime rounds to the minute": "a smalldatetime is not rounded to the minute",
	"write style 127":                         "style 127 of a datetime ends in Z, which only a datetimeoffset gets",
	"write style 26":                          "CONVERT style 26 is not written",
	"write style 27":                          "CONVERT style 27 is not written",
	"write style 28":                          "CONVERT style 28 is not written",
	"write style 29":                          "CONVERT style 29 is not written",
	"write style 30":                          "CONVERT style 30 is not written",
	"write style 31":                          "CONVERT style 31 is not written",
	"write style 32":                          "CONVERT style 32 is not written",
	"write style 33":                          "CONVERT style 33 is not written",
	"write style 34":                          "CONVERT style 34 is not written",
	"write style 35":                          "CONVERT style 35 is not written",
	"write style 115":                         "CONVERT style 115 is not written",
	"write style 130":                         "CONVERT style 130 is not written",
	"write style 131":                         "CONVERT style 131 is not written",
	"LEN(NULL)":                               "a NULL or a number argument is read as empty text",
	"LEN(12345)":                              "a NULL or a number argument is read as empty text",
	"REPLACE(NULL, 'a', 'b')":                 "a NULL or a number argument is read as empty text",
	"REVERSE(12345)":                          "a NULL or a number argument is read as empty text",
	"REVERSE(NULL)":                           "a NULL or a number argument is read as empty text",
	"CHARINDEX('x', NULL)":                    "a NULL or a number argument is read as empty text",
	"ROUND(2.675, 2)":                         "a decimal is held as a float64, so its scale and its rounding are lost",
	"ROUND(2.5, 0)":                           "a decimal is held as a float64, so its scale and its rounding are lost",
	"ROUND(-2.5, 0)":                          "a decimal is held as a float64, so its scale and its rounding are lost",
	"ROUND(1234.5678, -2)":                    "a decimal is held as a float64, so its scale and its rounding are lost",
	"ROUND(2.567, 1, 1)":                      "a decimal is held as a float64, so its scale and its rounding are lost",
	"ABS(-2.50)":                              "a decimal is held as a float64, so its scale and its rounding are lost",
	"SIGN(2.50)":                              "a decimal is held as a float64, so its scale and its rounding are lost",
	"POWER(2.5, 2)":                           "a decimal is held as a float64, so its scale and its rounding are lost",
	"5 / 2.0":                                 "a decimal is held as a float64, so its scale and its rounding are lost",
	"CAST(2.345 AS decimal(10,2))":            "a decimal is held as a float64, so its scale and its rounding are lost",
	"CAST(2.50 AS varchar(10))":               "a decimal is held as a float64, so its scale and its rounding are lost",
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
