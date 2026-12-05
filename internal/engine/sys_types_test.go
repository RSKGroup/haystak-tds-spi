// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// typedBackend holds tt, a column of every type a store declares, and tu, a column of every kind that a store gives no type name.
type typedBackend struct{ *inmem.Backend }

var typedCols = []catalog.Column{
	{Name: "c_int", Type: types.Type{Kind: types.Int32}},
	{Name: "c_big", Type: types.Type{Kind: types.Int64, Nullable: true}},
	{Name: "c_small", Type: types.Type{Kind: types.Int16, Name: "smallint", Nullable: true}},
	{Name: "c_tiny", Type: types.Type{Kind: types.Int8, Name: "tinyint", Nullable: true}},
	{Name: "c_bit", Type: types.Type{Kind: types.Bool, Nullable: true}},
	{Name: "c_real", Type: types.Type{Kind: types.Float64, Name: "real", Nullable: true}},
	{Name: "c_float", Type: types.Type{Kind: types.Float64, Nullable: true}},
	{Name: "c_money", Type: types.Type{Kind: types.Decimal, Name: "money", Precision: 19, Scale: 4, Nullable: true}},
	{Name: "c_smoney", Type: types.Type{Kind: types.Decimal, Name: "smallmoney", Precision: 10, Scale: 4, Nullable: true}},
	{Name: "c_sdt", Type: types.Type{Kind: types.Time, Name: "smalldatetime", Nullable: true}},
	{Name: "c_dt", Type: types.Type{Kind: types.Time, Name: "datetime", Nullable: true}},
	{Name: "c_date", Type: types.Type{Kind: types.Time, Name: "date", Nullable: true}},
	{Name: "c_time", Type: types.Type{Kind: types.Time, Name: "time", Scale: 7, Nullable: true}},
	{Name: "c_time3", Type: types.Type{Kind: types.Time, Name: "time", Scale: 3, Nullable: true}},
	{Name: "c_dt2", Type: types.Type{Kind: types.Time, Name: "datetime2", Scale: 7, Nullable: true}},
	{Name: "c_dt25", Type: types.Type{Kind: types.Time, Name: "datetime2", Scale: 5, Nullable: true}},
	{Name: "c_dto", Type: types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 7, Nullable: true}},
	{Name: "c_dto0", Type: types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 0, Nullable: true}},
	{Name: "c_dec", Type: types.Type{Kind: types.Decimal, Precision: 12, Scale: 3, Nullable: true}},
	{Name: "c_num", Type: types.Type{Kind: types.Decimal, Name: "numeric", Precision: 9, Scale: 2, Nullable: true}},
	{Name: "c_dec38", Type: types.Type{Kind: types.Decimal, Precision: 38, Scale: 10, Nullable: true}},
	{Name: "c_uid", Type: types.Type{Kind: types.UUID, Nullable: true}},
	{Name: "c_vb", Type: types.Type{Kind: types.Bytes, Name: "varbinary", MaxLen: 20, Nullable: true}},
	{Name: "c_nv", Type: types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 30, Nullable: true}},
	{Name: "c_v", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 10, Nullable: true}},
	{Name: "c_c", Type: types.Type{Kind: types.String, Name: "char", MaxLen: 4, Nullable: true}},
	{Name: "c_nc", Type: types.Type{Kind: types.String, Name: "nchar", MaxLen: 6, Nullable: true}},
	{Name: "c_bin", Type: types.Type{Kind: types.Bytes, Name: "binary", MaxLen: 8, Nullable: true}},
	{Name: "c_dec25", Type: types.Type{Kind: types.Decimal, Precision: 25, Scale: 5, Nullable: true}},
	{Name: "c_sn", Type: types.Type{Kind: types.String, Name: "sysname", MaxLen: 128, Nullable: true}},
}

var untypedCols = []catalog.Column{
	{Name: "c_i", Type: types.Type{Kind: types.Int32}},
	{Name: "c_b", Type: types.Type{Kind: types.Int64, Nullable: true}},
	{Name: "c_f", Type: types.Type{Kind: types.Float64, Nullable: true}},
	{Name: "c_bit", Type: types.Type{Kind: types.Bool, Nullable: true}},
	{Name: "c_g", Type: types.Type{Kind: types.UUID, Nullable: true}},
	{Name: "c_t", Type: types.Type{Kind: types.Time, Nullable: true}},
	{Name: "c_d", Type: types.Type{Kind: types.Decimal, Precision: 18, Scale: 2, Nullable: true}},
	{Name: "c_s", Type: types.Type{Kind: types.String, Nullable: true}},
	{Name: "c_x", Type: types.Type{Kind: types.Bytes, Nullable: true}},
	{Name: "c_d0", Type: types.Type{Kind: types.Decimal, Nullable: true}},
	{Name: "c_t0", Type: types.Type{Kind: types.Time, ScaleDeclared: true, Nullable: true}},
	{Name: "c_i8", Type: types.Type{Kind: types.Int8, Nullable: true}},
	{Name: "c_i16", Type: types.Type{Kind: types.Int16, Nullable: true}},
	{Name: "c_int2", Type: types.Type{Kind: types.Int32, Name: "integer", Nullable: true}},
	{Name: "c_dec2", Type: types.Type{Kind: types.Decimal, Name: "dec", Precision: 10, Scale: 2, Nullable: true}},
	{Name: "c_nv50", Type: types.Type{Kind: types.String, Name: "NVARCHAR(50)", MaxLen: 50, Nullable: true}},
	{Name: "c_p19", Type: types.Type{Kind: types.Decimal, Precision: 19, Scale: 4, Nullable: true}},
	{Name: "c_p20", Type: types.Type{Kind: types.Decimal, Precision: 20, Nullable: true}},
	{Name: "c_p28", Type: types.Type{Kind: types.Decimal, Precision: 28, Scale: 2, Nullable: true}},
	{Name: "c_p29", Type: types.Type{Kind: types.Decimal, Precision: 29, Scale: 2, Nullable: true}},
}

func (b typedBackend) Describe(ctx context.Context) (catalog.Schema, error) {
	s, err := b.Backend.Describe(ctx)
	s.Tables = append(s.Tables, catalog.Table{Name: "tu", Columns: untypedCols}, catalog.Table{
		Name: "tt", Columns: typedCols, PrimaryKey: []string{"c_int"},
		Indexes: []catalog.Index{{Name: "ix_tt_dec", Columns: []string{"c_dec", "c_v"}}},
	})
	return s, err
}

// sys.types and sys.systypes are SQL Server 2022's own rows and columns, and sys.columns names each column's type, precision, scale and length the way SQL Server does for the same table; each answer is SQL Server 2022's.
func TestSysTypesAndTheTypeIdsOfSysColumnsAreSqlServers(t *testing.T) {
	b := typedBackend{inmem.New()}
	if _, _, err := engine.Exec(context.Background(), b, "CREATE PROCEDURE pp @a int, @b sysname, @c nvarchar(10), @d decimal(10,2), @e uniqueidentifier, @f datetime2(3), @g bigint AS SELECT 1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := engine.Exec(context.Background(), b, "CREATE PROCEDURE pq @a integer, @b dec(10,2), @c NVARCHAR(20) AS SELECT 1"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ sql, rows, err string }{
		{`SELECT name, system_type_id, user_type_id, schema_id, principal_id, max_length, precision, scale, collation_name, CAST(is_nullable AS int), CAST(is_user_defined AS int), CAST(is_assembly_type AS int), default_object_id, rule_object_id, CAST(is_table_type AS int) FROM sys.types ORDER BY user_type_id`, "image|34|34|4|NULL|16|0|0|NULL|1|0|0|0|0|0 ; text|35|35|4|NULL|16|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; uniqueidentifier|36|36|4|NULL|16|0|0|NULL|1|0|0|0|0|0 ; date|40|40|4|NULL|3|10|0|NULL|1|0|0|0|0|0 ; time|41|41|4|NULL|5|16|7|NULL|1|0|0|0|0|0 ; datetime2|42|42|4|NULL|8|27|7|NULL|1|0|0|0|0|0 ; datetimeoffset|43|43|4|NULL|10|34|7|NULL|1|0|0|0|0|0 ; tinyint|48|48|4|NULL|1|3|0|NULL|1|0|0|0|0|0 ; smallint|52|52|4|NULL|2|5|0|NULL|1|0|0|0|0|0 ; int|56|56|4|NULL|4|10|0|NULL|1|0|0|0|0|0 ; smalldatetime|58|58|4|NULL|4|16|0|NULL|1|0|0|0|0|0 ; real|59|59|4|NULL|4|24|0|NULL|1|0|0|0|0|0 ; money|60|60|4|NULL|8|19|4|NULL|1|0|0|0|0|0 ; datetime|61|61|4|NULL|8|23|3|NULL|1|0|0|0|0|0 ; float|62|62|4|NULL|8|53|0|NULL|1|0|0|0|0|0 ; sql_variant|98|98|4|NULL|8016|0|0|NULL|1|0|0|0|0|0 ; ntext|99|99|4|NULL|16|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; bit|104|104|4|NULL|1|1|0|NULL|1|0|0|0|0|0 ; decimal|106|106|4|NULL|17|38|38|NULL|1|0|0|0|0|0 ; numeric|108|108|4|NULL|17|38|38|NULL|1|0|0|0|0|0 ; smallmoney|122|122|4|NULL|4|10|4|NULL|1|0|0|0|0|0 ; bigint|127|127|4|NULL|8|19|0|NULL|1|0|0|0|0|0 ; hierarchyid|240|128|4|NULL|892|0|0|NULL|1|0|1|0|0|0 ; geometry|240|129|4|NULL|-1|0|0|NULL|1|0|1|0|0|0 ; geography|240|130|4|NULL|-1|0|0|NULL|1|0|1|0|0|0 ; varbinary|165|165|4|NULL|8000|0|0|NULL|1|0|0|0|0|0 ; varchar|167|167|4|NULL|8000|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; binary|173|173|4|NULL|8000|0|0|NULL|1|0|0|0|0|0 ; char|175|175|4|NULL|8000|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; timestamp|189|189|4|NULL|8|0|0|NULL|0|0|0|0|0|0 ; nvarchar|231|231|4|NULL|8000|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; nchar|239|239|4|NULL|8000|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; xml|241|241|4|NULL|-1|0|0|NULL|1|0|0|0|0|0 ; sysname|231|256|4|NULL|256|0|0|SQL_Latin1_General_CP1_CI_AS|0|0|0|0|0|0", ""},
		{`SELECT name, system_type_id, user_type_id, schema_id, principal_id, max_length, precision, scale, collation_name, CAST(is_nullable AS int), CAST(is_user_defined AS int), CAST(is_assembly_type AS int), default_object_id, rule_object_id, CAST(is_table_type AS int) FROM sys.types`, "image|34|34|4|NULL|16|0|0|NULL|1|0|0|0|0|0 ; text|35|35|4|NULL|16|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; uniqueidentifier|36|36|4|NULL|16|0|0|NULL|1|0|0|0|0|0 ; date|40|40|4|NULL|3|10|0|NULL|1|0|0|0|0|0 ; time|41|41|4|NULL|5|16|7|NULL|1|0|0|0|0|0 ; datetime2|42|42|4|NULL|8|27|7|NULL|1|0|0|0|0|0 ; datetimeoffset|43|43|4|NULL|10|34|7|NULL|1|0|0|0|0|0 ; tinyint|48|48|4|NULL|1|3|0|NULL|1|0|0|0|0|0 ; smallint|52|52|4|NULL|2|5|0|NULL|1|0|0|0|0|0 ; int|56|56|4|NULL|4|10|0|NULL|1|0|0|0|0|0 ; smalldatetime|58|58|4|NULL|4|16|0|NULL|1|0|0|0|0|0 ; real|59|59|4|NULL|4|24|0|NULL|1|0|0|0|0|0 ; money|60|60|4|NULL|8|19|4|NULL|1|0|0|0|0|0 ; datetime|61|61|4|NULL|8|23|3|NULL|1|0|0|0|0|0 ; float|62|62|4|NULL|8|53|0|NULL|1|0|0|0|0|0 ; sql_variant|98|98|4|NULL|8016|0|0|NULL|1|0|0|0|0|0 ; ntext|99|99|4|NULL|16|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; bit|104|104|4|NULL|1|1|0|NULL|1|0|0|0|0|0 ; decimal|106|106|4|NULL|17|38|38|NULL|1|0|0|0|0|0 ; numeric|108|108|4|NULL|17|38|38|NULL|1|0|0|0|0|0 ; smallmoney|122|122|4|NULL|4|10|4|NULL|1|0|0|0|0|0 ; bigint|127|127|4|NULL|8|19|0|NULL|1|0|0|0|0|0 ; hierarchyid|240|128|4|NULL|892|0|0|NULL|1|0|1|0|0|0 ; geometry|240|129|4|NULL|-1|0|0|NULL|1|0|1|0|0|0 ; geography|240|130|4|NULL|-1|0|0|NULL|1|0|1|0|0|0 ; varbinary|165|165|4|NULL|8000|0|0|NULL|1|0|0|0|0|0 ; varchar|167|167|4|NULL|8000|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; binary|173|173|4|NULL|8000|0|0|NULL|1|0|0|0|0|0 ; char|175|175|4|NULL|8000|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; timestamp|189|189|4|NULL|8|0|0|NULL|0|0|0|0|0|0 ; nvarchar|231|231|4|NULL|8000|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; nchar|239|239|4|NULL|8000|0|0|SQL_Latin1_General_CP1_CI_AS|1|0|0|0|0|0 ; xml|241|241|4|NULL|-1|0|0|NULL|1|0|0|0|0|0 ; sysname|231|256|4|NULL|256|0|0|SQL_Latin1_General_CP1_CI_AS|0|0|0|0|0|0", ""},
		{`SELECT name, xtype, status, xusertype, length, xprec, xscale, tdefault, domain, uid, reserved, collationid, usertype, CAST(variable AS int), CAST(allownulls AS int), type, printfmt, prec, scale, collation FROM sys.systypes ORDER BY xusertype`, "image|34|0|34|16|0|0|0|0|4|0|NULL|20|0|1|34|NULL|NULL|NULL|NULL ; text|35|0|35|16|0|0|0|0|4|0|872468488|19|0|1|35|NULL|NULL|NULL|SQL_Latin1_General_CP1_CI_AS ; uniqueidentifier|36|0|36|16|0|0|0|0|4|0|NULL|0|0|1|37|NULL|16|NULL|NULL ; date|40|0|40|3|10|0|0|0|4|0|NULL|0|0|1|0|NULL|10|0|NULL ; time|41|0|41|5|16|7|0|0|4|0|NULL|0|0|1|0|NULL|16|7|NULL ; datetime2|42|0|42|8|27|7|0|0|4|0|NULL|0|0|1|0|NULL|27|7|NULL ; datetimeoffset|43|0|43|10|34|7|0|0|4|0|NULL|0|0|1|0|NULL|34|7|NULL ; tinyint|48|0|48|1|3|0|0|0|4|0|NULL|5|0|1|48|NULL|3|0|NULL ; smallint|52|0|52|2|5|0|0|0|4|0|NULL|6|0|1|52|NULL|5|0|NULL ; int|56|0|56|4|10|0|0|0|4|0|NULL|7|0|1|56|NULL|10|0|NULL ; smalldatetime|58|0|58|4|16|0|0|0|4|0|NULL|22|0|1|58|NULL|16|0|NULL ; real|59|0|59|4|24|0|0|0|4|0|NULL|23|0|1|59|NULL|24|NULL|NULL ; money|60|0|60|8|19|4|0|0|4|0|NULL|11|0|1|60|NULL|19|4|NULL ; datetime|61|0|61|8|23|3|0|0|4|0|NULL|12|0|1|61|NULL|23|3|NULL ; float|62|0|62|8|53|0|0|0|4|0|NULL|8|0|1|62|NULL|53|NULL|NULL ; sql_variant|98|0|98|8016|0|0|0|0|4|0|NULL|0|0|1|39|NULL|0|NULL|NULL ; ntext|99|0|99|16|0|0|0|0|4|0|872468488|0|0|1|35|NULL|NULL|NULL|SQL_Latin1_General_CP1_CI_AS ; bit|104|0|104|1|1|0|0|0|4|0|NULL|16|0|1|50|NULL|1|NULL|NULL ; decimal|106|0|106|17|38|38|0|0|4|0|NULL|24|0|1|55|NULL|38|38|NULL ; numeric|108|0|108|17|38|38|0|0|4|0|NULL|10|0|1|63|NULL|38|38|NULL ; smallmoney|122|0|122|4|10|4|0|0|4|0|NULL|21|0|1|122|NULL|10|4|NULL ; bigint|127|0|127|8|19|0|0|0|4|0|NULL|0|0|1|63|NULL|19|0|NULL ; hierarchyid|240|0|128|892|0|0|0|0|4|0|NULL|0|0|1|0|NULL|892|NULL|NULL ; geometry|240|0|129|-1|0|0|0|0|4|0|NULL|0|0|1|0|NULL|-1|NULL|NULL ; geography|240|0|130|-1|0|0|0|0|4|0|NULL|0|0|1|0|NULL|-1|NULL|NULL ; varbinary|165|0|165|8000|0|0|0|0|4|0|NULL|4|1|1|37|NULL|8000|NULL|NULL ; varchar|167|0|167|8000|0|0|0|0|4|0|872468488|2|1|1|39|NULL|8000|NULL|SQL_Latin1_General_CP1_CI_AS ; binary|173|0|173|8000|0|0|0|0|4|0|NULL|3|0|1|45|NULL|8000|NULL|NULL ; char|175|0|175|8000|0|0|0|0|4|0|872468488|1|0|1|47|NULL|8000|NULL|SQL_Latin1_General_CP1_CI_AS ; timestamp|189|1|189|8|0|0|0|0|4|0|NULL|80|0|0|45|NULL|8|NULL|NULL ; nvarchar|231|0|231|8000|0|0|0|0|4|0|872468488|0|1|1|39|NULL|4000|NULL|SQL_Latin1_General_CP1_CI_AS ; nchar|239|0|239|8000|0|0|0|0|4|0|872468488|0|0|1|47|NULL|4000|NULL|SQL_Latin1_General_CP1_CI_AS ; xml|241|0|241|-1|0|0|0|0|4|0|NULL|0|0|1|0|NULL|-1|NULL|NULL ; sysname|231|1|256|256|0|0|0|0|4|0|872468488|18|1|0|39|NULL|128|NULL|SQL_Latin1_General_CP1_CI_AS", ""},
		{`SELECT name, xtype, status, xusertype, length, xprec, xscale, tdefault, domain, uid, reserved, collationid, usertype, CAST(variable AS int), CAST(allownulls AS int), type, printfmt, prec, scale, collation FROM sys.systypes`, "image|34|0|34|16|0|0|0|0|4|0|NULL|20|0|1|34|NULL|NULL|NULL|NULL ; text|35|0|35|16|0|0|0|0|4|0|872468488|19|0|1|35|NULL|NULL|NULL|SQL_Latin1_General_CP1_CI_AS ; uniqueidentifier|36|0|36|16|0|0|0|0|4|0|NULL|0|0|1|37|NULL|16|NULL|NULL ; date|40|0|40|3|10|0|0|0|4|0|NULL|0|0|1|0|NULL|10|0|NULL ; time|41|0|41|5|16|7|0|0|4|0|NULL|0|0|1|0|NULL|16|7|NULL ; datetime2|42|0|42|8|27|7|0|0|4|0|NULL|0|0|1|0|NULL|27|7|NULL ; datetimeoffset|43|0|43|10|34|7|0|0|4|0|NULL|0|0|1|0|NULL|34|7|NULL ; tinyint|48|0|48|1|3|0|0|0|4|0|NULL|5|0|1|48|NULL|3|0|NULL ; smallint|52|0|52|2|5|0|0|0|4|0|NULL|6|0|1|52|NULL|5|0|NULL ; int|56|0|56|4|10|0|0|0|4|0|NULL|7|0|1|56|NULL|10|0|NULL ; smalldatetime|58|0|58|4|16|0|0|0|4|0|NULL|22|0|1|58|NULL|16|0|NULL ; real|59|0|59|4|24|0|0|0|4|0|NULL|23|0|1|59|NULL|24|NULL|NULL ; money|60|0|60|8|19|4|0|0|4|0|NULL|11|0|1|60|NULL|19|4|NULL ; datetime|61|0|61|8|23|3|0|0|4|0|NULL|12|0|1|61|NULL|23|3|NULL ; float|62|0|62|8|53|0|0|0|4|0|NULL|8|0|1|62|NULL|53|NULL|NULL ; sql_variant|98|0|98|8016|0|0|0|0|4|0|NULL|0|0|1|39|NULL|0|NULL|NULL ; ntext|99|0|99|16|0|0|0|0|4|0|872468488|0|0|1|35|NULL|NULL|NULL|SQL_Latin1_General_CP1_CI_AS ; bit|104|0|104|1|1|0|0|0|4|0|NULL|16|0|1|50|NULL|1|NULL|NULL ; decimal|106|0|106|17|38|38|0|0|4|0|NULL|24|0|1|55|NULL|38|38|NULL ; numeric|108|0|108|17|38|38|0|0|4|0|NULL|10|0|1|63|NULL|38|38|NULL ; smallmoney|122|0|122|4|10|4|0|0|4|0|NULL|21|0|1|122|NULL|10|4|NULL ; bigint|127|0|127|8|19|0|0|0|4|0|NULL|0|0|1|63|NULL|19|0|NULL ; hierarchyid|240|0|128|892|0|0|0|0|4|0|NULL|0|0|1|0|NULL|892|NULL|NULL ; geometry|240|0|129|-1|0|0|0|0|4|0|NULL|0|0|1|0|NULL|-1|NULL|NULL ; geography|240|0|130|-1|0|0|0|0|4|0|NULL|0|0|1|0|NULL|-1|NULL|NULL ; varbinary|165|0|165|8000|0|0|0|0|4|0|NULL|4|1|1|37|NULL|8000|NULL|NULL ; varchar|167|0|167|8000|0|0|0|0|4|0|872468488|2|1|1|39|NULL|8000|NULL|SQL_Latin1_General_CP1_CI_AS ; binary|173|0|173|8000|0|0|0|0|4|0|NULL|3|0|1|45|NULL|8000|NULL|NULL ; char|175|0|175|8000|0|0|0|0|4|0|872468488|1|0|1|47|NULL|8000|NULL|SQL_Latin1_General_CP1_CI_AS ; timestamp|189|1|189|8|0|0|0|0|4|0|NULL|80|0|0|45|NULL|8|NULL|NULL ; nvarchar|231|0|231|8000|0|0|0|0|4|0|872468488|0|1|1|39|NULL|4000|NULL|SQL_Latin1_General_CP1_CI_AS ; nchar|239|0|239|8000|0|0|0|0|4|0|872468488|0|0|1|47|NULL|4000|NULL|SQL_Latin1_General_CP1_CI_AS ; xml|241|0|241|-1|0|0|0|0|4|0|NULL|0|0|1|0|NULL|-1|NULL|NULL ; sysname|231|1|256|256|0|0|0|0|4|0|872468488|18|1|0|39|NULL|128|NULL|SQL_Latin1_General_CP1_CI_AS", ""},
		{`SELECT name, system_type_id, user_type_id, max_length, precision, scale FROM sys.columns WHERE object_id = OBJECT_ID('tt') ORDER BY column_id`, "c_int|56|56|4|10|0 ; c_big|127|127|8|19|0 ; c_small|52|52|2|5|0 ; c_tiny|48|48|1|3|0 ; c_bit|104|104|1|1|0 ; c_real|59|59|4|24|0 ; c_float|62|62|8|53|0 ; c_money|60|60|8|19|4 ; c_smoney|122|122|4|10|4 ; c_sdt|58|58|4|16|0 ; c_dt|61|61|8|23|3 ; c_date|40|40|3|10|0 ; c_time|41|41|5|16|7 ; c_time3|41|41|4|12|3 ; c_dt2|42|42|8|27|7 ; c_dt25|42|42|8|25|5 ; c_dto|43|43|10|34|7 ; c_dto0|43|43|8|26|0 ; c_dec|106|106|9|12|3 ; c_num|108|108|5|9|2 ; c_dec38|106|106|17|38|10 ; c_uid|36|36|16|0|0 ; c_vb|165|165|20|0|0 ; c_nv|231|231|60|0|0 ; c_v|167|167|10|0|0 ; c_c|175|175|4|0|0 ; c_nc|239|239|12|0|0 ; c_bin|173|173|8|0|0 ; c_dec25|106|106|13|25|5 ; c_sn|231|256|256|0|0", ""},
		{`SELECT name, system_type_id, user_type_id, max_length, precision, scale FROM sys.all_columns WHERE object_id = OBJECT_ID('tt') ORDER BY column_id`, "c_int|56|56|4|10|0 ; c_big|127|127|8|19|0 ; c_small|52|52|2|5|0 ; c_tiny|48|48|1|3|0 ; c_bit|104|104|1|1|0 ; c_real|59|59|4|24|0 ; c_float|62|62|8|53|0 ; c_money|60|60|8|19|4 ; c_smoney|122|122|4|10|4 ; c_sdt|58|58|4|16|0 ; c_dt|61|61|8|23|3 ; c_date|40|40|3|10|0 ; c_time|41|41|5|16|7 ; c_time3|41|41|4|12|3 ; c_dt2|42|42|8|27|7 ; c_dt25|42|42|8|25|5 ; c_dto|43|43|10|34|7 ; c_dto0|43|43|8|26|0 ; c_dec|106|106|9|12|3 ; c_num|108|108|5|9|2 ; c_dec38|106|106|17|38|10 ; c_uid|36|36|16|0|0 ; c_vb|165|165|20|0|0 ; c_nv|231|231|60|0|0 ; c_v|167|167|10|0|0 ; c_c|175|175|4|0|0 ; c_nc|239|239|12|0|0 ; c_bin|173|173|8|0|0 ; c_dec25|106|106|13|25|5 ; c_sn|231|256|256|0|0", ""},
		{`SELECT name, colid, xtype, length FROM sys.syscolumns WHERE id = OBJECT_ID('tt') ORDER BY colid`, "c_int|1|56|4 ; c_big|2|127|8 ; c_small|3|52|2 ; c_tiny|4|48|1 ; c_bit|5|104|1 ; c_real|6|59|4 ; c_float|7|62|8 ; c_money|8|60|8 ; c_smoney|9|122|4 ; c_sdt|10|58|4 ; c_dt|11|61|8 ; c_date|12|40|3 ; c_time|13|41|5 ; c_time3|14|41|4 ; c_dt2|15|42|8 ; c_dt25|16|42|8 ; c_dto|17|43|10 ; c_dto0|18|43|8 ; c_dec|19|106|9 ; c_num|20|108|5 ; c_dec38|21|106|17 ; c_uid|22|36|16 ; c_vb|23|165|20 ; c_nv|24|231|60 ; c_v|25|167|10 ; c_c|26|175|4 ; c_nc|27|239|12 ; c_bin|28|173|8 ; c_dec25|29|106|13 ; c_sn|30|231|256", ""},
		{`SELECT clmns.name AS [Name], CAST(clmns.is_nullable AS bit) AS [Nullable], usrt.name AS [DataType], ISNULL(baset.name, N'') AS [SystemType], CAST(CASE WHEN baset.name IN (N'nchar', N'nvarchar') AND clmns.max_length <> -1 THEN clmns.max_length/2 ELSE clmns.max_length END AS int) AS [Length], CAST(clmns.precision AS int) AS [NumericPrecision], CAST(clmns.scale AS int) AS [NumericScale], clmns.column_id AS [ID] FROM sys.tables AS tbl INNER JOIN sys.all_columns AS clmns ON clmns.object_id=tbl.object_id LEFT OUTER JOIN sys.types AS usrt ON usrt.user_type_id = clmns.user_type_id LEFT OUTER JOIN sys.types AS baset ON (baset.user_type_id = clmns.system_type_id and baset.user_type_id = baset.system_type_id) or ((baset.system_type_id = clmns.system_type_id) and (baset.user_type_id = clmns.user_type_id) and (baset.is_user_defined = 0) and (baset.is_assembly_type = 1)) WHERE (tbl.name=N'tt' and SCHEMA_NAME(tbl.schema_id)=N'dbo') ORDER BY clmns.column_id ASC`, "c_int|false|int|int|4|10|0|1 ; c_big|true|bigint|bigint|8|19|0|2 ; c_small|true|smallint|smallint|2|5|0|3 ; c_tiny|true|tinyint|tinyint|1|3|0|4 ; c_bit|true|bit|bit|1|1|0|5 ; c_real|true|real|real|4|24|0|6 ; c_float|true|float|float|8|53|0|7 ; c_money|true|money|money|8|19|4|8 ; c_smoney|true|smallmoney|smallmoney|4|10|4|9 ; c_sdt|true|smalldatetime|smalldatetime|4|16|0|10 ; c_dt|true|datetime|datetime|8|23|3|11 ; c_date|true|date|date|3|10|0|12 ; c_time|true|time|time|5|16|7|13 ; c_time3|true|time|time|4|12|3|14 ; c_dt2|true|datetime2|datetime2|8|27|7|15 ; c_dt25|true|datetime2|datetime2|8|25|5|16 ; c_dto|true|datetimeoffset|datetimeoffset|10|34|7|17 ; c_dto0|true|datetimeoffset|datetimeoffset|8|26|0|18 ; c_dec|true|decimal|decimal|9|12|3|19 ; c_num|true|numeric|numeric|5|9|2|20 ; c_dec38|true|decimal|decimal|17|38|10|21 ; c_uid|true|uniqueidentifier|uniqueidentifier|16|0|0|22 ; c_vb|true|varbinary|varbinary|20|0|0|23 ; c_nv|true|nvarchar|nvarchar|30|0|0|24 ; c_v|true|varchar|varchar|10|0|0|25 ; c_c|true|char|char|4|0|0|26 ; c_nc|true|nchar|nchar|6|0|0|27 ; c_bin|true|binary|binary|8|0|0|28 ; c_dec25|true|decimal|decimal|13|25|5|29 ; c_sn|true|sysname|nvarchar|128|0|0|30", ""},
		{`SELECT clmns.name AS [Name], ic.key_ordinal AS [ID], ISNULL(baset.name, N'') AS [DataType], CAST(clmns.precision AS int) AS [NumericPrecision], CAST(clmns.scale AS int) AS [NumericScale], i.name AS [Index] FROM sys.tables AS tbl INNER JOIN sys.indexes AS i ON (i.index_id > 0 and i.is_hypothetical = 0) AND (i.object_id=tbl.object_id) INNER JOIN sys.index_columns AS ic ON (ic.column_id > 0 and (ic.key_ordinal > 0 or ic.is_included_column != 0)) AND (ic.index_id=CAST(i.index_id AS int) AND ic.object_id=i.object_id) INNER JOIN sys.columns AS clmns ON clmns.object_id = ic.object_id and clmns.column_id = ic.column_id LEFT OUTER JOIN sys.types AS baset ON (baset.user_type_id = clmns.system_type_id and baset.user_type_id = baset.system_type_id) or ((baset.system_type_id = clmns.system_type_id) and (baset.user_type_id = clmns.user_type_id) and (baset.is_user_defined = 0) and (baset.is_assembly_type = 1)) WHERE (tbl.name=N'tt' and SCHEMA_NAME(tbl.schema_id)=N'dbo') ORDER BY i.index_id, ic.key_ordinal`, "c_int|1|int|10|0|PK_tt ; c_dec|1|decimal|12|3|ix_tt_dec ; c_v|2|varchar|0|0|ix_tt_dec", ""},
		{`SELECT i.name, c.name, ty.name, c.max_length, c.precision, c.scale FROM sys.indexes i INNER JOIN sys.index_columns ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id INNER JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id INNER JOIN sys.types ty ON ty.user_type_id = c.user_type_id WHERE i.object_id = OBJECT_ID('tt') ORDER BY i.index_id, ic.key_ordinal`, "PK_tt|c_int|int|4|10|0 ; ix_tt_dec|c_dec|decimal|9|12|3 ; ix_tt_dec|c_v|varchar|10|0|0", ""},
		{`SELECT c.name AS COLUMN_NAME, ty.name AS TYPE_NAME, c.max_length AS COLUMN_SIZE, c.precision, c.scale, c.is_nullable FROM sys.columns c INNER JOIN sys.types ty ON c.system_type_id = ty.system_type_id AND c.user_type_id = ty.user_type_id WHERE c.object_id = OBJECT_ID(N'dbo.tt') ORDER BY c.column_id`, "c_int|int|4|10|0|false ; c_big|bigint|8|19|0|true ; c_small|smallint|2|5|0|true ; c_tiny|tinyint|1|3|0|true ; c_bit|bit|1|1|0|true ; c_real|real|4|24|0|true ; c_float|float|8|53|0|true ; c_money|money|8|19|4|true ; c_smoney|smallmoney|4|10|4|true ; c_sdt|smalldatetime|4|16|0|true ; c_dt|datetime|8|23|3|true ; c_date|date|3|10|0|true ; c_time|time|5|16|7|true ; c_time3|time|4|12|3|true ; c_dt2|datetime2|8|27|7|true ; c_dt25|datetime2|8|25|5|true ; c_dto|datetimeoffset|10|34|7|true ; c_dto0|datetimeoffset|8|26|0|true ; c_dec|decimal|9|12|3|true ; c_num|numeric|5|9|2|true ; c_dec38|decimal|17|38|10|true ; c_uid|uniqueidentifier|16|0|0|true ; c_vb|varbinary|20|0|0|true ; c_nv|nvarchar|60|0|0|true ; c_v|varchar|10|0|0|true ; c_c|char|4|0|0|true ; c_nc|nchar|12|0|0|true ; c_bin|binary|8|0|0|true ; c_dec25|decimal|13|25|5|true ; c_sn|sysname|256|0|0|true", ""},
		{`SELECT t.name AS TABLE_NAME, c.name AS COLUMN_NAME, ty.name AS DATA_TYPE, c.column_id AS ORDINAL_POSITION, CASE WHEN ty.name IN ('nvarchar', 'nchar') THEN c.max_length / 2 ELSE c.max_length END AS CHAR_LEN FROM sys.tables t JOIN sys.schemas s ON t.schema_id = s.schema_id JOIN sys.columns c ON c.object_id = t.object_id JOIN sys.types ty ON c.system_type_id = ty.system_type_id AND ty.user_type_id = ty.system_type_id WHERE s.name = 'dbo' AND t.name = 'tt' ORDER BY c.column_id`, "tt|c_int|int|1|4 ; tt|c_big|bigint|2|8 ; tt|c_small|smallint|3|2 ; tt|c_tiny|tinyint|4|1 ; tt|c_bit|bit|5|1 ; tt|c_real|real|6|4 ; tt|c_float|float|7|8 ; tt|c_money|money|8|8 ; tt|c_smoney|smallmoney|9|4 ; tt|c_sdt|smalldatetime|10|4 ; tt|c_dt|datetime|11|8 ; tt|c_date|date|12|3 ; tt|c_time|time|13|5 ; tt|c_time3|time|14|4 ; tt|c_dt2|datetime2|15|8 ; tt|c_dt25|datetime2|16|8 ; tt|c_dto|datetimeoffset|17|10 ; tt|c_dto0|datetimeoffset|18|8 ; tt|c_dec|decimal|19|9 ; tt|c_num|numeric|20|5 ; tt|c_dec38|decimal|21|17 ; tt|c_uid|uniqueidentifier|22|16 ; tt|c_vb|varbinary|23|20 ; tt|c_nv|nvarchar|24|30 ; tt|c_v|varchar|25|10 ; tt|c_c|char|26|4 ; tt|c_nc|nchar|27|6 ; tt|c_bin|binary|28|8 ; tt|c_dec25|decimal|29|13 ; tt|c_sn|nvarchar|30|128", ""},
		{`SELECT ty.name FROM sys.types ty WHERE ty.system_type_id = 231 ORDER BY ty.user_type_id`, "nvarchar ; sysname", ""},
		{`SELECT name FROM sys.types WHERE is_assembly_type = 1 ORDER BY user_type_id`, "hierarchyid ; geometry ; geography", ""},
		{`SELECT name, collation_name FROM sys.types WHERE collation_name IS NOT NULL ORDER BY user_type_id`, "text|SQL_Latin1_General_CP1_CI_AS ; ntext|SQL_Latin1_General_CP1_CI_AS ; varchar|SQL_Latin1_General_CP1_CI_AS ; char|SQL_Latin1_General_CP1_CI_AS ; nvarchar|SQL_Latin1_General_CP1_CI_AS ; nchar|SQL_Latin1_General_CP1_CI_AS ; sysname|SQL_Latin1_General_CP1_CI_AS", ""},
		{`SELECT COUNT(*) FROM sys.types WHERE is_user_defined = 0`, "34", ""},
		{`SELECT name, max_length, precision, scale FROM sys.types WHERE name IN ('int', 'bigint', 'decimal', 'datetime2', 'nvarchar', 'varchar', 'money', 'time', 'uniqueidentifier', 'varbinary', 'bit', 'float', 'xml', 'sql_variant') ORDER BY user_type_id`, "uniqueidentifier|16|0|0 ; time|5|16|7 ; datetime2|8|27|7 ; int|4|10|0 ; money|8|19|4 ; float|8|53|0 ; sql_variant|8016|0|0 ; bit|1|1|0 ; decimal|17|38|38 ; bigint|8|19|0 ; varbinary|8000|0|0 ; varchar|8000|0|0 ; nvarchar|8000|0|0 ; xml|-1|0|0", ""},
		{`SELECT name FROM sys.types WHERE name LIKE 'date%' ORDER BY name`, "date ; datetime ; datetime2 ; datetimeoffset", ""},
		{`SELECT COUNT(*) FROM sys.types ty JOIN sys.columns c ON c.user_type_id = ty.user_type_id WHERE c.object_id = OBJECT_ID('tt')`, "30", ""},
		{`SELECT ty.name, COUNT(*) FROM sys.columns c JOIN sys.types ty ON c.user_type_id = ty.user_type_id WHERE c.object_id = OBJECT_ID('tt') GROUP BY ty.name ORDER BY ty.name`, "bigint|1 ; binary|1 ; bit|1 ; char|1 ; date|1 ; datetime|1 ; datetime2|2 ; datetimeoffset|2 ; decimal|3 ; float|1 ; int|1 ; money|1 ; nchar|1 ; numeric|1 ; nvarchar|1 ; real|1 ; smalldatetime|1 ; smallint|1 ; smallmoney|1 ; sysname|1 ; time|2 ; tinyint|1 ; uniqueidentifier|1 ; varbinary|1 ; varchar|1", ""},
		{`SELECT c.name FROM sys.columns c WHERE c.object_id = OBJECT_ID('tt') AND c.user_type_id IN (SELECT user_type_id FROM sys.types WHERE name IN ('datetime2', 'time')) ORDER BY c.column_id`, "c_time ; c_time3 ; c_dt2 ; c_dt25", ""},
		{`SELECT c.name FROM sys.columns c WHERE c.object_id = OBJECT_ID('tt') AND EXISTS (SELECT 1 FROM sys.types ty WHERE ty.user_type_id = c.user_type_id AND ty.name = 'decimal') ORDER BY c.column_id`, "c_dec ; c_dec38 ; c_dec25", ""},
		{`SELECT c.name, c.system_type_id, c.user_type_id, c.max_length, c.precision, c.scale, ty.name FROM sys.columns c JOIN sys.types ty ON ty.user_type_id = c.user_type_id WHERE c.object_id = OBJECT_ID('tu') ORDER BY c.column_id`, "c_i|56|56|4|10|0|int ; c_b|127|127|8|19|0|bigint ; c_f|62|62|8|53|0|float ; c_bit|104|104|1|1|0|bit ; c_g|36|36|16|0|0|uniqueidentifier ; c_t|42|42|8|27|7|datetime2 ; c_d|106|106|9|18|2|decimal ; c_s|231|231|-1|0|0|nvarchar ; c_x|165|165|-1|0|0|varbinary ; c_d0|106|106|9|18|0|decimal ; c_t0|42|42|6|19|0|datetime2 ; c_i8|48|48|1|3|0|tinyint ; c_i16|52|52|2|5|0|smallint ; c_int2|56|56|4|10|0|int ; c_dec2|106|106|9|10|2|decimal ; c_nv50|231|231|100|0|0|nvarchar ; c_p19|106|106|9|19|4|decimal ; c_p20|106|106|13|20|0|decimal ; c_p28|106|106|13|28|2|decimal ; c_p29|106|106|17|29|2|decimal", ""},
		{`SELECT COL_LENGTH('tu', 'c_i'), COL_LENGTH('tu', 'c_b'), COL_LENGTH('tu', 'c_t'), COL_LENGTH('tu', 'c_d'), COL_LENGTH('tu', 'c_s'), COL_LENGTH('tu', 'c_x')`, "4|8|8|9|-1|-1", ""},
		{`SELECT COL_LENGTH('tt', 'c_dec'), COL_LENGTH('tt', 'c_dt2'), COL_LENGTH('tt', 'c_nv'), COL_LENGTH('tt', 'c_int'), COL_LENGTH('tt', 'c_date'), COL_LENGTH('tt', 'c_time3'), COL_LENGTH('tt', 'c_sdt'), COL_LENGTH('tt', 'c_tiny'), COL_LENGTH('tt', 'c_small')`, "9|8|60|4|3|4|4|1|2", ""},
		{`SELECT TYPE_NAME(256), TYPE_NAME(189), TYPE_NAME(128), TYPE_NAME(129), TYPE_NAME(130), TYPE_NAME(231), TYPE_ID('sysname'), TYPE_ID('hierarchyid'), TYPE_ID('timestamp'), TYPE_ID('NVARCHAR'), TYPE_ID('nosuch')`, "sysname|timestamp|hierarchyid|geometry|geography|nvarchar|256|128|189|231|NULL", ""},
		{`SELECT TYPE_NAME(user_type_id), TYPE_NAME(system_type_id) FROM sys.columns WHERE object_id = OBJECT_ID('tu') AND column_id IN (1, 8)`, "int|int ; nvarchar|nvarchar", ""},
		{`SELECT COLUMNPROPERTY(OBJECT_ID('tt'), 'c_dec', 'precision'), COLUMNPROPERTY(OBJECT_ID('tt'), 'c_dec', 'scale'), COLUMNPROPERTY(OBJECT_ID('tt'), 'c_time3', 'scale')`, "12|3|3", ""},
		{`SELECT c.name, c.system_type_id, c.user_type_id, c.max_length, c.precision, c.scale, ty.name FROM sys.columns c JOIN sys.types ty ON ty.user_type_id = c.user_type_id WHERE c.object_id = OBJECT_ID('tu') AND c.column_id > 9 ORDER BY c.column_id`, "c_d0|106|106|9|18|0|decimal ; c_t0|42|42|6|19|0|datetime2 ; c_i8|48|48|1|3|0|tinyint ; c_i16|52|52|2|5|0|smallint ; c_int2|56|56|4|10|0|int ; c_dec2|106|106|9|10|2|decimal ; c_nv50|231|231|100|0|0|nvarchar ; c_p19|106|106|9|19|4|decimal ; c_p20|106|106|13|20|0|decimal ; c_p28|106|106|13|28|2|decimal ; c_p29|106|106|17|29|2|decimal", ""},
		{`SELECT c.name, c.system_type_id, c.user_type_id, c.max_length, c.precision, c.scale, ty.name FROM sys.columns c JOIN sys.types ty ON ty.user_type_id = c.user_type_id WHERE c.object_id = OBJECT_ID('tt') AND c.column_id > 28 ORDER BY c.column_id`, "c_dec25|106|106|13|25|5|decimal ; c_sn|231|256|256|0|0|sysname", ""},
		{`SELECT p.name, p.parameter_id, p.system_type_id, p.user_type_id FROM sys.parameters p WHERE p.object_id = OBJECT_ID('pp') ORDER BY p.parameter_id`, "@a|1|56|56 ; @b|2|231|256 ; @c|3|231|231 ; @d|4|106|106 ; @e|5|36|36 ; @f|6|42|42 ; @g|7|127|127", ""},
		{`SELECT p.name, ty.name FROM sys.parameters p JOIN sys.types ty ON ty.user_type_id = p.user_type_id WHERE p.object_id = OBJECT_ID('pp') ORDER BY p.parameter_id`, "@a|int ; @b|sysname ; @c|nvarchar ; @d|decimal ; @e|uniqueidentifier ; @f|datetime2 ; @g|bigint", ""},
		{`SELECT p.name, p.system_type_id, p.user_type_id, ty.name FROM sys.parameters p JOIN sys.types ty ON ty.user_type_id = p.user_type_id WHERE p.object_id = OBJECT_ID('pq') ORDER BY p.parameter_id`, "@a|56|56|int ; @b|106|106|decimal ; @c|231|231|nvarchar", ""},
	} {
		rows, err := queryRows(b, c.sql)
		got := ""
		if err != nil {
			got = sqlErrorText(err)
		}
		if rowText(rows) != c.rows || got != c.err {
			t.Errorf("%s\n got rows %q error %q\nwant rows %q error %q", c.sql, rowText(rows), got, c.rows, c.err)
		}
	}
}

func queryRows(b tds.Backend, sql string) ([][]any, error) {
	rs, err := engine.Query(context.Background(), b, sql)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var rows [][]any
	for rs.Next() {
		v, verr := rs.Values()
		if verr != nil {
			return rows, verr
		}
		rows = append(rows, v)
	}
	return rows, rs.Err()
}

// The columns of sys.types and sys.systypes carry the types SQL Server declares for them: tinyint, smallint, int and bit are not widened, and a column SQL Server allows NULL in does too.
func TestTheColumnsOfSysTypesAndSysSystypesAreOfSqlServersTypes(t *testing.T) {
	b := typedBackend{inmem.New()}
	type col struct {
		name string
		kind types.Kind
		null bool
	}
	for _, c := range []struct {
		sql  string
		want []col
	}{
		{"SELECT * FROM sys.types", []col{
			{"name", types.String, false}, {"system_type_id", types.Int8, false}, {"user_type_id", types.Int32, false}, {"schema_id", types.Int32, false},
			{"principal_id", types.Int32, true}, {"max_length", types.Int16, false}, {"precision", types.Int8, false}, {"scale", types.Int8, false},
			{"collation_name", types.String, true}, {"is_nullable", types.Bool, true}, {"is_user_defined", types.Bool, false},
			{"is_assembly_type", types.Bool, false}, {"default_object_id", types.Int32, false}, {"rule_object_id", types.Int32, false}, {"is_table_type", types.Bool, false},
		}},
		{"SELECT * FROM sys.systypes", []col{
			{"name", types.String, false}, {"xtype", types.Int8, false}, {"status", types.Int8, true}, {"xusertype", types.Int16, true},
			{"length", types.Int16, false}, {"xprec", types.Int8, false}, {"xscale", types.Int8, false}, {"tdefault", types.Int32, false},
			{"domain", types.Int32, false}, {"uid", types.Int16, true}, {"reserved", types.Int16, true}, {"collationid", types.Int32, true},
			{"usertype", types.Int16, true}, {"variable", types.Bool, false}, {"allownulls", types.Bool, true}, {"type", types.Int8, false},
			{"printfmt", types.String, true}, {"prec", types.Int16, true}, {"scale", types.Int8, true}, {"collation", types.String, true},
		}},
	} {
		rs, err := engine.Query(context.Background(), b, c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		cols := rs.Columns()
		rs.Close()
		if len(cols) != len(c.want) {
			t.Errorf("%s: %d columns, want %d", c.sql, len(cols), len(c.want))
			continue
		}
		for i, w := range c.want {
			if cols[i].Name != w.name || cols[i].Type.Kind != w.kind || cols[i].Type.Nullable != w.null {
				t.Errorf("%s column %d: got %s kind %v nullable %v, want %s kind %v nullable %v", c.sql, i+1, cols[i].Name, cols[i].Type.Kind, cols[i].Type.Nullable, w.name, w.kind, w.null)
			}
		}
	}
}
