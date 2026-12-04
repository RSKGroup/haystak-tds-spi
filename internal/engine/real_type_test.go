// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// Each type is SQL Server 2022's own for the same statement: a bit or a text beside a number is the type of the number, and a real beside a real, a whole number, a decimal or a money is a real, beside a float a float, and a SUM, an AVG or a math function of a real is a float.
var realTypeCases = []struct {
	expr        string
	kind        types.Kind
	prec, scale int
	name        string
}{
	{"CAST(0.1 AS real)", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) + 1", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) + 1e0", types.Float64, 0, 0, ""},
	{"CAST(0.1 AS real) + CAST(0.1 AS real)", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) * CAST(2 AS decimal(5,2))", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) - CAST(1 AS money)", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) / CAST(1 AS smallmoney)", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) * CAST(2 AS bigint)", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) * CAST(2 AS tinyint)", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) * CAST(2 AS smallint)", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) * 2.5", types.Float64, 0, 0, "real"},
	{"1 + CAST(0.1 AS real)", types.Float64, 0, 0, "real"},
	{"1e0 + CAST(0.1 AS real)", types.Float64, 0, 0, ""},
	{"-CAST(0.1 AS real)", types.Float64, 0, 0, "real"},
	{"ABS(CAST(0.1 AS real))", types.Float64, 0, 0, ""},
	{"SQRT(CAST(0.1 AS real))", types.Float64, 0, 0, ""},
	{"ROUND(CAST(0.1 AS real), 1)", types.Float64, 0, 0, ""},
	{"COALESCE(CAST(0.1 AS real), 1)", types.Float64, 0, 0, "real"},
	{"COALESCE(CAST(0.1 AS real), 1.5)", types.Float64, 0, 0, "real"},
	{"COALESCE(NULL, CAST(0.1 AS real))", types.Float64, 0, 0, "real"},
	{"COALESCE(CAST(0.1 AS real), CAST(1 AS float))", types.Float64, 0, 0, ""},
	{"COALESCE(CAST(0.1 AS real), CAST(1 AS money))", types.Float64, 0, 0, "real"},
	{"CASE WHEN 1 = 1 THEN CAST(0.1 AS real) ELSE 1 END", types.Float64, 0, 0, "real"},
	{"CASE WHEN 1 = 1 THEN CAST(0.1 AS real) ELSE 1e0 END", types.Float64, 0, 0, ""},
	{"ISNULL(CAST(0.1 AS real), 1)", types.Float64, 0, 0, "real"},
	{"IIF(1 = 1, CAST(0.1 AS real), 2)", types.Float64, 0, 0, "real"},
	{"NULLIF(CAST(0.1 AS real), 1)", types.Float64, 0, 0, "real"},
	{"CHOOSE(1, CAST(0.1 AS real), 2)", types.Float64, 0, 0, "real"},
	{"x FROM (SELECT CAST(0.1 AS real) AS x) t", types.Float64, 0, 0, "real"},
	{"x + 1 FROM (SELECT CAST(0.1 AS real) AS x) t", types.Float64, 0, 0, "real"},
	{"x + 1e0 FROM (SELECT CAST(0.1 AS real) AS x) t", types.Float64, 0, 0, ""},
	{"x FROM (SELECT x FROM (SELECT CAST(0.1 AS real) AS x) a) b", types.Float64, 0, 0, "real"},
	{"x FROM (SELECT CAST(0.1 AS real) + CAST(1 AS real) AS x) t", types.Float64, 0, 0, "real"},
	{"x + 1 FROM (SELECT CAST(0.1 AS real) + CAST(1 AS decimal(5,2)) AS x) t", types.Float64, 0, 0, "real"},
	{"x FROM (SELECT CAST(0.1 AS real) AS x UNION ALL SELECT 2) t", types.Float64, 0, 0, "real"},
	{"x FROM (VALUES (CAST(0.1 AS real)), (1)) v(x)", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) UNION ALL SELECT CAST(0.2 AS real)", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) UNION ALL SELECT 1", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) UNION ALL SELECT 1.5", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) UNION ALL SELECT CAST(1 AS money)", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) UNION ALL SELECT 1e0", types.Float64, 0, 0, ""},
	{"1 UNION ALL SELECT CAST(0.1 AS real)", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) UNION SELECT 1", types.Float64, 0, 0, "real"},
	{"CAST(0.1 AS real) EXCEPT SELECT 1", types.Float64, 0, 0, "real"},
	{"x FROM (SELECT CAST(0.1 AS real) AS x) t WHERE x > 0", types.Float64, 0, 0, "real"},
	{"MAX(x) FROM (SELECT CAST(0.1 AS real) AS x) t", types.Float64, 0, 0, "real"},
	{"MIN(x) FROM (SELECT CAST(0.1 AS real) AS x) t", types.Float64, 0, 0, "real"},
	{"SUM(x) FROM (SELECT CAST(0.1 AS real) AS x) t", types.Float64, 0, 0, ""},
	{"AVG(x) FROM (SELECT CAST(0.1 AS real) AS x) t", types.Float64, 0, 0, ""},
	{"SUM(x) OVER () FROM (SELECT CAST(0.1 AS real) AS x) t", types.Float64, 0, 0, ""},
	{"MAX(x) OVER () FROM (SELECT CAST(0.1 AS real) AS x) t", types.Float64, 0, 0, "real"},
	{"LAG(x) OVER (ORDER BY x) FROM (SELECT CAST(0.1 AS real) AS x) t", types.Float64, 0, 0, "real"},
	{"FIRST_VALUE(x) OVER (ORDER BY x) FROM (SELECT CAST(0.1 AS real) AS x) t", types.Float64, 0, 0, "real"},
	{"(SELECT CAST(0.1 AS real))", types.Float64, 0, 0, "real"},
	{"u.y FROM (SELECT 1 AS k) t CROSS APPLY (SELECT CAST(0.1 AS real) AS y) u", types.Float64, 0, 0, "real"},
	{"TRY_CAST(1 AS real)", types.Float64, 0, 0, "real"},
	{"CONVERT(real, 1)", types.Float64, 0, 0, "real"},
	{"TRY_CONVERT(real, '1.5')", types.Float64, 0, 0, "real"},
	{"PARSE('1.5' AS real)", types.Float64, 0, 0, "real"},
	{"CAST(x AS real) FROM (SELECT 1.5e0 AS x) t", types.Float64, 0, 0, "real"},
	{"CAST(x AS real) FROM (SELECT 1.5 AS x) t", types.Float64, 0, 0, "real"},
	{"x FROM (SELECT CAST(0.1 AS float) AS x) t", types.Float64, 0, 0, ""},
	{"x + 1 FROM (SELECT CAST(0.1 AS float) AS x) t", types.Float64, 0, 0, ""},
	{"CAST(0.1 AS real) + CAST(0.1 AS float)", types.Float64, 0, 0, ""},
	{"level FROM readings", types.Float64, 0, 0, "real"},
	{"level + 1 FROM readings", types.Float64, 0, 0, "real"},
	{"level + ratio FROM readings", types.Float64, 0, 0, ""},
	{"ratio FROM readings", types.Float64, 0, 0, ""},
	{"MAX(level) FROM readings", types.Float64, 0, 0, "real"},
	{"SUM(level) FROM readings", types.Float64, 0, 0, ""},
	{"level FROM (SELECT level FROM readings) t", types.Float64, 0, 0, "real"},
	{"CAST(1 AS bit) + CAST(5 AS tinyint)", types.Int8, 0, 0, ""},
	{"CAST(1 AS bit) + CAST(5 AS bigint)", types.Int64, 0, 0, ""},
	{"CAST(1 AS bit) + 7", types.Int32, 0, 0, ""},
	{"CAST(5 AS tinyint) - CAST(1 AS bit)", types.Int8, 0, 0, ""},
	{"CAST(1 AS bit) + CAST(1.5 AS decimal(5,2))", types.Decimal, 6, 2, ""},
	{"CAST(1 AS bit) / CAST(1.5 AS decimal(5,2))", types.Decimal, 13, 8, ""},
	{"CAST(1 AS bit) * 1.5", types.Decimal, 5, 2, ""},
	{"CAST(1 AS bit) + CAST(1.5 AS real)", types.Float64, 0, 0, "real"},
	{"CAST(1 AS bit) + CAST(1.5 AS float)", types.Float64, 0, 0, ""},
	{"'7' + CAST(5 AS tinyint)", types.Int8, 0, 0, ""},
	{"'7' + 7", types.Int32, 0, 0, ""},
	{"CAST(5 AS bigint) + '7'", types.Int64, 0, 0, ""},
	{"'' - CAST(5 AS smallint)", types.Int16, 0, 0, ""},
	{"CAST(1.5 AS real) + '7'", types.Float64, 0, 0, "real"},
	{"CAST(1.5 AS float) / '7'", types.Float64, 0, 0, ""},
	{"'7' + CAST(1.5 AS decimal(5,2))", types.Decimal, 6, 2, ""},
	{"in_stock + product_id FROM products", types.Int32, 0, 0, ""},
	{"in_stock + price FROM products", types.Decimal, 11, 2, ""},
	{"in_stock * weight FROM products", types.Float64, 0, 0, ""},
}

func TestARealOrAFloatHasTheTypeSQLServerGivesIt(t *testing.T) {
	for _, c := range realTypeCases {
		rs, err := queryText("SELECT " + c.expr)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		got := rs.Columns()[0].Type
		collect(t, rs)
		bad := got.Kind != c.kind
		if c.kind == types.Decimal && c.name == "" && (got.Precision != c.prec || got.Scale != c.scale) {
			bad = true
		}
		if c.kind == types.Decimal && c.name != "" && !strings.EqualFold(got.Name, c.name) {
			bad = true
		}
		if c.kind == types.Float64 && strings.EqualFold(got.Name, "real") != (c.name == "real") {
			bad = true
		}
		if bad {
			t.Errorf("%s: kind %v name %q (%d,%d), want kind %v name %q (%d,%d)", c.expr, got.Kind, got.Name, got.Precision, got.Scale, c.kind, c.name, c.prec, c.scale)
		}
	}
}

func TestACreatedRealColumnIsARealThatKeepsItsFloat32(t *testing.T) {
	b := inmem.New()
	for _, sql := range []string{
		"CREATE TABLE gauge (id INT, level REAL, ratio FLOAT)",
		"INSERT INTO gauge (id, level, ratio) VALUES (1, 1234.5678, 1234.5678)",
	} {
		if _, _, err := engine.Exec(context.Background(), b, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	rs, err := engine.Query(context.Background(), b, "SELECT level, ratio, level + 1 FROM gauge")
	if err != nil {
		t.Fatal(err)
	}
	cols := rs.Columns()
	rows := collect(t, rs)
	if got := []string{cols[0].Type.Name, cols[1].Type.Name, cols[2].Type.Name}; got[0] != "real" || got[1] != "" || got[2] != "real" {
		t.Errorf("column type names %q, want real, none, real", got)
	}
	if len(rows) != 1 || rows[0][0] != 1234.5677490234375 || rows[0][1] != 1234.5678 || rows[0][2] != 1235.5677490234375 {
		t.Errorf("row %v, want the real as its float32 and the float as written", rows)
	}
}
