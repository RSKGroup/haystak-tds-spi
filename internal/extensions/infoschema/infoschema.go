// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package infoschema

import (
	"fmt"
	"sort"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/routines"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

const (
	catalogName = "haystak"
	schemaName  = "dbo"
)

type viewBuilder func() ([]catalog.Column, [][]any)

// viewBuilders is the INFORMATION_SCHEMA.* dispatch table; its keys are the wired set SupportedViews reports.
func viewBuilders(schema catalog.Schema, rts []*tds.Routine, db string, vc ViewColumns) map[string]viewBuilder {
	cat := db
	if cat == "" {
		cat = catalogName
	}
	return map[string]viewBuilder{
		"TABLES":                  func() ([]catalog.Column, [][]any) { return tablesRows(schema, rts, cat) },
		"COLUMNS":                 func() ([]catalog.Column, [][]any) { return columnsRows(schema, rts, cat, vc) },
		"VIEWS":                   func() ([]catalog.Column, [][]any) { return viewsRows(rts, cat) },
		"ROUTINES":                func() ([]catalog.Column, [][]any) { return routinesRows(rts, cat) },
		"PARAMETERS":              func() ([]catalog.Column, [][]any) { return parametersRows(rts, cat) },
		"TABLE_CONSTRAINTS":       func() ([]catalog.Column, [][]any) { return tableConstraintsRows(schema) },
		"KEY_COLUMN_USAGE":        func() ([]catalog.Column, [][]any) { return keyColumnUsageRows(schema) },
		"REFERENTIAL_CONSTRAINTS": func() ([]catalog.Column, [][]any) { return referentialConstraintsRows(schema) },
		"SCHEMATA":                func() ([]catalog.Column, [][]any) { return schemataRows(cat) },
		"CHECK_CONSTRAINTS":       func() ([]catalog.Column, [][]any) { return checkConstraintsRows(schema) },
		"CONSTRAINT_COLUMN_USAGE": func() ([]catalog.Column, [][]any) { return constraintColumnUsageRows(schema) },
		"VIEW_TABLE_USAGE":        func() ([]catalog.Column, [][]any) { return viewTableUsageRows(schema, rts, cat) },
		"VIEW_COLUMN_USAGE":       func() ([]catalog.Column, [][]any) { return viewColumnUsageRows(schema, rts, cat) },
		"ROUTINE_COLUMNS":         routineColumnsRows,
		"CONSTRAINT_TABLE_USAGE":  func() ([]catalog.Column, [][]any) { return constraintTableUsageRows(schema) },
		"DOMAINS":                 domainsRows,
	}
}

// SupportedViews returns every wired INFORMATION_SCHEMA.* view name, upper-cased and sorted.
func SupportedViews() []string {
	builders := viewBuilders(catalog.Schema{}, nil, "", nil)
	names := make([]string, 0, len(builders))
	for name := range builders {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Resolve answers a query against INFORMATION_SCHEMA.* from a backend's declared schema and routines.
// Returns handled=false when the query does not target INFORMATION_SCHEMA.
func Resolve(schema catalog.Schema, rts []*tds.Routine, q *tds.Query) (rows tds.Rows, handled bool, err error) {
	return ResolveWith(schema, rts, q, nil)
}

// ResolveWith is Resolve whose WHERE, select list and ORDER BY are read with env, so a sub-select in them runs.
func ResolveWith(schema catalog.Schema, rts []*tds.Routine, q *tds.Query, env *exec.Env) (rows tds.Rows, handled bool, err error) {
	return ResolveInCatalog(schema, rts, q, env, "", nil)
}

// ViewColumns answers the columns a stored view selects, by its name; none for a view it cannot read.
type ViewColumns func(name string) []catalog.Column

// ResolveInCatalog is ResolveWith where a view, routine or schema reads db as its TABLE_CATALOG (the name of the session's database; "" reads haystak) and COLUMNS lists the columns vc answers for each stored view.
func ResolveInCatalog(schema catalog.Schema, rts []*tds.Routine, q *tds.Query, env *exec.Env, db string, vc ViewColumns) (rows tds.Rows, handled bool, err error) {
	if !strings.EqualFold(q.Schema, "INFORMATION_SCHEMA") {
		return nil, false, nil
	}
	build, ok := viewBuilders(schema, rts, db, vc)[strings.ToUpper(q.Table)]
	if !ok {
		return nil, true, fmt.Errorf("infoschema: INFORMATION_SCHEMA.%s not supported", q.Table)
	}
	cols, data := build()
	cols, data = applySpec(strings.ToUpper(q.Table), cols, data)
	r, err := exec.ApplyWith(cols, data, q, env)
	return r, true, err
}

// TypeName maps the canonical type model to the T-SQL type name reported by the catalog.
func TypeName(t types.Type) string { return systypes.Name(t) }

func tablesRows(schema catalog.Schema, rts []*tds.Routine, cat string) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("TABLE_CATALOG"), strCol("TABLE_SCHEMA"), strCol("TABLE_NAME"), strCol("TABLE_TYPE"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		rows = append(rows, []any{catalogOf(t), schemaName, t.Name, "BASE TABLE"})
	}
	for _, r := range rts {
		if r.Kind == tds.RoutineView {
			rows = append(rows, []any{cat, schemaName, r.Name, "VIEW"})
		}
	}
	return cols, rows
}

func columnsRows(schema catalog.Schema, rts []*tds.Routine, cat string, vc ViewColumns) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("TABLE_CATALOG"), strCol("TABLE_SCHEMA"), strCol("TABLE_NAME"),
		strCol("COLUMN_NAME"), intCol("ORDINAL_POSITION"), nstrCol("COLUMN_DEFAULT"), strCol("IS_NULLABLE"),
		strCol("DATA_TYPE"), nintCol("CHARACTER_MAXIMUM_LENGTH"), nintCol("CHARACTER_OCTET_LENGTH"),
		nintCol("NUMERIC_PRECISION"), nintCol("NUMERIC_PRECISION_RADIX"), nintCol("NUMERIC_SCALE"), nintCol("DATETIME_PRECISION"),
		nstrCol("CHARACTER_SET_NAME"), nstrCol("COLLATION_NAME"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		for i, c := range t.Columns {
			c.Type.Nullable = exec.ColumnNullable(c, t.Columns)
			rows = append(rows, columnRow(catalogOf(t), t.Name, c, i, c.Default))
		}
	}
	if vc == nil {
		return cols, rows
	}
	for _, r := range rts {
		if r.Kind != tds.RoutineView {
			continue
		}
		for i, c := range vc(r.Name) {
			rows = append(rows, columnRow(cat, r.Name, c, i, ""))
		}
	}
	return cols, rows
}

func columnRow(cat, table string, c catalog.Column, i int, defaultText string) []any {
	a := typeAttrs(c.Type)
	var def any
	if defaultText != "" {
		def = defaultText
	}
	return []any{
		cat, schemaName, table, c.Name, int64(i + 1), def,
		yesNo(c.Type.Nullable), columnDataType(c.Type),
		charLen(c.Type), a.octets, a.precision, a.radix, a.scale, a.datetime, a.charset, systypes.Collation(c.Type),
	}
}

// viewsRows is INFORMATION_SCHEMA.VIEWS: the portable view-definition read.
func viewsRows(rts []*tds.Routine, cat string) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("TABLE_CATALOG"), strCol("TABLE_SCHEMA"), strCol("TABLE_NAME"),
		strCol("VIEW_DEFINITION"), strCol("CHECK_OPTION"), strCol("IS_UPDATABLE"),
	}
	var rows [][]any
	for _, r := range rts {
		if r.Kind == tds.RoutineView {
			rows = append(rows, []any{cat, schemaName, r.Name, routines.InfoSchemaText(routines.ScriptDefinition(r)), "NONE", "NO"})
		}
	}
	return cols, rows
}

// routinesRows is INFORMATION_SCHEMA.ROUTINES: procedures and functions (views live in VIEWS).
func routinesRows(rts []*tds.Routine, cat string) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("SPECIFIC_CATALOG"), strCol("SPECIFIC_SCHEMA"), strCol("SPECIFIC_NAME"),
		strCol("ROUTINE_CATALOG"), strCol("ROUTINE_SCHEMA"), strCol("ROUTINE_NAME"),
		strCol("ROUTINE_TYPE"), nstrCol("DATA_TYPE"), strCol("ROUTINE_DEFINITION"),
	}
	var rows [][]any
	for _, r := range rts {
		var rtype string
		switch r.Kind {
		case tds.RoutineProc:
			rtype = "PROCEDURE"
		case tds.RoutineFunc:
			rtype = "FUNCTION"
		default:
			continue
		}
		rows = append(rows, []any{
			cat, schemaName, r.Name, cat, schemaName, r.Name,
			rtype, nil, routines.InfoSchemaText(routines.ScriptDefinition(r)),
		})
	}
	return cols, rows
}

// parametersRows is INFORMATION_SCHEMA.PARAMETERS: procedure/function parameters in declared order.
func parametersRows(rts []*tds.Routine, cat string) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("SPECIFIC_CATALOG"), strCol("SPECIFIC_SCHEMA"), strCol("SPECIFIC_NAME"),
		intCol("ORDINAL_POSITION"), strCol("PARAMETER_MODE"), strCol("PARAMETER_NAME"), strCol("DATA_TYPE"),
	}
	var rows [][]any
	for _, r := range rts {
		if r.Kind != tds.RoutineProc && r.Kind != tds.RoutineFunc {
			continue
		}
		for i, p := range r.Params {
			rows = append(rows, []any{
				cat, schemaName, r.Name, int64(i + 1), "IN", p.Name, baseTypeName(p.Type),
			})
		}
	}
	return cols, rows
}

// baseTypeName strips a declared parameter type ("decimal(10,2)") down to its base name ("decimal").
func baseTypeName(decl string) string {
	s := strings.ToLower(strings.TrimSpace(decl))
	if i := strings.IndexByte(s, '('); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return s
}

func tableConstraintsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("CONSTRAINT_CATALOG"), strCol("CONSTRAINT_SCHEMA"), strCol("CONSTRAINT_NAME"),
		strCol("TABLE_CATALOG"), strCol("TABLE_SCHEMA"), strCol("TABLE_NAME"), strCol("CONSTRAINT_TYPE"),
		strCol("IS_DEFERRABLE"), strCol("INITIALLY_DEFERRED"),
	}
	var rows [][]any
	add := func(t catalog.Table, name, kind string) {
		rows = append(rows, []any{catalogOf(t), schemaName, name, catalogOf(t), schemaName, t.Name, kind, "NO", "NO"})
	}
	for _, t := range schema.Tables {
		for _, ix := range exec.TableIndexes(t) {
			switch {
			case ix.Primary:
				add(t, ix.Name, "PRIMARY KEY")
			case ix.Unique:
				add(t, ix.Name, "UNIQUE")
			}
		}
		for _, fk := range t.ForeignKeys {
			add(t, exec.ForeignKeyName(t.Name, fk), "FOREIGN KEY")
		}
		for _, ck := range t.Checks {
			add(t, ck.Name, "CHECK")
		}
	}
	return cols, rows
}

func keyColumnUsageRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("CONSTRAINT_CATALOG"), strCol("CONSTRAINT_SCHEMA"), strCol("CONSTRAINT_NAME"),
		strCol("TABLE_CATALOG"), strCol("TABLE_SCHEMA"), strCol("TABLE_NAME"),
		strCol("COLUMN_NAME"), intCol("ORDINAL_POSITION"),
	}
	var rows [][]any
	add := func(t catalog.Table, name, col string, ord int) {
		rows = append(rows, []any{catalogOf(t), schemaName, name, catalogOf(t), schemaName, t.Name, col, int64(ord)})
	}
	for _, t := range schema.Tables {
		for _, ix := range exec.TableIndexes(t) {
			if ix.Primary || ix.Unique {
				for i, c := range ix.Columns {
					add(t, ix.Name, c, i+1)
				}
			}
		}
		for _, fk := range t.ForeignKeys {
			for i, c := range fk.Columns {
				add(t, exec.ForeignKeyName(t.Name, fk), c, i+1)
			}
		}
	}
	return cols, rows
}

func referentialConstraintsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("CONSTRAINT_CATALOG"), strCol("CONSTRAINT_SCHEMA"), strCol("CONSTRAINT_NAME"),
		strCol("UNIQUE_CONSTRAINT_CATALOG"), strCol("UNIQUE_CONSTRAINT_SCHEMA"), strCol("UNIQUE_CONSTRAINT_NAME"),
		strCol("MATCH_OPTION"), strCol("UPDATE_RULE"), strCol("DELETE_RULE"),
	}
	byName := map[string]catalog.Table{}
	for _, t := range schema.Tables {
		byName[strings.ToLower(t.Name)] = t
	}
	var rows [][]any
	for _, t := range schema.Tables {
		for _, fk := range t.ForeignKeys {
			rows = append(rows, []any{
				catalogOf(t), schemaName, exec.ForeignKeyName(t.Name, fk),
				catalogOf(t), schemaName, referencedKeyName(byName[strings.ToLower(fk.RefTable)], fk),
				"SIMPLE", fk.UpdateRule.String(), fk.DeleteRule.String(),
			})
		}
	}
	return cols, rows
}

// ReferencedKeyName is the name of the unique key a foreign key refers to: the primary key or unique constraint over the referenced columns.
func ReferencedKeyName(ref catalog.Table, fk catalog.ForeignKey) string {
	return referencedKeyName(ref, fk)
}

func referencedKeyName(ref catalog.Table, fk catalog.ForeignKey) string {
	for _, ix := range exec.TableIndexes(ref) {
		if (ix.Primary || ix.Unique) && len(ix.Columns) == len(fk.RefColumns) {
			same := true
			for i, c := range fk.RefColumns {
				same = same && strings.EqualFold(ix.Columns[i], c)
			}
			if same {
				return ix.Name
			}
		}
	}
	return "PK_" + fk.RefTable
}

// schemataRows is INFORMATION_SCHEMA.SCHEMATA: the schemas in this catalog.
func schemataRows(cat string) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("CATALOG_NAME"), strCol("SCHEMA_NAME"), strCol("SCHEMA_OWNER"),
		nstrCol("DEFAULT_CHARACTER_SET_CATALOG"), nstrCol("DEFAULT_CHARACTER_SET_SCHEMA"), strCol("DEFAULT_CHARACTER_SET_NAME"),
	}
	var rows [][]any
	for _, s := range []string{"dbo", "sys", "INFORMATION_SCHEMA"} {
		rows = append(rows, []any{cat, s, "dbo", nil, nil, "iso_1"})
	}
	return cols, rows
}

// checkConstraintsRows is INFORMATION_SCHEMA.CHECK_CONSTRAINTS: declared CHECK clauses.
func checkConstraintsRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("CONSTRAINT_CATALOG"), strCol("CONSTRAINT_SCHEMA"), strCol("CONSTRAINT_NAME"), strCol("CHECK_CLAUSE"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		for _, ck := range t.Checks {
			rows = append(rows, []any{catalogOf(t), schemaName, ck.Name, ck.Expression})
		}
	}
	return cols, rows
}

// constraintColumnUsageRows is INFORMATION_SCHEMA.CONSTRAINT_COLUMN_USAGE: the columns each key, foreign key and check constraint is on, on its own table.
func constraintColumnUsageRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("TABLE_CATALOG"), strCol("TABLE_SCHEMA"), strCol("TABLE_NAME"), strCol("COLUMN_NAME"),
		strCol("CONSTRAINT_CATALOG"), strCol("CONSTRAINT_SCHEMA"), strCol("CONSTRAINT_NAME"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		cat := catalogOf(t)
		add := func(col, name string) {
			rows = append(rows, []any{cat, schemaName, t.Name, col, cat, schemaName, name})
		}
		for _, ix := range exec.TableIndexes(t) {
			if ix.Primary || ix.Unique {
				for _, c := range ix.Columns {
					add(c, ix.Name)
				}
			}
		}
		for _, fk := range t.ForeignKeys {
			for _, c := range fk.Columns {
				add(c, exec.ForeignKeyName(t.Name, fk))
			}
		}
		for _, ck := range t.Checks {
			expr := strings.ToLower(ck.Expression)
			for _, c := range t.Columns {
				if strings.Contains(expr, "["+strings.ToLower(c.Name)+"]") {
					add(c.Name, ck.Name)
				}
			}
		}
	}
	return cols, rows
}

// viewTableUsageRows is INFORMATION_SCHEMA.VIEW_TABLE_USAGE: the base tables each view references.
func viewTableUsageRows(schema catalog.Schema, rts []*tds.Routine, cat string) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("VIEW_CATALOG"), strCol("VIEW_SCHEMA"), strCol("VIEW_NAME"),
		strCol("TABLE_CATALOG"), strCol("TABLE_SCHEMA"), strCol("TABLE_NAME"),
	}
	tableSet := map[string]catalog.Table{}
	for _, t := range schema.Tables {
		tableSet[strings.ToLower(t.Name)] = t
	}
	var rows [][]any
	for _, r := range rts {
		if r.Kind != tds.RoutineView {
			continue
		}
		for _, name := range routines.ReferencedNames(r.Body) {
			if t, ok := tableSet[strings.ToLower(name)]; ok {
				rows = append(rows, []any{cat, schemaName, r.Name, catalogOf(t), schemaName, name})
			}
		}
	}
	return cols, rows
}

// viewColumnUsageRows is INFORMATION_SCHEMA.VIEW_COLUMN_USAGE: base-table columns a view body references.
func viewColumnUsageRows(schema catalog.Schema, rts []*tds.Routine, cat string) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("VIEW_CATALOG"), strCol("VIEW_SCHEMA"), strCol("VIEW_NAME"),
		strCol("TABLE_CATALOG"), strCol("TABLE_SCHEMA"), strCol("TABLE_NAME"), strCol("COLUMN_NAME"),
	}
	byName := map[string]*catalog.Table{}
	for i := range schema.Tables {
		byName[strings.ToLower(schema.Tables[i].Name)] = &schema.Tables[i]
	}
	var rows [][]any
	for _, r := range rts {
		if r.Kind != tds.RoutineView {
			continue
		}
		toks := identTokens(r.Body)
		for _, tname := range routines.ReferencedNames(r.Body) {
			t, ok := byName[strings.ToLower(tname)]
			if !ok {
				continue
			}
			for _, c := range t.Columns {
				if toks[strings.ToLower(c.Name)] {
					rows = append(rows, []any{cat, schemaName, r.Name, catalogOf(*t), schemaName, t.Name, c.Name})
				}
			}
		}
	}
	return cols, rows
}

// identTokens collects the lowercased identifier-like tokens in a SQL body.
func identTokens(body string) map[string]bool {
	set := map[string]bool{}
	var sb strings.Builder
	flush := func() {
		if sb.Len() > 0 {
			set[strings.ToLower(sb.String())] = true
			sb.Reset()
		}
	}
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c == '_' || c == '.' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			if c == '.' {
				flush()
				continue
			}
			sb.WriteByte(c)
		} else {
			flush()
		}
	}
	flush()
	return set
}

// routineColumnsRows is INFORMATION_SCHEMA.ROUTINE_COLUMNS: empty, no table-valued functions exist.
func routineColumnsRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("TABLE_CATALOG"), strCol("TABLE_SCHEMA"), strCol("TABLE_NAME"), strCol("COLUMN_NAME"),
		intCol("ORDINAL_POSITION"), strCol("IS_NULLABLE"), strCol("DATA_TYPE"),
		nintCol("CHARACTER_MAXIMUM_LENGTH"), nintCol("NUMERIC_PRECISION"), nintCol("NUMERIC_SCALE"),
	}
	return cols, nil
}

// constraintTableUsageRows is INFORMATION_SCHEMA.CONSTRAINT_TABLE_USAGE: one row per constraint, on the table it belongs to.
func constraintTableUsageRows(schema catalog.Schema) ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("TABLE_CATALOG"), strCol("TABLE_SCHEMA"), strCol("TABLE_NAME"),
		strCol("CONSTRAINT_CATALOG"), strCol("CONSTRAINT_SCHEMA"), strCol("CONSTRAINT_NAME"),
	}
	var rows [][]any
	for _, t := range schema.Tables {
		cat := catalogOf(t)
		add := func(name string) {
			rows = append(rows, []any{cat, schemaName, t.Name, cat, schemaName, name})
		}
		for _, ix := range exec.TableIndexes(t) {
			if ix.Primary || ix.Unique {
				add(ix.Name)
			}
		}
		for _, fk := range t.ForeignKeys {
			add(exec.ForeignKeyName(t.Name, fk))
		}
		for _, ck := range t.Checks {
			add(ck.Name)
		}
	}
	return cols, rows
}

// domainsRows is INFORMATION_SCHEMA.DOMAINS: empty, no user-defined domains exist.
func domainsRows() ([]catalog.Column, [][]any) {
	cols := []catalog.Column{
		strCol("DOMAIN_CATALOG"), strCol("DOMAIN_SCHEMA"), strCol("DOMAIN_NAME"), strCol("DATA_TYPE"),
		nintCol("CHARACTER_MAXIMUM_LENGTH"), nintCol("NUMERIC_PRECISION"), nintCol("NUMERIC_SCALE"),
	}
	return cols, nil
}

// catalogOf is the table's database (TABLE_CATALOG), or the default catalog if untagged.
func catalogOf(t catalog.Table) string {
	if t.Catalog != "" {
		return t.Catalog
	}
	return catalogName
}

func strCol(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.String}}
}
func intCol(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int64}}
}
func nintCol(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.Int64, Nullable: true}}
}
func nstrCol(n string) catalog.Column {
	return catalog.Column{Name: n, Type: types.Type{Kind: types.String, Nullable: true}}
}

func yesNo(b bool) string {
	if b {
		return "YES"
	}
	return "NO"
}

func charLen(t types.Type) any {
	switch systypes.Name(t) {
	case "char", "varchar", "binary", "varbinary", "nchar", "nvarchar":
		if t.MaxLen > 0 {
			return int64(t.MaxLen)
		}
		return int64(-1)
	case "sysname":
		return int64(128)
	case "text", "image":
		return int64(2147483647)
	case "ntext":
		return int64(1073741823)
	case "xml":
		return int64(-1)
	case "sql_variant":
		return int64(0)
	}
	return nil
}

// columnDataType is DATA_TYPE of INFORMATION_SCHEMA.COLUMNS, where a sysname column is an nvarchar.
func columnDataType(t types.Type) string {
	if n := TypeName(t); n != "sysname" {
		return n
	}
	return "nvarchar"
}

type attrs struct {
	octets, precision, radix, scale, datetime, charset any
}

// typeAttrs are the columns of INFORMATION_SCHEMA.COLUMNS that follow from a column's type alone.
func typeAttrs(t types.Type) attrs {
	var a attrs
	name := systypes.Name(t)
	prec, scale := systypes.PrecScale(t)
	switch name {
	case "char", "varchar", "binary", "varbinary":
		a.octets = charLen(t)
	case "nchar", "nvarchar":
		a.octets = int64(-1)
		if t.MaxLen > 0 {
			a.octets = int64(t.MaxLen * 2)
		}
	case "sysname":
		a.octets = int64(256)
	case "text", "image":
		a.octets = int64(2147483647)
	case "ntext":
		a.octets = int64(2147483646)
	case "xml":
		a.octets = int64(-1)
	case "sql_variant":
		a.octets = int64(0)
	case "tinyint", "smallint", "int", "bigint", "decimal", "numeric", "money", "smallmoney":
		a.precision, a.radix, a.scale = prec, int64(10), scale
	case "real", "float":
		a.precision, a.radix = prec, int64(2)
	case "date", "smalldatetime":
		a.datetime = int64(0)
	case "datetime":
		a.datetime = int64(3)
	case "time", "datetime2", "datetimeoffset":
		a.datetime = scale
	}
	switch name {
	case "char", "varchar", "text":
		a.charset = "iso_1"
	case "nchar", "nvarchar", "ntext", "sysname":
		a.charset = "UNICODE"
	}
	return a
}

// applySpec puts a view's columns in SQL Server's order and of its types; a column the builder holds no data for answers NULL.
func applySpec(view string, cols []catalog.Column, rows [][]any) ([]catalog.Column, [][]any) {
	spec, ok := viewSpecs[view]
	if !ok {
		return cols, rows
	}
	at := make(map[string]int, len(cols))
	for i, c := range cols {
		at[c.Name] = i
	}
	var out []catalog.Column
	var from []int
	for _, f := range strings.Split(spec, ",") {
		p := strings.Split(f, ":")
		t := types.Type{Nullable: p[2] == "1"}
		switch p[1] {
		case "s":
			t.Kind = types.String
		case "i8":
			t.Kind = types.Int8
		case "i16":
			t.Kind = types.Int16
		case "i32":
			t.Kind = types.Int32
		case "i64":
			t.Kind = types.Int64
		case "t":
			t.Kind, t.Name = types.Time, "datetime"
		}
		out = append(out, catalog.Column{Name: p[0], Type: t})
		if i, ok := at[p[0]]; ok {
			from = append(from, i)
		} else {
			from = append(from, -1)
		}
	}
	shaped := make([][]any, len(rows))
	for r, row := range rows {
		nr := make([]any, len(out))
		for i, j := range from {
			if j >= 0 {
				nr[i] = row[j]
			}
		}
		shaped[r] = nr
	}
	return out, shaped
}
