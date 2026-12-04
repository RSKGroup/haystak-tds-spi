// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue/sqlvaluetest"
)

// gatewayDrift names each case this engine answers differently from SQL Server and why; a case that starts to agree must leave the list.
var gatewayDrift = map[string]string{
	"a real divided by money":                                                    "a real is carried as a double, so a real beside a number keeps a double's digits where SQL Server keeps a real's",
	"a real divided by smallmoney":                                               "a real is carried as a double, so a real beside a number keeps a double's digits where SQL Server keeps a real's",
	"money plus a uniqueidentifier is 402":                                       "a uniqueidentifier is typed as text, so a money beside it reads it as an amount where SQL Server stops with the type clash",
	"money in a list of money":                                                   "an IN list holds literals only in the gateway's parser, so a CAST in it is refused where SQL Server evaluates it",
	"money compared with a date is 402":                                          "a comparison of a number with a date is not refused, where SQL Server stops with the type clash",
	"hex: 0x10 + N'a'":                                                           "an N'..' literal and a cast to nvarchar or nchar are typed as varchar, so a binary beside one or made from one is read and written by the code page where SQL Server uses two bytes a character",
	"hex: CASE WHEN 0x4100 = N'A' THEN 'y' ELSE 'n' END":                         "an N'..' literal and a cast to nvarchar or nchar are typed as varchar, so a binary beside one or made from one is read and written by the code page where SQL Server uses two bytes a character",
	"hex: CASE WHEN 0x4100 > N'A' THEN 'y' ELSE 'n' END":                         "an N'..' literal and a cast to nvarchar or nchar are typed as varchar, so a binary beside one or made from one is read and written by the code page where SQL Server uses two bytes a character",
	"hex: CAST(N'AB' AS varbinary(4))":                                           "an N'..' literal and a cast to nvarchar or nchar are typed as varchar, so a binary beside one or made from one is read and written by the code page where SQL Server uses two bytes a character",
	"hex: CAST(N'AB' AS binary(4))":                                              "an N'..' literal and a cast to nvarchar or nchar are typed as varchar, so a binary beside one or made from one is read and written by the code page where SQL Server uses two bytes a character",
	"hex: CAST(CAST(N'AB' AS nchar(2)) AS varbinary(4))":                         "an N'..' literal and a cast to nvarchar or nchar are typed as varchar, so a binary beside one or made from one is read and written by the code page where SQL Server uses two bytes a character",
	"hex: DATALENGTH(N'ab')":                                                     "an N'..' literal and a cast to nvarchar or nchar are typed as varchar, so a binary beside one or made from one is read and written by the code page where SQL Server uses two bytes a character",
	"hex: N'a' / 0x0A":                                                           "an N'..' literal and a cast to nvarchar or nchar are typed as varchar, so a binary beside one or made from one is read and written by the code page where SQL Server uses two bytes a character",
	"hex: 0x0A & N'a'":                                                           "an N'..' literal and a cast to nvarchar or nchar are typed as varchar, so a binary beside one or made from one is read and written by the code page where SQL Server uses two bytes a character",
	"hex: CAST(N'abc' AS varbinary(3))":                                          "an N'..' literal and a cast to nvarchar or nchar are typed as varchar, so a binary beside one or made from one is read and written by the code page where SQL Server uses two bytes a character",
	"hex: CAST(CAST(0x4142 AS nvarchar(3)) AS varbinary(10))":                    "an N'..' literal and a cast to nvarchar or nchar are typed as varchar, so a binary beside one or made from one is read and written by the code page where SQL Server uses two bytes a character",
	"hex: -CAST(0x10 AS varbinary(4))":                                           "a minus before an expression is written as 0 - x, which SQL Server reads as a subtraction, so the unary minus it refuses for a binary is not told apart",
	"hex: -CAST(0x10 AS binary(4))":                                              "a minus before an expression is written as 0 - x, which SQL Server reads as a subtraction, so the unary minus it refuses for a binary is not told apart",
	"hex: ~0x10":                                                                 "the bitwise not operator is not in the gateway's parser",
	"hex: CASE WHEN 0x10 = CAST(0.0016 AS money) THEN 'y' ELSE 'n' END":          "a binary compared with a money or a datetime is read by the value of the other side, not by the type SQL Server converts it to",
	"hex: CASE WHEN 0x10 < CAST(1 AS smallmoney) THEN 'y' ELSE 'n' END":          "a binary compared with a money or a datetime is read by the value of the other side, not by the type SQL Server converts it to",
	"hex: CASE WHEN 0x10 < CAST('2026-03-06' AS datetime) THEN 'y' ELSE 'n' END": "a binary compared with a money or a datetime is read by the value of the other side, not by the type SQL Server converts it to",
	"hex: CAST(0x0000A4B800000000 AS decimal(10,2))":                             "SQL Server reads the stored form of a decimal from a binary and answers 8115 for a precision byte that is none, where this answers 8114 for every binary",
	"hex: CAST(0x0000A4B80000012C AS decimal(10,2))":                             "SQL Server reads the stored form of a decimal from a binary and answers 8115 for a precision byte that is none, where this answers 8114 for every binary",
	"hex: CAST(0xFFFFFFFFFFFFFFFF AS decimal(10,2))":                             "SQL Server reads the stored form of a decimal from a binary and answers 8115 for a precision byte that is none, where this answers 8114 for every binary",
	"hex: IIF(1 = 1, 0x10, CAST(1 AS bit))":                                      "a CASE or IIF of a binary beside a bit, a decimal or a float is typed by its first branch, where SQL Server converts the binary to the other type",
	"hex: CASE WHEN 1 = 1 THEN 0x10 ELSE 1.5 END":                                "a CASE or IIF of a binary beside a bit, a decimal or a float is typed by its first branch, where SQL Server converts the binary to the other type",
	"hex: CASE WHEN 1 = 1 THEN 0x10 ELSE 1.5e0 END":                              "a CASE or IIF of a binary beside a bit, a decimal or a float is typed by its first branch, where SQL Server converts the binary to the other type",
	"hex: DATEADD(day, 1, 0x10)":                                                 "a date function takes no binary here, where SQL Server reads it as a datetime",
	"hex: DATEDIFF(day, 0x10, CAST('2026-03-06' AS datetime))":                   "a date function takes no binary here, where SQL Server reads it as a datetime",
	"hex: DATEPART(day, 0x10)":                                                   "a date function takes no binary here, where SQL Server reads it as a datetime",
	"hex: YEAR(0x10)":                                                            "a date function takes no binary here, where SQL Server reads it as a datetime",
	"hex: MONTH(0x0000A4B800000000)":                                             "a date function takes no binary here, where SQL Server reads it as a datetime",
	"hex: DAY(0x0000A4B800000000)":                                               "a date function takes no binary here, where SQL Server reads it as a datetime",
	"hex: DATEADD(0x01, 1, CAST('2026-03-06' AS datetime))":                      "a date function takes no binary here, where SQL Server reads it as a datetime",
	"hex: DATEDIFF(day, 0x01, CAST('2026-03-06' AS date))":                       "a date function takes no binary here, where SQL Server reads it as a datetime",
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
	case []byte:
		return "0x" + strings.ToUpper(hex.EncodeToString(x))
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
