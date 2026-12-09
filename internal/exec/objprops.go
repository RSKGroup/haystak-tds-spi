// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strings"
	"unicode"

	"github.com/RSKGroup/haystak-tds-spi/internal/extensions/functions"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

type objectInfo struct {
	kind   string
	table  catalog.Table
	index  catalog.Index
	fkCols int
	fk     catalog.ForeignKey
}

// TableIndexes returns a table's declared indexes, synthesizing the clustered PK index from PrimaryKey when no explicit primary index was declared.
func TableIndexes(t catalog.Table) []catalog.Index {
	idxs := append([]catalog.Index{}, t.Indexes...)
	for _, ix := range idxs {
		if ix.Primary {
			return idxs
		}
	}
	if len(t.PrimaryKey) > 0 {
		pk := catalog.Index{Name: "PK_" + t.Name, Columns: t.PrimaryKey, Unique: true, Primary: true, Clustered: true}
		idxs = append([]catalog.Index{pk}, idxs...)
	}
	return idxs
}

// IndexIDs is the index_id of each index of a table, as sys.indexes and sysindexes number them: the clustered one is 1, the rest follow from 2 in the order the table lists them.
func IndexIDs(ixs []catalog.Index) []int64 {
	ids := make([]int64, len(ixs))
	next := int64(2)
	for i, ix := range ixs {
		if ix.Clustered {
			ids[i] = 1
		} else {
			ids[i] = next
			next++
		}
	}
	return ids
}

// CheckColumnID is the column a check constraint is on: the one its expression names alone, else 0 for a check across several.
func CheckColumnID(t catalog.Table, expr string) int64 {
	found := int64(0)
	inString := false
	for _, w := range strings.FieldsFunc(expr, func(r rune) bool {
		if r == '\'' {
			inString = !inString
		}
		return inString || (r != '_' && r != '@' && r != '#' && !unicode.IsLetter(r) && !unicode.IsDigit(r) && r <= 127)
	}) {
		for i, c := range t.Columns {
			if id := int64(i + 1); strings.EqualFold(c.Name, w) && found != id {
				if found != 0 {
					return 0
				}
				found = id
			}
		}
	}
	return found
}

type namedObject struct {
	name string
	o    objectInfo
}

// catalogObjects lists the objects a database holds, each by the name OBJECT_ID is asked for: its tables, their key, check and default constraints, and its routines.
func catalogObjects(schema catalog.Schema, routines []*tds.Routine) (list []namedObject, referenced map[string]bool) {
	referenced = map[string]bool{}
	for _, t := range schema.Tables {
		list = append(list, namedObject{t.Name, objectInfo{kind: "U", table: t}})
		for _, ix := range TableIndexes(t) {
			switch {
			case ix.Primary:
				list = append(list, namedObject{ix.Name, objectInfo{kind: "PK", table: t, index: ix}})
			case ix.Unique:
				list = append(list, namedObject{ix.Name, objectInfo{kind: "UQ", table: t, index: ix}})
			}
		}
		for _, fk := range t.ForeignKeys {
			list = append(list, namedObject{ForeignKeyName(t.Name, fk), objectInfo{kind: "F", table: t, fkCols: len(fk.Columns), fk: fk}})
			referenced[strings.ToLower(fk.RefTable)] = true
		}
		for _, ck := range t.Checks {
			list = append(list, namedObject{ck.Name, objectInfo{kind: "C", table: t, fkCols: int(CheckColumnID(t, ck.Expression))}})
		}
		for _, c := range t.Columns {
			if c.Default != "" {
				list = append(list, namedObject{"DF_" + t.Name + "_" + c.Name, objectInfo{kind: "D", table: t}})
			}
		}
	}
	for _, r := range routines {
		list = append(list, namedObject{r.Name, objectInfo{kind: routineKindCode(r.Kind)}})
	}
	return list, referenced
}

// Constraint is a key, check or default constraint of a table: Kind is PK, UQ, F, C or D and Name the one OBJECT_ID is asked for it.
type Constraint struct{ Name, Kind, Table string }

// Constraints lists the constraints OBJECT_ID resolves, so a catalog view that lists them shows the names and ids it answers.
func Constraints(schema catalog.Schema) []Constraint {
	list, _ := catalogObjects(schema, nil)
	var out []Constraint
	for _, n := range list {
		switch n.o.kind {
		case "PK", "UQ", "F", "C", "D":
			out = append(out, Constraint{Name: n.name, Kind: n.o.kind, Table: n.o.table.Name})
		}
	}
	return out
}

// CatalogObjectProps builds the OBJECTPROPERTY resolver: the value SQL Server answers for a property of the table, view, procedure, function or constraint an object id names, keyed by the ids OBJECT_ID emits.
func CatalogObjectProps(schema catalog.Schema, routines []*tds.Routine) func(int64, string) (int64, bool) {
	list, referenced := catalogObjects(schema, routines)
	objs := map[int64]objectInfo{}
	for _, n := range list {
		objs[functions.ObjectID(n.name)] = n.o
	}
	return func(id int64, prop string) (int64, bool) {
		o, ok := objs[id]
		if !ok {
			return 0, false
		}
		prop = strings.ToLower(prop)
		if v, ok := dynamicObjectProp(o, prop, referenced); ok {
			return v, true
		}
		v, ok := staticObjectProps[o.kind][prop]
		return v, ok
	}
}

func dynamicObjectProp(o objectInfo, prop string, referenced map[string]bool) (int64, bool) {
	t := o.table
	switch o.kind {
	case "U":
		ixs := TableIndexes(t)
		switch prop {
		case "tablehasclustindex":
			return boolToInt(anyIndex(ixs, func(ix catalog.Index) bool { return ix.Clustered })), true
		case "tablehasnonclustindex":
			return boolToInt(anyIndex(ixs, func(ix catalog.Index) bool { return !ix.Clustered })), true
		case "tablehasuniquecnst":
			return boolToInt(anyIndex(ixs, func(ix catalog.Index) bool { return ix.Unique && !ix.Primary })), true
		case "tablehascheckcnst":
			return boolToInt(len(t.Checks) > 0), true
		case "tablehasforeignkey":
			return boolToInt(len(t.ForeignKeys) > 0), true
		case "tablehasforeignref":
			return boolToInt(referenced[strings.ToLower(t.Name)]), true
		case "tablehasdefaultcnst":
			return boolToInt(anyColumn(t, func(c catalog.Column) bool { return c.Default != "" })), true
		case "isindexed", "tablehasindex":
			return boolToInt(len(ixs) > 0), true
		case "tablehasidentity":
			return boolToInt(anyColumn(t, func(c catalog.Column) bool { return c.Identity })), true
		case "tablehasprimarykey":
			return boolToInt(anyIndex(ixs, func(ix catalog.Index) bool { return ix.Primary })), true
		case "tablehastextimage":
			return boolToInt(anyColumn(t, func(c catalog.Column) bool { return isLOBText(c.Type.Name) })), true
		case "isindexable":
			return boolToInt(anyColumn(t, func(c catalog.Column) bool { return !isLOBText(c.Type.Name) })), true
		}
	case "PK", "UQ":
		switch prop {
		case "cnstisclustkey":
			return boolToInt(o.index.Clustered), true
		case "cnstisnonclustkey":
			return boolToInt(!o.index.Clustered), true
		}
	case "F":
		switch prop {
		case "cnstiscolumn":
			return boolToInt(o.fkCols == 1), true
		case "cnstisdeletecascade":
			return boolToInt(o.fk.DeleteRule == catalog.Cascade), true
		case "cnstisupdatecascade":
			return boolToInt(o.fk.UpdateRule == catalog.Cascade), true
		}
	case "C":
		if prop == "cnstiscolumn" {
			return boolToInt(o.fkCols > 0), true
		}
	}
	return 0, false
}

func isLOBText(name string) bool {
	switch strings.ToLower(name) {
	case "text", "ntext", "image":
		return true
	}
	return false
}

func anyIndex(ixs []catalog.Index, f func(catalog.Index) bool) bool {
	for _, ix := range ixs {
		if f(ix) {
			return true
		}
	}
	return false
}

func anyColumn(t catalog.Table, f func(catalog.Column) bool) bool {
	for _, c := range t.Columns {
		if f(c) {
			return true
		}
	}
	return false
}
