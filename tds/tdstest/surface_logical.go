// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import "github.com/RSKGroup/haystak-tds-spi/tds/types"

var logicalCases = []Case{
	{Element: "func:ISNULL", SQL: "SELECT ISNULL(NULLIF(1,1),'x')", Want: []any{"x"}},
	{Element: "func:COALESCE", SQL: "SELECT COALESCE('a','b')", Want: []any{"a"}},
	{Element: "func:NULLIF", Name: "NULLIF/distinct", SQL: "SELECT NULLIF(5,6)", Want: []any{5}},
	{Element: "func:NULLIF", Name: "NULLIF/equal", SQL: "SELECT NULLIF(5,5)", Want: []any{P(isNull)}},
	{Element: "func:CHOOSE", SQL: "SELECT CHOOSE(2,'a','b','c')", Want: []any{"b"}},
	{Element: "func:ISNULL", Name: "ISNULL/type-of-the-first-argument", SQL: "SELECT ISNULL(CAST(NULL AS decimal(10,3)), 0)", Check: checks(wantDecimal(10, 3), firstCol("0.000"))},
	{Element: "func:ISNULL", Name: "ISNULL/replacement-is-cut-to-the-first-argument", SQL: "SELECT ISNULL(CAST(NULL AS decimal(5,2)), CAST(2.555 AS decimal(5,3)))", Check: checks(wantDecimal(5, 2), firstCol("2.56"))},
	{Element: "func:ISNULL", Name: "ISNULL/an-int-first-argument-cuts-a-decimal", SQL: "SELECT ISNULL(CAST(NULL AS int), -2.9)", Check: checks(wantType(types.Int32, ""), firstCol("-2"))},
	{Element: "func:ISNULL", Name: "ISNULL/replacement-that-does-not-fit", SQL: "SELECT ISNULL(CAST(NULL AS decimal(3,2)), 1000)", WantError: "Arithmetic overflow error converting int to data type numeric."},
	{Element: "func:COALESCE", Name: "COALESCE/common-decimal-type", SQL: "SELECT COALESCE(CAST(NULL AS decimal(10,2)), CAST(0 AS int))", Check: checks(wantDecimal(12, 2), firstCol("0.00"))},
	{Element: "func:COALESCE", Name: "COALESCE/an-int-beside-a-decimal-is-a-decimal", SQL: "SELECT COALESCE(CAST(3 AS int), 2.5)", Check: checks(wantDecimal(11, 1), firstCol("3.0"))},
	{Element: "func:NULLIF", Name: "NULLIF/type-of-the-first-argument", SQL: "SELECT NULLIF(CAST(5 AS int), 2.5)", Check: checks(wantType(types.Int32, ""), firstCol("5"))},
	{Name: "lang/case-common-decimal-type", SQL: "SELECT CASE WHEN 1 = 2 THEN CAST(1.5 AS decimal(10,2)) ELSE 0 END", Check: checks(wantDecimal(10, 2), firstCol("0.00"))},
	{Name: "lang/case-int-beside-a-decimal", SQL: "SELECT CASE WHEN 1 = 1 THEN 1 ELSE 2.5 END", Check: checks(wantDecimal(2, 1), firstCol("1.0"))},
	{Name: "lang/case-past-38-digits-gives-up-scale", SQL: "SELECT CASE WHEN 1 = 1 THEN CAST(1.5 AS decimal(38,10)) ELSE CAST(2.123 AS decimal(38,2)) END", Check: checks(wantDecimal(38, 2), firstCol("1.50"))},
	{Name: "lang/case-a-float-beside-a-decimal-is-a-float", SQL: "SELECT CASE WHEN 1 = 1 THEN CAST(1.5 AS decimal(10,2)) ELSE CAST(2.5 AS float) END", Check: wantType(types.Float64, "")},
	{Name: "lang/iif-int-beside-a-decimal", SQL: "SELECT IIF(1 = 1, 1, 2.5)", Check: checks(wantDecimal(2, 1), firstCol("1.0"))},
	{Name: "lang/sum-of-a-case-over-a-decimal-is-a-decimal", SQL: "SELECT SUM(CASE WHEN id > 1 THEN price ELSE 0 END) FROM (VALUES (1, CAST(19.99 AS decimal(10,2))), (2, CAST(5.01 AS decimal(10,2)))) v(id, price)", Check: checks(wantDecimal(38, 2), firstCol("5.01"))},
}
