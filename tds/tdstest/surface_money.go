// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import "github.com/RSKGroup/haystak-tds-spi/tds/types"

// moneyCases are the places a money or a smallmoney is made or kept (a cast, arithmetic, the type of a CASE, COALESCE, UNION or VALUES, an aggregate, and the text of a conversion), each read from SQL Server, so a BI client reads MONEY with its four decimals where it read a FLOAT.
var moneyCases = []Case{
	{Name: "conv/cast-to-money-is-a-money", SQL: "SELECT CAST(19.99 AS money)", Check: checks(wantMoney("money"), firstCol("19.9900"))},
	{Name: "conv/cast-to-smallmoney-is-a-smallmoney", SQL: "SELECT CAST(-2.5 AS smallmoney)", Check: checks(wantMoney("smallmoney"), firstCol("-2.5000"))},
	{Name: "conv/cast-a-text-to-money-is-a-money", SQL: "SELECT CAST('$1,234.56785' AS money)", Check: checks(wantMoney("money"), firstCol("1234.5679"))},
	{Name: "conv/cast-an-int-to-smallmoney-keeps-4-decimals", SQL: "SELECT CAST(7 AS smallmoney)", Check: checks(wantMoney("smallmoney"), firstCol("7.0000"))},
	{Name: "conv/cast-a-money-to-int-rounds-half-away", SQL: "SELECT CAST(CAST(2.5 AS money) AS int)", Check: checks(wantType(types.Int32, ""), firstCol("3"))},
	{Name: "conv/cast-a-money-to-smallmoney", SQL: "SELECT CAST(CAST(5.5 AS money) AS smallmoney)", Check: checks(wantMoney("smallmoney"), firstCol("5.5000"))},
	{Name: "conv/cast-a-money-to-a-decimal-keeps-4-decimals", SQL: "SELECT CAST(CAST(5.5 AS money) AS decimal(12,4))", Check: checks(wantDecimal(12, 4), firstCol("5.5000"))},
	{Name: "arith/money-times-money-is-a-money", SQL: "SELECT CAST(19.99 AS money) * CAST(19.99 AS money)", Check: checks(wantMoney("money"), firstCol("399.6001"))},
	{Name: "arith/money-divided-by-an-int-is-a-money", SQL: "SELECT CAST(10 AS money) / 3", Check: checks(wantMoney("money"), firstCol("3.3333"))},
	{Name: "arith/an-int-divided-by-a-money-is-a-money", SQL: "SELECT 10 / CAST(3 AS money)", Check: checks(wantMoney("money"), firstCol("3.3333"))},
	{Name: "arith/smallmoney-times-smallmoney-is-a-smallmoney", SQL: "SELECT CAST(7.125 AS smallmoney) * CAST(7.125 AS smallmoney)", Check: checks(wantMoney("smallmoney"), firstCol("50.7656"))},
	{Name: "arith/smallmoney-beside-a-money-is-a-money", SQL: "SELECT CAST(7.125 AS smallmoney) + CAST(1 AS money)", Check: checks(wantMoney("money"), firstCol("8.1250"))},
	{Name: "arith/a-money-beside-a-decimal-is-a-decimal", SQL: "SELECT CAST(10 AS money) / 3.0", Check: checks(wantDecimal(23, 7), firstCol("3.3333333"))},
	{Name: "arith/a-money-beside-a-float-is-a-float", SQL: "SELECT CAST(10 AS money) * 1.5e0", Check: checks(wantType(types.Float64, ""), firstCol("15"))},
	{Name: "arith/negating-a-money-is-a-money", SQL: "SELECT -CAST(5.5 AS money)", Check: checks(wantMoney("money"), firstCol("-5.5000"))},
	{Name: "arith/a-money-remainder-is-a-money", SQL: "SELECT CAST(19.99 AS money) % 4", Check: checks(wantMoney("money"), firstCol("3.9900"))},
	{Name: "arith/smallmoney-past-its-range-is-8115", SQL: "SELECT CAST(214748 AS smallmoney) * CAST(2 AS smallmoney)", WantError: "Arithmetic overflow error converting expression to data type smallmoney."},
	{Name: "arith/money-past-its-range-is-8115", SQL: "SELECT CAST(922337203685477 AS money) + CAST(1 AS money)", WantError: "Arithmetic overflow error converting expression to data type money."},
	{Name: "lang/case-a-money-beside-an-int-is-a-money", SQL: "SELECT CASE WHEN 1 = 1 THEN 7 ELSE CAST(1.5 AS money) END", Check: checks(wantMoney("money"), firstCol("7.0000"))},
	{Name: "lang/case-a-money-beside-a-decimal-is-a-decimal", SQL: "SELECT CASE WHEN 1 = 1 THEN CAST(1.5 AS money) ELSE 2.25 END", Check: checks(wantDecimal(19, 4), firstCol("1.5000"))},
	{Name: "lang/case-a-money-beside-a-float-is-a-float", SQL: "SELECT CASE WHEN 1 = 1 THEN CAST(1.5 AS money) ELSE 2.5e0 END", Check: checks(wantType(types.Float64, ""), firstCol("1.5"))},
	{Element: "func:ISNULL", Name: "ISNULL/a-money-is-a-money", SQL: "SELECT ISNULL(CAST(NULL AS money), 5)", Check: checks(wantMoney("money"), firstCol("5.0000"))},
	{Element: "func:COALESCE", Name: "COALESCE/a-smallmoney-beside-a-money-is-a-money", SQL: "SELECT COALESCE(CAST(NULL AS smallmoney), CAST(2 AS money))", Check: checks(wantMoney("money"), firstCol("2.0000"))},
	{Name: "lang/union-a-money-beside-an-int-is-a-money", SQL: "SELECT x FROM (SELECT CAST(1.5 AS money) AS x UNION ALL SELECT 2) u ORDER BY x", Check: checks(wantMoney("money"), firstCol("1.5000", "2.0000"))},
	{Name: "lang/values-a-money-beside-an-int-is-a-money", SQL: "SELECT x FROM (VALUES (CAST(1.5 AS money)), (2)) v(x) ORDER BY x", Check: checks(wantMoney("money"), firstCol("1.5000", "2.0000"))},
	{Name: "lang/values-a-smallmoney-beside-a-decimal-is-a-decimal", SQL: "SELECT x FROM (VALUES (CAST(1.5 AS smallmoney)), (2.25)) v(x) ORDER BY x", Check: checks(wantDecimal(10, 4), firstCol("1.5000", "2.2500"))},
	{Name: "agg/sum-of-a-money-is-a-money", SQL: "SELECT SUM(x) FROM (VALUES (CAST(19.99 AS money)), (CAST(5.0001 AS money)), (CAST(0.5 AS money))) v(x)", Check: checks(wantMoney("money"), firstCol("25.4901"))},
	{Name: "agg/avg-of-a-money-is-a-money-cut-to-4-decimals", SQL: "SELECT AVG(x) FROM (VALUES (CAST(19.99 AS money)), (CAST(5.0001 AS money)), (CAST(0.5 AS money))) v(x)", Check: checks(wantMoney("money"), firstCol("8.4967"))},
	{Name: "agg/min-of-a-smallmoney-is-a-smallmoney", SQL: "SELECT MIN(x) FROM (VALUES (CAST(-2.5 AS smallmoney)), (CAST(7.125 AS smallmoney)), (CAST(1000.5 AS smallmoney))) v(x)", Check: checks(wantMoney("smallmoney"), firstCol("-2.5000"))},
	{Name: "agg/max-of-a-money-is-a-money", SQL: "SELECT MAX(x) FROM (VALUES (CAST(19.99 AS money)), (CAST(5.0001 AS money)), (CAST(0.5 AS money))) v(x)", Check: checks(wantMoney("money"), firstCol("19.9900"))},
	{Name: "agg/sum-of-a-smallmoney-is-a-money", SQL: "SELECT SUM(x) FROM (VALUES (CAST(-2.5 AS smallmoney)), (CAST(7.125 AS smallmoney)), (CAST(1000.5 AS smallmoney))) v(x)", Check: checks(wantMoney("money"), firstCol("1005.1250"))},
	{Name: "agg/sum-of-a-money-past-its-range-is-8115", SQL: "SELECT SUM(x) FROM (VALUES (CAST(922337203685477 AS money)), (CAST(1 AS money))) v(x)", WantError: "Arithmetic overflow error converting expression to data type money."},
	{Name: "arith/a-float-function-is-a-float", SQL: "SELECT SQRT(4)", Check: checks(wantType(types.Float64, ""), firstCol("2"))},
	{Name: "arith/a-money-times-pi-is-a-float", SQL: "SELECT PI() * CAST(2 AS money)", Check: checks(wantType(types.Float64, ""), firstCol("6.283185307179586"))},
	{Name: "arith/a-money-times-a-floored-float-is-a-float", SQL: "SELECT CAST(2 AS money) * FLOOR(2.5e0)", Check: checks(wantType(types.Float64, ""), firstCol("4"))},
	{Name: "arith/a-money-times-a-rounded-float-is-a-float", SQL: "SELECT CAST(2 AS money) * ROUND(2.5e0, 0)", Check: checks(wantType(types.Float64, ""), firstCol("6"))},
	{Name: "arith/a-negated-float-function-beside-a-smallmoney-is-a-float", SQL: "SELECT -SQRT(4) + CAST(2 AS smallmoney)", Check: checks(wantType(types.Float64, ""), firstCol("0"))},
	{Element: "func:DEGREES", Name: "DEGREES/degrees-of-a-money-is-a-money", SQL: "SELECT DEGREES(CAST(1 AS money))", Check: checks(wantMoney("money"), firstCol("57.2958"))},
	{Element: "func:RADIANS", Name: "RADIANS/radians-of-a-smallmoney-is-a-money", SQL: "SELECT RADIANS(CAST(180 AS smallmoney))", Check: checks(wantMoney("money"), firstCol("3.1416"))},
	{Name: "conv/money-to-text-is-2-decimals", SQL: "SELECT CAST(CAST(19.995 AS money) AS varchar(20))", Check: firstCol("20.00")},
	{Name: "conv/money-to-text-style-1-has-commas", SQL: "SELECT CONVERT(varchar(20), CAST(1234567.891 AS money), 1)", Check: firstCol("1,234,567.89")},
	{Name: "conv/money-to-text-style-2-has-4-decimals", SQL: "SELECT CONVERT(varchar(20), CAST(1234.5678 AS money), 2)", Check: firstCol("1234.5678")},
	{Name: "conv/smallmoney-to-char-is-right-justified", SQL: "SELECT CONVERT(char(10), CAST(5.5 AS smallmoney))", Check: firstCol("      5.50")},
	{Name: "conv/money-to-text-that-is-too-short-is-234", SQL: "SELECT CONVERT(varchar(3), CAST(1234.5 AS money))", WantError: "There is insufficient result space to convert a money value to varchar."},
}
