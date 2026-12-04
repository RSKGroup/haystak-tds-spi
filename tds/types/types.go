// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package types is the backend-neutral type system, mapped to concrete T-SQL types at the wire.
package types

// Kind is a backend-neutral column type, mapped to a T-SQL type by the gateway.
type Kind int

const (
	Unknown Kind = iota
	Bool
	Int32
	Int64
	Float64
	Decimal
	String
	Bytes
	Time
	UUID
	Int8  // TINYINT; SMO reads sys.databases tinyint columns as Byte
	Int16 // SMALLINT; SMO reads sys.columns.max_length as Int16
)

// Type is a column type: its Kind plus optional nullability, length, and decimal precision/scale.
type Type struct {
	Kind      Kind
	Nullable  bool
	MaxLen    int
	Precision int
	Scale     int
	Name      string // declared T-SQL type ("varchar", "money"); catalog reporters prefer it over the Kind default; a Decimal named "money" (19, 4) or "smallmoney" (10, 4) is the money kind

	// ScaleDeclared says a time's Scale is the one its source declared, 0 included; a time with no name, a Scale of 0 and no declared scale is a datetime2(7), which holds what a store gives.
	ScaleDeclared bool

	// NonNull says a computed value is never NULL (a constant, an ISNULL whose replacement is not), which the wire describes as NOT NULL; a column from a backend leaves it false and is described nullable.
	NonNull bool
}
