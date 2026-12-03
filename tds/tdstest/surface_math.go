// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import "github.com/RSKGroup/haystak-tds-spi/tds/types"

var mathCases = []Case{
	{Element: "func:ABS", SQL: "SELECT ABS(-3)", Want: []any{3}},
	{Element: "func:CEILING", SQL: "SELECT CEILING(2.1)", Want: []any{3}},
	{Element: "func:FLOOR", SQL: "SELECT FLOOR(2.9)", Want: []any{2}},
	{Element: "func:SQRT", SQL: "SELECT SQRT(16)", Want: []any{approx(4)}},
	{Element: "func:EXP", SQL: "SELECT EXP(0)", Want: []any{approx(1)}},
	{Element: "func:LOG10", SQL: "SELECT LOG10(100)", Want: []any{approx(2)}},
	{Element: "func:LOG", SQL: "SELECT LOG(1)", Want: []any{approx(0)}},
	{Element: "func:SIN", SQL: "SELECT SIN(0)", Want: []any{approx(0)}},
	{Element: "func:COS", SQL: "SELECT COS(0)", Want: []any{approx(1)}},
	{Element: "func:TAN", SQL: "SELECT TAN(0)", Want: []any{approx(0)}},
	{Element: "func:COT", SQL: "SELECT COT(1)", Want: []any{approx(0.6420926159343308)}},
	{Element: "func:ASIN", SQL: "SELECT ASIN(0)", Want: []any{approx(0)}},
	{Element: "func:ACOS", SQL: "SELECT ACOS(1)", Want: []any{approx(0)}},
	{Element: "func:ATAN", SQL: "SELECT ATAN(0)", Want: []any{approx(0)}},
	{Element: "func:ATN2", SQL: "SELECT ATN2(0,1)", Want: []any{approx(0)}},
	{Element: "func:DEGREES", SQL: "SELECT DEGREES(PI())", Want: []any{approx(180)}},
	{Element: "func:RADIANS", SQL: "SELECT RADIANS(180)", Want: []any{approx(3.141592653589793)}},
	{Element: "func:PI", SQL: "SELECT PI()", Want: []any{approx(3.141592653589793)}},
	{Element: "func:SQUARE", SQL: "SELECT SQUARE(5)", Want: []any{approx(25)}},
	{Element: "func:POWER", SQL: "SELECT POWER(2,10)", Want: []any{approx(1024)}},
	{Element: "func:ROUND", SQL: "SELECT ROUND(123.456,2)", Want: []any{approx(123.46)}},
	{Element: "func:SIGN", SQL: "SELECT SIGN(-7)", Want: []any{-1}},
	{Element: "func:RAND", SQL: "SELECT RAND()", Want: []any{inRange(0, 1)}},
	{Name: "arith/values-unify-the-scale", SQL: "SELECT x FROM (VALUES (2.5), (10.25)) v(x) WHERE x < 3", Want: []any{"2.50"}},
	{Name: "arith/values-decimal-type", SQL: "SELECT x FROM (VALUES (2.5), (10.25)) v(x)", Check: wantDecimal(4, 2)},
	{Name: "arith/decimal-plus-text", SQL: "SELECT 2.50 + '1.234'", Want: []any{"3.73"}},
	{Name: "arith/decimal-plus-text-type", SQL: "SELECT 2.5 + '1'", Check: wantDecimal(3, 1)},
	{Name: "arith/decimal-plus-no-number-is-an-error", SQL: "SELECT 2.5 + 'x'", WantError: "Error converting data type varchar to numeric."},
	{Name: "arith/decimal-round-overflow", SQL: "SELECT ROUND(9.99, 1)", WantError: "Arithmetic overflow error converting expression to data type numeric."},
	{Name: "arith/decimal-divide-by-zero", SQL: "SELECT 5.5 / 0.0", WantError: "Divide by zero error encountered."},
	{Name: "arith/int-plus-int-past-an-int", SQL: "SELECT 2147483647 + 1", WantError: "Arithmetic overflow error converting expression to data type int."},
	{Name: "arith/int-times-int-past-an-int", SQL: "SELECT 65536 * 65536", WantError: "Arithmetic overflow error converting expression to data type int."},
	{Name: "arith/bigint-plus-int-past-a-bigint", SQL: "SELECT CAST(9223372036854775807 AS bigint) + 1", WantError: "Arithmetic overflow error converting expression to data type bigint."},
	{Name: "arith/int-divided-by-zero", SQL: "SELECT 1 / 0", WantError: "Divide by zero error encountered."},
	{Name: "arith/int-modulo-zero", SQL: "SELECT 1 % 0", WantError: "Divide by zero error encountered."},
	{Name: "arith/int-plus-bigint-is-a-bigint", SQL: "SELECT CAST(2147483647 AS int) + CAST(1 AS bigint)", Check: checks(wantType(types.Int64, ""), firstCol("2147483648"))},
	{Name: "arith/int-divides-to-an-int", SQL: "SELECT -7 / 2", Check: checks(wantType(types.Int32, ""), firstCol("-3"))},
	{Name: "arith/a-literal-past-an-int-is-a-numeric", SQL: "SELECT 2147483648 + 1", Check: checks(wantDecimal(11, 0), firstCol("2147483649"))},
	{Name: "arith/a-numeric-literal-divides-as-a-numeric", SQL: "SELECT 5000000000 / 3", Check: checks(wantDecimal(16, 6), firstCol("1666666666.666666"))},
}
