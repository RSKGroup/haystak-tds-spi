// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package sysviews

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const dbName = "haystak"

var dbCreateDate = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

type viewBuilder func() ([]catalog.Column, [][]any)

// viewBuilders is the sys.* dispatch table; its keys are the wired set SupportedViews reports.
func viewBuilders(schema catalog.Schema, rts []*tds.Routine, dbs []string, readOnly map[string]bool, p tds.Principal, sess []tds.SessionInfo, vc ViewColumns) map[string]viewBuilder {
	return map[string]viewBuilder{
		"databases":                           func() ([]catalog.Column, [][]any) { return databasesRows(dbs, readOnly) },
		"configurations":                      configurationsRows,
		"schemas":                             schemasRows,
		"tables":                              func() ([]catalog.Column, [][]any) { return tablesRows(schema) },
		"objects":                             func() ([]catalog.Column, [][]any) { return objectsRows(schema, rts) },
		"all_objects":                         func() ([]catalog.Column, [][]any) { return objectsRows(schema, rts) },
		"views":                               func() ([]catalog.Column, [][]any) { return viewsRows(rts) },
		"all_views":                           func() ([]catalog.Column, [][]any) { return viewsRows(rts) },
		"procedures":                          func() ([]catalog.Column, [][]any) { return proceduresRows(rts) },
		"sql_modules":                         func() ([]catalog.Column, [][]any) { return sqlModulesRows(rts) },
		"all_sql_modules":                     func() ([]catalog.Column, [][]any) { return sqlModulesRows(rts) },
		"parameters":                          func() ([]catalog.Column, [][]any) { return parametersRows(rts) },
		"all_parameters":                      func() ([]catalog.Column, [][]any) { return parametersRows(rts) },
		"columns":                             func() ([]catalog.Column, [][]any) { return columnsAndViewColumns(schema, rts, vc) },
		"all_columns":                         func() ([]catalog.Column, [][]any) { return columnsAndViewColumns(schema, rts, vc) },
		"types":                               typesRows,
		"foreign_keys":                        func() ([]catalog.Column, [][]any) { return foreignKeysRows(schema) },
		"indexes":                             func() ([]catalog.Column, [][]any) { return indexesRows(schema) },
		"index_columns":                       func() ([]catalog.Column, [][]any) { return indexColumnsRows(schema) },
		"key_constraints":                     func() ([]catalog.Column, [][]any) { return keyConstraintsRows(schema) },
		"foreign_key_columns":                 func() ([]catalog.Column, [][]any) { return foreignKeyColumnsRows(schema) },
		"check_constraints":                   func() ([]catalog.Column, [][]any) { return checkConstraintsRows(schema) },
		"default_constraints":                 func() ([]catalog.Column, [][]any) { return defaultConstraintsRows(schema) },
		"identity_columns":                    func() ([]catalog.Column, [][]any) { return identityColumnsRows(schema) },
		"computed_columns":                    func() ([]catalog.Column, [][]any) { return computedColumnsRows(schema) },
		"sql_expression_dependencies":         func() ([]catalog.Column, [][]any) { return sqlExpressionDependenciesRows(schema, rts) },
		"triggers":                            func() ([]catalog.Column, [][]any) { return triggersRows(rts) },
		"extended_properties":                 extendedPropertiesRows,
		"sequences":                           sequencesRows,
		"synonyms":                            synonymsRows,
		"sysobjects":                          func() ([]catalog.Column, [][]any) { return sysobjectsRows(schema, rts) },
		"syscolumns":                          func() ([]catalog.Column, [][]any) { return syscolumnsRows(schema, rts, vc) },
		"systypes":                            systypesRows,
		"table_types":                         func() ([]catalog.Column, [][]any) { return tableTypesRows(schema) },
		"database_principals":                 func() ([]catalog.Column, [][]any) { return databasePrincipalsRows(p) },
		"server_principals":                   func() ([]catalog.Column, [][]any) { return serverPrincipalsRows(p) },
		"database_role_members":               func() ([]catalog.Column, [][]any) { return databaseRoleMembersRows(p) },
		"sysusers":                            func() ([]catalog.Column, [][]any) { return sysusersRows(p) },
		"sysdatabases":                        func() ([]catalog.Column, [][]any) { return sysdatabasesRows(dbs, readOnly) },
		"assemblies":                          assembliesRows,
		"assembly_types":                      assemblyTypesRows,
		"sysindexes":                          func() ([]catalog.Column, [][]any) { return sysindexesRows(schema) },
		"database_permissions":                databasePermissionsRows,
		"server_permissions":                  serverPermissionsRows,
		"system_objects":                      func() ([]catalog.Column, [][]any) { return objectCols(), nil },
		"stats":                               func() ([]catalog.Column, [][]any) { return statsRows(schema) },
		"stats_columns":                       func() ([]catalog.Column, [][]any) { return statsColumnsRows(schema) },
		"partitions":                          func() ([]catalog.Column, [][]any) { return partitionsRows(schema) },
		"database_files":                      databaseFilesRows,
		"filegroups":                          filegroupsRows,
		"dm_exec_sessions":                    func() ([]catalog.Column, [][]any) { return dmExecSessionsRows(sess) },
		"dm_exec_connections":                 func() ([]catalog.Column, [][]any) { return dmExecConnectionsRows(sess) },
		"dm_exec_requests":                    func() ([]catalog.Column, [][]any) { return dmExecRequestsRows(sess) },
		"dm_exec_query_stats":                 func() ([]catalog.Column, [][]any) { return dmExecQueryStatsRows() },
		"dm_os_waiting_tasks":                 func() ([]catalog.Column, [][]any) { return dmOsWaitingTasksRows() },
		"dm_os_host_info":                     func() ([]catalog.Column, [][]any) { return dmOsHostInfoRows() },
		"internal_tables":                     internalTablesRows,
		"data_spaces":                         dataSpacesRows,
		"partition_schemes":                   partitionSchemesRows,
		"xml_schema_collections":              xmlSchemaCollectionsRows,
		"column_encryption_keys":              columnEncryptionKeysRows,
		"masked_columns":                      maskedColumnsRows,
		"xml_indexes":                         xmlIndexesRows,
		"spatial_indexes":                     spatialIndexesRows,
		"assembly_modules":                    assemblyModulesRows,
		"trigger_events":                      triggerEventsRows,
		"system_sql_modules":                  systemSQLModulesRows,
		"master_files":                        masterFilesRows,
		"partition_functions":                 partitionFunctionsRows,
		"partition_range_values":              partitionRangeValuesRows,
		"partition_parameters":                partitionParametersRows,
		"destination_data_spaces":             destinationDataSpacesRows,
		"allocation_units":                    allocationUnitsRows,
		"dm_db_partition_stats":               dmDBPartitionStatsRows,
		"availability_replicas":               availabilityReplicasRows,
		"availability_groups":                 availabilityGroupsRows,
		"dm_hadr_database_replica_states":     dmHadrDatabaseReplicaStatesRows,
		"database_mirroring":                  databaseMirroringRows,
		"dm_hadr_cluster":                     dmHadrClusterRows,
		"dm_hadr_availability_replica_states": dmHadrAvailabilityReplicaStatesRows,
		"dm_hadr_availability_group_states":   dmHadrAvailabilityGroupStatesRows,
	}
}

// SupportedViews returns every wired sys.* view name, lower-cased and sorted.
func SupportedViews() []string {
	builders := viewBuilders(catalog.Schema{}, nil, nil, nil, tds.Principal{}, nil, nil)
	names := make([]string, 0, len(builders))
	for name := range builders {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Resolve answers a query against sys.* catalog views from a backend's declared schema and stored
// routines. Returns handled=false when the query does not target the sys schema.
func Resolve(schema catalog.Schema, rts []*tds.Routine, dbs []string, p tds.Principal, sess []tds.SessionInfo, spid int, q *tds.Query) (tds.Rows, bool, error) {
	return ResolveWith(schema, rts, dbs, p, sess, spid, q, nil)
}

// ResolveWith is Resolve whose WHERE, select list and ORDER BY run the sub-selects of base.
func ResolveWith(schema catalog.Schema, rts []*tds.Routine, dbs []string, p tds.Principal, sess []tds.SessionInfo, spid int, q *tds.Query, base *exec.Env) (tds.Rows, bool, error) {
	return ResolveViews(schema, rts, dbs, p, sess, spid, q, base, nil)
}

// ViewColumns answers the columns a stored view selects, by its name; none for a view it cannot read.
type ViewColumns func(name string) []catalog.Column

// ResolveViews is ResolveWith whose sys.columns and sys.all_columns list the columns vc answers for each stored view.
func ResolveViews(schema catalog.Schema, rts []*tds.Routine, dbs []string, p tds.Principal, sess []tds.SessionInfo, spid int, q *tds.Query, base *exec.Env, vc ViewColumns) (tds.Rows, bool, error) {
	return ResolveModes(schema, rts, dbs, nil, p, sess, spid, q, base, vc)
}

// ResolveModes is ResolveViews whose sys.databases reports the databases named in readOnly (lower-cased) as read-only.
func ResolveModes(schema catalog.Schema, rts []*tds.Routine, dbs []string, readOnly map[string]bool, p tds.Principal, sess []tds.SessionInfo, spid int, q *tds.Query, base *exec.Env, vc ViewColumns) (tds.Rows, bool, error) {
	if !strings.EqualFold(q.Schema, "sys") {
		return nil, false, nil
	}
	build, ok := viewBuilders(schema, rts, dbs, readOnly, p, sess, vc)[strings.ToLower(q.Table)]
	if !ok {
		return nil, true, fmt.Errorf("sysviews: sys.%s not supported", q.Table)
	}
	cols, data := build()
	if shape, ok := viewShapes[strings.ToLower(q.Table)]; ok {
		cols, data = shapeView(shape, cols, data)
	}
	obj, db := exec.CatalogResolvers(schema, rts, dbs)
	env := &exec.Env{ObjectName: obj, DBName: db, Table: exec.CatalogObjects(schema), ObjectProp: exec.CatalogObjectProps(schema, rts), RoutineDef: exec.RoutineDefs(rts), CurrentDB: q.Database, SPID: spid}
	env.DBUserID = func(name string) (int64, bool) { return PrincipalID(p, name) }
	if base != nil {
		env.Sub, env.SubType, env.ObjectID = base.Sub, base.SubType, base.ObjectID
		env.DBReadOnly = base.DBReadOnly
	}
	r, err := exec.ApplyWith(cols, data, q, env)
	return r, true, err
}

func databasesRows(dbs []string, readOnly map[string]bool) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("name"), int32c("database_id"), nint32c("source_database_id"), tinyc("state"), sname("state_desc"),
		bitc("is_read_only"), sname("collation_name"), tinyc("compatibility_level"),
		tinyc("containment"), tinyc("recovery_model"), tinyc("user_access"),
		bitc("is_in_standby"), bitc("is_fulltext_enabled"),
		bitc("is_distributor"), bitc("is_published"), bitc("is_subscribed"), bitc("is_merge_published"),
		tinyc("catalog_collation_type"), bitc("is_ledger_on"), dtc("create_date"),
		{Name: "owner_sid", Type: types.Type{Kind: types.Bytes, Nullable: true}},
	}
	mk := func(name string, id int64) []any {
		return []any{name, id, nil, int64(0), "ONLINE",
			readOnly[strings.ToLower(name)], "SQL_Latin1_General_CP1_CI_AS", int64(160),
			int64(0), int64(1), int64(0),
			false, false,
			false, false, false, false,
			int64(0), false, dbCreateDate,
			nil}
	}
	rows := make([][]any, 0, len(dbs)+4)
	for _, d := range listedDatabases(dbs) {
		rows = append(rows, mk(d.name, d.id))
	}
	return cols, rows
}

// listedDatabase is a database the catalog views list, with its id.
type listedDatabase struct {
	name string
	id   int64
}

// listedDatabases are the four system databases and then the backend's own, a single-database backend reporting the default catalog.
func listedDatabases(dbs []string) []listedDatabase {
	if len(dbs) == 0 {
		dbs = []string{dbName}
	}
	out := []listedDatabase{{"master", 1}, {"tempdb", 2}, {"model", 3}, {"msdb", 4}}
	for _, db := range dbs {
		out = append(out, listedDatabase{db, functions.DBIDForList(db, dbs)})
	}
	return out
}

func schemasRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{sname("name"), intc("schema_id"), intc("principal_id")}
	return cols, [][]any{
		{"dbo", int64(1), int64(1)},
		{"sys", int64(4), int64(4)},
		{"INFORMATION_SCHEMA", int64(3), int64(4)},
	}
}

func objectCols() []catalog.Column {
	return []catalog.Column{
		sname("name"), intc("object_id"), intc("schema_id"), sname("type"),
		sname("type_desc"), intc("is_ms_shipped"),
	}
}

// tablesRows is the full sys.tables surface SMO/Power BI read for the Tables node (name+object_id per table, the rest static).
func tablesRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	defs := []struct {
		col catalog.Column
		val any
	}{
		{sname("name"), nil}, {int32c("object_id"), nil}, {nint32c("principal_id"), nil},
		{int32c("schema_id"), int64(1)}, {int32c("parent_object_id"), int64(0)},
		{sname("type"), "U "}, {sname("type_desc"), "USER_TABLE"},
		{dtc("create_date"), dbCreateDate}, {dtc("modify_date"), dbCreateDate},
		{bitc("is_ms_shipped"), false}, {bitc("is_published"), false}, {bitc("is_schema_published"), false},
		{nint32c("lob_data_space_id"), int64(0)}, {nint32c("filestream_data_space_id"), nil},
		{int32c("max_column_id_used"), int64(0)}, {bitc("lock_on_bulk_load"), false}, {bitc("uses_ansi_nulls"), true},
		{bitc("is_replicated"), false}, {bitc("has_replication_filter"), false}, {bitc("is_merge_published"), false},
		{bitc("is_sync_tran_subscribed"), false}, {bitc("has_unchecked_assembly_data"), false},
		{int32c("text_in_row_limit"), int64(0)}, {bitc("large_value_types_out_of_row"), false}, {bitc("is_tracked_by_cdc"), false},
		{tinyc("lock_escalation"), int64(0)}, {sname("lock_escalation_desc"), "TABLE"},
		{bitc("is_filetable"), false}, {bitc("is_memory_optimized"), false},
		{tinyc("durability"), int64(0)}, {sname("durability_desc"), "SCHEMA_AND_DATA"},
		{tinyc("temporal_type"), int64(0)}, {sname("temporal_type_desc"), "NON_TEMPORAL_TABLE"}, {nint32c("history_table_id"), nil},
		{bitc("is_remote_data_archive_enabled"), false}, {bitc("is_external"), false},
		{nint32c("history_retention_period"), nil}, {nint32c("history_retention_period_unit"), nil}, {nsname("history_retention_period_unit_desc"), nil},
		{bitc("is_node"), false}, {bitc("is_edge"), false},
		{nint32c("data_retention_period"), int64(-1)}, {nint32c("data_retention_period_unit"), int64(0)}, {nsname("data_retention_period_unit_desc"), "INFINITE"},
		{tinyc("ledger_type"), int64(0)}, {sname("ledger_type_desc"), "NONE"}, {nint32c("ledger_view_id"), nil}, {bitc("is_dropped_ledger_table"), false},
	}
	cols := make([]catalog.Column, len(defs))
	base := make([]any, len(defs))
	for i, d := range defs {
		cols[i], base[i] = d.col, d.val
	}
	var rows [][]any
	for _, t := range schema.Tables {
		row := make([]any, len(defs))
		copy(row, base)
		row[0], row[1] = t.Name, oid(t.Name)
		rows = append(rows, row)
	}
	return cols, rows
}

// objectsRows is sys.objects: tables, the constraints beneath them, and the stored routines (sys.objects spans all object kinds).
func objectsRows(schema catalog.Schema, rts []*tds.Routine) ([]catalog.Column, [][]any) {
	var rows [][]any
	for _, t := range schema.Tables {
		rows = append(rows, []any{t.Name, oid(t.Name), int64(1), "U ", "USER_TABLE", int64(0), int64(0)})
	}
	for _, c := range exec.Constraints(schema) {
		typ, desc := constraintTypeCodes(c.Kind)
		rows = append(rows, []any{c.Name, oid(c.Name), int64(1), typ, desc, int64(0), oid(c.Table)})
	}
	for _, r := range rts {
		typ, desc := routineTypeCodes(r.Kind)
		rows = append(rows, []any{r.Name, oid(r.Name), int64(1), typ, desc, int64(0), routineParent(r)})
	}
	return append(objectCols(), int32c("parent_object_id")), rows
}

// routineParent is the object id of the table a trigger fires on, and 0 for any other routine.
func routineParent(r *tds.Routine) int64 {
	if r.Kind == tds.RoutineTrigger {
		if p := triggerParent(r.Body); p != "" {
			return oid(p)
		}
	}
	return 0
}

func constraintTypeCodes(kind string) (string, string) {
	switch kind {
	case "PK":
		return "PK", "PRIMARY_KEY_CONSTRAINT"
	case "UQ":
		return "UQ", "UNIQUE_CONSTRAINT"
	case "F":
		return "F ", "FOREIGN_KEY_CONSTRAINT"
	case "C":
		return "C ", "CHECK_CONSTRAINT"
	}
	return "D ", "DEFAULT_CONSTRAINT"
}

func viewsRows(rts []*tds.Routine) ([]catalog.Column, [][]any) {
	var rows [][]any
	for _, r := range rts {
		if r.Kind == tds.RoutineView {
			rows = append(rows, []any{r.Name, oid(r.Name), int64(1), "V ", "VIEW", int64(0)})
		}
	}
	return objectCols(), rows
}

func proceduresRows(rts []*tds.Routine) ([]catalog.Column, [][]any) {
	var rows [][]any
	for _, r := range rts {
		if r.Kind == tds.RoutineProc {
			rows = append(rows, []any{r.Name, oid(r.Name), int64(1), "P ", "SQL_STORED_PROCEDURE", int64(0)})
		}
	}
	return objectCols(), rows
}

// sqlModulesRows is sys.sql_modules: one row per routine carrying the reconstructed CREATE text in
// definition, so a client can script the object back out.
func sqlModulesRows(rts []*tds.Routine) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("object_id"), sname("definition"),
		intc("uses_ansi_nulls"), intc("uses_quoted_identifier"), intc("is_schema_bound"),
		intc("uses_database_collation"), intc("is_recompiled"), intc("null_on_null_input"),
	}
	var rows [][]any
	for _, r := range rts {
		rows = append(rows, []any{
			oid(r.Name), routines.ScriptDefinition(r),
			int64(1), int64(1), int64(0), int64(1), int64(0), int64(0),
		})
	}
	return cols, rows
}

// parametersRows is sys.parameters: one row per procedure parameter, in declared order.
func parametersRows(rts []*tds.Routine) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		int32c("object_id"), sname("name"), int32c("parameter_id"),
		tinyc("system_type_id"), int32c("user_type_id"), smallc("max_length"),
		tinyc("precision"), tinyc("scale"), bitc("is_output"),
	}
	var rows [][]any
	for _, r := range rts {
		for i, p := range r.Params {
			t := systypes.FromDeclared(p.Type)
			prec, scale := systypes.PrecScale(t)
			rows = append(rows, []any{
				oid(r.Name), p.Name, int64(i + 1),
				systypes.SystemID(t), systypes.UserID(t),
				systypes.Len(t), prec, scale, p.Output,
			})
		}
	}
	return cols, rows
}

// columnsAndViewColumns is sys.columns: the columns of each table, then those of each stored view vc reads.
func columnsAndViewColumns(schema catalog.Schema, rts []*tds.Routine, vc ViewColumns) ([]catalog.Column, [][]any) {
	cols, rows := columnsRows(schema)
	if vc == nil {
		return cols, rows
	}
	for _, r := range rts {
		if r.Kind != tds.RoutineView {
			continue
		}
		for j, c := range vc(r.Name) {
			rows = append(rows, columnRow(oid(r.Name), c, int64(j+1), 0))
		}
	}
	return cols, rows
}

func columnsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		int32c("object_id"), sname("name"), int32c("column_id"),
		tinyc("system_type_id"), int32c("user_type_id"), smallc("max_length"),
		tinyc("precision"), tinyc("scale"), bitc("is_nullable"), bitc("is_sparse"),
		nsname("collation_name"), bitc("is_ansi_padded"), bitc("is_rowguidcol"), bitc("is_identity"),
		bitc("is_computed"), bitc("is_filestream"), bitc("is_replicated"), bitc("is_non_sql_subscribed"),
		bitc("is_merge_published"), bitc("is_dts_replicated"), bitc("is_xml_document"),
		int32c("xml_collection_id"), int32c("default_object_id"), int32c("rule_object_id"), bitc("is_column_set"),
		tinyc("generated_always_type"), sname("generated_always_type_desc"),
		nint32c("encryption_type"), nsname("encryption_type_desc"), nsname("encryption_algorithm_name"),
		nint32c("column_encryption_key_id"), nsname("column_encryption_key_database_name"),
		bitc("is_hidden"), bitc("is_masked"), nint32c("graph_type"), nsname("graph_type_desc"), nbitc("is_data_deletion_filter_column"),
		tinyc("ledger_view_column_type"), nsname("ledger_view_column_type_desc"), bitc("is_dropped_ledger_column"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		for j, c := range t.Columns {
			c.Type.Nullable = exec.ColumnNullable(c, t.Columns)
			def := int64(0)
			if c.Default != "" {
				def = oid("DF_" + t.Name + "_" + c.Name)
			}
			rows = append(rows, columnRow(oid(t.Name), c, int64(j+1), def))
		}
	}
	return cols, rows
}

func columnRow(objectID int64, c catalog.Column, id, def int64) []any {
	prec, scale := systypes.PrecScale(c.Type)
	return []any{
		objectID, c.Name, id,
		systypes.SystemID(c.Type), systypes.UserID(c.Type), systypes.Len(c.Type),
		prec, scale, c.Type.Nullable, false,
		systypes.Collation(c.Type), systypes.AnsiPadded(c.Type), false, c.Identity,
		c.Computed != "", false, false, false,
		false, false, false,
		int64(0), def, int64(0), false,
		int64(0), "NOT_APPLICABLE",
		nil, nil, nil,
		nil, nil,
		false, false, nil, nil, false,
		int64(0), nil, false,
	}
}

func typesRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("name"), tinyc("system_type_id"), int32c("user_type_id"), int32c("schema_id"), nint32c("principal_id"),
		smallc("max_length"), tinyc("precision"), tinyc("scale"), nsname("collation_name"), nbitc("is_nullable"),
		bitc("is_user_defined"), bitc("is_assembly_type"), int32c("default_object_id"), int32c("rule_object_id"), bitc("is_table_type"),
	}
	return cols, systypes.TypeRows()
}

func foreignKeysRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("name"), intc("object_id"), intc("parent_object_id"), intc("referenced_object_id"),
		intc("schema_id"), sname("type"), sname("type_desc"), intc("is_disabled"), int32c("key_index_id"),
		intc("delete_referential_action"), sname("delete_referential_action_desc"), intc("update_referential_action"), sname("update_referential_action_desc"),
	}
	idxOf := map[string]int{}
	for i, t := range schema.Tables {
		idxOf[strings.ToLower(t.Name)] = i
	}
	var rows [][]any
	for _, t := range schema.Tables {
		for _, fk := range t.ForeignKeys {
			refOID, keyIndex := int64(0), int64(1)
			if ri, ok := idxOf[strings.ToLower(fk.RefTable)]; ok {
				refOID = oid(schema.Tables[ri].Name)
				keyIndex = referencedIndexID(schema.Tables[ri], fk.RefColumns)
			}
			name := exec.ForeignKeyName(t.Name, fk)
			rows = append(rows, []any{
				name, oid(name), oid(t.Name), refOID,
				int64(1), "F ", "FOREIGN_KEY_CONSTRAINT", int64(0), keyIndex,
				exec.ActionCode(fk.DeleteRule), exec.ActionDesc(fk.DeleteRule), exec.ActionCode(fk.UpdateRule), exec.ActionDesc(fk.UpdateRule),
			})
		}
	}
	return cols, rows
}

// referencedIndexID is the index_id of the unique index a foreign key to these columns is held by.
func referencedIndexID(t catalog.Table, cols []string) int64 {
	ixs := TableIndexes(t)
	for i, id := range indexIDs(ixs) {
		if ixs[i].Unique && len(ixs[i].Columns) == len(cols) {
			same := true
			for k, c := range cols {
				same = same && strings.EqualFold(ixs[i].Columns[k], c)
			}
			if same {
				return id
			}
		}
	}
	return 1
}

// IndexIDs is the index_id of each index of a table in sys.indexes: the clustered one is 1, the rest follow from 2.
func IndexIDs(ixs []catalog.Index) []int64 { return indexIDs(ixs) }

// TableIndexes returns a table's declared indexes, synthesizing the clustered PK index from PrimaryKey when no explicit primary index was declared.
func TableIndexes(t catalog.Table) []catalog.Index { return exec.TableIndexes(t) }

func indexesRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("object_id"), nsname("name"), intc("index_id"), intc("type"), sname("type_desc"),
		intc("is_unique"), intc("is_primary_key"), intc("is_unique_constraint"), intc("is_disabled"),
		int32c("data_space_id"), bitc("is_hypothetical"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		ixs := TableIndexes(t)
		clustered := false
		for _, ix := range ixs {
			clustered = clustered || ix.Clustered
		}
		if !clustered { // a table with no clustered index is a heap: one row at index_id 0 (SMO joins this)
			rows = append(rows, []any{oid(t.Name), nil, int64(0), int64(0), "HEAP", int64(0), int64(0), int64(0), int64(0), int64(1), false})
		}
		ids := indexIDs(ixs)
		for i, ix := range ixs {
			id, typ, desc := ids[i], int64(2), "NONCLUSTERED"
			if ix.Clustered {
				typ, desc = int64(1), "CLUSTERED"
			}
			rows = append(rows, []any{
				oid(t.Name), ix.Name, id, typ, desc,
				boolInt(ix.Unique), boolInt(ix.Primary), boolInt(ix.Unique && !ix.Primary), int64(0), int64(1), false,
			})
		}
	}
	return cols, rows
}

func indexColumnsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		int32c("object_id"), int32c("index_id"), int32c("index_column_id"), int32c("column_id"),
		tinyc("key_ordinal"), tinyc("partition_ordinal"), nbitc("is_descending_key"), nbitc("is_included_column"), tinyc("column_store_order_ordinal"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		ixs := TableIndexes(t)
		for i, id := range indexIDs(ixs) {
			for j, c := range ixs[i].Columns {
				rows = append(rows, []any{
					oid(t.Name), id, int64(j + 1), colID(t, c), int64(j + 1), int64(0), false, false, int64(0),
				})
			}
		}
	}
	return cols, rows
}

func keyConstraintsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("name"), intc("object_id"), intc("parent_object_id"), intc("schema_id"),
		sname("type"), sname("type_desc"), intc("unique_index_id"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		ixs := TableIndexes(t)
		ids := indexIDs(ixs)
		for i, ix := range ixs {
			switch {
			case ix.Primary:
				rows = append(rows, []any{ix.Name, oid(ix.Name), oid(t.Name), int64(1), "PK", "PRIMARY_KEY_CONSTRAINT", ids[i]})
			case ix.Unique:
				rows = append(rows, []any{ix.Name, oid(ix.Name), oid(t.Name), int64(1), "UQ", "UNIQUE_CONSTRAINT", ids[i]})
			}
		}
	}
	return cols, rows
}

func foreignKeyColumnsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("constraint_object_id"), intc("constraint_column_id"), intc("parent_object_id"),
		intc("parent_column_id"), intc("referenced_object_id"), intc("referenced_column_id"),
	}
	byName := tableByName(schema)
	var rows [][]any
	for _, t := range schema.Tables {
		for _, fk := range t.ForeignKeys {
			cname := exec.ForeignKeyName(t.Name, fk)
			ref := byName[strings.ToLower(fk.RefTable)]
			for k, c := range fk.Columns {
				var refOID, refColID int64
				if ref != nil {
					refOID = oid(ref.Name)
					if k < len(fk.RefColumns) {
						refColID = colID(*ref, fk.RefColumns[k])
					}
				}
				rows = append(rows, []any{oid(cname), int64(k + 1), oid(t.Name), colID(t, c), refOID, refColID})
			}
		}
	}
	return cols, rows
}

func checkConstraintsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("name"), intc("object_id"), intc("parent_object_id"), intc("schema_id"),
		sname("type"), sname("type_desc"), sname("definition"), intc("is_disabled"), int32c("parent_column_id"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		for _, ck := range t.Checks {
			rows = append(rows, []any{ck.Name, oid(ck.Name), oid(t.Name), int64(1), "C ", "CHECK_CONSTRAINT", ck.Expression, int64(0), exec.CheckColumnID(t, ck.Expression)})
		}
	}
	return cols, rows
}

func defaultConstraintsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("name"), intc("object_id"), intc("parent_object_id"), intc("parent_column_id"),
		intc("schema_id"), sname("type"), sname("type_desc"), sname("definition"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		for j, c := range t.Columns {
			if c.Default == "" {
				continue
			}
			name := "DF_" + t.Name + "_" + c.Name
			rows = append(rows, []any{name, oid(name), oid(t.Name), int64(j + 1), int64(1), "D ", "DEFAULT_CONSTRAINT", c.Default})
		}
	}
	return cols, rows
}

// derivedColumns is the sys.columns row of each column the pick holds true for, with the extra columns SQL Server adds to the view of them.
func derivedColumns(schema catalog.Schema, pick func(catalog.Column) bool, extra []catalog.Column, vals func(catalog.Column) []any) ([]catalog.Column, [][]any) {
	cols, rows := columnsRows(schema)
	cols = append(cols, extra...)
	var out [][]any
	n := 0
	for _, t := range schema.Tables {
		for _, c := range t.Columns {
			if pick(c) {
				out = append(out, append(append([]any(nil), rows[n]...), vals(c)...))
			}
			n++
		}
	}
	return cols, out
}

func identityColumnsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	return derivedColumns(schema, func(c catalog.Column) bool { return c.Identity },
		[]catalog.Column{nintc("seed_value"), nintc("increment_value"), nintc("last_value")},
		func(catalog.Column) []any { return []any{int64(1), int64(1), nil} })
}

func computedColumnsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	return derivedColumns(schema, func(c catalog.Column) bool { return c.Computed != "" },
		[]catalog.Column{nsname("definition"), bitc("is_persisted")},
		func(c catalog.Column) []any { return []any{c.Computed, false} })
}

func sqlExpressionDependenciesRows(schema catalog.Schema, rts []*tds.Routine) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("referencing_id"), intc("referencing_minor_id"), intc("referencing_class"), sname("referencing_class_desc"),
		intc("referenced_class"), sname("referenced_class_desc"), nsname("referenced_server_name"), nsname("referenced_database_name"),
		nsname("referenced_schema_name"), sname("referenced_entity_name"), nintc("referenced_id"), intc("referenced_minor_id"),
		intc("is_caller_dependent"), intc("is_ambiguous"),
	}
	known := objectNameSet(schema, rts)
	var rows [][]any
	for _, r := range rts {
		if r.Kind != tds.RoutineView {
			continue
		}
		for _, name := range routines.ReferencedNames(r.Body) {
			var refID, refSchema any
			if known[strings.ToLower(name)] {
				refID, refSchema = oid(name), "dbo"
			}
			rows = append(rows, []any{
				oid(r.Name), int64(0), int64(1), "OBJECT_OR_COLUMN",
				int64(1), "OBJECT_OR_COLUMN", nil, nil,
				refSchema, name, refID, int64(0),
				int64(0), int64(0),
			})
		}
	}
	return cols, rows
}

// triggersRows is sys.triggers: one row per trigger, parent_id resolved from the body's ON <table>.
func triggersRows(rts []*tds.Routine) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("name"), intc("object_id"), intc("parent_class"), sname("parent_class_desc"),
		intc("parent_id"), sname("type"), sname("type_desc"), intc("is_ms_shipped"),
		intc("is_disabled"), intc("is_instead_of_trigger"),
	}
	var rows [][]any
	for _, r := range rts {
		if r.Kind != tds.RoutineTrigger {
			continue
		}
		rows = append(rows, []any{
			r.Name, oid(r.Name), int64(1), "OBJECT_OR_COLUMN",
			oid(triggerParent(r.Body)), "TR", "SQL_TRIGGER", int64(0),
			int64(0), int64(0),
		})
	}
	return cols, rows
}

// triggerParent extracts the table a trigger fires on from its body's leading ON <table>.
func triggerParent(body string) string {
	tokens := strings.Fields(body)
	for i := 0; i+1 < len(tokens); i++ {
		if strings.EqualFold(tokens[i], "ON") {
			return routines.Unqualify(tokens[i+1])
		}
	}
	return ""
}

// extendedPropertiesRows is sys.extended_properties: empty, no extended properties are stored.
func extendedPropertiesRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("class"), sname("class_desc"), intc("major_id"), intc("minor_id"), sname("name"), nsname("value"),
	}
	return cols, nil
}

func objectNameSet(schema catalog.Schema, rts []*tds.Routine) map[string]bool {
	m := map[string]bool{}
	for _, t := range schema.Tables {
		m[strings.ToLower(t.Name)] = true
	}
	for _, r := range rts {
		m[strings.ToLower(r.Name)] = true
	}
	return m
}

// principal is a database principal as sys.database_principals and sysusers list it.
type principal struct {
	id       int64
	name     string
	role     bool
	fixed    bool // one of the nine fixed database roles
	sid      []byte
	created  time.Time
	modified time.Time
	schema   any  // default_schema_name
	owner    any  // owning_principal_id
	instance bool // a user that has a login, authentication_type INSTANCE
	access   bool // hasdbaccess
	made     bool // made in the database, not by its model: its tenant_id is the empty guid
}

// wellKnownPrincipals are the principals every database of SQL Server 2022 holds (a user database, model and tempdb list these 14), with the sids and dates its model database gives them.
var wellKnownPrincipals = append([]principal{
	{id: 0, name: "public", role: true, sid: mustHex("01050000000000090400000083741B006749C04BA943C02702F2A762"), created: modelDate(2003, 4, 8, 9, 10, 42, 317), modified: modelDate(2009, 4, 13, 12, 59, 14, 467), owner: int64(1)},
	{id: 1, name: "dbo", sid: []byte{1}, created: modelDate(2003, 4, 8, 9, 10, 42, 287), modified: dbCreateDate, schema: "dbo", instance: true, access: true},
	{id: 2, name: "guest", sid: []byte{0}, created: modelDate(2003, 4, 8, 9, 10, 42, 317), modified: modelDate(2003, 4, 8, 9, 10, 42, 317), schema: "guest"},
	{id: 3, name: "INFORMATION_SCHEMA", created: modelDate(2009, 4, 13, 12, 59, 11, 717), modified: modelDate(2009, 4, 13, 12, 59, 11, 717)},
	{id: 4, name: "sys", created: modelDate(2009, 4, 13, 12, 59, 11, 717), modified: modelDate(2009, 4, 13, 12, 59, 11, 717)},
}, fixedRoles()...)

// fixedRoles are the nine fixed database roles, whose sid is the database-role prefix and the role's id.
func fixedRoles() []principal {
	var out []principal
	for _, r := range []struct {
		id      int64
		name    string
		created int
	}{
		{16384, "db_owner", 333}, {16385, "db_accessadmin", 333}, {16386, "db_securityadmin", 350}, {16387, "db_ddladmin", 350},
		{16389, "db_backupoperator", 350}, {16390, "db_datareader", 363}, {16391, "db_datawriter", 363}, {16392, "db_denydatareader", 380}, {16393, "db_denydatawriter", 380},
	} {
		sid := append(mustHex("010500000000000904000000"), make([]byte, 12)...)
		sid = append(sid, byte(r.id), byte(r.id>>8), byte(r.id>>16), byte(r.id>>24))
		out = append(out, principal{id: r.id, name: r.name, role: true, fixed: true, sid: sid, created: modelDate(2003, 4, 8, 9, 10, 42, r.created), modified: modelDate(2009, 4, 13, 12, 59, 14, 467), owner: int64(1)})
	}
	return out
}

func modelDate(y, mo, d, h, mi, s, ms int) time.Time {
	return time.Date(y, time.Month(mo), d, h, mi, s, ms*1_000_000, time.UTC)
}

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// databasePrincipals are the principals of the database: the well-known ones, the caller and the caller's roles (a fixed role the caller holds is listed once, as itself).
func databasePrincipals(p tds.Principal) []principal {
	out := append([]principal(nil), wellKnownPrincipals...)
	if u := principalName(p); !isWellKnownName(u) {
		out = append(out, principal{id: 5, name: u, sid: loginSID(u), created: dbCreateDate, modified: dbCreateDate, schema: "dbo", instance: true, access: true, made: true})
	}
	seen := map[string]bool{}
	next := int64(6)
	for _, r := range p.Roles {
		if isWellKnownName(r) || seen[strings.ToLower(r)] {
			continue
		}
		seen[strings.ToLower(r)] = true
		out = append(out, principal{id: next, name: r, role: true, sid: append(mustHex("010500000000000904000000"), nameBytes(r)...), created: dbCreateDate, modified: dbCreateDate, owner: int64(1), made: true})
		next++
	}
	return out
}

// roleID is the principal id of a role of the caller: its own for a fixed role, else the next of 6 on.
func roleID(p tds.Principal, role string) int64 {
	if id, ok := wellKnownID(role); ok {
		return id
	}
	for _, d := range databasePrincipals(p) {
		if d.role && strings.EqualFold(d.name, role) {
			return d.id
		}
	}
	return 0
}

// loginSID is a sid of the length SQL Server gives a SQL login, made of the name, since the gateway holds no login's own.
func loginSID(name string) []byte {
	return nameBytes(name)
}

func nameBytes(name string) []byte {
	h := sha256.Sum256([]byte(strings.ToLower(name)))
	return h[:16]
}

func principalName(p tds.Principal) string {
	if p.Username != "" {
		return p.Username
	}
	return "haystak"
}

func wellKnownID(name string) (int64, bool) {
	for _, w := range wellKnownPrincipals {
		if strings.EqualFold(w.name, name) {
			return w.id, true
		}
	}
	return 0, false
}

func userPrincipalID(p tds.Principal) int64 {
	if id, ok := wellKnownID(principalName(p)); ok {
		return id
	}
	return 5
}

// databasePrincipalsRows is sys.database_principals: the well-known principals and the nine fixed roles, with the live authenticated
// user and its roles (the Principal seam).
func databasePrincipalsRows(p tds.Principal) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("name"), intc("principal_id"), sname("type"), sname("type_desc"),
		nsname("default_schema_name"), dtc("create_date"), dtc("modify_date"), intc("owning_principal_id"), {Name: "sid", Type: types.Type{Kind: types.Bytes, Nullable: true}},
		intc("is_fixed_role"), intc("authentication_type"), sname("authentication_type_desc"), {Name: "tenant_id", Type: types.Type{Kind: types.UUID, Nullable: true}},
	}
	var rows [][]any
	for _, d := range databasePrincipals(p) {
		typ, desc := "S", "SQL_USER"
		if d.role {
			typ, desc = "R", "DATABASE_ROLE"
		}
		auth, authDesc := int64(0), "NONE"
		if d.instance {
			auth, authDesc = 1, "INSTANCE"
		}
		var sid any
		if d.sid != nil {
			sid = d.sid
		}
		var tenant any
		if d.made {
			tenant = "00000000-0000-0000-0000-000000000000"
		}
		rows = append(rows, []any{d.name, d.id, typ, desc, d.schema, d.created, d.modified, d.owner, sid, boolInt(d.fixed), auth, authDesc, tenant})
	}
	return cols, rows
}

// serverPrincipalsRows is sys.server_principals: sa, public, and the live login.
func serverPrincipalsRows(p tds.Principal) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{sname("name"), intc("principal_id"), sname("type"), sname("type_desc"), intc("is_disabled")}
	rows := [][]any{
		{"sa", int64(1), "S", "SQL_LOGIN", int64(0)},
		{"public", int64(2), "R", "SERVER_ROLE", int64(0)},
	}
	if u := principalName(p); !strings.EqualFold(u, "sa") {
		rows = append(rows, []any{u, int64(3), "S", "SQL_LOGIN", int64(0)})
	}
	return cols, rows
}

// roleMembers are the memberships of the database as SQL Server lists them: db_owner holds dbo, and each role of the caller holds the caller; ordered by role and then member, once each.
func roleMembers(p tds.Principal) [][2]int64 {
	out := [][2]int64{{16384, 1}}
	seen := map[[2]int64]bool{out[0]: true}
	for _, r := range p.Roles {
		m := [2]int64{roleID(p, r), userPrincipalID(p)}
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i][0] != out[j][0] {
			return out[i][0] < out[j][0]
		}
		return out[i][1] < out[j][1]
	})
	return out
}

// databaseRoleMembersRows is sys.database_role_members: db_owner with dbo, and the live user's role memberships.
func databaseRoleMembersRows(p tds.Principal) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{intc("role_principal_id"), intc("member_principal_id")}
	var rows [][]any
	for _, m := range roleMembers(p) {
		rows = append(rows, []any{m[0], m[1]})
	}
	return cols, rows
}

func isWellKnownName(name string) bool { _, ok := wellKnownID(name); return ok }

// databasePermissionsRows is sys.database_permissions: empty, no grants are tracked.
func databasePermissionsRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("class"), sname("class_desc"), intc("major_id"), intc("minor_id"),
		intc("grantee_principal_id"), sname("permission_name"), sname("state"), sname("state_desc"),
	}
	return cols, nil
}

// serverPermissionsRows is sys.server_permissions: empty, no grants are tracked.
func serverPermissionsRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("class"), sname("class_desc"), intc("major_id"),
		intc("grantee_principal_id"), sname("permission_name"), sname("state_desc"),
	}
	return cols, nil
}

// tableTypesRows is sys.table_types: a projection over the backend's declared table types (empty if none).
func tableTypesRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("name"), intc("system_type_id"), intc("user_type_id"), intc("schema_id"),
		intc("is_user_defined"), intc("is_table_type"), intc("type_table_object_id"),
	}
	var rows [][]any
	for _, tt := range schema.TableTypes {
		rows = append(rows, []any{tt.Name, int64(243), oid(tt.Name), int64(1), int64(1), int64(1), oid(tt.Name)})
	}
	return cols, rows
}

// sequencesRows is sys.sequences: empty, no sequences are modeled.
// indexIDs is the index_id of each index of a table in indexesRows: the clustered one is 1, the rest follow from 2.
func indexIDs(ixs []catalog.Index) []int64 { return exec.IndexIDs(ixs) }

// statsRows is one statistics object per index, which is what SQL Server keeps for an index it builds.
func statsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		int32c("object_id"), sname("name"), int32c("stats_id"),
		bitc("auto_created"), bitc("user_created"), bitc("no_recompute"), bitc("has_filter"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		ixs := TableIndexes(t)
		for i, id := range indexIDs(ixs) {
			rows = append(rows, []any{oid(t.Name), ixs[i].Name, id, false, false, false, false})
		}
	}
	return cols, rows
}

func statsColumnsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{int32c("object_id"), int32c("stats_id"), int32c("stats_column_id"), int32c("column_id")}
	var rows [][]any
	for _, t := range schema.Tables {
		ixs := TableIndexes(t)
		for i, id := range indexIDs(ixs) {
			for j, c := range ixs[i].Columns {
				rows = append(rows, []any{oid(t.Name), id, int64(j + 1), colID(t, c)})
			}
		}
	}
	return cols, rows
}

func partitionsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{intc("partition_id"), intc("object_id"), intc("index_id"), intc("partition_number"), intc("rows")}
	var rows [][]any
	for _, t := range schema.Tables {
		rows = append(rows, []any{oid(t.Name), oid(t.Name), int64(1), int64(1), int64(0)})
	}
	return cols, rows
}

func databaseFilesRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("file_id"), sname("type_desc"), intc("data_space_id"),
		sname("name"), sname("physical_name"), sname("state_desc"), intc("size"),
	}
	return cols, [][]any{{int64(1), "ROWS", int64(1), dbName, dbName + ".mdf", "ONLINE", int64(0)}}
}

func filegroupsRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{sname("name"), intc("data_space_id"), sname("type"), sname("type_desc"), intc("is_default"), intc("is_read_only")}
	return cols, [][]any{{"PRIMARY", int64(1), "FG", "ROWS_FILEGROUP", int64(1), int64(0)}}
}

func sequencesRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("name"), intc("object_id"), intc("schema_id"),
		intc("start_value"), intc("increment"), intc("current_value"), intc("is_cycling"),
	}
	return cols, nil
}

// synonymsRows is sys.synonyms: empty, no synonyms are modeled.
func synonymsRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{sname("name"), intc("object_id"), intc("schema_id"), sname("base_object_name")}
	return cols, nil
}

// systypesRows is the legacy sys.systypes view, which SQL Server keeps beside sys.types.
func systypesRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("name"), tinyc("xtype"), ntinyc("status"), nsmallc("xusertype"), smallc("length"), tinyc("xprec"), tinyc("xscale"),
		int32c("tdefault"), int32c("domain"), nsmallc("uid"), nsmallc("reserved"), nint32c("collationid"), nsmallc("usertype"),
		bitc("variable"), nbitc("allownulls"), tinyc("type"), nsname("printfmt"), nsmallc("prec"), ntinyc("scale"), nsname("collation"),
	}
	return cols, systypes.SystypeRows()
}

// colID is a column's 1-based ordinal within its table (the column_id the catalog reports).
func colID(t catalog.Table, name string) int64 {
	for i, c := range t.Columns {
		if strings.EqualFold(c.Name, name) {
			return int64(i + 1)
		}
	}
	return 0
}

func tableByName(schema catalog.Schema) map[string]*catalog.Table {
	m := map[string]*catalog.Table{}
	for i := range schema.Tables {
		m[strings.ToLower(schema.Tables[i].Name)] = &schema.Tables[i]
	}
	return m
}

// oid is the one object_id scheme, shared with OBJECT_ID/OBJECT_NAME so the catalog views join.
func oid(name string) int64 { return functions.ObjectID(name) }

func routineTypeCodes(k tds.RoutineKind) (string, string) {
	switch k {
	case tds.RoutineProc:
		return "P ", "SQL_STORED_PROCEDURE"
	case tds.RoutineFunc:
		return "FN", "SQL_SCALAR_FUNCTION"
	case tds.RoutineTrigger:
		return "TR", "SQL_TRIGGER"
	}
	return "V ", "VIEW"
}

func sname(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.String}}
}
func intc(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int64}}
}
func int32c(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int32}}
}
func nint32c(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int32, Nullable: true}}
}
func tinyc(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int8}}
}
func smallc(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int16}}
}
func nintc(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int64, Nullable: true}}
}
func nbitc(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Bool, Nullable: true}}
}
func nsmallc(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int16, Nullable: true}}
}
func ntinyc(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int8, Nullable: true}}
}
func nsname(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.String, Nullable: true}}
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func tcol(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Time}}
}
func bitc(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Bool}}
}
func dtc(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Time, Nullable: true}}
}
func uidc(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.UUID, Nullable: true}}
}

// AlwaysOn/mirroring catalog stubs the SSMS database-list query reads; a backend without HA reports none, so empty.
func availabilityReplicasRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{uidc("replica_id"), uidc("group_id"), sname("replica_server_name")}, nil
}

func availabilityGroupsRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{uidc("group_id"), sname("name")}, nil
}

func dmHadrDatabaseReplicaStatesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{uidc("group_database_id"), tinyc("synchronization_state"), bitc("is_local"), uidc("group_id"), int32c("database_id")}, nil
}

func databaseMirroringRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("database_id"), int32c("mirroring_role"), int32c("mirroring_state"), uidc("mirroring_guid")}, nil
}

func dmHadrClusterRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{sname("cluster_name"), tinyc("quorum_type"), nsname("quorum_type_desc"), tinyc("quorum_state"), nsname("quorum_state_desc")}, nil
}

func dmHadrAvailabilityReplicaStatesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{uidc("replica_id"), uidc("group_id"), bitc("is_local"), tinyc("role"), nsname("role_desc"), tinyc("operational_state"), nsname("operational_state_desc"), tinyc("connected_state"), nsname("connected_state_desc"), tinyc("recovery_health"), tinyc("synchronization_health"), nsname("synchronization_health_desc")}, nil
}

func dmHadrAvailabilityGroupStatesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{uidc("group_id"), sname("primary_replica"), tinyc("primary_recovery_health"), tinyc("secondary_recovery_health"), tinyc("synchronization_health"), nsname("synchronization_health_desc")}, nil
}

// Storage/partitioning/feature-metadata catalog stubs SMO and Power BI LEFT JOIN; a storage-less backend reports them empty.
func internalTablesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("object_id"), sname("name"), int32c("schema_id"), int32c("parent_object_id"), int32c("parent_id"), int32c("parent_minor_id"), int32c("internal_type"), sname("internal_type_desc"), int32c("lob_data_space_id")}, nil
}

func dataSpacesRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{sname("name"), int32c("data_space_id"), sname("type"), sname("type_desc"), bitc("is_default"), bitc("is_system")}
	return cols, [][]any{{"PRIMARY", int64(1), "FG", "ROWS_FILEGROUP", true, false}}
}

func partitionSchemesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{sname("name"), int32c("data_space_id"), sname("type"), sname("type_desc"), bitc("is_default"), bitc("is_system"), int32c("function_id")}, nil
}

func xmlSchemaCollectionsRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("xml_collection_id"), int32c("schema_id"), sname("name"), nint32c("principal_id"), dtc("create_date"), dtc("modify_date")}, nil
}

func columnEncryptionKeysRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("column_encryption_key_id"), sname("name"), dtc("create_date"), dtc("modify_date")}, nil
}

func maskedColumnsRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("object_id"), int32c("column_id"), sname("name"), bitc("is_masked"), nsname("masking_function")}, nil
}

func xmlIndexesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("object_id"), int32c("index_id"), sname("name"), nint32c("using_xml_index_id"), nsname("secondary_type"), nsname("secondary_type_desc"), tinyc("xml_index_type"), nsname("xml_index_type_description")}, nil
}

func spatialIndexesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("object_id"), int32c("index_id"), sname("name"), tinyc("spatial_index_type"), nsname("spatial_index_type_desc"), nsname("tessellation_scheme")}, nil
}

func assemblyModulesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("object_id"), int32c("assembly_id"), nsname("assembly_class"), nsname("assembly_method"), nint32c("execute_as_principal_id")}, nil
}

func triggerEventsRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("object_id"), int32c("type"), sname("type_desc"), bitc("is_first"), bitc("is_last")}, nil
}

func systemSQLModulesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("object_id"), nsname("definition"), bitc("uses_ansi_nulls"), bitc("uses_quoted_identifier")}, nil
}

func masterFilesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("database_id"), int32c("file_id"), tinyc("type"), sname("type_desc"), int32c("data_space_id"), sname("name"), sname("physical_name"), tinyc("state"), sname("state_desc"), int32c("size"), int32c("max_size"), int32c("growth"), bitc("is_percent_growth"), bitc("is_read_only")}, nil
}

func partitionFunctionsRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{sname("name"), int32c("function_id"), sname("type"), sname("type_desc"), int32c("fanout"), bitc("boundary_value_on_right"), dtc("create_date"), dtc("modify_date")}, nil
}

func partitionRangeValuesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("function_id"), int32c("boundary_id"), int32c("parameter_id"), nsname("value")}, nil
}

func partitionParametersRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("function_id"), int32c("parameter_id"), tinyc("system_type_id"), int32c("user_type_id"), int32c("max_length"), tinyc("precision"), tinyc("scale")}, nil
}

func destinationDataSpacesRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{int32c("partition_scheme_id"), int32c("destination_id"), int32c("data_space_id")}, nil
}

func allocationUnitsRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{intc("allocation_unit_id"), tinyc("type"), sname("type_desc"), intc("container_id"), int32c("data_space_id"), intc("total_pages"), intc("used_pages"), intc("data_pages")}, nil
}

func dmDBPartitionStatsRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{intc("partition_id"), int32c("object_id"), int32c("index_id"), int32c("partition_number"), intc("in_row_data_page_count"), intc("in_row_used_page_count"), intc("in_row_reserved_page_count"), intc("lob_used_page_count"), intc("lob_reserved_page_count"), intc("row_overflow_used_page_count"), intc("row_overflow_reserved_page_count"), intc("used_page_count"), intc("reserved_page_count"), intc("row_count")}, nil
}

func configurationsRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("configuration_id"), sname("name"), intc("value"), intc("minimum"),
		intc("maximum"), intc("value_in_use"), nsname("description"),
		bitc("is_dynamic"), bitc("is_advanced"),
	}
	rows := [][]any{
		{int64(16384), "user options", int64(0), int64(0), int64(32767), int64(0), "user options", false, false},
		{int64(1543), "default trace enabled", int64(1), int64(0), int64(1), int64(1), "default trace enabled", true, true},
	}
	return cols, rows
}

// Runtime DMVs enumerate every live session from the server's registry snapshot in ctx.
func dmExecSessionsRows(sessions []tds.SessionInfo) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("session_id"), sname("login_name"), sname("host_name"), sname("program_name"),
		tcol("login_time"), sname("status"), intc("cpu_time"), intc("memory_usage"),
		intc("total_elapsed_time"), intc("reads"), intc("writes"), intc("logical_reads"),
		intc("database_id"), intc("is_user_process"), intc("authenticating_database_id"),
	}
	var rows [][]any
	for _, s := range sessions {
		rows = append(rows, []any{
			int64(s.SessionID), s.LoginName, s.Host, s.Program,
			s.LoginTime, "running", int64(0), int64(0),
			int64(0), int64(0), int64(0), int64(0), int64(0), int64(1), int64(1),
		})
	}
	return cols, rows
}

func dmExecConnectionsRows(sessions []tds.SessionInfo) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("session_id"), tcol("connect_time"), sname("net_transport"), sname("protocol_type"),
		sname("auth_scheme"), sname("client_net_address"), sname("local_net_address"),
		intc("local_tcp_port"), intc("most_recent_session_id"),
	}
	var rows [][]any
	for _, s := range sessions {
		rows = append(rows, []any{
			int64(s.SessionID), s.LoginTime, "TCP", "TSQL",
			"SQL", "127.0.0.1", "127.0.0.1", int64(1433), int64(s.SessionID),
		})
	}
	return cols, rows
}

func dmExecRequestsRows(sessions []tds.SessionInfo) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		intc("session_id"), sname("status"), sname("command"), intc("database_id"),
		tcol("start_time"), intc("cpu_time"), intc("total_elapsed_time"), intc("reads"),
		intc("writes"), intc("logical_reads"), nsname("wait_type"), intc("blocking_session_id"),
	}
	var rows [][]any
	for _, s := range sessions {
		rows = append(rows, []any{
			int64(s.SessionID), "running", "SELECT", int64(0),
			s.LoginTime, int64(0), int64(0), int64(0),
			int64(0), int64(0), nil, int64(0),
		})
	}
	return cols, rows
}

func dmExecQueryStatsRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{
		nsname("sql_handle"), nsname("plan_handle"), intc("execution_count"), intc("total_worker_time"),
		intc("total_elapsed_time"), intc("total_logical_reads"), intc("total_physical_reads"),
		tcol("creation_time"), tcol("last_execution_time"),
	}, nil
}

func dmOsWaitingTasksRows() ([]catalog.Column, [][]any) {
	return []catalog.Column{
		nsname("waiting_task_address"), intc("session_id"), sname("wait_type"),
		intc("wait_duration_ms"), intc("blocking_session_id"), nsname("resource_description"),
	}, nil
}

func dmOsHostInfoRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		sname("host_platform"), sname("host_distribution"), sname("host_release"),
		sname("host_service_pack_level"), intc("host_sku"), intc("os_language_version"),
	}
	rows := [][]any{
		{"Windows", "Windows", "10.0", "", int64(8), int64(1033)},
	}
	return cols, rows
}
