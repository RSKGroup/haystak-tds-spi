// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var (
	sigColumnsManaged      = procSig{name: "sp_columns_managed", params: []string{"@Catalog", "@Owner", "@Table", "@Column", "@SchemaType"}}
	sigIndexesManaged      = procSig{name: "sp_indexes_managed", params: []string{"@Catalog", "@Owner", "@Table", "@Name"}}
	sigIndexColumnsManaged = procSig{name: "sp_indexcolumns_managed", params: []string{"@Catalog", "@Owner", "@Table", "@ConstraintName", "@Column"}}
)

// managedCol declares a column the way sp_columns_managed and its two companions declare theirs: nvarchar(128) for a name, and the numeric kinds ADO.NET reads them as.
func managedCol(name string, k types.Kind, nullable bool) catalog.Column {
	t := types.Type{Kind: k, Nullable: nullable}
	if k == types.String {
		t.Name, t.MaxLen = "nvarchar", 128
	}
	return catalog.Column{Name: name, Type: t}
}

func columnsManagedShape() []catalog.Column {
	s, i := types.String, types.Int32
	cols := []catalog.Column{
		managedCol("TABLE_CATALOG", s, true), managedCol("TABLE_SCHEMA", s, true), managedCol("TABLE_NAME", s, false), managedCol("COLUMN_NAME", s, true),
		managedCol("ORDINAL_POSITION", i, true), managedCol("COLUMN_DEFAULT", s, true), managedCol("IS_NULLABLE", s, true), managedCol("DATA_TYPE", s, true),
		managedCol("CHARACTER_MAXIMUM_LENGTH", i, true), managedCol("CHARACTER_OCTET_LENGTH", i, true), managedCol("NUMERIC_PRECISION", types.Int8, true),
		managedCol("NUMERIC_PRECISION_RADIX", types.Int16, true), managedCol("NUMERIC_SCALE", i, true), managedCol("DATETIME_PRECISION", types.Int16, true),
		managedCol("CHARACTER_SET_CATALOG", s, true), managedCol("CHARACTER_SET_SCHEMA", s, true), managedCol("CHARACTER_SET_NAME", s, true),
		managedCol("COLLATION_CATALOG", s, true), managedCol("IS_SPARSE", types.Bool, true), managedCol("IS_COLUMN_SET", types.Bool, true), managedCol("IS_FILESTREAM", types.Bool, false),
	}
	cols[4].Type.Name, cols[6].Type.Name, cols[6].Type.MaxLen = "", "varchar", 3
	cols[5].Type.MaxLen = 4000
	return cols
}

// likeArg is whether a value matches a parameter read as a LIKE pattern, NULL (or left out) matching all, and a missing value matching only that.
func likeArg(a boundArgs, name string, value any) bool {
	p, null := a.text(name)
	if null {
		return true
	}
	s, ok := value.(string)
	return ok && exec.Like(s, p)
}

// sameArg is whether a value equals a parameter read as a name, NULL (or left out) matching all, and a missing value matching only that.
func sameArg(a boundArgs, name string, value any) bool {
	p, null := a.text(name)
	if null {
		return true
	}
	s, ok := value.(string)
	return ok && nameMatches(s, p, false)
}

// schemaTypeKeeps reads @SchemaType as SQL Server compares it to a number, before any row is read: the text converts to an int (an empty one is 0, a sign alone is 0, one past the range of an int is Msg 248, one that is no whole number is Msg 245), and 0 (the default) and 1 keep every column, as the gateway has no sparse column or column set; 2, any other number and NULL keep none.
func schemaTypeKeeps(a boundArgs) (bool, error) {
	v, given := a.val("@SchemaType")
	if !given {
		return true, nil
	}
	if v == nil {
		return false, nil
	}
	text := str(v)
	digits := strings.Trim(text, " ")
	neg := strings.HasPrefix(digits, "-")
	if neg || strings.HasPrefix(digits, "+") {
		digits = digits[1:]
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false, &procError{245, 1, fmt.Sprintf("Conversion failed when converting the nvarchar value '%s' to data type int.", text)}
		}
	}
	digits = strings.TrimLeft(digits, "0")
	limit := "2147483647"
	if neg {
		limit = "2147483648"
	}
	if len(digits) > len(limit) || (len(digits) == len(limit) && digits > limit) {
		return false, &procError{248, 1, fmt.Sprintf("The conversion of the nvarchar value '%s' overflowed an int column.", text)}
	}
	return digits == "" || (digits == "1" && !neg), nil
}

// spColumnsManaged is the Columns collection of ADO.NET's GetSchema: the columns of the tables and views, as INFORMATION_SCHEMA.COLUMNS gives them, with the sparse and file stream flags, the names read as LIKE patterns.
func spColumnsManaged(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigColumnsManaged, args)
	if err != nil {
		return nil, true, err
	}
	keep, err := schemaTypeKeeps(a)
	if err != nil {
		return nil, true, err
	}
	var data [][]any
	if keep {
		db := procDatabase(ctx, nil)
		schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: db})
		if err != nil {
			return nil, true, err
		}
		catalogs := map[string]any{}
		for _, t := range schema.Tables {
			catalogs[strings.ToLower(t.Name)] = catOf(t, db)
		}
		rs, err := Query(ctx, b, "SELECT TABLE_CATALOG, TABLE_SCHEMA, TABLE_NAME, COLUMN_NAME, ORDINAL_POSITION, COLUMN_DEFAULT, IS_NULLABLE, DATA_TYPE, CHARACTER_MAXIMUM_LENGTH, CHARACTER_OCTET_LENGTH, NUMERIC_PRECISION, NUMERIC_PRECISION_RADIX, NUMERIC_SCALE, DATETIME_PRECISION, CHARACTER_SET_NAME FROM INFORMATION_SCHEMA.COLUMNS")
		if err != nil {
			return nil, true, err
		}
		defer rs.Close()
		for rs.Next() {
			v, err := rs.Values()
			if err != nil {
				return nil, true, err
			}
			if cat, ok := catalogs[strings.ToLower(str(v[2]))]; ok {
				v[0] = cat
			} else if db != "" {
				v[0] = db
			}
			if !likeArg(a, "@Catalog", v[0]) || !likeArg(a, "@Owner", v[1]) || !likeArg(a, "@Table", v[2]) || !likeArg(a, "@Column", v[3]) {
				continue
			}
			data = append(data, append(append([]any{}, v[:14]...), nil, nil, v[14], nil, false, false, false))
		}
		if err := rs.Err(); err != nil {
			return nil, true, err
		}
	}
	rs, err := exec.Apply(columnsManagedShape(), data, &tds.Query{OrderBy: []tds.OrderItem{{Column: "TABLE_CATALOG"}, {Column: "TABLE_SCHEMA"}, {Column: "TABLE_NAME"}, {Column: "IS_NULLABLE"}, {Column: "ORDINAL_POSITION"}}})
	return rs, true, err
}

func indexesManagedShape() []catalog.Column {
	s := types.String
	cols := []catalog.Column{
		managedCol("constraint_catalog", s, true), managedCol("constraint_schema", s, true), managedCol("constraint_name", s, true),
		managedCol("table_catalog", s, true), managedCol("table_schema", s, true), managedCol("table_name", s, false), managedCol("index_name", s, true),
		managedCol("type_desc", s, true),
	}
	cols[7].Type.MaxLen = 60
	return cols
}

func indexColumnsManagedShape() []catalog.Column {
	s := types.String
	return []catalog.Column{
		managedCol("constraint_catalog", s, true), managedCol("constraint_schema", s, true), managedCol("constraint_name", s, true),
		managedCol("table_catalog", s, true), managedCol("table_schema", s, true), managedCol("table_name", s, false), managedCol("column_name", s, true),
		managedCol("ordinal_position", types.Int32, true), managedCol("KeyType", types.Int8, false), managedCol("index_name", s, true),
	}
}

// managedTable is a table of the session's database a call of sp_indexes_managed or sp_indexcolumns_managed names, with the catalog it is in.
type managedTable struct {
	catalog any
	table   catalog.Table
}

// managedTables are the tables the call's catalog, owner and table parameters name, each parameter read as a name and not as a pattern.
func managedTables(ctx context.Context, b tds.Backend, a boundArgs) ([]managedTable, error) {
	if !sameArg(a, "@Owner", "dbo") {
		return nil, nil
	}
	db := procDatabase(ctx, nil)
	schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: db})
	if err != nil {
		return nil, err
	}
	var out []managedTable
	for _, t := range schema.Tables {
		cat := catOf(t, db)
		if sameArg(a, "@Catalog", cat) && sameArg(a, "@Table", t.Name) {
			out = append(out, managedTable{cat, t})
		}
	}
	return out, nil
}

// spIndexesManaged is the Indexes collection of ADO.NET's GetSchema: each index of a table, by name and kind.
func spIndexesManaged(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigIndexesManaged, args)
	if err != nil {
		return nil, true, err
	}
	tables, err := managedTables(ctx, b, a)
	if err != nil {
		return nil, true, err
	}
	var data [][]any
	for _, mt := range tables {
		cat, t := mt.catalog, mt.table
		for _, ix := range exec.TableIndexes(t) {
			if !sameArg(a, "@Name", ix.Name) {
				continue
			}
			kind := "NONCLUSTERED"
			if ix.Clustered {
				kind = "CLUSTERED"
			}
			data = append(data, []any{cat, "dbo", ix.Name, cat, "dbo", t.Name, ix.Name, kind})
		}
	}
	rs, err := exec.Apply(indexesManagedShape(), data, &tds.Query{OrderBy: []tds.OrderItem{{Column: "table_name"}, {Column: "index_name"}}})
	return rs, true, err
}

// spIndexColumnsManaged is the IndexColumns collection of ADO.NET's GetSchema: each column of an index, with its place in the key and the id of its type.
func spIndexColumnsManaged(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigIndexColumnsManaged, args)
	if err != nil {
		return nil, true, err
	}
	tables, err := managedTables(ctx, b, a)
	if err != nil {
		return nil, true, err
	}
	var data [][]any
	for _, mt := range tables {
		cat, t := mt.catalog, mt.table
		for _, ix := range exec.TableIndexes(t) {
			if !sameArg(a, "@ConstraintName", ix.Name) {
				continue
			}
			for k, c := range ix.Columns {
				cd, found := colDef(t, c)
				if !found || !sameArg(a, "@Column", cd.Name) {
					continue
				}
				data = append(data, []any{cat, "dbo", ix.Name, cat, "dbo", t.Name, cd.Name, int64(k + 1), systypes.SystemID(cd.Type), ix.Name})
			}
		}
	}
	rs, err := exec.Apply(indexColumnsManagedShape(), data, &tds.Query{OrderBy: []tds.OrderItem{{Column: "table_name"}, {Column: "index_name"}, {Column: "column_name"}}})
	return rs, true, err
}
