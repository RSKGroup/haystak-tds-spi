// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

// Package systypes is SQL Server's system types: the rows of sys.types and sys.systypes, and what a column's type is in them.
package systypes

import (
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

var byName = func() map[string][]any {
	m := make(map[string][]any, len(typeData))
	for _, r := range typeData {
		m[r[0].(string)] = r
	}
	return m
}()

var byUserID = func() map[int64][]any {
	m := make(map[int64][]any, len(typeData))
	for _, r := range typeData {
		m[r[2].(int64)] = r
	}
	return m
}()

// TypeRows is a copy of the rows of sys.types.
func TypeRows() [][]any { return copyRows(typeData) }

// SystypeRows is a copy of the rows of sys.systypes.
func SystypeRows() [][]any { return copyRows(systypeData) }

func copyRows(src [][]any) [][]any {
	out := make([][]any, len(src))
	for i, r := range src {
		out[i] = append([]any(nil), r...)
	}
	return out
}

// NameOfUserID is the name of the type with this user_type_id.
func NameOfUserID(id int64) (string, bool) {
	r, ok := byUserID[id]
	if !ok {
		return "", false
	}
	return r[0].(string), true
}

// UserIDOfName is the user_type_id of the type with this name, which may carry a length ("nvarchar(50)").
func UserIDOfName(name string) (int64, bool) {
	r, ok := byName[declaredName(name)]
	if !ok {
		return 0, false
	}
	return r[2].(int64), true
}

// SystemIDOfName is the system_type_id of the type with this name, which may carry a length ("nvarchar(50)").
func SystemIDOfName(name string) (int64, bool) {
	r, ok := byName[declaredName(name)]
	if !ok {
		return 0, false
	}
	return r[1].(int64), true
}

func kindName(k types.Kind) string {
	switch k {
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
		return "float"
	case types.Decimal:
		return "decimal"
	case types.Bytes:
		return "varbinary"
	case types.Time:
		return "datetime2"
	case types.UUID:
		return "uniqueidentifier"
	}
	return "nvarchar"
}

func declaredName(decl string) string {
	name := strings.ToLower(strings.TrimSpace(decl))
	if i := strings.IndexByte(name, '('); i >= 0 {
		name = strings.TrimSpace(name[:i])
	}
	switch name {
	case "integer":
		return "int"
	case "dec":
		return "decimal"
	}
	return name
}

// row is the sys.types row a column's type is: the one it names, else the one its kind stands for.
func row(t types.Type) []any {
	if r, ok := byName[declaredName(t.Name)]; ok {
		return r
	}
	return byName[kindName(t.Kind)]
}

// Name is the name of the system type a column's type is.
func Name(t types.Type) string { return row(t)[0].(string) }

// SystemID is the system_type_id of a column's type.
func SystemID(t types.Type) int64 { return row(t)[1].(int64) }

// UserID is the user_type_id of a column's type.
func UserID(t types.Type) int64 { return row(t)[2].(int64) }

// timeScale is the fractional-seconds scale of a time, datetime2 or datetimeoffset; a time that declares none is a datetime2(7).
func timeScale(t types.Type) int64 {
	if t.Name == "" && t.Scale == 0 && !t.ScaleDeclared {
		return 7
	}
	return int64(t.Scale)
}

// PrecScale is the precision and scale of a column's type: the type's own for a fixed one, the declared ones for a decimal or numeric, and the digits a time with a scale holds.
func PrecScale(t types.Type) (int64, int64) {
	r := row(t)
	switch r[0].(string) {
	case "decimal", "numeric":
		prec := int64(t.Precision)
		if prec == 0 {
			prec = 18
		}
		return prec, int64(t.Scale)
	case "time", "datetime2", "datetimeoffset":
		scale := timeScale(t)
		base := map[string]int64{"time": 8, "datetime2": 19, "datetimeoffset": 26}[r[0].(string)]
		if scale > 0 {
			base += scale + 1
		}
		return base, scale
	}
	return r[6].(int64), r[7].(int64)
}

// Len is the storage width in bytes of a column's type, -1 for max or unbounded.
func Len(t types.Type) int64 {
	r := row(t)
	switch r[0].(string) {
	case "decimal", "numeric":
		prec, _ := PrecScale(t)
		switch {
		case prec <= 9:
			return 5
		case prec <= 19:
			return 9
		case prec <= 28:
			return 13
		}
		return 17
	case "time", "datetime2", "datetimeoffset":
		step := int64(0)
		switch scale := timeScale(t); {
		case scale >= 5:
			step = 2
		case scale >= 3:
			step = 1
		}
		return map[string]int64{"time": 3, "datetime2": 6, "datetimeoffset": 8}[r[0].(string)] + step
	case "char", "varchar", "binary", "varbinary":
		if t.MaxLen > 0 {
			return int64(t.MaxLen)
		}
		return -1
	case "nchar", "nvarchar":
		if t.MaxLen > 0 {
			return int64(t.MaxLen * 2)
		}
		return -1
	}
	return r[5].(int64)
}

// Collation is the collation a column of this type has, nil for a type that has none.
func Collation(t types.Type) any { return row(t)[8] }

// AnsiPadded is whether a column of this type is padded, as sys.columns.is_ansi_padded says.
func AnsiPadded(t types.Type) bool {
	switch row(t)[0].(string) {
	case "char", "varchar", "nchar", "nvarchar", "binary", "varbinary", "sysname":
		return true
	}
	return false
}

// FromDeclared is the column type a declared type names: "nvarchar(10)", "decimal(10,2)", "datetime2(3)" or "int".
func FromDeclared(decl string) types.Type {
	t := types.Type{Name: declaredName(decl)}
	if r, ok := byName[t.Name]; ok {
		t.Kind = kindOf(r[0].(string))
	}
	open := strings.IndexByte(decl, '(')
	end := strings.LastIndexByte(decl, ')')
	if open < 0 || end < open {
		switch t.Name {
		case "char", "varchar", "nchar", "nvarchar", "binary", "varbinary":
			t.MaxLen = 1
		case "time", "datetime2", "datetimeoffset":
			t.Scale = 7
		}
		return t
	}
	args := strings.Split(decl[open+1:end], ",")
	first := strings.ToLower(strings.TrimSpace(args[0]))
	n, err := strconv.Atoi(first)
	if err != nil {
		return t
	}
	switch t.Name {
	case "decimal", "numeric":
		t.Precision = n
		if len(args) > 1 {
			t.Scale, _ = strconv.Atoi(strings.TrimSpace(args[1]))
		}
	case "time", "datetime2", "datetimeoffset":
		t.Scale = n
	case "float":
		if n <= 24 {
			t.Name = "real"
		}
	default:
		t.MaxLen = n
	}
	return t
}

func kindOf(name string) types.Kind {
	switch name {
	case "bit":
		return types.Bool
	case "tinyint":
		return types.Int8
	case "smallint":
		return types.Int16
	case "int":
		return types.Int32
	case "bigint":
		return types.Int64
	case "float", "real":
		return types.Float64
	case "decimal", "numeric", "money", "smallmoney":
		return types.Decimal
	case "binary", "varbinary", "image", "timestamp":
		return types.Bytes
	case "date", "time", "datetime", "datetime2", "datetimeoffset", "smalldatetime":
		return types.Time
	case "uniqueidentifier":
		return types.UUID
	}
	return types.String
}
