// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/infoschema"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/sysviews"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var sigTables = procSig{name: "sp_tables", params: []string{"@table_name", "@table_owner", "@table_qualifier", "@table_type", "@fUsePattern"}}

func tablesColumns() []catalog.Column {
	return []catalog.Column{
		shapeCol("TABLE_QUALIFIER", types.String, true), shapeCol("TABLE_OWNER", types.String, true),
		shapeCol("TABLE_NAME", types.String, true), shapeCol("TABLE_TYPE", types.String, true), shapeCol("REMARKS", types.String, true),
	}
}

// catalogObject is one row of sp_tables: a table or view of a schema.
type catalogObject struct {
	qualifier any
	owner     string
	name      string
	typ       string
}

// catalogObjects are the tables and views a database holds: the stored ones under dbo, and the catalog views this gateway answers under sys and INFORMATION_SCHEMA.
func catalogObjects(ctx context.Context, b tds.Backend, db string) ([]catalogObject, error) {
	var out []catalogObject
	if !isSystemDB(db) {
		schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: db})
		if err != nil {
			return nil, err
		}
		for _, t := range schema.Tables {
			out = append(out, catalogObject{catOf(t, db), "dbo", t.Name, "TABLE"})
		}
		for _, r := range listRoutines(ctx, b, db) {
			if r.Kind == tds.RoutineView {
				out = append(out, catalogObject{catOf(catalog.Table{}, db), "dbo", r.Name, "VIEW"})
			}
		}
	}
	for _, n := range sysviews.SupportedViews() {
		out = append(out, catalogObject{catOf(catalog.Table{}, db), "sys", n, "VIEW"})
	}
	for _, n := range infoschema.SupportedViews() {
		out = append(out, catalogObject{catOf(catalog.Table{}, db), "INFORMATION_SCHEMA", n, "VIEW"})
	}
	return out, nil
}

// procDatabase is the database a catalog procedure reads: the session's, or the one the call names when the session has none.
func procDatabase(ctx context.Context, qualifier any) string {
	if db := currentDB(ctx); db != "" {
		return db
	}
	if qualifier != nil {
		return strings.TrimRight(str(qualifier), " ")
	}
	return ""
}

// spTables is the getTables backing proc: the tables and views, the list of databases, of owners or of table types when SQL Server's three forms of the call ask for one.
func spTables(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigTables, args)
	if err != nil {
		return nil, true, err
	}
	pattern, err := a.flag("@fUsePattern", true)
	if err != nil {
		return nil, true, err
	}
	name, nameNull := a.text("@table_name")
	owner, ownerNull := a.text("@table_owner")
	typ, typNull := a.text("@table_type")
	qv, _ := a.val("@table_qualifier")
	cols := tablesColumns()
	order := &tds.Query{OrderBy: []tds.OrderItem{{Column: "TABLE_TYPE"}, {Column: "TABLE_QUALIFIER"}, {Column: "TABLE_OWNER"}, {Column: "TABLE_NAME"}}}
	finish := func(data [][]any) (tds.Rows, bool, error) {
		rs, err := exec.Apply(cols, data, order)
		return rs, true, err
	}
	qs, qNull := a.text("@table_qualifier")
	switch {
	case !qNull && qs == "%" && !ownerNull && owner == "" && !nameNull && name == "":
		var data [][]any
		for _, db := range databaseList(ctx, b) {
			data = append(data, []any{db, nil, nil, nil, nil})
		}
		return finish(data)
	case !qNull && qs == "" && !ownerNull && owner == "%" && !nameNull && name == "":
		return finish([][]any{{nil, "dbo", nil, nil, nil}, {nil, "INFORMATION_SCHEMA", nil, nil, nil}, {nil, "sys", nil, nil, nil}})
	case !qNull && qs == "" && !ownerNull && owner == "" && !nameNull && name == "" && !typNull && typ == "%":
		return finish([][]any{{nil, nil, nil, "SYSTEM TABLE", nil}, {nil, nil, nil, "TABLE", nil}, {nil, nil, nil, "VIEW", nil}})
	}
	switch dbQualifierOf(ctx, qv) {
	case qualEmpty:
		return finish(nil)
	case qualWrong:
		return nil, true, errWrongDatabase
	}
	wantType := func(t string) bool { return true }
	if !typNull {
		upper := strings.ToUpper(typ)
		wantType = func(t string) bool { return strings.Contains(upper, "'"+t+"'") }
	}
	objs, err := catalogObjects(ctx, b, procDatabase(ctx, qv))
	if err != nil {
		return nil, true, err
	}
	var data [][]any
	for _, o := range objs {
		if !wantType(o.typ) || (!nameNull && !nameMatches(o.name, name, pattern)) {
			continue
		}
		if !ownerNull && owner != "" && !nameMatches(o.owner, owner, pattern) {
			continue
		}
		data = append(data, []any{o.qualifier, o.owner, o.name, o.typ, nil})
	}
	return finish(data)
}

// databaseList is the databases the server holds, or the session's own when the backend names none.
func databaseList(ctx context.Context, b tds.Backend) []string {
	if dbs, err := databaseNames(ctx, b); err == nil && len(dbs) > 0 {
		return dbs
	}
	if db := currentDB(ctx); db != "" {
		return []string{db}
	}
	return nil
}
