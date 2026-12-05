// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

type discoveryBackend struct{ typedBackend }

func (b discoveryBackend) Describe(ctx context.Context) (catalog.Schema, error) {
	s, err := b.typedBackend.Describe(ctx)
	s.Tables = append(s.Tables,
		catalog.Table{Name: "tp", Columns: []catalog.Column{
			{Name: "id", Type: types.Type{Kind: types.Int32}},
			{Name: "nm", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 10}},
		}, PrimaryKey: []string{"id"}, Indexes: []catalog.Index{
			{Name: "IX_tp_nm", Columns: []string{"nm"}},
			{Name: "UQ_tp_nm", Columns: []string{"nm"}, Unique: true},
		}},
		catalog.Table{Name: "tc", Columns: []catalog.Column{
			{Name: "id", Type: types.Type{Kind: types.Int32}, Identity: true},
			{Name: "pid", Type: types.Type{Kind: types.Int32}},
			{Name: "qty", Type: types.Type{Kind: types.Int32}, Default: "((5))"},
			{Name: "total", Type: types.Type{Kind: types.Int32, Nullable: true}, Computed: "([qty]*(2))"},
			{Name: "note", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 20, Nullable: true}},
		}, PrimaryKey: []string{"id"},
			ForeignKeys: []catalog.ForeignKey{{Columns: []string{"pid"}, RefTable: "tp", RefColumns: []string{"id"}}},
			Checks: []catalog.Check{
				{Name: "CK_tc_qty", Expression: "([qty]>(0))"},
				{Name: "CK_tc_two", Expression: "([qty]>=(0) AND [pid]>=(0))"},
				{Name: "CK_tc_note", Expression: "([note]<>'qty')"},
				{Name: "CK_tc_rng", Expression: "([qty]>(0) AND [qty]<(100))"},
			}},
		catalog.Table{Name: "tr", Columns: []catalog.Column{
			{Name: "id", Type: types.Type{Kind: types.Int32}},
			{Name: "nm", Type: types.Type{Kind: types.String, Name: "varchar", MaxLen: 10}, Default: "('x')"},
		}, PrimaryKey: []string{"id"}, ForeignKeys: []catalog.ForeignKey{{Columns: []string{"nm"}, RefTable: "tp", RefColumns: []string{"nm"}}},
			Checks: []catalog.Check{{Name: "CK_tr_id", Expression: "([id]>(0))"}}},
		catalog.Table{Name: "th", Columns: []catalog.Column{
			{Name: "a", Type: types.Type{Kind: types.Int32, Nullable: true}},
			{Name: "b", Type: types.Type{Kind: types.String, Name: "text", Nullable: true}},
		}, Indexes: []catalog.Index{{Name: "IX_th_a", Columns: []string{"a"}}}},
		catalog.Table{Name: "tx", Columns: []catalog.Column{
			{Name: "c_text", Type: types.Type{Kind: types.String, Name: "text", Nullable: true}},
			{Name: "c_ntext", Type: types.Type{Kind: types.String, Name: "ntext", Nullable: true}},
			{Name: "c_image", Type: types.Type{Kind: types.Bytes, Name: "image", Nullable: true}},
			{Name: "c_xml", Type: types.Type{Kind: types.String, Name: "xml", Nullable: true}},
			{Name: "c_vmax", Type: types.Type{Kind: types.String, Name: "varchar", Nullable: true}},
			{Name: "c_nvmax", Type: types.Type{Kind: types.String, Name: "nvarchar", Nullable: true}},
			{Name: "c_vbmax", Type: types.Type{Kind: types.Bytes, Name: "varbinary", Nullable: true}},
			{Name: "c_uid", Type: types.Type{Kind: types.UUID, Nullable: true}},
			{Name: "c_bit", Type: types.Type{Kind: types.Bool, Nullable: true}},
			{Name: "c_dtoff", Type: types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 2, Nullable: true}},
			{Name: "c_time", Type: types.Type{Kind: types.Time, Name: "time", Scale: 5, Nullable: true}},
			{Name: "c_dt2", Type: types.Type{Kind: types.Time, Name: "datetime2", Scale: 1, Nullable: true}},
			{Name: "c_date", Type: types.Type{Kind: types.Time, Name: "date", Nullable: true}},
			{Name: "c_sdt", Type: types.Type{Kind: types.Time, Name: "smalldatetime", Nullable: true}},
			{Name: "c_dt", Type: types.Type{Kind: types.Time, Name: "datetime", Nullable: true}},
			{Name: "c_f24", Type: types.Type{Kind: types.Float64, Name: "real", Nullable: true}},
			{Name: "c_f53", Type: types.Type{Kind: types.Float64, Name: "float", Nullable: true}},
			{Name: "c_real", Type: types.Type{Kind: types.Float64, Name: "real", Nullable: true}},
			{Name: "c_dec", Type: types.Type{Kind: types.Decimal, Name: "decimal", Precision: 10, Scale: 3, Nullable: true}},
			{Name: "c_num", Type: types.Type{Kind: types.Decimal, Name: "numeric", Precision: 5, Nullable: true}},
			{Name: "c_mon", Type: types.Type{Kind: types.Decimal, Name: "money", Precision: 19, Scale: 4, Nullable: true}},
			{Name: "c_smon", Type: types.Type{Kind: types.Decimal, Name: "smallmoney", Precision: 10, Scale: 4, Nullable: true}},
			{Name: "c_tiny", Type: types.Type{Kind: types.Int8, Name: "tinyint", Nullable: true}},
			{Name: "c_small", Type: types.Type{Kind: types.Int16, Name: "smallint", Nullable: true}},
			{Name: "c_int", Type: types.Type{Kind: types.Int32, Nullable: true}},
			{Name: "c_big", Type: types.Type{Kind: types.Int64, Nullable: true}},
			{Name: "c_char", Type: types.Type{Kind: types.String, Name: "char", MaxLen: 5, Nullable: true}},
			{Name: "c_nchar", Type: types.Type{Kind: types.String, Name: "nchar", MaxLen: 7, Nullable: true}},
			{Name: "c_bin", Type: types.Type{Kind: types.Bytes, Name: "binary", MaxLen: 4, Nullable: true}},
			{Name: "c_vbin", Type: types.Type{Kind: types.Bytes, Name: "varbinary", MaxLen: 9, Nullable: true}},
			{Name: "c_sn", Type: types.Type{Kind: types.String, Name: "sysname", MaxLen: 128, Nullable: true}},
			{Name: "c_ts", Type: types.Type{Kind: types.Bytes, Name: "timestamp"}},
			{Name: "c_var", Type: types.Type{Kind: types.Bytes, Name: "sql_variant", Nullable: true}},
		}},
		catalog.Table{Name: "tz", Columns: []catalog.Column{{Name: "c", Type: types.Type{Kind: types.String, Name: "ntext", Nullable: true}}}},
		catalog.Table{Name: "ti", Columns: []catalog.Column{{Name: "c", Type: types.Type{Kind: types.Bytes, Name: "image", Nullable: true}}}},
		catalog.Table{Name: "tq", Columns: []catalog.Column{
			{Name: "a", Type: types.Type{Kind: types.Int32}},
			{Name: "b", Type: types.Type{Kind: types.Int32}, Identity: true},
		}, PrimaryKey: []string{"a"}, Indexes: []catalog.Index{
			{Name: "PK_tq", Columns: []string{"a"}, Unique: true, Primary: true},
			{Name: "CX_tq", Columns: []string{"b"}, Clustered: true},
		}},
		catalog.Table{Name: "tm", Columns: []catalog.Column{
			{Name: "a", Type: types.Type{Kind: types.Int32}},
			{Name: "b", Type: types.Type{Kind: types.Int32}},
		}, PrimaryKey: []string{"a", "b"}},
		catalog.Table{Name: "tn", Columns: []catalog.Column{
			{Name: "a", Type: types.Type{Kind: types.Int32}},
			{Name: "b", Type: types.Type{Kind: types.Int32}},
		}, ForeignKeys: []catalog.ForeignKey{{Columns: []string{"a", "b"}, RefTable: "tm", RefColumns: []string{"a", "b"}}}},
	)
	return s, err
}

func newDiscoveryBackend(t *testing.T) discoveryBackend {
	t.Helper()
	b := discoveryBackend{typedBackend{inmem.New()}}
	for _, ddl := range []string{
		"CREATE PROCEDURE pp @a int, @b sysname, @c nvarchar(10), @d decimal(10,2), @e uniqueidentifier, @f datetime2(3), @g bigint AS SELECT 1",
		"CREATE PROCEDURE pq @a integer, @b dec(10,2), @c NVARCHAR(20), @d datetime2(0) AS SELECT 1",
		"CREATE VIEW vv AS SELECT c_int, c_big FROM tt",
	} {
		if _, _, err := engine.Exec(context.Background(), b, ddl); err != nil {
			t.Fatalf("%s: %v", ddl, err)
		}
	}
	if err := b.PutRoutine(context.Background(), &tds.Routine{Name: "fn1", Kind: tds.RoutineFunc, Body: "BEGIN RETURN 1 END"}); err != nil {
		t.Fatal(err)
	}
	return b
}

type discoveryCase struct{ sql, rows, err string }

func runDiscoveryCases(t *testing.T, cases []discoveryCase) {
	t.Helper()
	b := newDiscoveryBackend(t)
	for _, c := range cases {
		rows, err := queryRows(b, c.sql)
		got := ""
		if err != nil {
			got = sqlErrorText(err)
		}
		if g := bitsAsNumbers(rowText(rows)); g != c.rows || got != c.err {
			t.Errorf("%s\n got rows %q error %q\nwant rows %q error %q", c.sql, g, got, c.rows, c.err)
		}
	}
}

func bitsAsNumbers(text string) string {
	rows := strings.Split(text, " ; ")
	for i, r := range rows {
		cells := strings.Split(r, "|")
		for j, c := range cells {
			switch c {
			case "true":
				cells[j] = "1"
			case "false":
				cells[j] = "0"
			}
		}
		rows[i] = strings.Join(cells, "|")
	}
	return strings.Join(rows, " ; ")
}

// The catalog views SSMS, Tableau and Power BI read answer the columns SQL Server 2022 has, in its order and of its types.
func TestTheColumnsOfTheCatalogViewsAreSqlServers(t *testing.T) {
	kinds := map[string]types.Kind{
		"sysname": types.String, "nvarchar": types.String, "varchar": types.String, "char": types.String,
		"int": types.Int32, "tinyint": types.Int8, "smallint": types.Int16, "bigint": types.Int64,
		"bit": types.Bool, "datetime": types.Time, "varbinary": types.Bytes, "sql_variant": types.Int64,
	}
	b := newDiscoveryBackend(t)
	for view, want := range map[string]string{
		"objects":             "name:sysname:0,object_id:int:0,principal_id:int:1,schema_id:int:0,parent_object_id:int:0,type:char:1,type_desc:nvarchar:1,create_date:datetime:0,modify_date:datetime:0,is_ms_shipped:bit:0,is_published:bit:0,is_schema_published:bit:0",
		"all_objects":         "name:sysname:0,object_id:int:0,principal_id:int:1,schema_id:int:0,parent_object_id:int:0,type:char:1,type_desc:nvarchar:1,create_date:datetime:0,modify_date:datetime:0,is_ms_shipped:bit:1,is_published:bit:1,is_schema_published:bit:1",
		"views":               "name:sysname:0,object_id:int:0,principal_id:int:1,schema_id:int:0,parent_object_id:int:0,type:char:1,type_desc:nvarchar:1,create_date:datetime:0,modify_date:datetime:0,is_ms_shipped:bit:0,is_published:bit:0,is_schema_published:bit:0,is_replicated:bit:1,has_replication_filter:bit:1,has_opaque_metadata:bit:0,has_unchecked_assembly_data:bit:0,with_check_option:bit:0,is_date_correlation_view:bit:0,is_tracked_by_cdc:bit:1,has_snapshot:bit:1,ledger_view_type:tinyint:1,ledger_view_type_desc:nvarchar:1,is_dropped_ledger_view:bit:1",
		"all_views":           "name:sysname:0,object_id:int:0,principal_id:int:1,schema_id:int:0,parent_object_id:int:0,type:char:0,type_desc:nvarchar:1,create_date:datetime:0,modify_date:datetime:0,is_ms_shipped:bit:1,is_published:bit:1,is_schema_published:bit:1,is_replicated:bit:1,has_replication_filter:bit:1,has_opaque_metadata:bit:1,has_unchecked_assembly_data:bit:1,with_check_option:bit:1,is_date_correlation_view:bit:1,is_tracked_by_cdc:bit:1,has_snapshot:bit:1,ledger_view_type:tinyint:1,ledger_view_type_desc:nvarchar:1,is_dropped_ledger_view:bit:1",
		"procedures":          "name:sysname:0,object_id:int:0,principal_id:int:1,schema_id:int:0,parent_object_id:int:0,type:char:1,type_desc:nvarchar:1,create_date:datetime:0,modify_date:datetime:0,is_ms_shipped:bit:0,is_published:bit:0,is_schema_published:bit:0,is_auto_executed:bit:0,is_execution_replicated:bit:1,is_repl_serializable_only:bit:1,skips_repl_constraints:bit:1",
		"indexes":             "object_id:int:0,name:sysname:1,index_id:int:0,type:tinyint:0,type_desc:nvarchar:1,is_unique:bit:1,data_space_id:int:1,ignore_dup_key:bit:1,is_primary_key:bit:1,is_unique_constraint:bit:1,fill_factor:tinyint:0,is_padded:bit:1,is_disabled:bit:1,is_hypothetical:bit:1,is_ignored_in_optimization:bit:1,allow_row_locks:bit:1,allow_page_locks:bit:1,has_filter:bit:1,filter_definition:nvarchar:1,compression_delay:int:1,suppress_dup_key_messages:bit:1,auto_created:bit:1,optimize_for_sequential_key:bit:1",
		"key_constraints":     "name:sysname:0,object_id:int:0,principal_id:int:1,schema_id:int:0,parent_object_id:int:0,type:char:1,type_desc:nvarchar:1,create_date:datetime:0,modify_date:datetime:0,is_ms_shipped:bit:0,is_published:bit:0,is_schema_published:bit:0,unique_index_id:int:1,is_system_named:bit:0,is_enforced:bit:1",
		"foreign_keys":        "name:sysname:0,object_id:int:0,principal_id:int:1,schema_id:int:0,parent_object_id:int:0,type:char:1,type_desc:nvarchar:1,create_date:datetime:0,modify_date:datetime:0,is_ms_shipped:bit:0,is_published:bit:0,is_schema_published:bit:0,referenced_object_id:int:1,key_index_id:int:1,is_disabled:bit:0,is_not_for_replication:bit:0,is_not_trusted:bit:0,delete_referential_action:tinyint:1,delete_referential_action_desc:nvarchar:1,update_referential_action:tinyint:1,update_referential_action_desc:nvarchar:1,is_system_named:bit:0",
		"check_constraints":   "name:sysname:0,object_id:int:0,principal_id:int:1,schema_id:int:0,parent_object_id:int:0,type:char:1,type_desc:nvarchar:1,create_date:datetime:0,modify_date:datetime:0,is_ms_shipped:bit:0,is_published:bit:0,is_schema_published:bit:0,is_disabled:bit:0,is_not_for_replication:bit:0,is_not_trusted:bit:0,parent_column_id:int:0,definition:nvarchar:1,uses_database_collation:bit:1,is_system_named:bit:0",
		"default_constraints": "name:sysname:0,object_id:int:0,principal_id:int:1,schema_id:int:0,parent_object_id:int:0,type:char:1,type_desc:nvarchar:1,create_date:datetime:0,modify_date:datetime:0,is_ms_shipped:bit:0,is_published:bit:0,is_schema_published:bit:0,parent_column_id:int:0,definition:nvarchar:1,is_system_named:bit:0",
		"triggers":            "name:sysname:0,object_id:int:0,parent_class:tinyint:0,parent_class_desc:nvarchar:1,parent_id:int:0,type:char:0,type_desc:nvarchar:1,create_date:datetime:0,modify_date:datetime:0,is_ms_shipped:bit:0,is_disabled:bit:0,is_not_for_replication:bit:0,is_instead_of_trigger:bit:0",
		"trigger_events":      "object_id:int:0,type:int:0,type_desc:nvarchar:0,is_first:bit:1,is_last:bit:1,event_group_type:int:1,event_group_type_desc:nvarchar:1,is_trigger_event:bit:1",
		"stats":               "object_id:int:0,name:nvarchar:1,stats_id:int:0,auto_created:bit:1,user_created:bit:1,no_recompute:bit:1,has_filter:bit:1,filter_definition:nvarchar:1,is_temporary:bit:1,is_incremental:bit:1,has_persisted_sample:bit:1,stats_generation_method:int:0,stats_generation_method_desc:varchar:0,auto_drop:bit:1",
		"stats_columns":       "object_id:int:0,stats_id:int:0,stats_column_id:int:1,column_id:int:1",
		"identity_columns":    "object_id:int:0,name:sysname:1,column_id:int:0,system_type_id:tinyint:0,user_type_id:int:0,max_length:smallint:0,precision:tinyint:0,scale:tinyint:0,collation_name:sysname:1,is_nullable:bit:1,is_ansi_padded:bit:0,is_rowguidcol:bit:0,is_identity:bit:0,is_filestream:bit:0,is_replicated:bit:1,is_non_sql_subscribed:bit:1,is_merge_published:bit:1,is_dts_replicated:bit:1,is_xml_document:bit:0,xml_collection_id:int:0,default_object_id:int:0,rule_object_id:int:0,seed_value:sql_variant:1,increment_value:sql_variant:1,last_value:sql_variant:1,is_not_for_replication:bit:1,is_computed:bit:0,is_sparse:bit:0,is_column_set:bit:0,generated_always_type:tinyint:1,generated_always_type_desc:nvarchar:1,encryption_type:int:1,encryption_type_desc:nvarchar:1,encryption_algorithm_name:nvarchar:1,column_encryption_key_id:int:1,column_encryption_key_database_name:sysname:1,is_hidden:bit:0,is_masked:bit:0,graph_type:int:1,graph_type_desc:nvarchar:1,is_data_deletion_filter_column:bit:1,ledger_view_column_type:int:1,ledger_view_column_type_desc:nvarchar:1,is_dropped_ledger_column:bit:1",
		"computed_columns":    "object_id:int:0,name:sysname:1,column_id:int:0,system_type_id:tinyint:0,user_type_id:int:0,max_length:smallint:0,precision:tinyint:0,scale:tinyint:0,collation_name:sysname:1,is_nullable:bit:1,is_ansi_padded:bit:0,is_rowguidcol:bit:0,is_identity:bit:0,is_filestream:bit:0,is_replicated:bit:1,is_non_sql_subscribed:bit:1,is_merge_published:bit:1,is_dts_replicated:bit:1,is_xml_document:bit:0,xml_collection_id:int:0,default_object_id:int:0,rule_object_id:int:0,definition:nvarchar:1,uses_database_collation:bit:0,is_persisted:bit:0,is_computed:bit:1,is_sparse:bit:0,is_column_set:bit:0,generated_always_type:tinyint:1,generated_always_type_desc:nvarchar:1,encryption_type:int:1,encryption_type_desc:nvarchar:1,encryption_algorithm_name:nvarchar:1,column_encryption_key_id:int:1,column_encryption_key_database_name:sysname:1,is_hidden:bit:0,is_masked:bit:0,graph_type:int:1,graph_type_desc:nvarchar:1,is_data_deletion_filter_column:bit:1,ledger_view_column_type:int:1,ledger_view_column_type_desc:nvarchar:1,is_dropped_ledger_column:bit:1",
		"sql_modules":         "object_id:int:0,definition:nvarchar:1,uses_ansi_nulls:bit:1,uses_quoted_identifier:bit:1,is_schema_bound:bit:1,uses_database_collation:bit:1,is_recompiled:bit:1,null_on_null_input:bit:1,execute_as_principal_id:int:1,uses_native_compilation:bit:1,inline_type:bit:1,is_inlineable:bit:1",
		"all_sql_modules":     "object_id:int:0,definition:nvarchar:1,uses_ansi_nulls:bit:1,uses_quoted_identifier:bit:1,is_schema_bound:bit:1,uses_database_collation:bit:1,is_recompiled:bit:1,null_on_null_input:bit:1,execute_as_principal_id:int:1,uses_native_compilation:bit:1,inline_type:bit:1,is_inlineable:bit:1",
		"parameters":          "object_id:int:0,name:sysname:1,parameter_id:int:0,system_type_id:tinyint:0,user_type_id:int:0,max_length:smallint:0,precision:tinyint:0,scale:tinyint:0,is_output:bit:0,is_cursor_ref:bit:0,has_default_value:bit:0,is_xml_document:bit:0,default_value:sql_variant:1,xml_collection_id:int:0,is_readonly:bit:0,is_nullable:bit:1,encryption_type:int:1,encryption_type_desc:nvarchar:1,encryption_algorithm_name:sysname:1,column_encryption_key_id:int:1,column_encryption_key_database_name:sysname:1",
		"all_parameters":      "object_id:int:0,name:sysname:1,parameter_id:int:0,system_type_id:tinyint:0,user_type_id:int:0,max_length:smallint:0,precision:tinyint:0,scale:tinyint:0,is_output:bit:0,is_cursor_ref:bit:0,has_default_value:bit:0,is_xml_document:bit:0,default_value:sql_variant:1,xml_collection_id:int:0,is_readonly:bit:0,is_nullable:bit:1,encryption_type:int:1,encryption_type_desc:nvarchar:1,encryption_algorithm_name:sysname:1,column_encryption_key_id:int:1,column_encryption_key_database_name:sysname:1",
		"database_principals": "name:sysname:0,principal_id:int:0,type:char:0,type_desc:nvarchar:1,default_schema_name:sysname:1,create_date:datetime:0,modify_date:datetime:0,owning_principal_id:int:1,sid:varbinary:1,is_fixed_role:bit:0,authentication_type:int:0,authentication_type_desc:nvarchar:1,default_language_name:sysname:1,default_language_lcid:int:1,allow_encrypted_value_modifications:bit:0,tenant_id:uniqueidentifier:1",
		"foreign_key_columns": "constraint_object_id:int:0,constraint_column_id:int:0,parent_object_id:int:0,parent_column_id:int:0,referenced_object_id:int:0,referenced_column_id:int:0",
	} {
		rs, err := engine.Query(context.Background(), b, "SELECT * FROM sys."+view)
		if err != nil {
			t.Errorf("sys.%s: %v", view, err)
			continue
		}
		cols := rs.Columns()
		for rs.Next() {
			vals, _ := rs.Values()
			for i, v := range vals {
				if v == nil {
					continue
				}
				_, isBool := v.(bool)
				_, isInt := v.(int64)
				if k := cols[i].Type.Kind; (k == types.Bool && !isBool) || ((k == types.Int8 || k == types.Int16 || k == types.Int32 || k == types.Int64) && !isInt) {
					t.Errorf("sys.%s column %s is of kind %v and holds %T", view, cols[i].Name, k, v)
				}
			}
		}
		rs.Close()
		var got []string
		for _, c := range cols {
			n := "0"
			if c.Type.Nullable {
				n = "1"
			}
			got = append(got, c.Name+":"+kindName(c.Type.Kind)+":"+n)
		}
		var exp []string
		for _, c := range strings.Split(want, ",") {
			f := strings.Split(c, ":")
			exp = append(exp, f[0]+":"+kindName(kinds[f[1]])+":"+f[2])
		}
		if strings.Join(got, ",") != strings.Join(exp, ",") {
			t.Errorf("sys.%s columns\n got %s\nwant %s", view, strings.Join(got, ","), strings.Join(exp, ","))
		}
	}
}

func kindName(k types.Kind) string {
	return map[types.Kind]string{
		types.String: "string", types.Int32: "int32", types.Int8: "int8", types.Int16: "int16", types.Int64: "int64",
		types.Bool: "bool", types.Time: "time", types.Bytes: "bytes",
	}[k]
}
