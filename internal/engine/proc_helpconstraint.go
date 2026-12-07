// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/sysviews"
	"github.com/RSKGroup/haystak-tds-spi/internal/fold"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var sigHelpconstraint = procSig{name: "sp_helpconstraint", params: []string{"@objname", "@nomsg"}, required: "@objname"}

func helpCol(name string, width int, nullable bool) catalog.Column {
	return catalog.Column{Name: name, Type: types.Type{Kind: types.String, MaxLen: width, Nullable: nullable}}
}

// helpEntry is the rows one constraint takes in the answer: its own, and for a foreign key the row that names the table it references.
type helpEntry struct {
	name string
	rows [][]any
}

// spHelpconstraint is sp_helpconstraint: the object's name, its constraints in the order of their names, and the foreign keys that reference it, as the result sets and messages SQL Server sends (@nomsg = 'nomsg' leaves out the name).
func spHelpconstraint(ctx context.Context, b tds.Backend, args []procArg) (tds.Rows, bool, error) {
	a, err := bindProcArgs(sigHelpconstraint, args)
	if err != nil {
		return nil, true, err
	}
	objname, null := a.text("@objname")
	if null {
		objname = "(null)"
	}
	db := currentDB(ctx)
	if db == "" {
		db = "master"
	}
	named, schemaPart, obj, split := exec.SplitObjectName(objname)
	if split && named != "" && !strings.EqualFold(named, db) {
		return nil, true, errWrongDatabase
	}
	if null || !split {
		return nil, true, noObject(objname, db)
	}
	var t catalog.Table
	var all []catalog.Table
	isTable := false
	if schemaPart == "" || strings.EqualFold(schemaPart, "dbo") {
		sc, _, err := introspectSchema(ctx, b, &tds.Query{Database: currentDB(ctx)})
		if err != nil {
			return nil, true, err
		}
		all = sc.Tables
		for _, c := range all {
			if strings.EqualFold(c.Name, obj) {
				t, isTable = c, true
				break
			}
		}
	}
	if !isTable && !objectNamed(ctx, b, objname) { // a view, a procedure or a system view has no constraints to list
		return nil, true, noObject(objname, db)
	}
	var sets []tds.Rows
	add := func(cols []catalog.Column, data [][]any) error {
		rs, err := exec.Apply(cols, data, &tds.Query{})
		sets = append(sets, rs)
		return err
	}
	blank := infoRows{Info{Number: 0, State: 1, Class: 0, Message: " "}}
	if nm, nmNull := a.textOr("@nomsg", "msg"); !nmNull && !strings.EqualFold(nm, "nomsg") {
		if err := add([]catalog.Column{helpCol("Object Name", 776, true)}, [][]any{{objname}}); err != nil {
			return nil, true, err
		}
		sets = append(sets, blank)
	}
	var constraints [][]any
	var referencedBy [][]any
	if isTable {
		constraints = helpConstraintRows(t, all, db)
		referencedBy = helpReferencedBy(t, all, db)
	}
	if len(constraints) > 0 {
		cols := []catalog.Column{
			helpCol("constraint_type", 256, false), helpCol("constraint_name", 128, false), helpCol("delete_action", 11, false), helpCol("update_action", 11, false),
			helpCol("status_enabled", 8, false), helpCol("status_for_replication", 19, false), helpCol("constraint_keys", 2126, true),
		}
		if err := add(cols, constraints); err != nil {
			return nil, true, err
		}
	} else {
		sets = append(sets, infoRows{Info{Number: 15469, State: 1, Class: 10, Message: fmt.Sprintf("No constraints are defined on object '%s', or you do not have permissions.", objname)}})
	}
	sets = append(sets, blank)
	if len(referencedBy) > 0 {
		if err := add([]catalog.Column{helpCol("Table is referenced by foreign key", 512, true)}, referencedBy); err != nil {
			return nil, true, err
		}
	} else {
		sets = append(sets, infoRows{Info{Number: 15470, State: 1, Class: 10, Message: fmt.Sprintf("No foreign keys reference table '%s', or you do not have permissions on referencing tables.", objname)}})
	}
	return joinSets(sets), true, nil
}

func noObject(name, db string) error {
	return &procError{15009, 1, fmt.Sprintf("The object '%s' does not exist in database '%s' or is invalid for this operation.", name, db)}
}

// objectNamed is whether OBJECT_ID finds an object of that name in the session's database.
func objectNamed(ctx context.Context, b tds.Backend, name string) bool {
	v, err := scalarOf(ctx, b, "OBJECT_ID("+sqlLiteral(name)+")")
	return err == nil && v != nil
}

// helpConstraintRows is the constraint rows of a table: primary key and unique, foreign key, check and default, ordered by the constraint's name as the default collation orders it.
func helpConstraintRows(t catalog.Table, all []catalog.Table, db string) [][]any {
	na := "(n/a)"
	var entries []helpEntry
	for _, ix := range sysviews.TableIndexes(t) {
		if !ix.Primary && !ix.Unique {
			continue
		}
		kind, clustered := "UNIQUE", " (non-clustered)"
		if ix.Primary {
			kind = "PRIMARY KEY"
		}
		if ix.Clustered {
			clustered = " (clustered)"
		}
		entries = append(entries, helpEntry{ix.Name, [][]any{{kind + clustered, ix.Name, na, na, na, na, strings.Join(ix.Columns, ", ")}}})
	}
	for _, fk := range t.ForeignKeys {
		name := exec.ForeignKeyName(t.Name, fk)
		refName, refCols := fk.RefTable, fk.RefColumns
		for _, r := range all {
			if strings.EqualFold(r.Name, fk.RefTable) {
				refName = r.Name
				if len(refCols) == 0 {
					refCols = r.PrimaryKey
				}
				break
			}
		}
		refers := "REFERENCES " + db + ".dbo." + refName + " (" + strings.Join(refCols, ", ") + ")"
		entries = append(entries, helpEntry{name, [][]any{
			{"FOREIGN KEY", name, helpAction(fk.DeleteRule), helpAction(fk.UpdateRule), "Enabled", "Is_For_Replication", strings.Join(fk.Columns, ", ")},
			{" ", " ", " ", " ", " ", " ", refers},
		}})
	}
	for _, ck := range t.Checks {
		kind := "CHECK Table Level "
		if id := exec.CheckColumnID(t, ck.Expression); id > 0 && int(id) <= len(t.Columns) {
			kind = "CHECK on column " + t.Columns[id-1].Name
		}
		entries = append(entries, helpEntry{ck.Name, [][]any{{kind, ck.Name, na, na, "Enabled", "Is_For_Replication", ck.Expression}}})
	}
	for _, c := range t.Columns {
		if c.Default != "" {
			name := "DF_" + t.Name + "_" + c.Name
			entries = append(entries, helpEntry{name, [][]any{{"DEFAULT on column " + c.Name, name, na, na, na, na, c.Default}}})
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return fold.Compare(entries[i].name, entries[j].name) < 0 })
	var out [][]any
	for _, e := range entries {
		out = append(out, e.rows...)
	}
	return out
}

// helpAction is the text sp_helpconstraint gives a foreign key's rule.
func helpAction(a catalog.ReferentialAction) string {
	return [...]string{"No Action", "Cascade", "Set Null", "Set Default"}[exec.ActionCode(a)]
}

// helpReferencedBy is one row, database.schema.table: key, for each foreign key that references the table, in the order of those texts.
func helpReferencedBy(t catalog.Table, all []catalog.Table, db string) [][]any {
	var texts []string
	for _, c := range all {
		for _, fk := range c.ForeignKeys {
			if strings.EqualFold(fk.RefTable, t.Name) {
				texts = append(texts, db+".dbo."+c.Name+": "+exec.ForeignKeyName(c.Name, fk))
			}
		}
	}
	sort.SliceStable(texts, func(i, j int) bool { return fold.Compare(texts[i], texts[j]) < 0 })
	out := make([][]any, len(texts))
	for i, s := range texts {
		out[i] = []any{s}
	}
	return out
}
