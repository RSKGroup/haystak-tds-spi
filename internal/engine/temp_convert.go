// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"slices"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/systypes"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// convNames are the types of convTable, its rows the type a value is converted from and its columns the type it goes to.
var convNames = []string{"bit", "tinyint", "smallint", "int", "bigint", "decimal", "money", "smallmoney", "float", "real", "char", "varchar", "nchar", "nvarchar", "binary", "varbinary", "date", "time", "datetime", "datetime2", "smalldatetime", "datetimeoffset", "uniqueidentifier", "text", "ntext", "image", "xml", "varchar_max", "nvarchar_max", "varbinary_max", "sql_variant"}

// convTable is the number of the error SQL Server raises when a column of the type of the row is altered to the type of the column, 0 where it converts the values (as an assignment does, with no CONVERT written).
var convTable = [][]uint16{
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 206, 0, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0},                                                                // bit
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 206, 0, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0},                                                                // tinyint
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 206, 0, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0},                                                                // smallint
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 206, 0, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0},                                                                // int
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 206, 0, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0},                                                                // bigint
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 206, 0, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0},                                                                // decimal
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 206, 0, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0},                                                                // money
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 206, 0, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0},                                                                // smallmoney
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 206, 0, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0},                                                                // float
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 206, 0, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0},                                                                // real
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 257, 257, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 257, 0},                                                                            // char
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 257, 257, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 257, 0},                                                                            // varchar
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 257, 257, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 0, 0, 0, 257, 0},                                                                          // nchar
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 257, 257, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 0, 0, 0, 257, 0},                                                                          // nvarchar
	{0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 0, 0, 0, 0, 0, 257, 257, 0, 257, 0, 257, 0, 206, 206, 0, 0, 0, 0, 0, 0},                                                                  // binary
	{0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 0, 0, 0, 0, 0, 257, 257, 0, 257, 0, 257, 0, 206, 206, 0, 0, 0, 0, 0, 0},                                                                  // varbinary
	{206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0, 257, 257, 0, 206, 0, 0, 0, 0, 206, 206, 206, 206, 206, 0, 0, 257, 0},                                            // date
	{206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0, 257, 257, 206, 0, 0, 0, 0, 0, 206, 206, 206, 206, 206, 0, 0, 257, 0},                                            // time
	{257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 0, 0, 0, 0, 257, 257, 0, 0, 0, 0, 0, 0, 206, 206, 206, 206, 206, 0, 0, 257, 0},                                              // datetime
	{206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0, 257, 257, 0, 0, 0, 0, 0, 0, 206, 206, 206, 206, 206, 0, 0, 257, 0},                                              // datetime2
	{257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 0, 0, 0, 0, 257, 257, 0, 0, 0, 0, 0, 0, 206, 206, 206, 206, 206, 0, 0, 257, 0},                                              // smalldatetime
	{206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0, 257, 257, 0, 0, 0, 0, 0, 0, 206, 206, 206, 206, 206, 0, 0, 257, 0},                                              // datetimeoffset
	{206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0, 0, 0, 206, 206, 206, 206, 206, 206, 0, 206, 206, 206, 206, 0, 0, 0, 0},                                          // uniqueidentifier
	{4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 0, 0, 0, 0, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 0, 4927, 4927, 0, 0, 0, 4927, 4927},             // text
	{4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 0, 0, 0, 0, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 0, 4927, 0, 0, 0, 4927, 4927},             // ntext
	{4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 0, 0, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 4927, 0, 4927, 4927, 4927, 0, 4927}, // image
	{206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0, 0, 0, 206, 206, 206, 206, 206, 206, 206, 206, 206, 206, 0, 0, 0, 0, 206},                                        // xml
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 257, 257, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 257, 206},                                                                          // varchar_max
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 257, 257, 0, 0, 0, 0, 0, 0, 0, 0, 0, 206, 0, 0, 0, 257, 206},                                                                        // nvarchar_max
	{0, 0, 0, 0, 0, 0, 0, 0, 206, 206, 0, 0, 0, 0, 0, 0, 257, 257, 0, 257, 0, 257, 0, 206, 206, 0, 0, 0, 0, 0, 206},                                                                // varbinary_max
	{257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 257, 206, 206, 206, 206, 257, 257, 257, 0},                      // sql_variant
}

// convName is the name a type has in convTable: its system type, with _max for a (max) type.
func convName(t types.Type) string {
	n := systypes.Name(t)
	if (n == "varchar" || n == "nvarchar" || n == "varbinary") && t.MaxLen == 0 && t.Name != "" && !strings.Contains(t.Name, "(") {
		return n + "_max"
	}
	return n
}

// convRefusal is the error SQL Server raises when a column of the type from is altered to the type to, nil where it converts the values.
func convRefusal(col string, from, to types.Type) error {
	f, g := convName(from), convName(to)
	if g == "timestamp" {
		return &numberedError{4927, "Cannot alter column '" + col + "' to be data type timestamp."}
	}
	if f == "timestamp" {
		return &numberedError{4928, "Cannot alter column '" + col + "' because it is 'timestamp'."}
	}
	fi, gi := slices.Index(convNames, f), slices.Index(convNames, g)
	if fi < 0 || gi < 0 {
		return nil
	}
	shown := func(n string) string { return strings.TrimSuffix(n, "_max") }
	switch code := convTable[fi][gi]; code {
	case 206:
		return &numberedError{206, "Operand type clash: " + shown(f) + " is incompatible with " + shown(g)}
	case 257:
		return &numberedError{257, "Implicit conversion from data type " + shown(f) + " to " + shown(g) + " is not allowed. Use the CONVERT function to run this query."}
	case 4927:
		return &numberedError{4927, "Cannot alter column '" + col + "' to be data type " + shown(g) + "."}
	}
	return nil
}
