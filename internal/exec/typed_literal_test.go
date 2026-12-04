// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func typedLit(v any, t types.Type) *tds.ValueExpr {
	return &tds.ValueExpr{Kind: tds.ValLit, Lit: v, LitType: &t}
}

func TestATypedLiteralNamesItsTypeToAClash(t *testing.T) {
	cases := []struct {
		lit  *tds.ValueExpr
		want string
	}{
		{typedLit(int64(1), types.Type{Kind: types.Int8}), "tinyint"},
		{typedLit(int64(1), types.Type{Kind: types.Int16}), "smallint"},
		{typedLit(int64(1), types.Type{Kind: types.Int32}), "int"},
		{typedLit(int64(1), types.Type{Kind: types.Int64}), "bigint"},
		{typedLit(int64(1), types.Type{Kind: types.Int32, Name: "SMALLINT"}), "smallint"},
		{typedLit(1.5, types.Type{Kind: types.Decimal, Precision: 5, Scale: 2}), "decimal"},
		{typedLit(1.5, types.Type{Kind: types.Decimal, Precision: 5, Scale: 2, Name: "numeric"}), "numeric"},
		{typedLit(1.5, types.Type{Kind: types.Float64}), "float"},
		{typedLit(1.5, types.Type{Kind: types.Float64, Name: "real"}), "real"},
	}
	for _, c := range cases {
		if got := numberTypeName(c.lit, nil, nil); got != c.want {
			t.Errorf("%v: named %q, want %q", *c.lit.LitType, got, c.want)
		}
	}
}

func TestATypedLiteralIsAFloatOnlyWhereItsTypeIs(t *testing.T) {
	cases := []struct {
		lit  *tds.ValueExpr
		want string
	}{
		{typedLit(1.5, types.Type{Kind: types.Float64}), "float"},
		{typedLit(1.5, types.Type{Kind: types.Float64, Name: "float"}), "float"},
		{typedLit(1.5, types.Type{Kind: types.Float64, Name: "real"}), "real"},
		{typedLit(1.5, types.Type{Kind: types.Float64, Name: "money"}), ""},
		{typedLit(1.5, types.Type{Kind: types.Decimal, Precision: 5, Scale: 2}), ""},
		{typedLit(int64(1), types.Type{Kind: types.Int64}), ""},
		{&tds.ValueExpr{Kind: tds.ValLit, Lit: 1.5}, "float"},
	}
	for _, c := range cases {
		if got := floatOperandName(c.lit, nil); got != c.want {
			t.Errorf("%+v: float operand %q, want %q", c.lit, got, c.want)
		}
	}
}

func TestATypedLiteralNamesAPlainTypeToAClash(t *testing.T) {
	cases := []struct {
		lit  *tds.ValueExpr
		want string
		ok   bool
	}{
		{typedLit(true, types.Type{Kind: types.Bool}), "bit", true},
		{typedLit("x", types.Type{Kind: types.String}), "varchar", true},
		{typedLit("x", types.Type{Kind: types.String, Name: "NVARCHAR"}), "nvarchar", true},
		{typedLit([]byte{1}, types.Type{Kind: types.Bytes}), "varbinary", true},
		{typedLit("x", types.Type{Kind: types.UUID}), "uniqueidentifier", true},
		{typedLit(int64(1), types.Type{Kind: types.Int64}), "", false},
		{typedLit(int64(1), types.Type{Kind: types.Time}), "", false},
	}
	for _, c := range cases {
		got, ok := plainOperandName(c.lit, nil)
		if got != c.want || ok != c.ok {
			t.Errorf("%v: named %q %v, want %q %v", *c.lit.LitType, got, ok, c.want, c.ok)
		}
	}
}

func TestATypedLiteralIsATimeOfTheScaleItsTypeDeclares(t *testing.T) {
	cases := []struct {
		t     types.Type
		name  string
		scale int
	}{
		{types.Type{Kind: types.Time, Name: "date"}, "date", 0},
		{types.Type{Kind: types.Time, Name: "time", Scale: 2, ScaleDeclared: true}, "time", 2},
		{types.Type{Kind: types.Time, Name: "datetime2", Scale: 4, ScaleDeclared: true}, "datetime2", 4},
		{types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 1, ScaleDeclared: true}, "datetimeoffset", 1},
		{types.Type{Kind: types.Time, Scale: 5, ScaleDeclared: true}, "datetime2", 5},
		{types.Type{Kind: types.Time}, "datetime", 3},
		{types.Type{Kind: types.Int64}, "datetime", 3},
		{types.Type{Kind: types.Decimal, Precision: 5, Scale: 2, ScaleDeclared: true}, "datetime", 3},
	}
	for _, c := range cases {
		name, scale := temporalType(typedLit(nil, c.t), nil)
		if name != c.name || scale != c.scale {
			t.Errorf("%+v: %q %d, want %q %d", c.t, name, scale, c.name, c.scale)
		}
	}
}
