// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/sysviews"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var (
	sigStoredProcedures = procSig{name: "sp_stored_procedures", params: []string{"@sp_name", "@sp_owner", "@sp_qualifier", "@fUsePattern"}}
	sigSprocColumns     = procSig{name: "sp_sproc_columns", params: []string{"@procedure_name", "@procedure_owner", "@procedure_qualifier", "@column_name", "@ODBCVer", "@fUsePattern"}}
	sigSprocColumns100  = procSig{name: "sp_sproc_columns_100", params: sigSprocColumns.params}
	sigDatabases        = procSig{name: "sp_databases"}
)

// procedureObject is a stored procedure or function as the ODBC procedures list it, in the group SQL Server numbers a procedure 1 and a function 0.
type procedureObject struct {
	routine *tds.Routine
	number  int64
}

func procedureObjects(ctx context.Context, b tds.Backend, db string) []procedureObject {
	var out []procedureObject
	for _, r := range listRoutines(ctx, b, db) {
		switch r.Kind {
		case tds.RoutineProc:
			out = append(out, procedureObject{r, 1})
		case tds.RoutineFunc:
			out = append(out, procedureObject{r, 0})
		}
	}
	return out
}

// systemProcedures are the procedures this gateway answers, listed under sys as SQL Server lists its own; the caller sorts them.
func systemProcedures() []string {
	names := make([]string, 0, len(procDispatch))
	for n := range procDispatch {
		names = append(names, n)
	}
	return names
}

func hasProcedure(procs []procedureObject, name string) bool {
	for _, p := range procs {
		if sameName(p.routine.Name, name) {
			return true
		}
	}
	return false
}

// isDefaultSchema is whether an owner argument names dbo, the schema every procedure of this gateway is in.
func isDefaultSchema(owner string) bool {
	return strings.EqualFold(strings.TrimRight(owner, " "), "dbo")
}

func storedProceduresColumns() []catalog.Column {
	s, i := types.String, types.Int32
	return []catalog.Column{
		shapeCol("PROCEDURE_QUALIFIER", s, true), shapeCol("PROCEDURE_OWNER", s, true), shapeCol("PROCEDURE_NAME", s, true),
		shapeCol("NUM_INPUT_PARAMS", i, true), shapeCol("NUM_OUTPUT_PARAMS", i, true), shapeCol("NUM_RESULT_SETS", i, true),
		shapeCol("REMARKS", s, true), shapeCol("PROCEDURE_TYPE", types.Int16, true),
	}
}

// spStoredProcedures is the getProcedures backing proc: the stored procedures and functions the call names, and the system procedures this gateway answers.
func spStoredProcedures(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigStoredProcedures, args)
	if err != nil {
		return nil, true, err
	}
	pattern, err := a.flag("@fUsePattern", true)
	if err != nil {
		return nil, true, err
	}
	qv, _ := a.val("@sp_qualifier")
	name, nameNull := a.text("@sp_name")
	owner, ownerNull := a.text("@sp_owner")
	switch dbQualifierOf(ctx, qv) {
	case qualWrong:
		return nil, true, errWrongDatabase
	case qualEmpty:
		name, nameNull, owner, ownerNull = "", false, "", false
	}
	if !nameNull && name == "%" {
		nameNull = true
	}
	if !ownerNull && owner == "%" {
		ownerNull = true
	}
	db := procDatabase(ctx, qv)
	procs := procedureObjects(ctx, b, db)
	exact := !nameNull && !strings.ContainsAny(owner+name, "%_") && hasProcedure(procs, name) && (ownerNull || owner == "" || isDefaultSchema(owner))
	fast := !pattern || exact
	q := catOf(catalog.Table{}, db)
	row := func(owner, name string, number int64) []any {
		return []any{q, owner, fmt.Sprintf("%s;%d", name, number), int64(-1), int64(-1), int64(-1), nil, int64(2)}
	}
	var data [][]any
	switch {
	case fast && nameNull:
		for _, p := range procs {
			data = append(data, row("dbo", p.routine.Name, p.number))
		}
		for _, n := range systemProcedures() {
			data = append(data, row("sys", n, 1))
		}
	case fast:
		for _, p := range procs {
			if sameName(p.routine.Name, name) && (ownerNull || owner == "" || isDefaultSchema(owner)) {
				data = append(data, row("dbo", p.routine.Name, p.number))
			}
		}
	default:
		pn, po := "%", "%"
		if !nameNull {
			pn = name
		}
		if !ownerNull {
			po = owner
		}
		for _, p := range procs {
			if exec.Like(p.routine.Name, pn) && exec.Like("dbo", po) {
				data = append(data, row("dbo", p.routine.Name, p.number))
			}
		}
		system := nameNull || exec.Like(name, "sp_%") || exec.Like(name, "xp_%")
		if system && exec.Like("sys", po) {
			for _, n := range systemProcedures() {
				if exec.Like(n, pn) {
					data = append(data, row("sys", n, 1))
				}
			}
		}
	}
	rs, err := exec.Apply(storedProceduresColumns(), data, &tds.Query{OrderBy: []tds.OrderItem{{Column: "PROCEDURE_QUALIFIER"}, {Column: "PROCEDURE_OWNER"}, {Column: "PROCEDURE_NAME"}}})
	return rs, true, err
}

func sprocColumnsColumns(v100 bool) []catalog.Column {
	s, i, n := types.String, types.Int32, types.Int16
	cols := []catalog.Column{
		shapeCol("PROCEDURE_QUALIFIER", s, true), shapeCol("PROCEDURE_OWNER", s, true), shapeCol("PROCEDURE_NAME", s, true), shapeCol("COLUMN_NAME", s, true),
		shapeCol("COLUMN_TYPE", n, true), shapeCol("DATA_TYPE", n, true), shapeCol("TYPE_NAME", s, true), shapeCol("PRECISION", i, true),
		shapeCol("LENGTH", i, true), shapeCol("SCALE", n, true), shapeCol("RADIX", n, true), shapeCol("NULLABLE", n, true),
		shapeCol("REMARKS", s, true), shapeCol("COLUMN_DEF", s, true), shapeCol("SQL_DATA_TYPE", n, true), shapeCol("SQL_DATETIME_SUB", n, true),
		shapeCol("CHAR_OCTET_LENGTH", i, true), shapeCol("ORDINAL_POSITION", i, true), shapeCol("IS_NULLABLE", s, true),
	}
	if v100 {
		for _, c := range sprocColumns100Extra {
			cols = append(cols, shapeCol(c, s, true))
		}
	}
	return append(cols, shapeCol("SS_DATA_TYPE", types.Int8, true))
}

// sprocColumns100Extra are the columns sp_sproc_columns_100 holds between IS_NULLABLE and SS_DATA_TYPE; a parameter of a built-in type has no value in any of them.
var sprocColumns100Extra = []string{
	"SS_TYPE_CATALOG_NAME", "SS_TYPE_SCHEMA_NAME", "SS_UDT_CATALOG_NAME", "SS_UDT_SCHEMA_NAME", "SS_UDT_ASSEMBLY_TYPE_NAME",
	"SS_XML_SCHEMACOLLECTION_CATALOG_NAME", "SS_XML_SCHEMACOLLECTION_SCHEMA_NAME", "SS_XML_SCHEMACOLLECTION_NAME",
}

// sprocRow is the row of one parameter or return value, with the columns sp_sproc_columns_100 adds when v100: the last column, SS_DATA_TYPE, follows them.
func sprocRow(v100 bool, head []any, ss int64) []any {
	if v100 {
		for range sprocColumns100Extra {
			head = append(head, nil)
		}
	}
	return append(head, ss)
}

var groupNumber = regexp.MustCompile(`^ *([+-]?)([0-9]*) *$`)

// procedureGroup is the group number a name's ";N" part holds, read as SQL Server reads the two characters after the semicolon: as an int, of which a lone sign or blanks is 0.
func procedureGroup(text string) (int64, error) {
	r := []rune(text)
	if len(r) > 2 {
		r = r[:2]
	}
	s := string(r)
	m := groupNumber.FindStringSubmatch(s)
	if m == nil {
		return 0, &procError{245, 1, fmt.Sprintf("Conversion failed when converting the nvarchar value '%s' to data type int.", s)}
	}
	if m[2] == "" {
		return 0, nil
	}
	n, _ := strconv.ParseInt(m[1]+m[2], 10, 64)
	return n, nil
}

// sprocColumn is the answer for one parameter of a procedure: the ODBC type and sizes of its declared type, for the driver version of the call; sp_sproc_columns_100 gives the date and time types as the ODBC structs they bind to and a max type as itself with no size.
func sprocColumn(q any, p procedureObject, param tds.RoutineParam, ordinal int64, v3, v100 bool) []any {
	t := systypes.FromDeclared(param.Type)
	n := systypes.Name(t)
	info := odbcColumn(t, n, v3, v100, v100)
	switch n {
	case "date", "time", "datetime2", "datetimeoffset":
		_, scale := systypes.PrecScale(t)
		info.scale = scale
		info.sub = map[string]int64{"date": 1, "time": 0, "datetime2": 3, "datetimeoffset": 0}[n]
	}
	direction := int64(1)
	if param.Output {
		direction = 2
	}
	return sprocRow(v100, []any{
		q, "dbo", fmt.Sprintf("%s;%d", p.routine.Name, p.number), param.Name, direction,
		info.dataType, info.typeName, info.precision, info.length, info.scale, info.radix, int64(1), nil,
		nil, info.sqlType, info.sub, info.octets, ordinal, "YES",
	}, ssDataType(n, true))
}

func returnValueRow(q any, p procedureObject, v100 bool) []any {
	return sprocRow(v100, []any{
		q, "dbo", fmt.Sprintf("%s;%d", p.routine.Name, p.number), "@RETURN_VALUE", int64(5),
		int64(4), "int", int64(10), int64(4), int64(0), int64(10), int64(0), nil,
		nil, int64(4), nil, nil, int64(0), "NO",
	}, 56)
}

var returnsTable = regexp.MustCompile(`(?i)^\s*RETURNS\s+(@\S+\s+)?TABLE`)

// functionReturn is what a function returns: a scalar of the type its RETURNS names, or a table; ok is false for a function whose text names no return.
func functionReturn(r *tds.Routine) (decl string, table, ok bool) {
	if decl, ok := sysviews.ReturnType(r.Body); ok {
		return decl, false, true
	}
	table = returnsTable.MatchString(r.Body)
	return "", table, table
}

// functionReturnRow is the row of a function's return value: the value of a scalar function as a nullable parameter of its type in the direction 5, and for a function that returns a table the row that says so.
func functionReturnRow(q any, p procedureObject, decl string, table, v3, v100 bool) []any {
	if table {
		return sprocRow(v100, []any{
			q, "dbo", fmt.Sprintf("%s;%d", p.routine.Name, p.number), "@TABLE_RETURN_VALUE", int64(3),
			nil, "table", int64(0), int64(0), int64(0), int64(0), int64(0), "Result table returned by table valued function",
			nil, nil, nil, nil, int64(0), "NO",
		}, 0)
	}
	row := sprocColumn(q, p, tds.RoutineParam{Name: "@RETURN_VALUE", Type: decl}, 0, v3, v100)
	row[4] = int64(5)
	return row
}

func spSprocColumns(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	return sprocColumnsProc(ctx, b, args, sigSprocColumns)
}

// spSprocColumns100 is sp_sproc_columns_100, which the JDBC driver calls for getProcedureColumns and getFunctionColumns: the same rows, with the date and time types as the ODBC structs, a max type as itself, eight more columns before SS_DATA_TYPE, and the return value of a procedure or a table-valued function only for the column name it names whole.
func spSprocColumns100(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	return sprocColumnsProc(ctx, b, args, sigSprocColumns100)
}

// sprocColumnsProc is the getProcedureColumns backing proc: the return value and the parameters of the procedures and functions the call names, as ODBC describes them for the driver version it asks for.
func sprocColumnsProc(ctx context.Context, b tds.Backend, args []procArg, sig procSig) (tds.Rows, bool, error) {
	v100 := sig.name == sigSprocColumns100.name
	a, err := bindProcArgs(sig, args)
	if err != nil {
		return nil, true, err
	}
	ver, err := a.integer("@ODBCVer", 2)
	if err != nil {
		return nil, true, err
	}
	if v, ok := a.val("@ODBCVer"); ok && v == nil {
		ver = 0
	}
	pattern, err := a.flag("@fUsePattern", true)
	if err != nil {
		return nil, true, err
	}
	qv, _ := a.val("@procedure_qualifier")
	name, nameNull := a.textOr("@procedure_name", "%")
	owner, ownerNull := a.text("@procedure_owner")
	col, colNull := a.text("@column_name")
	switch dbQualifierOf(ctx, qv) {
	case qualWrong:
		return nil, true, errWrongDatabase
	case qualEmpty:
		name, nameNull, owner, ownerNull = "", false, "", false
	}
	if nameNull {
		name = "%"
	}
	lower, upper := int64(0), int64(32767)
	if i := strings.IndexByte(name, ';'); i >= 0 {
		g, err := procedureGroup(name[i+1:])
		if err != nil {
			return nil, true, err
		}
		lower, upper, name = g, g, name[:i]
	}
	db := procDatabase(ctx, qv)
	procs := procedureObjects(ctx, b, db)
	ownerMatches := ownerNull || isDefaultSchema(owner)
	fast := !pattern
	if pattern && !strings.ContainsAny(owner+name, "%_[") && !strings.ContainsAny(col, "%_[") && hasProcedure(procs, name) {
		fast = true
	}
	pickName, pickColumn := func(n string) bool { return exec.Like(n, name) && (ownerNull || exec.Like("dbo", owner)) }, func(c string) bool { return colNull || exec.Like(c, col) }
	if fast {
		pickName = func(n string) bool { return sameName(n, name) && ownerMatches }
		pickColumn = func(c string) bool { return colNull || sameName(c, col) }
	}
	scalarReturn := func() bool {
		return colNull || (pattern && exec.Like("@RETURN_VALUE", col)) || (!pattern && sameName(col, "@RETURN_VALUE"))
	}
	named := func(whole string, match func(string) bool) bool {
		return colNull || sameName(col, whole) || (!v100 && match(whole))
	}
	q := catOf(catalog.Table{}, db)
	var data [][]any
	for _, p := range procs {
		if !pickName(p.routine.Name) || p.number < lower || p.number > upper {
			continue
		}
		switch decl, table, ok := functionReturn(p.routine); {
		case p.number == 1:
			if named("@RETURN_VALUE", pickColumn) || sameName(col, "@TABLE_RETURN_VALUE") {
				data = append(data, returnValueRow(q, p, v100))
			}
		case ok && table:
			if named("@TABLE_RETURN_VALUE", pickColumn) || sameName(col, "@RETURN_VALUE") {
				data = append(data, functionReturnRow(q, p, "", true, ver == 3, v100))
			}
		case ok:
			if (ver == 2 || ver == 3) && scalarReturn() {
				data = append(data, functionReturnRow(q, p, decl, false, ver == 3, v100))
			}
		}
		if ver != 2 && ver != 3 {
			continue
		}
		for i, param := range p.routine.Params {
			if pickColumn(param.Name) {
				data = append(data, sprocColumn(q, p, param, int64(i+1), ver == 3, v100))
			}
		}
	}
	rs, err := exec.Apply(sprocColumnsColumns(v100), data, &tds.Query{OrderBy: []tds.OrderItem{{Column: "PROCEDURE_QUALIFIER"}, {Column: "PROCEDURE_OWNER"}, {Column: "PROCEDURE_NAME"}}})
	return rs, true, err
}

// spDatabases is the SQLTables-style list of databases the server holds; the gateway keeps no size for a database, so DATABASE_SIZE is NULL.
func spDatabases(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	if _, err := bindProcArgs(sigDatabases, args); err != nil {
		return nil, true, err
	}
	cols := []catalog.Column{shapeCol("DATABASE_NAME", types.String, true), shapeCol("DATABASE_SIZE", types.Int32, true), shapeCol("REMARKS", types.String, true)}
	var data [][]any
	for _, db := range databaseList(ctx, b) {
		data = append(data, []any{db, nil, nil})
	}
	rs, err := exec.Apply(cols, data, &tds.Query{OrderBy: []tds.OrderItem{{Column: "DATABASE_NAME"}}})
	return rs, true, err
}
