// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var (
	sigTablePrivileges  = procSig{name: "sp_table_privileges", params: []string{"@table_name", "@table_owner", "@table_qualifier", "@fUsePattern"}, required: "@table_name"}
	sigColumnPrivileges = procSig{name: "sp_column_privileges", params: []string{"@table_name", "@table_owner", "@table_qualifier", "@column_name"}, required: "@table_name"}
)

// The gateway holds no permission model: the owner of a table, dbo, holds every permission on it and grants it to itself, as SQL Server answers for a database owner.
var tablePermissions = []string{"DELETE", "INSERT", "REFERENCES", "SELECT", "UPDATE"}

func tablePrivilegesShape() []catalog.Column {
	var cols []catalog.Column
	for _, n := range []string{"TABLE_QUALIFIER", "TABLE_OWNER", "TABLE_NAME", "GRANTOR", "GRANTEE", "PRIVILEGE", "IS_GRANTABLE"} {
		cols = append(cols, shapeCol(n, types.String, true))
	}
	return cols
}

func columnPrivilegesShape() []catalog.Column {
	var cols []catalog.Column
	for _, n := range []string{"TABLE_QUALIFIER", "TABLE_OWNER", "TABLE_NAME", "COLUMN_NAME", "GRANTOR", "GRANTEE", "PRIVILEGE", "IS_GRANTABLE"} {
		cols = append(cols, shapeCol(n, types.String, true))
	}
	return cols
}

// spTablePrivileges is the getTablePrivileges backing proc: the permissions on the tables and views the call names, by pattern or by name.
func spTablePrivileges(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigTablePrivileges, args)
	if err != nil {
		return nil, true, err
	}
	qv, _ := a.val("@table_qualifier")
	if k := dbQualifierOf(ctx, qv); k == qualEmpty || k == qualWrong {
		return nil, true, errWrongDatabase
	}
	pattern, err := a.flag("@fUsePattern", true)
	if err != nil {
		return nil, true, err
	}
	name, nameNull := a.text("@table_name")
	owner, ownerNull := a.text("@table_owner")
	objs, err := catalogObjects(ctx, b, procDatabase(ctx, qv))
	if err != nil {
		return nil, true, err
	}
	var data [][]any
	for _, o := range objs {
		if o.owner != "dbo" {
			continue
		}
		if pattern {
			if (!nameNull && !exec.Like(o.name, name)) || (!ownerNull && !exec.Like(o.owner, owner)) {
				continue
			}
		} else if (!nameNull && !sameName(o.name, name)) || (!ownerNull && !sameName(o.owner, owner)) {
			continue
		}
		for _, p := range tablePermissions {
			data = append(data, []any{o.qualifier, o.owner, o.name, "dbo", "dbo", p, "YES"})
		}
	}
	rs, err := exec.Apply(tablePrivilegesShape(), data, &tds.Query{OrderBy: []tds.OrderItem{{Column: "TABLE_OWNER"}, {Column: "TABLE_NAME"}, {Column: "PRIVILEGE"}, {Column: "GRANTEE"}}})
	return rs, true, err
}

// spColumnPrivileges is the getColumnPrivileges backing proc: the permissions on the columns of the table the call names.
func spColumnPrivileges(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigColumnPrivileges, args)
	if err != nil {
		return nil, true, err
	}
	qv, _ := a.val("@table_qualifier")
	if k := dbQualifierOf(ctx, qv); k == qualEmpty || k == qualWrong {
		return nil, true, errWrongDatabase
	}
	name, nameNull := a.text("@table_name")
	owner, ownerNull := a.text("@table_owner")
	pat, patNull := a.text("@column_name")
	if patNull {
		pat = "%"
	}
	var data [][]any
	if !nameNull && (ownerNull || isDefaultSchema(owner)) {
		db := procDatabase(ctx, qv)
		objs, err := catalogObjects(ctx, b, db)
		if err != nil {
			return nil, true, err
		}
		for _, o := range objs {
			if o.owner != "dbo" || !sameName(o.name, name) {
				continue
			}
			for _, c := range objectColumns(ctx, b, db, o) {
				if !exec.Like(c.Name, pat) {
					continue
				}
				for _, p := range tablePermissions[1:] {
					data = append(data, []any{o.qualifier, o.owner, name, c.Name, "dbo", "dbo", p, "YES"})
				}
			}
		}
	}
	rs, err := exec.Apply(columnPrivilegesShape(), data, &tds.Query{OrderBy: []tds.OrderItem{{Column: "COLUMN_NAME"}, {Column: "PRIVILEGE"}}})
	return rs, true, err
}

// objectColumns are the columns of a table or view of the database.
func objectColumns(ctx context.Context, b tds.Backend, db string, o catalogObject) []catalog.Column {
	if o.typ == "VIEW" {
		return viewColumns(ctx, b, o.name)
	}
	schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: db})
	if err != nil {
		return nil
	}
	for _, t := range schema.Tables {
		if t.Name == o.name {
			return t.Columns
		}
	}
	return nil
}
