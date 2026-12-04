// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import "github.com/RSKGroup/haystak-tds-spi/tds/types"

// Aggregates run over sys.types, a static 20-row catalog with schema_id=4 on every backend, so the
// results are exact and backend-independent (variance/stdev of a constant column is 0).
var aggregateCases = []Case{
	{Element: "agg:COUNT", SQL: "SELECT COUNT(*) FROM sys.types", Want: []any{20}},
	{Element: "agg:COUNT", Name: "COUNT/distinct-operand", SQL: "SELECT COUNT(DISTINCT schema_id) + 1 FROM sys.types", Want: []any{2}},
	{Element: "agg:COUNT_BIG", SQL: "SELECT COUNT_BIG(*) FROM sys.types", Want: []any{20}},
	{Element: "agg:SUM", SQL: "SELECT SUM(schema_id) FROM sys.types", Want: []any{approx(80)}},
	{Element: "agg:AVG", SQL: "SELECT AVG(schema_id) FROM sys.types", Want: []any{approx(4)}},
	{Element: "agg:MIN", SQL: "SELECT MIN(schema_id) FROM sys.types", Want: []any{4}},
	{Element: "agg:MAX", SQL: "SELECT MAX(schema_id) FROM sys.types", Want: []any{4}},
	{Element: "agg:STDEV", SQL: "SELECT STDEV(schema_id) FROM sys.types", Want: []any{approx(0)}},
	{Element: "agg:STDEVP", SQL: "SELECT STDEVP(schema_id) FROM sys.types", Want: []any{approx(0)}},
	{Element: "agg:VAR", SQL: "SELECT VAR(schema_id) FROM sys.types", Want: []any{approx(0)}},
	{Element: "agg:VARP", SQL: "SELECT VARP(schema_id) FROM sys.types", Want: []any{approx(0)}},
	{Element: "agg:STRING_AGG", SQL: "SELECT STRING_AGG(name, ',') FROM sys.types", Want: []any{"bit,tinyint,smallint,int,bigint,decimal,numeric,float,real,date,time,datetime,datetime2,char,varchar,nchar,nvarchar,binary,varbinary,uniqueidentifier"}},
	{Element: "agg:CHECKSUM_AGG", SQL: "SELECT CHECKSUM_AGG(schema_id) FROM sys.types", Want: []any{0}}, // 20 XORs of 4 = 0
	{Element: "agg:APPROX_COUNT_DISTINCT", SQL: "SELECT APPROX_COUNT_DISTINCT(schema_id) FROM sys.types", Want: []any{1}},
	{Name: "agg/sum-keeps-the-scale", SQL: "SELECT SUM(x) FROM (VALUES (CAST(19.99 AS decimal(10,2))), (CAST(5.01 AS decimal(10,2))), (CAST(0.5 AS decimal(10,2)))) v(x)", Want: []any{"25.50"}},
	{Name: "agg/sum-type", SQL: "SELECT SUM(x) FROM (VALUES (CAST(19.99 AS decimal(10,2))), (CAST(5.01 AS decimal(10,2)))) v(x)", Check: wantDecimal(38, 2)},
	{Name: "agg/avg-cuts-at-six", SQL: "SELECT AVG(x) FROM (VALUES (CAST(0.01 AS decimal(10,2))), (CAST(0.01 AS decimal(10,2))), (CAST(0.00 AS decimal(10,2)))) v(x)", Want: []any{"0.006666"}},
	{Name: "agg/avg-type", SQL: "SELECT AVG(x) FROM (VALUES (CAST(19.99 AS decimal(10,2))), (CAST(5.01 AS decimal(10,2)))) v(x)", Check: wantDecimal(38, 6)},
	{Name: "agg/min-keeps-the-scale", SQL: "SELECT MIN(x) FROM (VALUES (CAST(2.5 AS decimal(10,3))), (CAST(7.125 AS decimal(10,3)))) v(x)", Want: []any{"2.500"}},
	{Name: "agg/sum-of-nothing-is-null", SQL: "SELECT SUM(x) FROM (VALUES (CAST(NULL AS decimal(10,2)))) v(x)", Want: []any{P(isNull)}},
	{Name: "agg/sum-overflow", SQL: "SELECT SUM(x) FROM (VALUES (CAST('99999999999999999999999999999999999999' AS decimal(38,0))), (CAST(1 AS decimal(38,0)))) v(x)", WantError: "Arithmetic overflow error converting expression to data type numeric."},
	{Name: "agg/max-of-a-date-keeps-its-type", SQL: "SELECT CAST(MAX(d) AS varchar(30)) FROM (VALUES (CAST('2026-03-06' AS date)), (CAST('2025-01-02' AS date))) v(d)", Want: []any{"2026-03-06"}},
	{Name: "agg/min-of-a-datetimeoffset-keeps-its-type", SQL: "SELECT CAST(MIN(d) AS varchar(40)) FROM (VALUES (CAST('2026-03-06 16:25:13.5 +05:00' AS datetimeoffset(2))), (CAST('2025-01-02 03:04:05 -03:30' AS datetimeoffset(2)))) v(d)", Want: []any{"2025-01-02 03:04:05.00 -03:30"}},
	{Name: "agg/max-of-a-time-keeps-its-scale", SQL: "SELECT CAST(MAX(d) AS varchar(30)) FROM (VALUES (CAST('16:25:13.123' AS time(2))), (CAST('03:04:05' AS time(2)))) v(d)", Want: []any{"16:25:13.12"}},
	{Name: "agg/count-is-an-int", SQL: "SELECT COUNT(*) FROM sys.types", Check: checks(wantType(types.Int32, ""), firstCol("20"))},
	{Name: "agg/count_big-is-a-bigint", SQL: "SELECT COUNT_BIG(*) FROM sys.types", Check: checks(wantType(types.Int64, ""), firstCol("20"))},
	{Name: "agg/sum-of-an-int-is-an-int", SQL: "SELECT SUM(x) FROM (VALUES (CAST(5 AS int)), (CAST(8 AS int)), (CAST(NULL AS int))) v(x)", Check: checks(wantType(types.Int32, ""), firstCol("13"))},
	{Name: "agg/sum-of-a-smallint-is-an-int", SQL: "SELECT SUM(x) FROM (VALUES (CAST(30000 AS smallint)), (CAST(30000 AS smallint))) v(x)", Check: checks(wantType(types.Int32, ""), firstCol("60000"))},
	{Name: "agg/avg-of-an-int-is-cut-to-an-int", SQL: "SELECT AVG(x) FROM (VALUES (CAST(5 AS int)), (CAST(8 AS int)), (CAST(NULL AS int))) v(x)", Check: checks(wantType(types.Int32, ""), firstCol("6"))},
	{Name: "agg/avg-of-an-int-is-cut-toward-zero", SQL: "SELECT AVG(x) FROM (VALUES (CAST(-5 AS int)), (CAST(-8 AS int))) v(x)", Check: checks(wantType(types.Int32, ""), firstCol("-6"))},
	{Name: "agg/sum-of-a-bigint-is-a-bigint", SQL: "SELECT SUM(x) FROM (VALUES (CAST(5000000000 AS bigint)), (CAST(1 AS bigint))) v(x)", Check: checks(wantType(types.Int64, ""), firstCol("5000000001"))},
	{Name: "agg/sum-of-a-float-stays-a-float", SQL: "SELECT SUM(x) FROM (VALUES (CAST(2.5 AS float)), (CAST(5 AS float))) v(x)", Check: checks(wantType(types.Float64, ""), firstCol("7.5"))},
	{Name: "agg/sum-of-an-int-past-an-int-overflows", SQL: "SELECT SUM(x) FROM (VALUES (CAST(2147483647 AS int)), (CAST(1 AS int))) v(x)", WantError: "Arithmetic overflow error converting expression to data type int."},
	{Name: "agg/avg-of-an-int-past-an-int-overflows", SQL: "SELECT AVG(x) FROM (VALUES (CAST(2147483647 AS int)), (CAST(2147483647 AS int))) v(x)", WantError: "Arithmetic overflow error converting expression to data type int."},
	{Name: "agg/sum-of-a-bigint-past-a-bigint-overflows", SQL: "SELECT SUM(x) FROM (VALUES (CAST(9223372036854775807 AS bigint)), (CAST(1 AS bigint))) v(x)", WantError: "Arithmetic overflow error converting expression to data type bigint."},
	{Name: "agg/sum-of-an-int-times-a-number-past-an-int-overflows", SQL: "SELECT SUM(x) * 1000000000 FROM (VALUES (CAST(5 AS int)), (CAST(8 AS int))) v(x)", WantError: "Arithmetic overflow error converting expression to data type int."},
	{Name: "agg/count-beside-a-decimal-counts-an-int", SQL: "SELECT COUNT(*) * 1.0 FROM sys.types", Check: checks(wantDecimal(13, 1), firstCol("20.0"))},
	{Name: "agg/order-by-a-column-outside-an-aggregate-is-8127", SQL: "SELECT COUNT(*) AS c FROM (VALUES (1), (2)) v(n) ORDER BY n", WantError: "Column \"v.n\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{Name: "agg/order-by-a-column-outside-the-group-by-is-8127", SQL: "SELECT n, COUNT(*) AS c FROM (VALUES (1, 5), (2, 6), (2, 7)) v(n, m) GROUP BY n ORDER BY m", WantError: "Column \"v.m\" is invalid in the ORDER BY clause because it is not contained in either an aggregate function or the GROUP BY clause."},
	{Name: "agg/order-by-a-position-past-the-list-is-108", SQL: "SELECT COUNT(*) AS c FROM (VALUES (1), (2)) v(n) ORDER BY 2", WantError: "The ORDER BY position number 2 is out of range of the number of items in the select list."},
	{Name: "agg/order-by-an-alias-and-a-group-column", SQL: "SELECT TOP 1 n, COUNT(*) AS c FROM (VALUES (1), (2), (2)) v(n) GROUP BY n ORDER BY c DESC, n", Want: []any{2, 2}},
	{Name: "agg/an-unaliased-count-has-no-name", SQL: "SELECT COUNT(*) FROM (VALUES (1), (2)) v(n)", Check: wantNames("")},
	{Name: "agg/an-unaliased-sum-and-max-have-no-name", SQL: "SELECT n, SUM(m), MAX(m) FROM (VALUES (1, 5), (2, 6)) v(n, m) GROUP BY n", Check: wantNames("n", "", "")},
	{Name: "agg/an-alias-beside-an-unaliased-aggregate", SQL: "SELECT COUNT(*) AS c, MAX(n) FROM (VALUES (1), (2)) v(n)", Check: wantNames("c", "")},
	{Name: "agg/an-unaliased-window-has-no-name", SQL: "SELECT ROW_NUMBER() OVER (ORDER BY n) FROM (VALUES (1), (2)) v(n)", Check: wantNames("")},
}
