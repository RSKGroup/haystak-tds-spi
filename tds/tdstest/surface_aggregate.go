// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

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
}
