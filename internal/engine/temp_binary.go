// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// binaryTarget is how a message names the type of column k when it is binary or varbinary ("binary", "varbinary", "varbinary(max)"), and "" for any other.
func (t *tempTable) binaryTarget(k int) string { return binaryOf(declAt(t, k)) }

// binaryOf is binaryTarget for a declared type.
func binaryOf(decl string) string {
	word := strings.ToLower(declWord(decl))
	if word != "binary" && word != "varbinary" {
		return ""
	}
	if strings.Contains(strings.ToLower(decl), "(max)") {
		return word + "(max)"
	}
	return word
}

// sourceName is how a message names the type of a value: a text is a varchar unless its type says otherwise, and a length of max is written.
func sourceName(src types.Type) string {
	name := systypes.Name(src)
	if src.Kind != types.String {
		return name
	}
	switch strings.ToLower(src.Name) {
	case "nvarchar", "nchar", "char", "ntext":
		name = strings.ToLower(src.Name)
	default:
		name = "varchar"
	}
	if systypes.Len(src) == -1 {
		name += "(max)"
	}
	return name
}

// refuseForBinary is Msg 257 for a value of type src put in column k when that column is binary or varbinary and the value is a text or a date or a time, which SQL Server does not convert by itself (Msg 206 for ntext); nil for any other column and value.
func (t *tempTable) refuseForBinary(k int, src types.Type) error {
	return refuseFor(t.binaryTarget(k), src)
}

// refuseFor is refuseForBinary for a column that a message names target, "" for one that is not binary.
func refuseFor(target string, src types.Type) error {
	if target == "" || (src.Kind != types.String && src.Kind != types.Time) {
		return nil
	}
	name := sourceName(src)
	if name == "ntext" {
		return &numberedError{206, "Operand type clash: ntext is incompatible with " + target}
	}
	return &numberedError{257, "Implicit conversion from data type " + name + " to " + target + " is not allowed. Use the CONVERT function to run this query."}
}

// refuseColumns is the first refusal of refuseForBinary over the columns an insert or an update reads, the table's column of each given in target.
func (t *tempTable) refuseColumns(target []int, cols []catalog.Column) error {
	for j, at := range target {
		if err := t.refuseForBinary(at, cols[j].Type); err != nil {
			return err
		}
	}
	return nil
}

// valueTypes is the columns that the values of one row of a VALUES list read as.
func valueTypes(ctx context.Context, b tds.Backend, cells []string) ([]catalog.Column, error) {
	rs, _, err := queryOne(ctx, b, "SELECT "+strings.Join(cells, ", "))
	if err != nil {
		return nil, err
	}
	cols, _, err := materialize(rs)
	return cols, err
}

// checkValueTypes is Msg 257 for the first cell of a VALUES list, in the order of the rows and the columns, that is a text or a date or a time put in a binary column. Each row is read alone, as checkValueLengths reads it, with all its values so that a name that is not bound is left to the statement, and with the values for the binary columns only when another value fails.
func checkValueTypes(ctx context.Context, b tds.Backend, t *tempTable, target []int, rows [][]string) error {
	for _, row := range rows {
		var all, bin []string
		var allAt, binAt []int
		for j, v := range row {
			if plainValue(v) {
				continue
			}
			all, allAt = append(all, "("+v+")"), append(allAt, target[j])
			if t.binaryTarget(target[j]) != "" {
				bin, binAt = append(bin, "("+v+")"), append(binAt, target[j])
			}
		}
		if len(bin) == 0 {
			continue
		}
		cols, err := valueTypes(ctx, b, all)
		at := allAt
		if valueFailure(err) != nil {
			cols, err = valueTypes(ctx, b, bin)
			at = binAt
		}
		if err != nil {
			return nil // the statement raises it, before the types of the rows after this one
		}
		if err := t.refuseColumns(at, cols); err != nil {
			return err
		}
	}
	return nil
}

// hasBinary is whether any column of the table is binary or varbinary.
func (t *tempTable) hasBinary() bool {
	for k := range t.cols {
		if t.binaryTarget(k) != "" {
			return true
		}
	}
	return false
}

// typesFirst is err of a statement that failed on a value, or the Msg 257 of a SET value that is a text or a date put in a binary column: SQL Server reads the types of the whole statement before any value.
func (t *tempTable) typesFirst(ctx context.Context, b tds.Backend, err error, targets []int, values []string, qual string) error {
	if valueFailure(err) == nil {
		return err
	}
	var cells []string
	var at []int
	for k, v := range values {
		if text, ok := t.blanked(v, qual); ok && t.binaryTarget(targets[k]) != "" {
			cells, at = append(cells, "("+text+")"), append(at, targets[k])
		}
	}
	if len(cells) == 0 {
		return err
	}
	rs, serr := selectQuery(ctx, b, "SELECT "+strings.Join(cells, ", "))
	if serr != nil {
		return err
	}
	cols, _, serr := materialize(rs)
	if serr != nil {
		return err
	}
	if terr := t.refuseColumns(at, cols); terr != nil {
		return terr
	}
	return err
}

// sourceTypesFirst is err of an INSERT of a SELECT that failed on a value, or the Msg 257 of a column of the SELECT that is a text or a date put in a binary column, read from the SELECT with no row.
func (t *tempTable) sourceTypesFirst(ctx context.Context, b tds.Backend, err error, cols []string, sel string) error {
	target := t.targets(cols)
	if valueFailure(err) == nil || !t.hasBinary() || target == nil {
		return err
	}
	names := make([]string, len(target))
	for j := range names {
		names[j] = "c" + strconv.Itoa(j)
	}
	rs, _, serr := queryOne(ctx, b, "SELECT * FROM ("+sel+") AS src ("+strings.Join(names, ", ")+") WHERE 1 = 0")
	if serr != nil {
		return err
	}
	if terr := t.refuseColumns(target, rs.Columns()); terr != nil {
		return terr
	}
	return err
}

// refuseDefaults is Msg 257 for the first DEFAULT of a binary column that is a text or a date or a time, which SQL Server refuses when the column is made.
func refuseDefaults(ctx context.Context, b tds.Backend, cols []catalog.Column, decls []string) error {
	if len(decls) != len(cols) {
		return nil
	}
	for k, c := range cols {
		target := binaryOf(decls[k])
		if c.Default == "" || target == "" {
			continue
		}
		rs, err := selectQuery(ctx, b, "SELECT ("+c.Default+")")
		if err != nil {
			continue
		}
		got, _, err := materialize(rs)
		if err != nil {
			continue
		}
		if err := refuseFor(target, got[0].Type); err != nil {
			return err
		}
	}
	return nil
}
