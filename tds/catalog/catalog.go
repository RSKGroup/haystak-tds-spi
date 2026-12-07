// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package catalog is the schema model a tds.Backend declares: tables, columns, and keys.
package catalog

import "github.com/RSKGroup/haystak-tds-spi/tds/types"

// Schema is one database's worth of tables, returned by Backend.Describe. TableTypes is optional
// metadata a backend may declare to feed sys.table_types.
type Schema struct {
	Tables     []Table
	TableTypes []TableType
}

// TableType is a user-defined table type (CREATE TYPE ... AS TABLE); it drives sys.table_types.
type TableType struct {
	Name    string
	Columns []Column
}

// Table is one table's definition: columns, keys, and (multi-database backends) its Catalog. Indexes
// and Checks are optional metadata a backend may declare to feed sys.indexes/sys.check_constraints etc.
type Table struct {
	Name        string
	Catalog     string
	Columns     []Column
	PrimaryKey  []string
	ForeignKeys []ForeignKey
	Indexes     []Index
	Checks      []Check
}

// Column is one column: its name, type, optional default expression, and identity/computed metadata.
type Column struct {
	Name     string
	Type     types.Type
	Default  string
	Identity bool   // IDENTITY column (drives sys.identity_columns)
	Computed string // computed-column expression, empty when not computed (drives sys.computed_columns)
}

// ForeignKey declares that Columns reference RefColumns in RefTable; it drives sys.foreign_keys and joins.
// An empty Name reads as FK_<table>_<RefTable>, and a zero rule as NO ACTION.
type ForeignKey struct {
	Columns    []string
	RefTable   string
	RefColumns []string
	Name       string
	UpdateRule ReferentialAction
	DeleteRule ReferentialAction
}

// ReferentialAction is what a foreign key does to the rows that reference a row when it is updated or deleted; the values are the codes of sys.foreign_keys.
type ReferentialAction int

const (
	NoAction ReferentialAction = iota
	Cascade
	SetNull
	SetDefault
)

// String is the action as SQL writes it: NO ACTION, CASCADE, SET NULL or SET DEFAULT.
func (a ReferentialAction) String() string {
	switch a {
	case Cascade:
		return "CASCADE"
	case SetNull:
		return "SET NULL"
	case SetDefault:
		return "SET DEFAULT"
	}
	return "NO ACTION"
}

// Index is one index on a table; it drives sys.indexes / sys.index_columns.
type Index struct {
	Name      string
	Columns   []string
	Unique    bool
	Primary   bool
	Clustered bool
}

// Check is one CHECK constraint; it drives sys.check_constraints / INFORMATION_SCHEMA.CHECK_CONSTRAINTS.
type Check struct {
	Name       string
	Expression string
}
