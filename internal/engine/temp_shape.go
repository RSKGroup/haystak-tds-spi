// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strconv"
	"strings"
)

// columnAt is a column of a CREATE TABLE or an ALTER TABLE ADD as written, in the order written; a column whose type the engine does not make is one too.
type columnAt struct {
	name     string
	decl     string // the type as written, "" for a computed column
	known    bool   // a type SQL Server knows
	identity bool
	nullSaid bool // NULL was written
}

// isSQLType is whether SQL Server knows the type a declaration names, sys. before the name included.
func isSQLType(decl string) bool {
	word := strings.ToLower(declWord(decl))
	return systemTypes[strings.TrimPrefix(word, "sys.")]
}

// countsIdentity is whether a declared type can hold an IDENTITY: an integer type, or decimal or numeric with a scale of 0.
func countsIdentity(decl string) bool {
	switch word := strings.TrimPrefix(strings.ToLower(declWord(decl)), "sys."); word {
	case "int", "bigint", "smallint", "tinyint":
		return true
	case "decimal", "numeric":
		if open := strings.IndexByte(decl, '('); open >= 0 {
			if args := splitTopList(decl[open+1 : strings.LastIndexByte(decl, ')')]); len(args) > 1 {
				scale, err := strconv.Atoi(strings.TrimSpace(args[1]))
				return err == nil && scale == 0
			}
		}
		return true
	}
	return false
}

// sizeError is the first size, precision or scale error of the columns in the order written (Msg 131, 1001, 2750, 183, 1002): SQL Server reads the types before it looks at a name; first is the number of columns the table has already.
func (d *tempDef) sizeError(first int) error {
	for i, c := range d.shape {
		if c.decl == "" {
			continue
		}
		if err := sizeError(c.name, first+i+1, c.decl); err != nil {
			return err
		}
	}
	return nil
}

// nullIdentities is Msg 8147 for each IDENTITY column that says NULL, in the order written, which SQL Server lists before the names.
func (d *tempDef) nullIdentities(table string) []error {
	var errs []error
	for _, c := range d.shape {
		if c.identity && c.nullSaid {
			errs = append(errs, withState(8147, "Could not create IDENTITY attribute on nullable column '"+c.name+"', table '"+table+"'.", 1))
		}
	}
	return errs
}

// shapeError is the first error SQL Server finds as it reads the columns one by one: a name an earlier column (or, for an ALTER, the table) has already (Msg 2705, state 4 for a column of the table), a type it does not know (Msg 2715), an IDENTITY of a type that cannot count (Msg 2749) and a second IDENTITY (Msg 2744); existing is the table's columns before an ADD and its IDENTITY count is the one it has.
func (d *tempDef) shapeError(table string, existing []string, identities int) error {
	pos := len(existing)
	for i, c := range d.shape {
		pos++
		for _, o := range existing {
			if sameColumn(o, c.name) {
				return repeated(c.name, table, c.decl == "", 5, 4)
			}
		}
		for _, o := range d.shape[:i] {
			if sameColumn(o.name, c.name) {
				return repeated(c.name, table, c.decl == "" || o.decl == "", 2, 3)
			}
		}
		if c.decl != "" && !c.known {
			return &numberedError{2715, "Column, parameter, or variable #" + strconv.Itoa(pos) + ": Cannot find data type " + declWord(c.decl) + "."}
		}
		if !c.identity {
			continue
		}
		if !countsIdentity(c.decl) {
			return withState(2749, "Identity column '"+c.name+"' must be of data type int, bigint, smallint, tinyint, or decimal or numeric with a scale of 0, unencrypted, and constrained to be nonnullable.", 2)
		}
		if identities++; identities > 1 {
			return &numberedError{2744, "Multiple identity columns specified for table '" + table + "'. Only one identity column per table is allowed."}
		}
	}
	return nil
}

// sameColumn is whether two column names are one: case and the blanks at the end do not count.
func sameColumn(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(a, " "), strings.TrimRight(b, " "))
}

// repeated is Msg 2705 for a column name that is not the first; its state is computed when a computed column is one of the two, and plain otherwise.
func repeated(name, table string, computed bool, ifComputed, plain uint8) error {
	state := plain
	if computed {
		state = ifComputed
	}
	return withState(2705, "Column names in each table must be unique. Column name '"+name+"' in table '"+table+"' is specified more than once.", state)
}
