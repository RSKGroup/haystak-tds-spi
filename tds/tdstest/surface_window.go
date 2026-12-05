// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import "github.com/RSKGroup/haystak-tds-spi/tds/types"

// Window functions over sys.types (static 34 rows, schema_id=4 everywhere): all rows tie under
// ORDER BY schema_id, so RANK/DENSE_RANK collapse to 1 under DISTINCT; the others assert shape.
var windowCases = []Case{
	{Element: "win:ROW_NUMBER", SQL: "SELECT ROW_NUMBER() OVER (ORDER BY name) AS rn FROM sys.types", Check: checks(wantCols("rn"), exactRows(34))},
	{Element: "win:RANK", SQL: "SELECT DISTINCT rk FROM (SELECT RANK() OVER (ORDER BY schema_id) AS rk FROM sys.types) t", Want: []any{1}},
	{Element: "win:DENSE_RANK", SQL: "SELECT DISTINCT dr FROM (SELECT DENSE_RANK() OVER (ORDER BY schema_id) AS dr FROM sys.types) t", Want: []any{1}},
	{Element: "win:LAG", SQL: "SELECT LAG(name) OVER (ORDER BY name) AS lg FROM sys.types", Check: checks(wantCols("lg"), exactRows(34))},
	{Element: "win:LEAD", SQL: "SELECT LEAD(name) OVER (ORDER BY name) AS ld FROM sys.types", Check: checks(wantCols("ld"), exactRows(34))},
	{Element: "win:NTILE", SQL: "SELECT MAX(b) AS m FROM (SELECT NTILE(4) OVER (ORDER BY name) AS b FROM sys.types) t", Want: []any{4}},
	{Element: "win:FIRST_VALUE", SQL: "SELECT DISTINCT fv FROM (SELECT FIRST_VALUE(schema_id) OVER (ORDER BY name) AS fv FROM sys.types) t", Want: []any{4}},
	{Element: "win:LAST_VALUE", SQL: "SELECT DISTINCT lv FROM (SELECT LAST_VALUE(schema_id) OVER (ORDER BY name) AS lv FROM sys.types) t", Want: []any{4}},
	{Element: "win:PERCENT_RANK", SQL: "SELECT DISTINCT pr FROM (SELECT PERCENT_RANK() OVER (ORDER BY schema_id) AS pr FROM sys.types) t", Want: []any{approx(0)}},
	{Element: "win:CUME_DIST", SQL: "SELECT DISTINCT cd FROM (SELECT CUME_DIST() OVER (ORDER BY schema_id) AS cd FROM sys.types) t", Want: []any{approx(1)}},
	{Element: "win:PERCENTILE_CONT", SQL: "SELECT DISTINCT m FROM (SELECT PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY schema_id) OVER () AS m FROM sys.types) t", Want: []any{approx(4)}},
	{Element: "win:PERCENTILE_DISC", SQL: "SELECT DISTINCT m FROM (SELECT PERCENTILE_DISC(0.5) WITHIN GROUP (ORDER BY schema_id) OVER () AS m FROM sys.types) t", Want: []any{approx(4)}},
	{Element: "win:PERCENTILE_CONT", Name: "win:PERCENTILE_CONT/a-fraction-past-one-is-refused", SQL: "SELECT PERCENTILE_CONT(5) WITHIN GROUP (ORDER BY schema_id) OVER () AS m FROM sys.types", WantError: "Input parameter of percentile function is outside of range [0, 1]."},
	{Element: "win:PERCENTILE_DISC", Name: "win:PERCENTILE_DISC/a-negative-fraction-is-refused", SQL: "SELECT PERCENTILE_DISC(-0.1) WITHIN GROUP (ORDER BY schema_id) OVER () AS m FROM sys.types", WantError: "Input parameter of percentile function is outside of range [0, 1]."},
	{Element: "win:SUM", SQL: "SELECT DISTINCT s FROM (SELECT SUM(schema_id) OVER () AS s FROM sys.types) t", Want: []any{approx(136)}},
	{Element: "win:AVG", SQL: "SELECT DISTINCT a FROM (SELECT AVG(schema_id) OVER () AS a FROM sys.types) t", Want: []any{approx(4)}},
	{Element: "win:COUNT", SQL: "SELECT DISTINCT c FROM (SELECT COUNT(*) OVER () AS c FROM sys.types) t", Want: []any{34}},
	{Element: "win:MIN", SQL: "SELECT DISTINCT mn FROM (SELECT MIN(schema_id) OVER () AS mn FROM sys.types) t", Want: []any{4}},
	{Element: "win:MAX", SQL: "SELECT DISTINCT mx FROM (SELECT MAX(schema_id) OVER () AS mx FROM sys.types) t", Want: []any{4}},
	{Element: "win:SUM", Name: "win:SUM/decimal-keeps-the-scale", SQL: "SELECT x, SUM(x) OVER () FROM (VALUES (CAST(1.10 AS decimal(10,2))), (CAST(2.25 AS decimal(10,2)))) v(x)", Check: wantDecimalWindow("3.35", 38, 2)},
	{Element: "win:AVG", Name: "win:AVG/decimal-cuts-at-six", SQL: "SELECT x, AVG(x) OVER () FROM (VALUES (CAST(1.10 AS decimal(10,2))), (CAST(2.25 AS decimal(10,2)))) v(x)", Check: wantDecimalWindow("1.675000", 38, 6)},
	{Element: "win:MIN", Name: "win:MIN/decimal-keeps-the-scale", SQL: "SELECT x, MIN(x) OVER () FROM (VALUES (CAST(1.10 AS decimal(10,2))), (CAST(2.25 AS decimal(10,2)))) v(x)", Check: wantDecimalWindow("1.10", 10, 2)},
	{Element: "win:MAX", Name: "win:MAX/decimal-keeps-the-scale", SQL: "SELECT x, MAX(x) OVER (ORDER BY x) FROM (VALUES (CAST(1.10 AS decimal(10,2))), (CAST(2.25 AS decimal(10,2)))) v(x)", Check: wantDecimalWindow("2.25", 10, 2)},
	{Element: "win:SUM", Name: "win:SUM/percent-of-total", SQL: "SELECT x * 100.0 / SUM(x) OVER () AS p FROM (VALUES (CAST(25.00 AS decimal(10,2))), (CAST(75.00 AS decimal(10,2)))) v(x) ORDER BY x", Check: firstCol("25.000000000000000000000000", "75.000000000000000000000000")},
	{Element: "win:SUM", Name: "win:SUM/total-minus-the-row", SQL: "SELECT SUM(x) OVER () - x AS r FROM (VALUES (CAST(25.00 AS decimal(10,2))), (CAST(75.00 AS decimal(10,2)))) v(x) ORDER BY x", Check: firstCol("75.00", "25.00")},
	{Element: "win:MAX", Name: "win:MAX/cast-of-a-window", SQL: "SELECT CAST(MAX(x) OVER () AS varchar(10)) AS r FROM (VALUES (CAST(25.00 AS decimal(10,2))), (CAST(75.00 AS decimal(10,2)))) v(x) ORDER BY x", Check: firstCol("75.00", "75.00")},
	{Element: "win:SUM", Name: "win:SUM/percent-of-total-over-a-group-by", SQL: "SELECT g, SUM(x) * 100.0 / SUM(SUM(x)) OVER () AS p FROM (VALUES ('a', CAST(25.00 AS decimal(10,2))), ('b', CAST(75.00 AS decimal(10,2)))) v(g, x) GROUP BY g ORDER BY g", Check: checks(wantCols("p"), exactRows(2), secondCol("25.000000", "75.000000"))},
	{Element: "win:ROW_NUMBER", Name: "win:ROW_NUMBER/a-null-key-sorts-first", SQL: "SELECT ROW_NUMBER() OVER (ORDER BY x, id) AS r FROM (VALUES (1, CAST(2.25 AS decimal(10,2))), (2, CAST(NULL AS decimal(10,2))), (3, CAST(0.05 AS decimal(10,2)))) v(id, x) ORDER BY id", Check: firstCol("3", "1", "2")},
	{Element: "win:ROW_NUMBER", Name: "win:ROW_NUMBER/a-null-key-sorts-last-when-descending", SQL: "SELECT ROW_NUMBER() OVER (ORDER BY x DESC, id) AS r FROM (VALUES (1, CAST(2.25 AS decimal(10,2))), (2, CAST(NULL AS decimal(10,2))), (3, CAST(0.05 AS decimal(10,2)))) v(id, x) ORDER BY id", Check: firstCol("1", "3", "2")},
	{Element: "win:RANK", Name: "win:RANK/null-keys-are-peers", SQL: "SELECT RANK() OVER (ORDER BY x) AS r FROM (VALUES (1, CAST(NULL AS decimal(10,2))), (2, CAST(NULL AS decimal(10,2))), (3, CAST(0.05 AS decimal(10,2)))) v(id, x) ORDER BY id", Check: firstCol("1", "1", "3")},
	{Element: "win:SUM", Name: "win:SUM/running-total", SQL: "SELECT SUM(x) OVER (ORDER BY id ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS r FROM (VALUES (1, CAST(10.50 AS decimal(10,2))), (2, CAST(20.25 AS decimal(10,2))), (3, CAST(40.00 AS decimal(10,2))), (4, CAST(9.25 AS decimal(10,2)))) v(id, x) ORDER BY id", Check: firstCol("10.50", "30.75", "70.75", "80.00")},
	{Element: "win:AVG", Name: "win:AVG/moving-average", SQL: "SELECT AVG(x) OVER (ORDER BY id ROWS BETWEEN 1 PRECEDING AND CURRENT ROW) AS r FROM (VALUES (1, CAST(10.50 AS decimal(10,2))), (2, CAST(20.25 AS decimal(10,2))), (3, CAST(40.00 AS decimal(10,2))), (4, CAST(9.25 AS decimal(10,2)))) v(id, x) ORDER BY id", Check: firstCol("10.500000", "15.375000", "30.125000", "24.625000")},
	{Element: "win:LAST_VALUE", Name: "win:LAST_VALUE/the-default-frame-ends-at-the-row", SQL: "SELECT LAST_VALUE(x) OVER (ORDER BY id) AS r FROM (VALUES (1, CAST(10.50 AS decimal(10,2))), (2, CAST(20.25 AS decimal(10,2))), (3, CAST(40.00 AS decimal(10,2))), (4, CAST(9.25 AS decimal(10,2)))) v(id, x) ORDER BY id", Check: firstCol("10.50", "20.25", "40.00", "9.25")},
	{Element: "win:COUNT_BIG", SQL: "SELECT DISTINCT c FROM (SELECT COUNT_BIG(*) OVER () AS c FROM sys.types) t", Want: []any{34}},
	{Element: "win:COUNT_BIG", Name: "win:COUNT_BIG/is-a-bigint", SQL: "SELECT COUNT_BIG(*) OVER () AS c FROM sys.types", Check: checks(wantType(types.Int64, ""), exactRows(34))},
	{Element: "win:COUNT", Name: "win:COUNT/is-an-int", SQL: "SELECT COUNT(*) OVER () AS c FROM sys.types", Check: checks(wantType(types.Int32, ""), exactRows(34))},
	{Element: "win:SUM", Name: "win:SUM/an-int-is-an-int", SQL: "SELECT SUM(x) OVER () FROM (VALUES (CAST(5 AS int)), (CAST(8 AS int)), (CAST(NULL AS int))) v(x)", Check: checks(wantType(types.Int32, ""), firstCol("13", "13", "13"))},
	{Element: "win:AVG", Name: "win:AVG/an-int-is-cut-to-an-int", SQL: "SELECT AVG(x) OVER () FROM (VALUES (CAST(5 AS int)), (CAST(8 AS int)), (CAST(NULL AS int))) v(x)", Check: checks(wantType(types.Int32, ""), firstCol("6", "6", "6"))},
	{Element: "win:SUM", Name: "win:SUM/a-bigint-is-a-bigint", SQL: "SELECT SUM(x) OVER () FROM (VALUES (CAST(5000000000 AS bigint)), (CAST(1 AS bigint))) v(x)", Check: checks(wantType(types.Int64, ""), firstCol("5000000001", "5000000001"))},
	{Element: "win:SUM", Name: "win:SUM/a-running-int-sum-past-an-int-overflows", SQL: "SELECT SUM(x) OVER (ORDER BY id) FROM (VALUES (1, CAST(2147483647 AS int)), (2, CAST(1 AS int))) v(id, x)", WantError: "Arithmetic overflow error converting expression to data type int."},
	{Element: "win:SUM", Name: "win:SUM/an-int-total-past-an-int-overflows", SQL: "SELECT SUM(x) OVER () FROM (VALUES (CAST(2147483647 AS int)), (CAST(1 AS int))) v(x)", WantError: "Arithmetic overflow error converting expression to data type int."},
	{Element: "win:STDEV", SQL: "SELECT STDEV(x) OVER () FROM (VALUES (1), (2), (4), (8)) v(x)", Check: checks(wantType(types.Float64, ""), firstCol("3.095695936834452", "3.095695936834452", "3.095695936834452", "3.095695936834452"))},
	{Element: "win:STDEVP", SQL: "SELECT STDEVP(x) OVER () FROM (VALUES (1), (2), (4), (8)) v(x)", Check: checks(wantType(types.Float64, ""), firstCol("2.680951323690902", "2.680951323690902", "2.680951323690902", "2.680951323690902"))},
	{Element: "win:VAR", SQL: "SELECT VAR(x) OVER () FROM (VALUES (1), (2), (4), (8)) v(x)", Check: checks(wantType(types.Float64, ""), firstCol("9.583333333333334", "9.583333333333334", "9.583333333333334", "9.583333333333334"))},
	{Element: "win:VARP", SQL: "SELECT VARP(x) OVER () FROM (VALUES (1), (2), (4), (8)) v(x)", Check: checks(wantType(types.Float64, ""), firstCol("7.1875", "7.1875", "7.1875", "7.1875"))},
}
