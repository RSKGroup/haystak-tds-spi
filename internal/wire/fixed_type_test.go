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

// A fixed type has no NULL, so a column the engine describes as never NULL that holds a value its fixed form cannot carry (the total row of a ROLLUP, an empty PIVOT cell) is sent in its nullable form with the nullable flag, the way SQL Server sends it, and a client reads NULL.
func TestANullInANotNullFixedColumnMakesTheColumnNullable(t *testing.T) {
	when := time.Date(2026, 3, 6, 16, 25, 0, 0, time.UTC)
	whenMs := time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.UTC)
	for _, c := range []struct {
		typ      types.Type
		carried  any
		bad      []any
		nullable []byte
		value    string
	}{
		{types.Type{Kind: types.Int8, Name: "tinyint"}, int64(7), []any{nil}, []byte{0x26, 1}, "0107"},
		{types.Type{Kind: types.Int16, Name: "smallint"}, int64(-2), []any{nil}, []byte{0x26, 2}, "02feff"},
		{types.Type{Kind: types.Int32, Name: "int"}, int64(258), []any{nil}, []byte{0x26, 4}, "0402010000"},
		{types.Type{Kind: types.Int64, Name: "bigint"}, int64(-3), []any{nil}, []byte{0x26, 8}, "08fdffffffffffffff"},
		{types.Type{Kind: types.Bool, Name: "bit"}, true, []any{nil}, []byte{0x68, 1}, "0101"},
		{types.Type{Kind: types.Float64, Name: "float"}, 1.5, []any{nil}, []byte{0x6D, 8}, "08000000000000f83f"},
		{types.Type{Kind: types.Float64, Name: "real"}, 2.5, []any{nil}, []byte{0x6D, 4}, "0400002040"},
		{types.Type{Kind: types.Decimal, Name: "money"}, 3.25, []any{nil, 1e19}, []byte{0x6E, 8}, "0800000000f47e0000"},
		{types.Type{Kind: types.Decimal, Name: "smallmoney"}, 4.5, []any{nil, 1e9}, []byte{0x6E, 4}, "04c8af0000"},
		{types.Type{Kind: types.Time, Name: "datetime"}, whenMs, []any{nil, "x"}, []byte{0x6F, 8}, "0805b4000031990e01"},
		{types.Type{Kind: types.Time, Name: "smalldatetime"}, when, []any{nil, "x", time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)}, []byte{0x6F, 4}, "0405b4d903"},
	} {
		c.typ.NonNull = true
		for _, bad := range c.bad {
			cols := []catalog.Column{{Name: "a", Type: c.typ}, {Name: "n", Type: types.Type{Kind: types.Int32, Name: "int", NonNull: true}}}
			rows := [][]any{{c.carried, int64(1)}, {bad, int64(2)}, {c.carried, int64(3)}}
			out := BuildResultSet(cols, rows, false)
			want := []byte{tokenColMetadata, 2, 0, 0, 0, 0, 0, 0x01, 0x00}
			want = append(append(want, c.nullable...), bVarchar("a")...)
			want = append(want, 0, 0, 0, 0, 0, 0, 0x38)
			want = append(want, bVarchar("n")...)
			carried, _ := hex.DecodeString(c.value)
			for i, n := range []byte{1, 2, 3} {
				want = append(want, tokenRow)
				if i == 1 {
					want = append(want, 0x00)
				} else {
					want = append(want, carried...)
				}
				want = append(want, n, 0, 0, 0)
			}
			if !bytes.HasPrefix(out, want) {
				t.Errorf("%s with %v among its values is sent as\n%x\nwant it to start with\n%x", c.typ.Name, bad, out, want)
			}
		}
	}
}

// A column with no value its fixed form cannot carry stays in the fixed form, a never-NULL column of a type that has no fixed form is left as it was, and the columns of the caller are not written.
func TestAColumnWithNoNullKeepsItsFixedFormAndTheCallersColumnsAreNotWritten(t *testing.T) {
	cols := []catalog.Column{
		{Name: "a", Type: types.Type{Kind: types.Int32, Name: "int", NonNull: true}},
		{Name: "b", Type: types.Type{Kind: types.Int32, Name: "int", NonNull: true}},
		{Name: "d", Type: types.Type{Kind: types.Decimal, Name: "decimal", Precision: 10, Scale: 2, NonNull: true}},
	}
	out := BuildResultSet(cols, [][]any{{int64(1), int64(2), 1.5}, {int64(3), nil, 2.5}}, false)
	want := []byte{tokenColMetadata, 3, 0, 0, 0, 0, 0, 0x00, 0x00, typeINT}
	want = append(want, bVarchar("a")...)
	want = append(want, 0, 0, 0, 0, 0x01, 0x00, 0x26, 4)
	want = append(want, bVarchar("b")...)
	want = append(want, 0, 0, 0, 0, 0x00, 0x00, 0x6A, 9, 10, 2)
	want = append(want, bVarchar("d")...)
	if !bytes.HasPrefix(out, want) {
		t.Errorf("the columns are described as\n%x\nwant\n%x", out, want)
	}
	for _, c := range cols {
		if !c.Type.NonNull {
			t.Errorf("the caller's column %s was written", c.Name)
		}
	}
}

// A result with no row has nothing that a fixed form cannot carry, so its never-NULL columns stay fixed.
func TestAnEmptyResultKeepsItsNotNullColumnsFixed(t *testing.T) {
	out := BuildResultSet([]catalog.Column{{Name: "a", Type: types.Type{Kind: types.Int32, Name: "int", NonNull: true}}}, nil, false)
	want := append([]byte{tokenColMetadata, 1, 0, 0, 0, 0, 0, 0x00, 0x00, typeINT}, bVarchar("a")...)
	if !bytes.HasPrefix(out, want) {
		t.Errorf("an empty result is\n%x\nwant it to start with\n%x", out, want)
	}
}

// The type codes of the eleven fixed types and their widths are the bytes TDS defines (the values go-mssqldb v1.10.0 lists in types.go), written here as literals so that a constant that is off by one cannot agree with a test that names the same constant.
func TestTheFixedTypesAreTheCodesAndWidthsTDSDefines(t *testing.T) {
	when := time.Date(2026, 3, 6, 16, 25, 0, 0, time.UTC)
	whenMs := time.Date(2026, 3, 6, 16, 25, 13, 123000000, time.UTC)
	for _, c := range []struct {
		typ   types.Type
		value any
		code  byte
		width int
		bytes string
	}{
		{types.Type{Kind: types.Int8, Name: "tinyint"}, int64(7), 0x30, 1, "07"},
		{types.Type{Kind: types.Bool, Name: "bit"}, true, 0x32, 1, "01"},
		{types.Type{Kind: types.Int16, Name: "smallint"}, int64(-2), 0x34, 2, "feff"},
		{types.Type{Kind: types.Int32, Name: "int"}, int64(258), 0x38, 4, "02010000"},
		{types.Type{Kind: types.Int64, Name: "bigint"}, int64(-3), 0x7F, 8, "fdffffffffffffff"},
		{types.Type{Kind: types.Time, Name: "smalldatetime"}, when, 0x3A, 4, "05b4d903"},
		{types.Type{Kind: types.Float64, Name: "real"}, 2.5, 0x3B, 4, "00002040"},
		{types.Type{Kind: types.Decimal, Name: "money"}, 3.25, 0x3C, 8, "00000000f47e0000"},
		{types.Type{Kind: types.Time, Name: "datetime"}, whenMs, 0x3D, 8, "05b4000031990e01"},
		{types.Type{Kind: types.Float64, Name: "float"}, 1.5, 0x3E, 8, "000000000000f83f"},
		{types.Type{Kind: types.Decimal, Name: "smallmoney"}, 4.5, 0x7A, 4, "c8af0000"},
	} {
		c.typ.NonNull = true
		if code, width := fixedType(c.typ); code != c.code || width != c.width {
			t.Errorf("%s is the fixed type %#x of width %d, want %#x of width %d", c.typ.Name, code, width, c.code, c.width)
		}
		if got := typeInfo(c.typ); !bytes.Equal(got, []byte{c.code}) {
			t.Errorf("%s is described as %x, want %02x", c.typ.Name, got, c.code)
		}
		value, _ := hex.DecodeString(c.bytes)
		want := append([]byte{0x81, 1, 0, 0, 0, 0, 0, 0, 0, c.code, 1, 'a', 0, 0xD1}, value...)
		out := BuildResultSet([]catalog.Column{{Name: "a", Type: c.typ}}, [][]any{{c.value}}, false)
		if !bytes.HasPrefix(out, want) || len(out) <= len(want) || out[len(want)] != 0xFD {
			t.Errorf("%s is sent as\n%x\nwant it to start with\n%x and a DONE token", c.typ.Name, out, want)
		}
	}
}
