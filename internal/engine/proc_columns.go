// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var (
	sigColumns   = procSig{name: "sp_columns", params: []string{"@table_name", "@table_owner", "@table_qualifier", "@column_name", "@ODBCVer"}, required: "@table_name"}
	sigColumns90 = procSig{name: "sp_columns_90", params: []string{"@table_name", "@table_owner", "@table_qualifier", "@column_name", "@ODBCVer", "@fUsePattern"}, required: "@table_name"}

	sigColumns100 = procSig{name: "sp_columns_100", params: []string{"@table_name", "@table_owner", "@table_qualifier", "@column_name", "@NameScope", "@ODBCVer", "@fUsePattern"}, required: "@table_name"}
)

func columnsColumns(v90, v100 bool) []catalog.Column {
	s, i, n := types.String, types.Int32, types.Int16
	cols := []catalog.Column{
		shapeCol("TABLE_QUALIFIER", s, true), shapeCol("TABLE_OWNER", s, true), shapeCol("TABLE_NAME", s, true), shapeCol("COLUMN_NAME", s, true),
		shapeCol("DATA_TYPE", n, true), shapeCol("TYPE_NAME", s, true), shapeCol("PRECISION", i, true), shapeCol("LENGTH", i, true),
		shapeCol("SCALE", n, true), shapeCol("RADIX", n, true), shapeCol("NULLABLE", n, true), shapeCol("REMARKS", s, true),
		shapeCol("COLUMN_DEF", s, true), shapeCol("SQL_DATA_TYPE", n, true), shapeCol("SQL_DATETIME_SUB", n, true), shapeCol("CHAR_OCTET_LENGTH", i, true),
		shapeCol("ORDINAL_POSITION", i, true), shapeCol("IS_NULLABLE", s, true),
	}
	if v100 {
		for _, c := range []string{"SS_IS_SPARSE", "SS_IS_COLUMN_SET", "SS_IS_COMPUTED", "SS_IS_IDENTITY"} {
			cols = append(cols, shapeCol(c, n, true))
		}
	}
	if v90 {
		for _, c := range []string{"SS_UDT_CATALOG_NAME", "SS_UDT_SCHEMA_NAME", "SS_UDT_ASSEMBLY_TYPE_NAME", "SS_XML_SCHEMACOLLECTION_CATALOG_NAME", "SS_XML_SCHEMACOLLECTION_SCHEMA_NAME", "SS_XML_SCHEMACOLLECTION_NAME"} {
			cols = append(cols, shapeCol(c, s, true))
		}
	}
	return append(cols, shapeCol("SS_DATA_TYPE", types.Int8, true))
}

func spColumns(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	return columnsProc(ctx, b, args, sigColumns)
}

func spColumns90(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	return columnsProc(ctx, b, args, sigColumns90)
}

func spColumns100(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	return columnsProc(ctx, b, args, sigColumns100)
}

// columnsProc is the getColumns backing proc: the columns of the tables and views the call names, as ODBC describes them for the driver version it asks for.
func columnsProc(ctx context.Context, b tds.Backend, args []procArg, sig procSig) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sig, args)
	if err != nil {
		return nil, true, err
	}
	v100 := sig.name == sigColumns100.name
	v90 := v100 || sig.name == sigColumns90.name
	pattern, err := a.flag("@fUsePattern", true)
	if err != nil {
		return nil, true, err
	}
	ver, err := a.integer("@ODBCVer", 2)
	if err != nil {
		return nil, true, err
	}
	name, nameNull := a.text("@table_name")
	owner, ownerNull := a.text("@table_owner")
	colName, colNull := a.text("@column_name")
	if pattern {
		colName = strings.ReplaceAll(colName, "[", "[[]")
	}
	qv, _ := a.val("@table_qualifier")
	switch dbQualifierOf(ctx, qv) {
	case qualEmpty, qualWrong:
		return nil, true, errWrongDatabase
	}
	nameScopeOK := true
	if nv, given := a.val("@NameScope"); v100 && given {
		scope, err := a.integer("@NameScope", 0)
		if err != nil {
			return nil, true, err
		}
		nameScopeOK = nv != nil && (scope == 0 || scope == 2)
	}
	cols := columnsColumns(v90, v100)
	order := &tds.Query{OrderBy: []tds.OrderItem{{Column: "TABLE_OWNER"}, {Column: "TABLE_NAME"}, {Column: "ORDINAL_POSITION"}}}
	db := procDatabase(ctx, qv)
	if !nameScopeOK || isSystemDB(db) || (!ownerNull && !nameMatches("dbo", owner, pattern)) {
		rs, err := exec.Apply(cols, nil, order)
		return rs, true, err
	}
	schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: db})
	if err != nil {
		return nil, true, err
	}
	var data [][]any
	collect := func(qualifier any, table string, cs []catalog.Column) {
		for i, c := range cs {
			if !colNull && !nameMatches(c.Name, colName, pattern) {
				continue
			}
			c.Type.Nullable = exec.ColumnNullable(c, cs)
			data = append(data, columnRow(qualifier, table, c, int64(i+1), ver == 3, v90, v100))
		}
	}
	for _, t := range schema.Tables {
		if nameNull || nameMatches(t.Name, name, pattern) {
			collect(catOf(t, db), t.Name, t.Columns)
		}
	}
	for _, r := range listRoutines(ctx, b, db) {
		if r.Kind == tds.RoutineView && (nameNull || nameMatches(r.Name, name, pattern)) {
			collect(catOf(catalog.Table{}, db), r.Name, viewColumns(ctx, b, r.Name))
		}
	}
	rs, err := exec.Apply(cols, data, order)
	return rs, true, err
}

// viewColumns are the columns a stored view answers, read from the empty result of selecting from it.
func viewColumns(ctx context.Context, b tds.Backend, name string) []catalog.Column {
	rs, err := Query(ctx, b, "SELECT TOP 0 * FROM ["+strings.ReplaceAll(name, "]", "]]")+"]")
	if err != nil {
		return nil
	}
	defer rs.Close()
	return rs.Columns()
}

// viewColumnReader reads the columns of the stored views of database db, one view a call.
func viewColumnReader(ctx context.Context, b tds.Backend, db string) func(string) []catalog.Column {
	return func(name string) []catalog.Column { return viewColumnsIn(ctx, b, db, name) }
}

// viewColumnsIn is viewColumns for a view of the database db, which is the session's own when it is empty or the current one.
func viewColumnsIn(ctx context.Context, b tds.Backend, db, name string) []catalog.Column {
	if db == "" || strings.EqualFold(db, currentDB(ctx)) {
		return viewColumns(ctx, b, name)
	}
	rs, err := Query(ctx, b, "SELECT TOP 0 * FROM ["+strings.ReplaceAll(db, "]", "]]")+"].[dbo].["+strings.ReplaceAll(name, "]", "]]")+"]")
	if err != nil {
		return nil
	}
	defer rs.Close()
	return rs.Columns()
}

// columnRow is the answer for one column: the ODBC data type and sizes of its SQL Server type, for the driver version and the proc's form.
func columnRow(qualifier any, table string, c catalog.Column, ordinal int64, v3, v90, v100 bool) []any {
	t := c.Type
	n := systypes.Name(t)
	info := odbcColumn(t, n, v3, v90, v100)
	typeName := info.typeName
	if c.Identity {
		typeName += " identity"
		if n == "decimal" || n == "numeric" {
			typeName = n + "() identity"
		}
	}
	nullable := t.Nullable && !c.Identity && n != "timestamp"
	var def any
	if c.Default != "" {
		def = c.Default
	}
	row := []any{
		qualifier, "dbo", table, c.Name,
		info.dataType, typeName, info.precision, info.length,
		info.scale, info.radix, boolInt64(nullable), nil,
		def, info.sqlType, info.sub, info.octets,
		ordinal, yesNo(nullable),
	}
	if v100 {
		row = append(row, int64(0), int64(0), boolInt64(c.Computed != ""), boolInt64(c.Identity))
	}
	if v90 {
		row = append(row, nil, nil, nil, nil, nil, nil)
	}
	return append(row, ssDataType(n, nullable))
}

func boolInt64(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

type odbcInfo struct {
	dataType  int64
	typeName  string
	precision int64
	length    int64
	scale     any
	radix     any
	sqlType   int64
	sub       any
	octets    any
}

// odbcColumn is what SQL Server's sp_columns answers for a type: n is its sys.types name, v3 whether the driver is ODBC 3 (not 2), v90 whether the proc is sp_columns_90, which names the max types and xml as themselves.
func odbcColumn(t types.Type, n string, v3, v90, v100 bool) odbcInfo {
	prec, scale := systypes.PrecScale(t)
	size := systypes.Len(t)
	text := func(dt int64, wide bool) odbcInfo {
		if size < 0 {
			return maxType(n, dt, wide, v90)
		}
		prec := size
		if wide {
			prec = size / 2
		}
		return odbcInfo{dt, n, prec, size, nil, nil, dt, nil, size}
	}
	switch n {
	case "bit":
		return odbcInfo{-7, n, 1, 1, nil, nil, -7, nil, nil}
	case "tinyint":
		return odbcInfo{-6, n, 3, 1, int64(0), int64(10), -6, nil, nil}
	case "smallint":
		return odbcInfo{5, n, 5, 2, int64(0), int64(10), 5, nil, nil}
	case "int":
		return odbcInfo{4, n, 10, 4, int64(0), int64(10), 4, nil, nil}
	case "bigint":
		return odbcInfo{-5, n, 19, 8, int64(0), int64(10), -5, nil, nil}
	case "real", "float":
		dt, p, l := int64(7), int64(7), int64(4)
		if n == "float" {
			dt, p, l = 6, 15, 8
		}
		radix := int64(10)
		if v3 {
			radix = 2
			p = 24
			if n == "float" {
				p = 53
			}
		}
		return odbcInfo{dt, n, p, l, nil, radix, dt, nil, nil}
	case "decimal", "numeric":
		dt := int64(3)
		if n == "numeric" {
			dt = 2
		}
		return odbcInfo{dt, n, prec, prec + 2, scale, int64(10), dt, nil, nil}
	case "money":
		return odbcInfo{3, n, 19, 21, int64(4), int64(10), 3, nil, nil}
	case "smallmoney":
		return odbcInfo{3, n, 10, 12, int64(4), int64(10), 3, nil, nil}
	case "smalldatetime", "datetime":
		dt := int64(11)
		if v3 {
			dt = 93
		}
		p, sc := int64(16), int64(0)
		if n == "datetime" {
			p, sc = 23, 3
		}
		return odbcInfo{dt, n, p, 16, sc, nil, 9, int64(3), nil}
	case "date", "time", "datetime2", "datetimeoffset":
		if v100 {
			return dateTimeColumn(n, prec, scale, v3)
		}
		return odbcInfo{-9, n, prec, prec * 2, nil, nil, -9, nil, nil}
	case "uniqueidentifier":
		return odbcInfo{-11, n, 36, 16, nil, nil, -11, nil, nil}
	case "char":
		return text(1, false)
	case "varchar":
		return text(12, false)
	case "nchar":
		return text(-8, true)
	case "nvarchar", "sysname":
		return text(-9, true)
	case "binary":
		return text(-2, false)
	case "varbinary":
		return text(-3, false)
	case "timestamp":
		return odbcInfo{-2, n, 8, 8, nil, nil, -2, nil, int64(8)}
	case "text":
		return odbcInfo{-1, n, 2147483647, 2147483647, nil, nil, -1, nil, int64(2147483647)}
	case "ntext":
		return odbcInfo{-10, n, 1073741823, 2147483646, nil, nil, -10, nil, int64(2147483646)}
	case "image":
		return odbcInfo{-4, n, 2147483647, 2147483647, nil, nil, -4, nil, int64(2147483647)}
	case "xml":
		if v90 {
			return odbcInfo{-152, n, 0, 0, nil, nil, -152, nil, int64(0)}
		}
		return odbcInfo{-10, n, 1073741823, 2147483646, nil, nil, -10, nil, int64(2147483646)}
	case "sql_variant":
		return odbcInfo{-150, n, 0, 8000, nil, int64(10), -150, nil, int64(8000)}
	}
	return odbcInfo{-9, n, prec, size, nil, nil, -9, nil, nil}
}

// dateTimeColumn is what sp_columns_100 answers for the four date and time types: the ODBC date and time structs they bind to, in the driver's ODBC 2 or 3 codes.
func dateTimeColumn(n string, prec, scale int64, v3 bool) odbcInfo {
	switch n {
	case "date":
		dt := int64(9)
		if v3 {
			dt = 91
		}
		return odbcInfo{dt, n, prec, 6, int64(0), nil, 9, int64(1), nil}
	case "time":
		return odbcInfo{-154, n, prec, 12, scale, nil, -154, int64(0), nil}
	case "datetime2":
		dt := int64(11)
		if v3 {
			dt = 93
		}
		return odbcInfo{dt, n, prec, 16, scale, nil, 9, int64(3), nil}
	}
	return odbcInfo{-155, n, prec, 20, scale, nil, -155, int64(0), nil}
}

// maxType is a varchar, nvarchar or varbinary of no declared length: sp_columns answers it as the text, ntext or image it is read as, and sp_columns_90 as itself with no size.
func maxType(n string, dt int64, wide, v90 bool) odbcInfo {
	if v90 {
		return odbcInfo{dt, n, 0, 0, nil, nil, dt, nil, int64(0)}
	}
	switch {
	case wide:
		return odbcInfo{-10, "ntext", 1073741823, 2147483646, nil, nil, -10, nil, int64(2147483646)}
	case dt == -3:
		return odbcInfo{-4, "image", 2147483647, 2147483647, nil, nil, -4, nil, int64(2147483647)}
	}
	return odbcInfo{-1, "text", 2147483647, 2147483647, nil, nil, -1, nil, int64(2147483647)}
}

// ssDataType is the SQL Server type code sp_columns ends with: the legacy TDS type of the column, which depends on whether it can hold NULL.
func ssDataType(n string, nullable bool) int64 {
	pick := func(null, notNull int64) int64 {
		if nullable {
			return null
		}
		return notNull
	}
	switch n {
	case "tinyint":
		return pick(38, 48)
	case "smallint":
		return pick(38, 52)
	case "int":
		return pick(38, 56)
	case "bigint":
		return pick(108, 63)
	case "bit":
		return 50
	case "real":
		return pick(109, 59)
	case "float":
		return pick(109, 62)
	case "money":
		return pick(110, 60)
	case "smallmoney":
		return pick(110, 122)
	case "smalldatetime":
		return pick(111, 58)
	case "datetime":
		return pick(111, 61)
	case "decimal":
		return pick(106, 55)
	case "numeric":
		return pick(108, 63)
	case "uniqueidentifier":
		return 37
	case "char", "nchar":
		return pick(39, 47)
	case "varchar", "nvarchar", "sysname", "sql_variant":
		return 39
	case "binary":
		return pick(37, 45)
	case "varbinary":
		return 37
	case "timestamp":
		return 45
	case "text", "ntext":
		return 35
	case "image":
		return 34
	}
	return 0
}
