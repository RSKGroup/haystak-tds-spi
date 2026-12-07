// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/infoschema"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var (
	sigPkeys = procSig{name: "sp_pkeys", params: []string{"@table_name", "@table_owner", "@table_qualifier"}, required: "@table_name"}
	sigFkeys = procSig{name: "sp_fkeys", params: []string{"@pktable_name", "@pktable_owner", "@pktable_qualifier", "@fktable_name", "@fktable_owner", "@fktable_qualifier"}}
)

// sameName is whether two object names are one, whatever the case and the spaces after them.
func sameName(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(a, " "), strings.TrimRight(b, " "))
}

// ownerIs is whether a call's owner argument allows dbo: any owner when it is left out, else exactly dbo.
func ownerIs(a boundArgs, name string, emptyAllows bool) bool {
	owner, null := a.text(name)
	if null || (emptyAllows && owner == "") {
		return true
	}
	return sameName(owner, "dbo")
}

// spPkeys is the getPrimaryKeys backing proc: the columns of a table's primary key, in key order.
func spPkeys(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigPkeys, args)
	if err != nil {
		return nil, true, err
	}
	qv, _ := a.val("@table_qualifier")
	switch dbQualifierOf(ctx, qv) {
	case qualEmpty, qualWrong:
		return nil, true, errWrongDatabase
	}
	cols := []catalog.Column{
		shapeCol("TABLE_QUALIFIER", types.String, true), shapeCol("TABLE_OWNER", types.String, true), shapeCol("TABLE_NAME", types.String, true),
		shapeCol("COLUMN_NAME", types.String, true), shapeCol("KEY_SEQ", types.Int16, true), shapeCol("PK_NAME", types.String, true),
	}
	var data [][]any
	name, nameNull := a.text("@table_name")
	db := procDatabase(ctx, qv)
	if !nameNull && ownerIs(a, "@table_owner", false) {
		schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: db})
		if err != nil {
			return nil, true, err
		}
		for _, t := range schema.Tables {
			if !sameName(t.Name, name) {
				continue
			}
			for _, ix := range exec.TableIndexes(t) {
				if !ix.Primary {
					continue
				}
				for k, c := range ix.Columns {
					data = append(data, []any{catOf(t, db), "dbo", t.Name, columnName(t, c), int64(k + 1), ix.Name})
				}
			}
		}
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

// columnName is a table's column by the name it is declared with.
func columnName(t catalog.Table, name string) string {
	if c, ok := colDef(t, name); ok {
		return c.Name
	}
	return name
}

// spFkeys is the getImportedKeys and getExportedKeys backing proc: the column pairs of the foreign keys between the tables the call names.
func spFkeys(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigFkeys, args)
	if err != nil {
		return nil, true, err
	}
	pkName, pkNull := a.text("@pktable_name")
	fkName, fkNull := a.text("@fktable_name")
	if pkNull && fkNull {
		return nil, true, &procError{15252, 1, "The primary or foreign key table name must be given."}
	}
	pq, _ := a.val("@pktable_qualifier")
	fq, _ := a.val("@fktable_qualifier")
	for _, q := range []any{pq, fq} {
		switch dbQualifierOf(ctx, q) {
		case qualEmpty, qualWrong:
			return nil, true, errWrongDatabase
		}
	}
	cols := []catalog.Column{
		shapeCol("PKTABLE_QUALIFIER", types.String, true), shapeCol("PKTABLE_OWNER", types.String, true), shapeCol("PKTABLE_NAME", types.String, true), shapeCol("PKCOLUMN_NAME", types.String, true),
		shapeCol("FKTABLE_QUALIFIER", types.String, true), shapeCol("FKTABLE_OWNER", types.String, true), shapeCol("FKTABLE_NAME", types.String, true), shapeCol("FKCOLUMN_NAME", types.String, true),
		shapeCol("KEY_SEQ", types.Int16, false), shapeCol("UPDATE_RULE", types.Int16, true), shapeCol("DELETE_RULE", types.Int16, true),
		shapeCol("FK_NAME", types.String, true), shapeCol("PK_NAME", types.String, true), shapeCol("DEFERRABILITY", types.Int16, true),
	}
	order := &tds.Query{OrderBy: []tds.OrderItem{{Column: "PKTABLE_QUALIFIER"}, {Column: "PKTABLE_OWNER"}, {Column: "PKTABLE_NAME"}, {Column: "KEY_SEQ"}, {Column: "PKCOLUMN_NAME"}}}
	if !pkNull {
		order = &tds.Query{OrderBy: []tds.OrderItem{{Column: "FKTABLE_QUALIFIER"}, {Column: "FKTABLE_OWNER"}, {Column: "FKTABLE_NAME"}, {Column: "KEY_SEQ"}, {Column: "FKCOLUMN_NAME"}}}
	}
	var data [][]any
	db := procDatabase(ctx, pq)
	if ownerIs(a, "@pktable_owner", true) && ownerIs(a, "@fktable_owner", true) {
		schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: db})
		if err != nil {
			return nil, true, err
		}
		tables := map[string]catalog.Table{}
		for _, t := range schema.Tables {
			tables[strings.ToLower(t.Name)] = t
		}
		for _, t := range schema.Tables {
			if !fkNull && !sameName(t.Name, fkName) {
				continue
			}
			for _, fk := range t.ForeignKeys {
				if !pkNull && !sameName(fk.RefTable, pkName) {
					continue
				}
				ref, found := tables[strings.ToLower(fk.RefTable)]
				refName, pkKey := fk.RefTable, "PK_"+fk.RefTable
				if found {
					refName, pkKey = ref.Name, infoschema.ReferencedKeyName(ref, fk)
				}
				for k, c := range fk.Columns {
					pkcol := ""
					if k < len(fk.RefColumns) {
						pkcol = columnName(ref, fk.RefColumns[k])
					}
					data = append(data, []any{
						catOf(ref, db), "dbo", refName, pkcol, catOf(t, db), "dbo", t.Name, columnName(t, c),
						int64(k + 1), fkeysRule(fk.UpdateRule, !pkNull), fkeysRule(fk.DeleteRule, !pkNull), exec.ForeignKeyName(t.Name, fk), pkKey, int64(7),
					})
				}
			}
		}
	}
	rs, err := exec.Apply(cols, data, order)
	return rs, true, err
}

// fkeysRule is the rule as sp_fkeys numbers it: CASCADE 0, NO ACTION 1, SET NULL 2, SET DEFAULT 3 when the call names the referenced table; a call that names only the referencing table answers 0 for CASCADE and 1 for every other rule.
func fkeysRule(a catalog.ReferentialAction, byReferenced bool) int64 {
	switch a {
	case catalog.Cascade:
		return 0
	case catalog.SetNull:
		if byReferenced {
			return 2
		}
	case catalog.SetDefault:
		if byReferenced {
			return 3
		}
	}
	return 1
}
