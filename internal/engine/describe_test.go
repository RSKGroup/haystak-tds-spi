// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

type setShape struct {
	cols []catalog.Column
	rows [][]any
}

func shapes(t *testing.T, s *engine.Session, sql string) []setShape {
	t.Helper()
	res, _, err := s.ExecBatch(context.Background(), sql)
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	var out []setShape
	for _, r := range res {
		if r.Rows != nil {
			out = append(out, setShape{r.Rows.Columns(), collect(t, r.Rows)})
		}
	}
	return out
}

func colIndex(cols []catalog.Column, name string) int {
	for i, c := range cols {
		if c.Name == name {
			return i
		}
	}
	return -1
}

// sp_describe_first_result_set answers a row of 39 columns for each column the first result set of a batch sends (1506); the answers are SQL Server 2022's.
func TestDescribeFirstResultSet(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	got := shapes(t, s, "EXEC sp_describe_first_result_set N'SELECT product_id, sku, price, in_stock, margin, 1 AS one FROM products'")
	if len(got) != 1 || len(got[0].rows) != 6 || len(got[0].cols) != 39 {
		t.Fatalf("want one set of 6 rows and 39 columns, got %d sets: %+v", len(got), got)
	}
	c, rows := got[0].cols, got[0].rows
	field := func(row int, name string) any { return rows[row][colIndex(c, name)] }
	for i, w := range []struct {
		name, typ    string
		length, prec any
		identity     bool
		computed     bool
		updateable   bool
		tdsID, tdsLn any
	}{
		{"product_id", "int", int64(4), int64(10), true, false, false, int64(38), int64(4)},
		{"sku", "nvarchar(32)", int64(64), int64(0), false, false, true, int64(231), int64(64)},
		{"price", "decimal(10,2)", int64(9), int64(10), false, false, true, int64(106), int64(17)},
		{"in_stock", "bit", int64(1), int64(1), false, false, true, int64(104), int64(1)},
		{"margin", "decimal(12,2)", int64(9), int64(12), false, false, true, int64(106), int64(17)},
	} {
		if field(i, "name") != w.name || field(i, "system_type_name") != w.typ || field(i, "max_length") != w.length || field(i, "precision") != w.prec {
			t.Errorf("column %d: %v %v %v %v, want %s %s %v %v", i, field(i, "name"), field(i, "system_type_name"), field(i, "max_length"), field(i, "precision"), w.name, w.typ, w.length, w.prec)
		}
		if field(i, "column_ordinal") != int64(i+1) || field(i, "is_identity_column") != w.identity || field(i, "tds_type_id") != w.tdsID || field(i, "tds_length") != w.tdsLn {
			t.Errorf("column %s: ordinal %v identity %v tds %v/%v", w.name, field(i, "column_ordinal"), field(i, "is_identity_column"), field(i, "tds_type_id"), field(i, "tds_length"))
		}
		if field(i, "is_updateable") != w.updateable || field(i, "is_computed_column") != w.computed || field(i, "is_hidden") != false {
			t.Errorf("column %s: updateable %v computed %v", w.name, field(i, "is_updateable"), field(i, "is_computed_column"))
		}
	}
	if field(1, "collation_name") != "SQL_Latin1_General_CP1_CI_AS" || field(1, "tds_collation_id") != int64(13632521) || field(1, "tds_collation_sort_id") != int64(52) {
		t.Errorf("a string column carries the default collation: %v %v %v", field(1, "collation_name"), field(1, "tds_collation_id"), field(1, "tds_collation_sort_id"))
	}
	if field(5, "name") != "one" || field(5, "is_nullable") != false || field(5, "is_updateable") != false || field(5, "is_computed_column") != true || field(5, "tds_type_id") != int64(56) {
		t.Errorf("a constant is a computed NOT NULL column: %v", rows[5])
	}
}

func TestDescribeFirstResultSetShapes(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	count := func(sql string) int {
		got := shapes(t, s, sql)
		if len(got) != 1 {
			t.Fatalf("%s: %d sets", sql, len(got))
		}
		return len(got[0].rows)
	}
	for sql, want := range map[string]int{
		"EXEC sp_describe_first_result_set N'SELECT 1 AS a; SELECT 2 AS b, 3 AS c'":                                      1,
		"EXEC sp_describe_first_result_set N'UPDATE users SET name = ''x'''":                                             0,
		"EXEC sp_describe_first_result_set N'DECLARE @v int = 3; SELECT @v AS v'":                                        1,
		"EXEC sp_describe_first_result_set N'SELECT @p AS v', N'@p varchar(10)'":                                         1,
		"EXEC sp_describe_first_result_set @tsql = N'SELECT id, name FROM users', @browse_information_mode = 1":          2,
		"EXEC sp_describe_first_result_set N'SELECT COUNT(*) AS n FROM users'":                                           1,
		"EXEC sp_describe_first_result_set N'SELECT u.id, o.amount FROM users u JOIN orders o ON o.user_id = u.id'":      2,
		"EXEC sp_describe_first_result_set N'SELECT id FROM users UNION ALL SELECT id FROM orders'":                      1,
		"EXEC sp_describe_first_result_set N'SELECT * FROM users'":                                                       2,
		"EXEC sp_describe_first_result_set N'EXEC sp_tables'":                                                            5,
		"EXEC sp_describe_first_result_set N'IF 1 = 1 SELECT 1 AS a'":                                                    0,
		"EXEC sp_describe_first_result_set N'SELECT TOP 0 id FROM users'":                                                1,
		"EXEC sp_describe_first_result_set N'SELECT name FROM users WHERE id = (SELECT MAX(id) FROM orders)'":            1,
		"EXEC sp_describe_first_result_set N'SELECT id AS a, name AS b FROM users ORDER BY name OFFSET 1 ROWS'":          2,
		"EXEC sp_describe_first_result_set N'WITH x AS (SELECT id FROM users) SELECT id FROM x'":                         1,
		"EXEC sp_describe_first_result_set N'SELECT id FROM users; INSERT users (id) VALUES (99)'":                       1,
		"EXEC sp_describe_first_result_set N'/* c */ SELECT name FROM users'":                                            1,
		"EXEC sp_describe_first_result_set N'SELECT price FROM items'":                                                   1,
		"EXEC sp_describe_first_result_set N'SELECT ref, made, data FROM items'":                                         3,
		"EXEC sp_describe_first_result_set N'SELECT product_id FROM products WHERE price > @minprice', N'@minprice int'": 1,
	} {
		if got := count(sql); got != want {
			t.Errorf("%s: %d rows, want %d", sql, got, want)
		}
	}
	if got := text(batchSets(t, s, "SELECT COUNT(*) FROM users")); got != "[[[2]]]" {
		t.Errorf("the described statements wrote to the table: %s", got)
	}
}

func TestDescribeFirstResultSetErrors(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	for sql, want := range map[string]string{
		"EXEC sp_describe_first_result_set":                             "expects parameter '@tsql'",
		"EXEC sp_describe_first_result_set N'SELECT * FROM nosuch'":     "nosuch",
		"EXEC sp_describe_first_result_set N'SELECT nosuch FROM users'": "nosuch",
		"EXEC sp_describe_first_result_set N'SELECT 1', NULL, 0, 5":     "too many arguments",
		"EXEC sp_describe_first_result_set @sql = N'SELECT 1'":          "is not a parameter",
	} {
		_, _, err := s.ExecBatch(context.Background(), sql)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want an error naming %q", sql, err, want)
		}
	}
}

func TestDescribeFirstResultSetOfAProcedure(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	batchSets(t, s, "CREATE PROCEDURE dbo.pTwo AS BEGIN SELECT 1 AS a; SELECT name FROM users END")
	batchSets(t, s, "CREATE PROCEDURE dbo.pWrite AS BEGIN INSERT users (id, name) VALUES (50, 'z'); SELECT 7 AS w END")
	got := shapes(t, s, "EXEC sp_describe_first_result_set N'EXEC dbo.pTwo'")
	if len(got) != 1 || len(got[0].rows) != 1 || got[0].rows[0][colIndex(got[0].cols, "name")] != "a" {
		t.Errorf("the first result set of a procedure: %+v", got)
	}
	got = shapes(t, s, "EXEC sp_describe_first_result_set N'EXEC dbo.pWrite'")
	if len(got) != 1 || len(got[0].rows) != 1 {
		t.Errorf("a procedure that writes: %+v", got)
	}
	if n := text(batchSets(t, s, "SELECT COUNT(*) FROM users WHERE id = 50")); n != "[[[0]]]" {
		t.Errorf("describing a procedure ran its INSERT: %s", n)
	}
}

// SET FMTONLY ON makes a statement send its columns and no row, and one that writes does not run (1506).
func TestFmtOnly(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	got := shapes(t, s, "SET FMTONLY ON; SELECT id, name FROM users; SELECT COUNT(*) AS c FROM users; SELECT 1 AS a; INSERT users (id, name) VALUES (60, 'q'); SELECT id FROM users WHERE id = 60; SET FMTONLY OFF; SELECT COUNT(*) AS n FROM users")
	if len(got) != 5 {
		t.Fatalf("want 5 result sets, got %d: %+v", len(got), got)
	}
	for i, want := range []string{"id,name", "c", "a", "id"} {
		var names []string
		for _, c := range got[i].cols {
			names = append(names, c.Name)
		}
		if strings.Join(names, ",") != want || len(got[i].rows) != 0 {
			t.Errorf("set %d: columns %v rows %v, want columns %s and no row", i, names, got[i].rows, want)
		}
	}
	if fmt.Sprint(got[4].rows) != "[[2]]" {
		t.Errorf("after SET FMTONLY OFF a statement answers its rows, and the INSERT did not run: %v", got[4].rows)
	}
}

func TestFmtOnlyStaysOnAcrossBatches(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	batchSets(t, s, "SET FMTONLY ON")
	if got := shapes(t, s, "SELECT id FROM users"); len(got) != 1 || len(got[0].rows) != 0 || len(got[0].cols) != 1 {
		t.Errorf("a later batch of the session: %+v", got)
	}
	batchSets(t, s, "SET FMTONLY OFF")
	if got := shapes(t, s, "SELECT id FROM users"); len(got) != 1 || len(got[0].rows) != 2 {
		t.Errorf("after OFF: %+v", got)
	}
}

func TestFmtOnlyProcedureAndCatalog(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	batchSets(t, s, "CREATE PROCEDURE dbo.pTwo AS BEGIN SELECT 1 AS a; SELECT name FROM users END")
	batchSets(t, s, "CREATE PROCEDURE dbo.pWrite AS BEGIN INSERT users (id, name) VALUES (50, 'z'); SELECT 7 AS w END")
	got := shapes(t, s, "SET FMTONLY ON; EXEC dbo.pTwo; EXEC dbo.pWrite; EXEC sp_tables; SELECT @@VERSION AS v; SET FMTONLY OFF")
	if len(got) != 5 {
		t.Fatalf("want 5 result sets, got %d: %+v", len(got), got)
	}
	for i, g := range got {
		if len(g.rows) != 0 || len(g.cols) == 0 {
			t.Errorf("set %d: %d columns, rows %v", i, len(g.cols), g.rows)
		}
	}
	if n := text(batchSets(t, s, "SELECT COUNT(*) FROM users WHERE id = 50")); n != "[[[0]]]" {
		t.Errorf("FMTONLY ran a procedure's INSERT: %s", n)
	}
}

// sp_columns_100 answers 29 columns, the four SS_IS ones added to sp_columns_90's, and the date and time types as the ODBC structs they bind to (1506).
func TestColumns100(t *testing.T) {
	s := engine.NewSession(inmem.New(), "haystak")
	r100 := shapes(t, s, "EXEC sp_columns_100 'products'")
	r90 := shapes(t, s, "EXEC sp_columns_90 'products'")
	if len(r100) != 1 || len(r100[0].cols) != 29 || len(r100[0].rows) != 8 {
		t.Fatalf("want 8 rows of 29 columns, got %d sets, %d columns, %d rows", len(r100), len(r100[0].cols), len(r100[0].rows))
	}
	c := r100[0].cols
	var names []string
	for _, x := range c[18:22] {
		names = append(names, x.Name)
	}
	if strings.Join(names, ",") != "SS_IS_SPARSE,SS_IS_COLUMN_SET,SS_IS_COMPUTED,SS_IS_IDENTITY" {
		t.Errorf("columns 19 to 22: %v", names)
	}
	for i, row := range r100[0].rows {
		wantComputed, wantIdentity := int64(0), int64(0)
		switch row[colIndex(c, "COLUMN_NAME")] {
		case "margin":
			wantComputed = 1
		case "product_id":
			wantIdentity = 1
		}
		if row[18] != int64(0) || row[19] != int64(0) || row[20] != wantComputed || row[21] != wantIdentity {
			t.Errorf("row %d (%v): SS_IS_* %v", i, row[3], row[18:22])
		}
		rest := append(append([]any{}, row[:18]...), row[22:]...)
		if row[colIndex(c, "COLUMN_NAME")] != "created" && fmt.Sprint(rest) != fmt.Sprint(r90[0].rows[i]) {
			t.Errorf("row %d differs from sp_columns_90 beyond the SS_IS columns: %v vs %v", i, rest, r90[0].rows[i])
		}
	}
	created := func(sql string) []any {
		got := shapes(t, s, sql)
		if len(got) != 1 || len(got[0].rows) != 1 {
			t.Fatalf("%s: %+v", sql, got)
		}
		return got[0].rows[0]
	}
	for _, c := range []struct {
		sql                  string
		dataType, length, st any
		sub                  any
	}{
		{"EXEC sp_columns_100 'products', @column_name = 'created'", int64(11), int64(16), int64(9), int64(3)},
		{"EXEC sp_columns_100 'products', @column_name = 'created', @ODBCVer = 3", int64(93), int64(16), int64(9), int64(3)},
		{"EXEC sp_columns_100 'products', NULL, NULL, 'created', 2, 3", int64(93), int64(16), int64(9), int64(3)},
	} {
		row := created(c.sql)
		if row[4] != c.dataType || row[7] != c.length || row[13] != c.st || row[14] != c.sub || row[5] != "datetime2" {
			t.Errorf("%s: %v", c.sql, row[:16])
		}
	}
	if row := created("EXEC sp_columns_90 'products', @column_name = 'created'"); row[4] != int64(-9) {
		t.Errorf("sp_columns_90 keeps its text reading of datetime2: %v", row[4])
	}
}

func TestColumns100NameScope(t *testing.T) {
	s := engine.NewSession(inmem.New(), "haystak")
	for sql, want := range map[string]int{
		"EXEC sp_columns_100 'users'":                            2,
		"EXEC sp_columns_100 'users', @NameScope = 0":            2,
		"EXEC sp_columns_100 'users', @NameScope = 2":            2,
		"EXEC sp_columns_100 'users', @NameScope = 1":            0,
		"EXEC sp_columns_100 'users', @NameScope = 3":            0,
		"EXEC sp_columns_100 'users', @NameScope = NULL":         0,
		"EXEC sp_columns_100 'users', NULL, NULL, NULL, 2, 3":    2,
		"EXEC sp_columns_100 'users', NULL, NULL, NULL, 2, 3, 1": 2,
		"EXEC sp_columns_100 'us%', NULL, NULL, NULL, 2, 3, 1":   2,
		"EXEC sp_columns_100 'users', @column_name = 'nam%'":     1,
		"EXEC sp_columns_100 'nosuch'":                           0,
	} {
		got := shapes(t, s, sql)
		if len(got) != 1 || len(got[0].rows) != want {
			t.Errorf("%s: %+v, want %d rows", sql, got, want)
		}
	}
}

type rowTally struct {
	*inmem.Backend
	read *int
}

type tallyRows struct {
	tds.Rows
	read *int
}

func (c *rowTally) Scan(ctx context.Context, q *tds.Query) (tds.Rows, error) {
	rs, err := c.Backend.Scan(ctx, q)
	if err != nil {
		return nil, err
	}
	return tallyRows{rs, c.read}, nil
}

func (c tallyRows) Next() bool {
	ok := c.Rows.Next()
	if ok {
		*c.read++
	}
	return ok
}

// A describing run reads no row of the table it describes.
func TestDescribeReadsNoRow(t *testing.T) {
	read := 0
	s := engine.NewSession(&rowTally{inmem.New(), &read}, "master")
	shapes(t, s, "EXEC sp_describe_first_result_set N'SELECT id, name FROM users ORDER BY name'")
	shapes(t, s, "SET FMTONLY ON; SELECT id, name FROM users ORDER BY name; SELECT COUNT(*) AS n FROM users; SELECT name, COUNT(*) AS c FROM users GROUP BY name; SELECT DISTINCT name FROM users; SELECT u.id, o.amount FROM users u JOIN orders o ON o.user_id = u.id; SELECT id FROM users UNION SELECT id FROM orders; SET FMTONLY OFF")
	if read != 0 {
		t.Errorf("a describing run read %d rows", read)
	}
	shapes(t, s, "SELECT id, name FROM users")
	if read == 0 {
		t.Error("the counting backend counts nothing: the check above proves nothing")
	}
}

func TestFmtOnlyDoesNotRunWrites(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	batchSets(t, s, "SET FMTONLY ON")
	for _, sql := range []string{
		"UPDATE users SET name = 'x'", "DELETE FROM users", "INSERT users (id, name) VALUES (70, 'w')",
		"CREATE VIEW dbo.vFmt AS SELECT id FROM users", "CREATE PROCEDURE dbo.pFmt AS SELECT 1 AS a", "DROP TABLE users", "TRUNCATE TABLE users",
	} {
		if got := shapes(t, s, sql); len(got) != 0 {
			t.Errorf("%s answered %v", sql, got)
		}
	}
	batchSets(t, s, "SET FMTONLY OFF")
	if got := text(batchSets(t, s, "SELECT name FROM users ORDER BY id")); got != "[[[ada] [alan]]]" {
		t.Errorf("a statement ran under FMTONLY: %s", got)
	}
	if got := text(batchSets(t, s, "SELECT COUNT(*) FROM sys.views WHERE name = 'vFmt'")); got != "[[[0]]]" {
		t.Errorf("CREATE VIEW ran under FMTONLY: %s", got)
	}
	if _, _, err := s.ExecBatch(context.Background(), "EXEC dbo.pFmt"); err == nil {
		t.Error("CREATE PROCEDURE ran under FMTONLY")
	}
}

func TestFmtOnlyInControlFlow(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	if got := shapes(t, s, "SET FMTONLY ON; IF 1 = 1 SET FMTONLY OFF; SELECT id FROM users"); len(got) != 1 || len(got[0].rows) != 2 {
		t.Errorf("a SET FMTONLY OFF in an IF takes effect: %+v", got)
	}
	batchSets(t, s, "IF 1 = 1 SET FMTONLY ON")
	if got := shapes(t, s, "SELECT id FROM users"); len(got) != 1 || len(got[0].cols) != 1 || len(got[0].rows) != 0 {
		t.Errorf("a SET FMTONLY ON in an IF lasts the session: %+v", got)
	}
	if got := shapes(t, s, "IF 1 = 1 EXEC sp_tables; IF 1 = 1 INSERT users (id, name) VALUES (80, 'v')"); len(got) != 1 || len(got[0].cols) != 5 || len(got[0].rows) != 0 {
		t.Errorf("a procedure's rows in an IF while FMTONLY is on: %+v", got)
	}
	batchSets(t, s, "SET FMTONLY OFF")
	if got := text(batchSets(t, s, "SELECT COUNT(*) FROM users WHERE id = 80")); got != "[[[0]]]" {
		t.Errorf("an INSERT in an IF ran while FMTONLY was on: %s", got)
	}
	batchSets(t, s, "SET FMTONLY ON")
	if got := shapes(t, s, "IF (SELECT COUNT(*) FROM users) = 2 SELECT id AS yes FROM users ELSE SELECT id AS no FROM users"); len(got) != 1 || got[0].cols[0].Name != "yes" || len(got[0].rows) != 0 {
		t.Errorf("a condition reads its table while FMTONLY is on: %+v", got)
	}
}

func TestDescribeSkipsUseAndRowcount(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	for _, sql := range []string{
		"EXEC sp_describe_first_result_set N'USE master; SELECT id FROM users'",
		"EXEC sp_describe_first_result_set N'SET ROWCOUNT 5; SELECT id FROM users'",
		"EXEC sp_describe_first_result_set N'SET NOCOUNT ON; SELECT id FROM users'",
	} {
		if got := shapes(t, s, sql); len(got) != 1 || len(got[0].rows) != 1 {
			t.Errorf("%s: %+v", sql, got)
		}
	}
}

// Where a described column comes from, and its place in the ORDER BY, as SQL Server 2022 answers them.
func TestDescribeFirstResultSetSources(t *testing.T) {
	s := engine.NewSession(inmem.New(), "master")
	for _, c := range []struct {
		sql  string
		want []string // per column: updateable computed ordinal descending length
	}{
		{"SELECT id, name FROM users", []string{"true false <nil> <nil> <nil>", "true false <nil> <nil> <nil>"}},
		{"SELECT * FROM users", []string{"true false <nil> <nil> <nil>", "true false <nil> <nil> <nil>"}},
		{"SELECT id + 1 AS x, 'a' AS s FROM users", []string{"false true <nil> <nil> <nil>", "false true <nil> <nil> <nil>"}},
		{"SELECT COUNT(*) AS c, MAX(id) AS m FROM users", []string{"false false <nil> <nil> <nil>", "false false <nil> <nil> <nil>"}},
		{"SELECT id FROM users UNION ALL SELECT id FROM orders", []string{"false false <nil> <nil> <nil>"}},
		{"SELECT id, name FROM users ORDER BY name DESC", []string{"true false <nil> <nil> 1", "true false 1 true 1"}},
		{"SELECT id, name FROM users ORDER BY name DESC, id", []string{"true false 2 false 2", "true false 1 true 2"}},
		{"SELECT id FROM users ORDER BY name", []string{"true false <nil> <nil> 1"}},
		{"SELECT id AS a, name FROM users ORDER BY a", []string{"true false 1 false 1", "true false <nil> <nil> 1"}},
		{"SELECT TOP 2 id, name FROM users ORDER BY 2", []string{"true false <nil> <nil> 1", "true false 1 false 1"}},
		{"SELECT id, name FROM users ORDER BY id + 1", []string{"true false <nil> <nil> 1", "true false <nil> <nil> 1"}},
		{"SELECT DISTINCT id FROM users ORDER BY id", []string{"true false <nil> <nil> <nil>"}},
		{"SELECT id FROM users WHERE id > 1 ORDER BY id", []string{"true false 1 false 1"}},
		{"SELECT * FROM users u JOIN orders o ON o.user_id = u.id", nil},
	} {
		got := shapes(t, s, "EXEC sp_describe_first_result_set N'"+strings.ReplaceAll(c.sql, "'", "''")+"'")
		if len(got) != 1 {
			t.Errorf("%s: %d sets", c.sql, len(got))
			continue
		}
		if c.want == nil {
			continue
		}
		if len(got[0].rows) != len(c.want) {
			t.Errorf("%s: %d columns, want %d", c.sql, len(got[0].rows), len(c.want))
			continue
		}
		for i, row := range got[0].rows {
			cols := got[0].cols
			f := func(n string) any { return row[colIndex(cols, n)] }
			if g := fmt.Sprint(f("is_updateable"), f("is_computed_column"), f("ordinal_in_order_by_list"), f("order_by_is_descending"), f("order_by_list_length")); g != c.want[i] {
				t.Errorf("%s column %d: %s, want %s", c.sql, i+1, g, c.want[i])
			}
		}
	}
}
