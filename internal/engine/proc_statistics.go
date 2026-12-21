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
	sigStatistics    = procSig{name: "sp_statistics", params: []string{"@table_name", "@table_owner", "@table_qualifier", "@index_name", "@is_unique", "@accuracy"}, required: "@table_name"}
	sigStatistics100 = procSig{name: "sp_statistics_100", params: sigStatistics.params, required: "@table_name"}
)

// firstUpper is the first character of a text, in upper case, or "" for an empty one.
func firstUpper(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1])
}

// spStatistics is the getIndexInfo backing proc: a row for the table with its row and page counts, then a row per column of each index, the unique ones first.
func spStatistics(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	return statisticsProc(ctx, b, args, sigStatistics)
}

// spStatistics100 is sp_statistics_100, which answers what sp_statistics answers and names itself in its errors.
func spStatistics100(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	return statisticsProc(ctx, b, args, sigStatistics100)
}

func statisticsProc(ctx context.Context, b tds.Backend, args []procArg, sig procSig) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sig, args)
	if err != nil {
		return nil, true, err
	}
	qv, _ := a.val("@table_qualifier")
	switch dbQualifierOf(ctx, qv) {
	case qualEmpty, qualWrong:
		return nil, true, errWrongDatabase
	}
	if acc, null := a.textOr("@accuracy", "Q"); !null && firstUpper(acc) != "Q" && firstUpper(acc) != "E" {
		return nil, true, invalidArg("accuracy", "'Q' or 'E'")
	}
	uniqueText, uniqueNull := a.textOr("@is_unique", "N")
	uniqueOnly := uniqueNull || firstUpper(uniqueText) == "Y"
	indexPat, indexNull := a.textOr("@index_name", "%")
	name, nameNull := a.text("@table_name")
	cols := []catalog.Column{
		shapeCol("TABLE_QUALIFIER", types.String, true), shapeCol("TABLE_OWNER", types.String, true), shapeCol("TABLE_NAME", types.String, false),
		shapeCol("NON_UNIQUE", types.Int16, true), shapeCol("INDEX_QUALIFIER", types.String, true), shapeCol("INDEX_NAME", types.String, true),
		shapeCol("TYPE", types.Int16, false), shapeCol("SEQ_IN_INDEX", types.Int16, true), shapeCol("COLUMN_NAME", types.String, true),
		shapeCol("COLLATION", types.String, true), shapeCol("CARDINALITY", types.Int32, true), shapeCol("PAGES", types.Int32, true),
		shapeCol("FILTER_CONDITION", types.String, true),
	}
	order := &tds.Query{OrderBy: []tds.OrderItem{{Column: "NON_UNIQUE"}, {Column: "TYPE"}, {Column: "INDEX_NAME"}, {Column: "SEQ_IN_INDEX"}}}
	var data [][]any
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
			rows, err := tableRowCount(ctx, b, t.Name)
			if err != nil {
				return nil, true, err
			}
			pages := tablePages(t, rows)
			data = append(data, []any{catOf(t, db), "dbo", t.Name, nil, nil, nil, int64(0), nil, nil, nil, rows, pages, nil})
			if indexNull {
				continue
			}
			for _, ix := range exec.TableIndexes(t) {
				unique := ix.Unique || ix.Primary
				if (uniqueOnly && !unique) || !exec.Like(ix.Name, indexPat) {
					continue
				}
				nonUnique, typ := int64(1), int64(3)
				if unique {
					nonUnique = 0
				}
				var card, pg any
				if ix.Clustered {
					typ, card, pg = 1, rows, pages
				}
				for k, c := range ix.Columns {
					data = append(data, []any{catOf(t, db), "dbo", t.Name, nonUnique, t.Name, ix.Name, typ, int64(k + 1), columnName(t, c), "A", card, pg, nil})
				}
			}
		}
	}
	rs, err := exec.Apply(cols, data, order)
	return rs, true, err
}

// tableRowCount is the rows a table holds, counted by the backend.
func tableRowCount(ctx context.Context, b tds.Backend, table string) (int64, error) {
	rs, err := Query(ctx, b, "SELECT COUNT(*) FROM ["+strings.ReplaceAll(table, "]", "]]")+"]")
	if err != nil {
		return 0, err
	}
	defer rs.Close()
	if !rs.Next() {
		return 0, rs.Err()
	}
	v, err := rs.Values()
	if err != nil || len(v) != 1 {
		return 0, err
	}
	switch n := v[0].(type) {
	case int64:
		return n, nil
	}
	return 0, fmt.Errorf("a row count of %T", v[0])
}

// tablePages is the data pages SQL Server holds a table in: its rows laid out at the width its columns declare, 8096 bytes a page and two for each row's slot.
func tablePages(t catalog.Table, rows int64) int64 {
	var fixed, bits, vars, varBytes, stored int64
	for _, c := range t.Columns {
		if c.Computed != "" {
			continue
		}
		stored++
		n := systypes.Name(c.Type)
		size := systypes.Len(c.Type)
		switch n {
		case "bit":
			bits++
		case "varchar", "nvarchar", "varbinary", "sysname", "sql_variant", "xml":
			vars++
			if size > 0 {
				varBytes += size
			}
		case "text", "ntext", "image":
			vars++
			varBytes += 16
		default:
			if size > 0 {
				fixed += size
			}
		}
	}
	width := 4 + fixed + (bits+7)/8 + 2 + (stored+7)/8
	if vars > 0 {
		width += 2 + 2*vars + varBytes
	}
	perPage := max(1, 8096/(width+2))
	return (rows + perPage - 1) / perPage
}
