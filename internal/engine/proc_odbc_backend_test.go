// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// odbcBackend is the discovery backend with tsn and tsl: one column of every type SQL Server has, the first not allowing NULL and the second allowing it.
type odbcBackend struct{ discoveryBackend }

func odbcTypeColumns(nullable bool) []catalog.Column {
	col := func(name string, k types.Kind, decl string, mod func(*types.Type)) catalog.Column {
		t := types.Type{Kind: k, Name: decl, Nullable: nullable}
		if mod != nil {
			mod(&t)
		}
		return catalog.Column{Name: name, Type: t}
	}
	maxLen := func(n int) func(*types.Type) { return func(t *types.Type) { t.MaxLen = n } }
	scale := func(n int) func(*types.Type) { return func(t *types.Type) { t.Scale = n } }
	dec := func(p, s int) func(*types.Type) { return func(t *types.Type) { t.Precision, t.Scale = p, s } }
	return []catalog.Column{
		col("c_int", types.Int32, "int", nil), col("c_big", types.Int64, "bigint", nil), col("c_small", types.Int16, "smallint", nil),
		col("c_tiny", types.Int8, "tinyint", nil), col("c_bit", types.Bool, "bit", nil), col("c_real", types.Float64, "real", nil),
		col("c_f53", types.Float64, "float", nil), col("c_mon", types.Decimal, "money", dec(19, 4)), col("c_smon", types.Decimal, "smallmoney", dec(10, 4)),
		col("c_sdt", types.Time, "smalldatetime", nil), col("c_dt", types.Time, "datetime", nil), col("c_date", types.Time, "date", nil),
		col("c_time", types.Time, "time", scale(5)), col("c_dt2", types.Time, "datetime2", scale(1)), col("c_dtoff", types.Time, "datetimeoffset", scale(2)),
		col("c_dec", types.Decimal, "decimal", dec(10, 3)), col("c_num", types.Decimal, "numeric", dec(5, 0)), col("c_uid", types.UUID, "uniqueidentifier", nil),
		col("c_char", types.String, "char", maxLen(5)), col("c_nchar", types.String, "nchar", maxLen(7)), col("c_vc", types.String, "varchar", maxLen(5)),
		col("c_nvc", types.String, "nvarchar", maxLen(9)), col("c_bin", types.Bytes, "binary", maxLen(4)), col("c_vbin", types.Bytes, "varbinary", maxLen(9)),
		col("c_ts", types.Bytes, "timestamp", nil),
		col("c_sn", types.String, "sysname", maxLen(128)), col("c_vmax", types.String, "varchar", nil), col("c_nvmax", types.String, "nvarchar", nil),
		col("c_vbmax", types.Bytes, "varbinary", nil), col("c_xml", types.String, "xml", nil), col("c_text", types.String, "text", nil),
		col("c_ntext", types.String, "ntext", nil), col("c_image", types.Bytes, "image", nil), col("c_var", types.Bytes, "sql_variant", nil),
	}
}

func (b odbcBackend) Describe(ctx context.Context) (catalog.Schema, error) {
	s, err := b.discoveryBackend.Describe(ctx)
	s.Tables = append(s.Tables,
		catalog.Table{Name: "tsn", Columns: append(odbcTypeColumns(false), catalog.Column{Name: "c_idb", Type: types.Type{Kind: types.Int64, Name: "bigint"}, Identity: true})},
		catalog.Table{Name: "tsl", Columns: odbcTypeColumns(true)},
		catalog.Table{Name: "fz", Columns: []catalog.Column{intCol("id", false), intCol("pid", true)},
			ForeignKeys: []catalog.ForeignKey{{Columns: []string{"pid"}, RefTable: "tp", RefColumns: []string{"id"}}}},
		catalog.Table{Name: "fa", Columns: []catalog.Column{intCol("id", false), intCol("pid", true)},
			ForeignKeys: []catalog.ForeignKey{{Columns: []string{"pid"}, RefTable: "tp", RefColumns: []string{"id"}}}},
		catalog.Table{Name: "fm", Columns: []catalog.Column{intCol("id", false), intCol("a", false), intCol("b", false), intCol("pid", true)},
			ForeignKeys: []catalog.ForeignKey{{Columns: []string{"pid"}, RefTable: "tp", RefColumns: []string{"id"}}, {Columns: []string{"a", "b"}, RefTable: "tm", RefColumns: []string{"a", "b"}}}},
		catalog.Table{Name: "fq", Columns: []catalog.Column{intCol("a", false), intCol("b", false)},
			ForeignKeys: []catalog.ForeignKey{{Columns: []string{"a", "b"}, RefTable: "tm", RefColumns: []string{"a", "b"}}}},
		catalog.Table{Name: "tk", Columns: []catalog.Column{intCol("b", false), intCol("a", false)}, PrimaryKey: []string{"b", "a"}},
		catalog.Table{Name: "fr", Columns: []catalog.Column{intCol("id", false), intCol("p", false), intCol("q", false)},
			ForeignKeys: []catalog.ForeignKey{{Columns: []string{"q", "p"}, RefTable: "tk", RefColumns: []string{"b", "a"}}}},
		catalog.Table{Name: "tsk", Columns: append(indexableColumns(false), catalog.Column{Name: "c_ts", Type: types.Type{Kind: types.Bytes, Name: "timestamp"}}), PrimaryKey: columnNames(indexableColumns(false))},
		catalog.Table{Name: "tsk2", Columns: indexableColumns(true), Indexes: []catalog.Index{{Name: "UQ_tsk2", Columns: columnNames(indexableColumns(true)), Unique: true}}},
		catalog.Table{Name: "tpu", Columns: []catalog.Column{intCol("a", false), intCol("b", true), intCol("c", false), intCol("d", true)}, PrimaryKey: []string{"a"}, Indexes: []catalog.Index{
			{Name: "PK_tpu", Columns: []string{"a"}, Primary: true},
			{Name: "CX_tpu", Columns: []string{"b"}, Unique: true, Clustered: true},
			{Name: "UQ_tpu_c", Columns: []string{"c"}, Unique: true},
			{Name: "IX_tpu_d", Columns: []string{"d"}},
		}},
		catalog.Table{Name: "tsv", Columns: []catalog.Column{intCol("id", false), {Name: "ver", Type: types.Type{Kind: types.Bytes, Name: "timestamp"}}, varcharCol("nm", 10)}},
		catalog.Table{Name: "tpp", Columns: []catalog.Column{intCol("a", false), intCol("b", true)}, Indexes: []catalog.Index{{Name: "PK_tpp", Columns: []string{"a"}, Primary: true}}},
		catalog.Table{Name: "tid", Columns: []catalog.Column{{Name: "a", Type: types.Type{Kind: types.Int32, Name: "int", Nullable: true}, Identity: true}, intCol("b", true)}, Indexes: []catalog.Index{{Name: "UQ_tid", Columns: []string{"a"}, Unique: true}}},
		catalog.Table{Name: "tpn", Columns: []catalog.Column{intCol("a", true), intCol("b", true)}, PrimaryKey: []string{"a"}},
		catalog.Table{Name: "tsw", Columns: []catalog.Column{intCol("id", true), varcharCol("nm", 10)}, Indexes: []catalog.Index{{Name: "UQ_tsw", Columns: []string{"id"}, Unique: true}}},
		catalog.Table{Name: "tnu", Columns: []catalog.Column{
			{Name: "a", Type: types.Type{Kind: types.Decimal, Name: "numeric", Precision: 10, Nullable: true}, Identity: true},
			{Name: "b", Type: types.Type{Kind: types.Decimal, Name: "decimal", Precision: 5}},
		}},
		catalog.Table{Name: "tnv", Columns: []catalog.Column{{Name: "a", Type: types.Type{Kind: types.Decimal, Name: "decimal", Precision: 9}, Identity: true}}},
	)
	return s, err
}

// indexableColumns are the columns of odbcTypeColumns a SQL Server index can hold as a key.
func indexableColumns(nullable bool) []catalog.Column {
	skip := map[string]bool{"c_vmax": true, "c_nvmax": true, "c_vbmax": true, "c_xml": true, "c_text": true, "c_ntext": true, "c_image": true, "c_var": true, "c_ts": true}
	var out []catalog.Column
	for _, c := range odbcTypeColumns(nullable) {
		if !skip[c.Name] {
			out = append(out, c)
		}
	}
	return out
}

func columnNames(cs []catalog.Column) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

func intCol(name string, nullable bool) catalog.Column {
	return catalog.Column{Name: name, Type: types.Type{Kind: types.Int32, Name: "int", Nullable: nullable}}
}

func boolCol(name string) catalog.Column {
	return catalog.Column{Name: name, Type: types.Type{Kind: types.Bool, Name: "bit"}}
}

func notNullVarchar(name string, n int) catalog.Column {
	return catalog.Column{Name: name, Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: n}}
}

func varcharCol(name string, n int) catalog.Column {
	return catalog.Column{Name: name, Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: n, Nullable: true}}
}

// newOdbcBackend adds the tables the row and page counts of sp_statistics are read from: they hold rows, which the tables of the discovery backend do not.
func newOdbcBackend(t *testing.T) odbcBackend {
	t.Helper()
	b := odbcBackend{newDiscoveryBackend(t)}
	ctx := context.Background()
	for _, ddl := range []string{
		"CREATE PROCEDURE pall @p_int int, @p_big bigint, @p_small smallint, @p_tiny tinyint, @p_bit bit, @p_real real, @p_f53 float, @p_mon money, @p_smon smallmoney, @p_sdt smalldatetime, @p_dt datetime, @p_date date, @p_time time(5), @p_dt2 datetime2(1), @p_dtoff datetimeoffset(2), @p_dec decimal(10,3), @p_num numeric(5,0), @p_uid uniqueidentifier, @p_char char(5), @p_nchar nchar(7), @p_vc varchar(5), @p_nvc nvarchar(9), @p_bin binary(4), @p_vbin varbinary(9), @p_sn sysname, @p_vmax varchar(max), @p_nvmax nvarchar(max), @p_vbmax varbinary(max), @p_xml xml, @p_var sql_variant, @p_f24 float(24), @p_t0 time, @p_dt20 datetime2, @p_dto datetimeoffset AS SELECT 1",
		"CREATE PROCEDURE pdef @a char, @b varchar, @c nvarchar, @d nchar, @e binary, @f varbinary, @g decimal, @h numeric, @i time(0), @j datetime2(0), @k datetimeoffset(0), @l dec(10,2), @m integer, @n float(30), @o float(53), @p NVARCHAR(MAX), @q Int, @r VarChar(20), @s text, @t ntext, @u image AS SELECT 1",
		"CREATE PROCEDURE pparse @a decimal(10, 2), @b int, @c nvarchar(10) = N'x', @d int OUTPUT, @e varchar ( 5 ), @f int=5, @g varchar(7) = 'k' OUTPUT, @h int out, @i float(30) output AS SELECT 1",
		"CREATE VIEW vts AS SELECT id, ver FROM tsvq",
		"CREATE PROCEDURE pflt @a float(24), @b float(25), @c float(1), @d float(53), @e float, @f real AS SELECT 1",
		"CREATE PROCEDURE pdflt @a char = ')', @b varchar(5) = 'x(y)', @c int = NULL AS SELECT 1",
		"CREATE PROCEDURE pnop WITH RECOMPILE AS SELECT 1",
		"CREATE PROCEDURE pu_a @a int AS SELECT 1",
		"CREATE PROCEDURE puxa @b int AS SELECT 1",
	} {
		if _, _, err := engine.Exec(ctx, b, ddl); err != nil {
			t.Fatalf("%s: %v", ddl, err)
		}
	}
	tables := []catalog.Table{
		{Name: "sa", Columns: []catalog.Column{intCol("id", false), varcharCol("nm", 10)}, PrimaryKey: []string{"id"}, Indexes: []catalog.Index{
			{Name: "PK_sa", Columns: []string{"id"}, Unique: true, Primary: true, Clustered: true},
			{Name: "IX_sa_nm", Columns: []string{"nm"}}, {Name: "UQ_sa_nm", Columns: []string{"nm"}, Unique: true},
		}},
		{Name: "sb", Columns: []catalog.Column{intCol("a", true), varcharCol("b", 20)}},
		{Name: "sc", Columns: []catalog.Column{intCol("a", false), intCol("b", false), intCol("c", true)}, PrimaryKey: []string{"a", "b"}},
		{Name: "sd", Columns: []catalog.Column{intCol("id", false), varcharCol("nm", 10)}, PrimaryKey: []string{"id"}},
		{Name: "se", Columns: []catalog.Column{intCol("a", false), {Name: "b", Type: types.Type{Kind: types.Int32, Name: "int"}, Identity: true}}, PrimaryKey: []string{"a"}, Indexes: []catalog.Index{
			{Name: "PK_se", Columns: []string{"a"}, Unique: true, Primary: true},
			{Name: "CX_se", Columns: []string{"b"}, Clustered: true},
		}},
		{Name: "sf", Columns: []catalog.Column{intCol("id", false), varcharCol("v", 100)}, PrimaryKey: []string{"id"}},
		{Name: "sg", Columns: []catalog.Column{
			intCol("id", false),
			{Name: "d", Type: types.Type{Kind: types.Time, Name: "datetime", Nullable: true}},
			{Name: "m", Type: types.Type{Kind: types.Decimal, Name: "money", Precision: 19, Scale: 4, Nullable: true}},
			{Name: "g", Type: types.Type{Kind: types.UUID, Name: "uniqueidentifier", Nullable: true}},
			{Name: "nc", Type: types.Type{Kind: types.String, Name: "nchar", MaxLen: 10, Nullable: true}},
			{Name: "bit1", Type: types.Type{Kind: types.Bool, Name: "bit", Nullable: true}},
			{Name: "bit2", Type: types.Type{Kind: types.Bool, Name: "bit", Nullable: true}},
		}},
		{Name: "sh", Columns: []catalog.Column{intCol("id", false), varcharCol("nm", 10)}, PrimaryKey: []string{"id"}},
		{Name: "pgl", Columns: []catalog.Column{
			intCol("id", false), {Name: "big", Type: types.Type{Kind: types.Int64, Name: "bigint"}},
			boolCol("b1"), boolCol("b2"), boolCol("b3"), notNullVarchar("d1", 300), notNullVarchar("d2", 149),
		}, PrimaryKey: []string{"id"}},
		{Name: "pgh", Columns: []catalog.Column{
			intCol("id", false), {Name: "big", Type: types.Type{Kind: types.Int64, Name: "bigint"}},
			boolCol("b1"), boolCol("b2"), boolCol("b3"), notNullVarchar("d1", 200), notNullVarchar("d2", 200), notNullVarchar("d3", 76),
			{Name: "dbl", Type: types.Type{Kind: types.Int32, Name: "int", Nullable: true}, Computed: "id*2"},
		}, PrimaryKey: []string{"id"}},
		{Name: "tsvq", Columns: []catalog.Column{intCol("id", false), {Name: "ver", Type: types.Type{Kind: types.Bytes, Name: "timestamp"}}, varcharCol("nm", 10)}},
		{Name: "pg1", Columns: []catalog.Column{intCol("id", false), notNullVarchar("nm", 10)}},
		{Name: "tpi", Columns: []catalog.Column{intCol("id", false), varcharCol("nm", 10)}, PrimaryKey: []string{"id"}, Indexes: []catalog.Index{
			{Name: "PK_tpi", Columns: []string{"id"}, Primary: true, Clustered: true},
		}},
		{Name: "tix", Columns: []catalog.Column{intCol("id", false), varcharCol("a", 10), varcharCol("b", 10)}, Indexes: []catalog.Index{
			{Name: "IX_zz", Columns: []string{"a"}}, {Name: "IX_aa", Columns: []string{"b"}},
		}},
		{Name: "ub", Columns: []catalog.Column{intCol("id", false), varcharCol("k", 5)}, PrimaryKey: []string{"id"}, Indexes: []catalog.Index{
			{Name: "PK_ub", Columns: []string{"id"}, Primary: true, Clustered: true}, {Name: "IX_u", Columns: []string{"k"}},
		}},
		{Name: "ua", Columns: []catalog.Column{intCol("id", false), intCol("v", true)}, PrimaryKey: []string{"id"}, Indexes: []catalog.Index{
			{Name: "PK_ua", Columns: []string{"id"}, Primary: true, Clustered: true}, {Name: "IX_u", Columns: []string{"v"}},
		}},
	}
	for i := range tables {
		if err := b.CreateTable(ctx, &tables[i]); err != nil {
			t.Fatal(err)
		}
	}
	insert := func(table string, rows ...[]any) {
		if _, err := b.Insert(ctx, &tds.Insert{Table: table, Rows: rows}); err != nil {
			t.Fatal(err)
		}
	}
	insert("sa", []any{int64(1), "ann"}, []any{int64(2), "bob"}, []any{int64(3), "cy"}, []any{int64(4), "di"}, []any{int64(5), "ed"})
	insert("sb", []any{int64(1), "x"}, []any{int64(2), nil}, []any{nil, "z"})
	insert("sc", []any{int64(1), int64(1), nil}, []any{int64(1), int64(2), int64(5)}, []any{int64(2), int64(1), int64(6)}, []any{int64(2), int64(2), int64(7)}, []any{int64(3), int64(1), int64(8)}, []any{int64(3), int64(2), int64(9)}, []any{int64(4), int64(1), nil})
	for i := 1; i <= 4; i++ {
		insert("se", []any{int64(i * 10), int64(i)})
	}
	for i := 1; i <= 300; i++ {
		insert("sf", []any{int64(i), strings.Repeat("v", 100)})
	}
	for i := 1; i <= 3000; i++ {
		insert("sg", []any{int64(i), time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), "1", "00000000-0000-0000-0000-000000000001", "x", true, false})
	}
	for i := 1; i <= 2000; i++ {
		insert("sh", []any{int64(i), "abcdefghij"})
	}
	var pgl, pgh [][]any
	for i := 1; i <= 272; i++ {
		pgl = append(pgl, []any{int64(i), int64(i), true, false, true, strings.Repeat("x", 300), strings.Repeat("y", 149)})
	}
	for i := 1; i <= 240; i++ {
		pgh = append(pgh, []any{int64(i), int64(i), true, false, true, strings.Repeat("x", 200), strings.Repeat("y", 200), strings.Repeat("z", 76)})
	}
	insert("pgl", pgl...)
	if _, err := b.Insert(ctx, &tds.Insert{Table: "pgh", Columns: []string{"id", "big", "b1", "b2", "b3", "d1", "d2", "d3"}, Rows: pgh}); err != nil {
		t.Fatal(err)
	}
	insert("pg1", []any{int64(1), "a"})
	if _, _, err := engine.Exec(ctx, b, "CREATE VIEW vs AS SELECT id, nm FROM sa"); err != nil {
		t.Fatal(err)
	}
	return b
}

// runOdbcCases runs each statement as a session of the database testdb and compares its rows and error with what SQL Server 2022 answered over the same objects.
func runOdbcCases(t *testing.T, cases []discoveryCase) {
	t.Helper()
	runOdbcCasesOn(t, newOdbcBackend(t), cases)
}

// runOdbcCasesOn runs the statements against a backend the caller made.
func runOdbcCasesOn(t *testing.T, b odbcBackend, cases []discoveryCase) {
	t.Helper()
	ctx := engine.WithDatabase(context.Background(), "testdb")
	for _, c := range cases {
		var rows [][]any
		rs, err := engine.Query(ctx, b, c.sql)
		if err == nil && rs != nil {
			for rs.Next() {
				v, verr := rs.Values()
				if verr != nil {
					err = verr
					break
				}
				rows = append(rows, v)
			}
			rs.Close()
		}
		got := ""
		if err != nil {
			got = sqlErrorText(err)
		}
		if g := bitsAsNumbers(rowText(rows)); g != c.rows || got != c.err {
			t.Errorf("%s\n got rows %q error %q\nwant rows %q error %q", c.sql, g, got, c.rows, c.err)
		}
	}
}
