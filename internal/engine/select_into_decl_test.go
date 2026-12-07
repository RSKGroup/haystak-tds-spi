// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// declOf writes the type of a column as a declaration a CAST reads; a length past what a declaration holds is max, a type with no length of its own is not cast at all.
func TestDeclOfWritesAColumnTypeAsADeclaration(t *testing.T) {
	for _, c := range []struct {
		t    types.Type
		want string
	}{
		{types.Type{Kind: types.Int32, Name: "int"}, "int"},
		{types.Type{Kind: types.Int32}, "int"},
		{types.Type{Kind: types.Int64}, "bigint"},
		{types.Type{Kind: types.Bool}, "bit"},
		{types.Type{Kind: types.Float64}, "float"},
		{types.Type{Kind: types.Float64, Name: "real"}, "real"},
		{types.Type{Kind: types.String, Name: "varchar", MaxLen: 10}, "varchar(10)"},
		{types.Type{Kind: types.String, Name: "varchar", MaxLen: 8000}, "varchar(8000)"},
		{types.Type{Kind: types.String, Name: "varchar", MaxLen: 8001}, "varchar(max)"},
		{types.Type{Kind: types.String, Name: "varchar"}, "varchar(max)"},
		{types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 4000}, "nvarchar(4000)"},
		{types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 4001}, "nvarchar(max)"},
		{types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 5000}, "nvarchar(max)"},
		{types.Type{Kind: types.String, MaxLen: 255}, "nvarchar(255)"},
		{types.Type{Kind: types.String, Name: "char", MaxLen: 3}, "char(3)"},
		{types.Type{Kind: types.String, Name: "char", MaxLen: 9000}, ""},
		{types.Type{Kind: types.String, Name: "nchar", MaxLen: 4001}, ""},
		{types.Type{Kind: types.String, Name: "nchar", MaxLen: 4000}, "nchar(4000)"},
		{types.Type{Kind: types.Bytes, Name: "varbinary", MaxLen: 16}, "varbinary(16)"},
		{types.Type{Kind: types.Bytes, Name: "varbinary", MaxLen: 8001}, "varbinary(max)"},
		{types.Type{Kind: types.Bytes, Name: "binary", MaxLen: 8001}, ""},
		{types.Type{Kind: types.Decimal, Name: "decimal", Precision: 9, Scale: 2}, "decimal(9,2)"},
		{types.Type{Kind: types.Decimal, Name: "numeric", Precision: 38, Scale: 0}, "numeric(38,0)"},
		{types.Type{Kind: types.Time, Name: "datetime2", Scale: 3, ScaleDeclared: true}, "datetime2(3)"},
		{types.Type{Kind: types.Time, Name: "datetime2", Scale: 0, ScaleDeclared: true}, "datetime2(0)"},
		{types.Type{Kind: types.Time, Name: "datetime2", Scale: 5}, "datetime2(5)"},
		{types.Type{Kind: types.Time, Name: "datetime2"}, "datetime2"},
		{types.Type{Kind: types.Time, Name: "date"}, "date"},
		{types.Type{Kind: types.Time, Name: "time", Scale: 2, ScaleDeclared: true}, "time(2)"},
	} {
		if got := declOf(c.t); got != c.want {
			t.Errorf("%+v: %q, want %q", c.t, got, c.want)
		}
	}
}
