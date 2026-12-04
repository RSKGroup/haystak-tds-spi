// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// UnionTimes gives a column of a set operation that has a date or time arm that type (the highest by data type precedence): a text arm is read as it (error 241 for a text no date reads), a number arm is the days since 1900-01-01 where the type is a datetime or smalldatetime and error 206 for any other. Each arm is the columns its rows have, its select items and its rows, a row that changes being replaced by a copy.
func UnionTimes(out []catalog.Column, armCols [][]catalog.Column, armSel [][]tds.SelectItem, armRows [][][]any) ([]catalog.Column, error) {
	out = append([]catalog.Column(nil), out...)
	for j := range out {
		var best types.Type
		scale, hasTime, hasDate, above := 0, false, false, false
		for _, cols := range armCols {
			if j >= len(cols) || cols[j].Type.Kind != types.Time {
				continue
			}
			name := timeTypeName(cols[j].Type)
			scale = max(scale, timeScale(cols[j].Type))
			hasTime, hasDate, above = hasTime || name == "time", hasDate || name == "date", above || timeRank(name) > 2
			if best.Kind != types.Time || timeRank(name) > timeRank(timeTypeName(best)) {
				best = cols[j].Type
			}
		}
		if best.Kind != types.Time {
			continue
		}
		if hasTime && hasDate && !above {
			return nil, &sqlError{206, "Operand type clash: time is incompatible with date"}
		}
		switch timeTypeName(best) {
		case "time", "datetime2", "datetimeoffset":
			best.Scale = scale
		}
		bestName := timeTypeName(best)
		for a, cols := range armCols {
			if j >= len(cols) {
				continue
			}
			t := cols[j].Type
			expr := &tds.ValueExpr{Kind: tds.ValLit}
			if a < len(armSel) && j < len(armSel[a]) && armSel[a][j].Expr != nil {
				expr = armSel[a][j].Expr
			}
			switch {
			case t.Kind == types.Unknown:
			case t.Kind == types.Time:
				if err := convertColumnArm(armRows[a], j, func(v any) (any, bool, error) {
					d, err := timeBranchValue(v, t, best)
					return d, err == nil && !sameTimeType(t, best), err
				}); err != nil {
					return nil, err
				}
			case t.Kind == types.String && !isBytes(t):
				cast := &tds.ValueExpr{Kind: tds.ValCast, Left: expr, Cast: strings.ToUpper(bestName), CastLen: best.Scale}
				if err := convertColumnArm(armRows[a], j, func(v any) (any, bool, error) {
					s, ok := v.(string)
					if !ok {
						return v, false, nil
					}
					d, err := castDate(cast, s, sqlvalue.NoStyle, nil)
					return d, err == nil, err
				}); err != nil {
					return nil, err
				}
			case numberKind(t):
				if bestName != "datetime" && bestName != "smalldatetime" {
					return nil, &sqlError{206, "Operand type clash: " + armNumberName(t, expr) + " is incompatible with " + bestName}
				}
				cast := &tds.ValueExpr{Kind: tds.ValCast, Left: expr, Cast: strings.ToUpper(bestName)}
				if err := convertColumnArm(armRows[a], j, func(v any) (any, bool, error) {
					d, err := castNumberToDate(cast, v, nil)
					return d, err == nil, err
				}); err != nil {
					return nil, err
				}
			}
		}
		keep := out[j].Type.Nullable
		out[j].Type = best
		out[j].Type.Nullable = keep
	}
	return out, nil
}

func numberKind(t types.Type) bool {
	switch t.Kind {
	case types.Bool, types.Int8, types.Int16, types.Int32, types.Int64, types.Float64, types.Decimal:
		return true
	}
	return false
}

// armNumberName is the name SQL Server gives the type of a number arm in an error.
func armNumberName(t types.Type, expr *tds.ValueExpr) string {
	if name := moneyName(t); name != "" {
		return name
	}
	switch t.Kind {
	case types.Bool:
		return "bit"
	case types.Int8:
		return "tinyint"
	case types.Int16:
		return "smallint"
	case types.Int32:
		return "int"
	case types.Int64:
		return "bigint"
	case types.Float64:
		if strings.EqualFold(t.Name, "real") {
			return "real"
		}
		return "float"
	}
	if expr != nil && (expr.Kind == tds.ValLit || (expr.Kind == tds.ValCast && strings.EqualFold(expr.Cast, "NUMERIC"))) {
		return "numeric"
	}
	return "decimal"
}

// convertColumnArm replaces each cell of column j of one arm that f changes, copying its row first; it stops at the first error.
func convertColumnArm(rows [][]any, j int, f func(v any) (any, bool, error)) error {
	for ri, row := range rows {
		if j >= len(row) || row[j] == nil {
			continue
		}
		c, changed, err := f(row[j])
		if err != nil {
			return err
		}
		if changed {
			cp := append([]any(nil), row...)
			cp[j] = c
			rows[ri] = cp
		}
	}
	return nil
}
