// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package wire

import (
	"bytes"
	"encoding/hex"
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// A tinyint, smallint, int, bigint, bit, float, real, money, smallmoney, datetime or smalldatetime that is never NULL is sent as SQL Server sends it, the fixed type of its width and the value with no length byte (the bytes are SQL Server 2022's for a table of NOT NULL columns of these types): Microsoft.Data.SqlClient reads the nullable form of these with a flag that says NOT NULL as a fixed one, and ends the connection at the first row, so that SELECT 1 and SELECT GETDATE() ended it.
func TestANotNullNumberOrTimeIsSentAsAFixedType(t *testing.T) {
	col := func(name, typ string, k types.Kind, nonNull bool) catalog.Column {
		return catalog.Column{Name: name, Type: types.Type{Kind: k, Name: typ, NonNull: nonNull}}
	}
	cols := []catalog.Column{
		col("f", "float", types.Float64, true), col("r", "real", types.Float64, true), col("m", "money", types.Decimal, true),
		col("sm", "smallmoney", types.Decimal, true), col("d", "datetime", types.Time, true), col("sd", "smalldatetime", types.Time, true),
		col("ti", "tinyint", types.Int8, true), col("si", "smallint", types.Int16, true), col("i", "int", types.Int32, true),
		col("bi", "bigint", types.Int64, true), col("b", "bit", types.Bool, true),
	}
	row := []any{1.5, 2.5, 3.25, 4.5, time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.UTC), time.Date(2026, 3, 6, 16, 25, 0, 0, time.UTC), int64(7), int64(-2), int64(258), int64(-3), true}
	out := BuildResultSet(cols, [][]any{row}, false)

	want := []byte{tokenColMetadata, 11, 0}
	for i, code := range []byte{typeFLOAT, typeREAL, typeMONEY, typeSMALLMONEY, typeDATETIME, typeSMALLDATETIME, typeTINYINT, typeSMALLINT, typeINT, typeBIGINT, typeBIT} {
		want = append(want, 0, 0, 0, 0, 0, 0, code)
		want = append(want, bVarchar(cols[i].Name)...)
	}
	values, _ := hex.DecodeString("000000000000f83f" + "00002040" + "00000000f47e0000" + "c8af0000" + "05b4000031990e01" + "05b4d903" + "07" + "feff" + "02010000" + "fdffffffffffffff" + "01")
	want = append(append(want, tokenRow), values...)
	if !bytes.HasPrefix(out, want) {
		t.Errorf("a NOT NULL result set is %x\nwant it to start with %x", out, want)
	}
}

// The same types that may hold a NULL are still sent in their nullable form, and the types SQL Server sends in the nullable form when NOT NULL are not changed.
func TestANullableNumberOrTimeKeepsItsNullableType(t *testing.T) {
	for _, c := range []struct {
		name string
		typ  types.Type
		want byte
	}{
		{"float", types.Type{Kind: types.Float64, Name: "float"}, typeFLTN},
		{"real", types.Type{Kind: types.Float64, Name: "real"}, typeFLTN},
		{"money", types.Type{Kind: types.Decimal, Name: "money"}, typeMONEYN},
		{"smallmoney", types.Type{Kind: types.Decimal, Name: "smallmoney"}, typeMONEYN},
		{"datetime", types.Type{Kind: types.Time, Name: "datetime"}, typeDATETIMN},
		{"smalldatetime", types.Type{Kind: types.Time, Name: "smalldatetime"}, typeDATETIMN},
		{"tinyint", types.Type{Kind: types.Int8, Name: "tinyint"}, typeINTN},
		{"smallint", types.Type{Kind: types.Int16, Name: "smallint"}, typeINTN},
		{"int", types.Type{Kind: types.Int32, Name: "int"}, typeINTN},
		{"bigint", types.Type{Kind: types.Int64, Name: "bigint"}, typeINTN},
		{"bit", types.Type{Kind: types.Bool, Name: "bit"}, typeBITN},
		{"decimal", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 10, Scale: 2, NonNull: true}, typeDECIMALN},
		{"uniqueidentifier", types.Type{Kind: types.UUID, Name: "uniqueidentifier", NonNull: true}, typeGUID},
		{"datetime2", types.Type{Kind: types.Time, Name: "datetime2", Scale: 3, NonNull: true}, typeDATETIME2},
	} {
		if got := typeInfo(c.typ); got[0] != c.want {
			t.Errorf("%s is sent as type %#x, want %#x", c.name, got[0], c.want)
		}
	}
}

// A fixed type has no NULL, so a value a NOT NULL column cannot hold is sent as the zero of its width.
func TestAFixedTypeHasNoNull(t *testing.T) {
	for _, c := range []struct {
		typ   types.Type
		value any
		width int
	}{
		{types.Type{Kind: types.Float64, Name: "float", NonNull: true}, nil, 8},
		{types.Type{Kind: types.Float64, Name: "real", NonNull: true}, nil, 4},
		{types.Type{Kind: types.Decimal, Name: "money", NonNull: true}, nil, 8},
		{types.Type{Kind: types.Decimal, Name: "smallmoney", NonNull: true}, nil, 4},
		{types.Type{Kind: types.Time, Name: "datetime", NonNull: true}, nil, 8},
		{types.Type{Kind: types.Time, Name: "smalldatetime", NonNull: true}, "x", 4},
		{types.Type{Kind: types.Int8, Name: "tinyint", NonNull: true}, nil, 1},
		{types.Type{Kind: types.Int16, Name: "smallint", NonNull: true}, nil, 2},
		{types.Type{Kind: types.Int32, Name: "int", NonNull: true}, nil, 4},
		{types.Type{Kind: types.Int64, Name: "bigint", NonNull: true}, "x", 8},
		{types.Type{Kind: types.Bool, Name: "bit", NonNull: true}, nil, 1},
	} {
		if got := encodeValue(c.typ, c.value); !bytes.Equal(got, make([]byte, c.width)) {
			t.Errorf("%s holding %v is %x, want %d zero bytes", c.typ.Name, c.value, got, c.width)
		}
	}
}
