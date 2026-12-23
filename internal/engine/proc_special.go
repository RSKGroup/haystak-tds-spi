// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/sysviews"
	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var (
	sigSpecial    = procSig{name: "sp_special_columns", params: []string{"@table_name", "@table_owner", "@table_qualifier", "@col_type", "@scope", "@nullable", "@ODBCVer"}, required: "@table_name"}
	sigSpecial100 = procSig{name: "sp_special_columns_100", params: sigSpecial.params, required: "@table_name"}
)

func specialColumnsShape() []catalog.Column {
	return []catalog.Column{
		shapeCol("SCOPE", types.Int16, true), shapeCol("COLUMN_NAME", types.String, true), shapeCol("DATA_TYPE", types.Int16, true), shapeCol("TYPE_NAME", types.String, true),
		shapeCol("PRECISION", types.Int32, true), shapeCol("LENGTH", types.Int32, true), shapeCol("SCALE", types.Int16, true), shapeCol("PSEUDO_COLUMN", types.Int16, true),
	}
}

// charParam is a char(1) parameter: left out is def, else its first character in upper case (SQL Server cuts the value to one), "" when NULL.
func charParam(a boundArgs, name, def string) string {
	s, _ := a.textOr(name, def)
	return firstUpper(s)
}

// spSpecialColumns is the getBestRowIdentifier and getVersionColumns backing proc: the key columns of a table's best unique index, or its timestamp columns.
func spSpecialColumns(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	return specialColumnsProc(ctx, b, args, sigSpecial)
}

// spSpecialColumns100 is sp_special_columns_100: the same columns, with the date and time types as the ODBC date and time structs they bind to, as sp_columns_100 answers them.
func spSpecialColumns100(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	return specialColumnsProc(ctx, b, args, sigSpecial100)
}

func specialColumnsProc(ctx context.Context, b tds.Backend, args []procArg, sig procSig) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sig, args)
	if err != nil {
		return nil, true, err
	}
	colType := charParam(a, "@col_type", "R")
	if colType != "R" && colType != "V" {
		return nil, true, invalidArg("col_type", "'R' or 'V'")
	}
	scope := charParam(a, "@scope", "T")
	if scope != "C" && scope != "T" {
		return nil, true, invalidArg("scope", "'C' or 'T'")
	}
	nullable := charParam(a, "@nullable", "U")
	if nullable != "U" && nullable != "O" {
		return nil, true, invalidArg("nullable", "'U' or 'O'")
	}
	ver, err := a.integer("@ODBCVer", 2)
	if err != nil {
		return nil, true, err
	}
	if v, given := a.val("@ODBCVer"); given && v == nil {
		ver = 0
	}
	qv, _ := a.val("@table_qualifier")
	if k := dbQualifierOf(ctx, qv); k == qualEmpty || k == qualWrong {
		return nil, true, errWrongDatabase
	}
	name, nameNull := a.text("@table_name")
	owner, ownerNull := a.text("@table_owner")
	cols := specialColumnsShape()
	var data [][]any
	if !nameNull && (ownerNull || strings.EqualFold(owner, "dbo")) {
		db := procDatabase(ctx, qv)
		schema, _, err := introspectSchema(ctx, b, &tds.Query{Database: db})
		if err != nil {
			return nil, true, err
		}
		for _, t := range schema.Tables {
			if sameName(t.Name, name) {
				if colType == "V" {
					data = versionRows(t.Columns)
				} else if ver == 2 || ver == 3 {
					data = rowIDRows(t, nullable == "O", scope == "C", ver == 3, sig.name == sigSpecial100.name)
				}
			}
		}
		if colType == "V" && data == nil {
			for _, r := range listRoutines(ctx, b, db) {
				if r.Kind == tds.RoutineView && sameName(r.Name, name) {
					data = versionRows(viewColumns(ctx, b, r.Name))
				}
			}
		}
	}
	rs, err := exec.Apply(cols, data, &tds.Query{})
	return rs, true, err
}

// versionRows are the timestamp columns of a table or view.
func versionRows(cs []catalog.Column) [][]any {
	var data [][]any
	for _, c := range cs {
		if systypes.Name(c.Type) == "timestamp" {
			data = append(data, []any{nil, c.Name, int64(-2), "timestamp", int64(8), int64(8), nil, int64(1)})
		}
	}
	return data
}

// rowIDRows are the key columns of the unique index SQL Server picks as a table's best row identifier: the lowest numbered unique index, or, when no nullable column is wanted, the highest numbered unique index that has none.
func rowIDRows(t catalog.Table, notNullOnly, current, v3, v100 bool) [][]any {
	ixs := exec.TableIndexes(t)
	ids := sysviews.IndexIDs(ixs)
	chosen := -1
	for i, ix := range ixs {
		if (!ix.Unique && !ix.Primary) || (notNullOnly && keyHoldsNull(t, ix)) {
			continue
		}
		if chosen < 0 || (notNullOnly && ids[i] > ids[chosen]) || (!notNullOnly && ids[i] < ids[chosen]) {
			chosen = i
		}
	}
	if chosen < 0 {
		return nil
	}
	scope := int64(1)
	if current {
		scope = 0
	}
	var data [][]any
	for _, c := range ixs[chosen].Columns {
		cd, found := colDef(t, c)
		if !found {
			continue
		}
		n := systypes.Name(cd.Type)
		info := odbcColumn(cd.Type, n, v3, false, v100)
		typeName := info.typeName
		if cd.Identity {
			typeName += " identity"
		}
		data = append(data, []any{scope, cd.Name, info.dataType, typeName, info.precision, info.length, info.scale, int64(1)})
	}
	return data
}

// keyHoldsNull is whether a column of the index can hold NULL: a primary key column and an identity column cannot.
func keyHoldsNull(t catalog.Table, ix catalog.Index) bool {
	for _, c := range ix.Columns {
		cd, found := colDef(t, c)
		if found && cd.Type.Nullable && !cd.Identity && !ix.Primary {
			return true
		}
	}
	return false
}
