// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func nullableCol(name string, t types.Type, nullable bool, computed string) catalog.Column {
	t.Nullable = nullable
	return catalog.Column{Name: name, Type: t, Computed: computed}
}

// nullabilityBackend holds the tables and views the answers of SQL Server 2022 below were read over: base tables nb1 and nb2, nc with a computed column of each kind of expression, and the views nv1 to nv9.
func nullabilityBackend(t *testing.T) *inmem.Backend {
	t.Helper()
	b := inmem.New()
	ctx := context.Background()
	i32, f64 := types.Type{Kind: types.Int32, Name: "int"}, types.Type{Kind: types.Float64, Name: "float"}
	vc := func(n int) types.Type { return types.Type{Kind: types.String, Name: "varchar", MaxLen: n} }
	dec := func(p, s int) types.Type {
		return types.Type{Kind: types.Decimal, Name: "decimal", Precision: p, Scale: s}
	}
	num := func(p, s int) types.Type {
		return types.Type{Kind: types.Decimal, Name: "numeric", Precision: p, Scale: s}
	}
	real, dt := types.Type{Kind: types.Float64, Name: "real"}, types.Type{Kind: types.Time, Name: "datetime"}
	tables := []catalog.Table{
		{Name: "nb1", Columns: []catalog.Column{
			nullableCol("id", i32, false, ""), nullableCol("a", i32, false, ""), nullableCol("b", i32, true, ""),
			nullableCol("s", vc(10), false, ""), nullableCol("d", dec(9, 2), false, ""), nullableCol("f", f64, false, ""),
		}},
		{Name: "nb2", Columns: []catalog.Column{nullableCol("id", i32, false, ""), nullableCol("x", i32, false, "")}},
		{Name: "nc", Columns: []catalog.Column{
			nullableCol("id", i32, false, ""), nullableCol("price", dec(10, 2), false, ""), nullableCol("name", vc(20), false, ""),
			nullableCol("n", i32, true, ""), nullableCol("f", f64, false, ""), nullableCol("r", real, false, ""), nullableCol("dt", dt, false, ""),
			nullableCol("nm", vc(20), true, ""), nullableCol("fn", f64, true, ""),
			nullableCol("c_col", vc(20), false, "([name])"), nullableCol("c_n", i32, true, "([n])"), nullableCol("c_cat", vc(21), false, "([name]+'x')"),
			nullableCol("c_upper", vc(20), false, "(upper([name]))"), nullableCol("c_now", dt, false, "(getdate())"),
			nullableCol("c_flt", f64, false, "([f]*(2))"), nullableCol("c_fdiv", f64, false, "([f]/[f])"), nullableCol("c_real", real, false, "([r]*(2))"),
			nullableCol("c_int", i32, false, "([id]*(2))"), nullableCol("c_dec", num(13, 3), false, "([price]*(0.3))"),
			nullableCol("c_cast", i32, false, "(CONVERT([int],[price]))"), nullableCol("c_isn", i32, false, "(isnull([n],(0)))"),
			nullableCol("c_coal", i32, false, "(coalesce([n],(0)))"), nullableCol("c_case", i32, false, "(case when [id]>(1) then (1) else (0) end)"),
			nullableCol("c_case2", vc(1), false, "(case when [id]>(1) then 'a'  end)"), nullableCol("c_lit", num(2, 1), false, "((1.5))"),
			nullableCol("c_neg", i32, false, "( -[id])"), nullableCol("c_len", i32, false, "(len([name]))"),
			nullableCol("c_idn", i32, false, "([id]+[n])"), nullableCol("c_fdec", f64, false, "([f]+(0.5))"),
			nullableCol("c_bitnot", i32, false, "(~[id])"), nullableCol("c_isn2", i32, false, "(isnull([n],[id]))"), nullableCol("c_isn3", i32, false, "(isnull([id],[n]))"),
			nullableCol("c_coal2", i32, false, "(coalesce([id],[n]))"), nullableCol("c_case3", i32, false, "(case when [id]>(1) then [id] else (0) end)"),
			nullableCol("c_case4", i32, false, "(case when [n] IS NULL then (0) else [id] end)"), nullableCol("c_real2", real, false, "((2)*[r])"),
			nullableCol("c_case5", i32, false, "(case when [n] IS NULL then [id] else [n] end)"), nullableCol("c_co1", i32, false, "(coalesce((1),[n]))"),
			nullableCol("c_co2", i32, false, "(coalesce([id],[id]))"), nullableCol("c_co3", i32, false, "(coalesce((1),(2)))"),
			nullableCol("c_co4", i32, false, "(coalesce([n],[id],(0)))"), nullableCol("c_co5", i32, false, "(coalesce(NULL,[id]))"),
			nullableCol("c_cat2", vc(40), false, "([name]+[nm])"), nullableCol("c_flt2", f64, false, "([f]*[fn])"), nullableCol("c_flt3", f64, false, "([fn]*(2))"),
		}},
	}
	for i := range tables {
		if err := b.CreateTable(ctx, &tables[i]); err != nil {
			t.Fatal(err)
		}
	}
	views := map[string]string{
		"nv1": "SELECT id, SUM(a) AS sa, MAX(a) AS ma, MIN(s) AS mins, COUNT(*) AS cn, COUNT(b) AS cb, AVG(d) AS ad, SUM(f) AS sf, a+1 AS ap, s+'x' AS sc, 1 AS one, GETDATE() AS g, UPPER(s) AS us, CAST(a AS bigint) AS ca, ISNULL(b,0) AS isn, d*2 AS dm, f*2 AS fm FROM nb1 GROUP BY id, s, a, d, f, b",
		"nv2": "SELECT t.id, t.a, u.x, u.id AS uid FROM nb1 t LEFT JOIN nb2 u ON u.id=t.id",
		"nv3": "SELECT t.id, u.x, u.id AS uid FROM nb1 t RIGHT JOIN nb2 u ON u.id=t.id",
		"nv4": "SELECT t.id, u.x FROM nb1 t FULL JOIN nb2 u ON u.id=t.id",
		"nv5": "SELECT id, b FROM nb1 UNION ALL SELECT id, x FROM nb2",
		"nv6": "SELECT id, x FROM nb2 UNION ALL SELECT id, b FROM nb1",
		"nv7": "SELECT d.id, d.s2 FROM (SELECT id, SUM(a) AS s2 FROM nb1 GROUP BY id) d",
		"nv8": "SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS rn, SUM(a) OVER (PARTITION BY id) AS sw, (SELECT MAX(x) FROM nb2 WHERE nb2.id=nb1.id) AS sq, CASE WHEN a>1 THEN 'x' ELSE 'y' END AS cs, -1 AS neg, NULL AS nl, a AS ac FROM nb1",
		"nv9": "SELECT user_id, total FROM (SELECT id AS user_id, SUM(a) AS total FROM nb1 GROUP BY id) q",
	}
	for n, body := range views {
		if err := b.PutRoutine(ctx, &tds.Routine{Schema: "dbo", Name: n, Kind: tds.RoutineView, Body: body}); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func nullabilityText(b tds.Backend, sql string) string {
	res, _, err := engine.NewSession(b, "testdb").ExecBatch(context.Background(), sql)
	if err != nil {
		return "error: " + err.Error()
	}
	var sb strings.Builder
	for _, r := range res {
		for r.Rows.Next() {
			v, err := r.Rows.Values()
			if err != nil {
				return "error: " + err.Error()
			}
			cells := make([]string, len(v))
			for i, c := range v {
				switch x := c.(type) {
				case nil:
					cells[i] = "NULL"
				case bool:
					cells[i] = "0"
					if x {
						cells[i] = "1"
					}
				case []byte:
					cells[i] = "0x" + strings.ToUpper(hex.EncodeToString(x))
				default:
					cells[i] = fmt.Sprint(c)
				}
			}
			sb.WriteString(strings.Join(cells, "|") + "\n")
		}
		r.Rows.Close()
	}
	return strings.TrimRight(sb.String(), "\n")
}

// sys.columns, INFORMATION_SCHEMA.COLUMNS, syscolumns and sp_columns tell a computed column and a column of a view as nullable as SQL Server does (1575); every answer was read from SQL Server 2022 over the same tables and views.
func TestColumnNullabilityIsAsSQLServerReadsIt(t *testing.T) {
	raw, err := os.ReadFile("testdata/column_nullable_oracle.txt")
	if err != nil {
		t.Fatal(err)
	}
	b := nullabilityBackend(t)
	n := 0
	for _, block := range strings.Split(string(raw), "<<<\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		head, want, _ := strings.Cut(strings.TrimPrefix(block, ">>> "), "\n")
		n++
		if got := nullabilityText(b, head); got != strings.TrimRight(want, "\n") {
			t.Errorf("%s\n got:\n%s\nwant:\n%s", head, got, want)
		}
	}
	if n < 20 {
		t.Fatalf("read %d statements of the SQL Server answers, want at least 20", n)
	}
}
