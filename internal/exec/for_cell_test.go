// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func forDec(t *testing.T, text string, prec, scale int) sqlvalue.Decimal {
	t.Helper()
	d, ok := sqlvalue.DecimalOf(text, prec, scale)
	if !ok {
		t.Fatalf("decimal %s", text)
	}
	return d
}

// Each row is a value of a column type and the text SQL Server 2022 wrote for it in a FOR JSON document.
func TestForCellWritesAValueAsSQLServerWritesItInAForDocument(t *testing.T) {
	at := func(y int, m time.Month, d, h, mi, s, ns int, loc *time.Location) time.Time {
		return time.Date(y, m, d, h, mi, s, ns, loc)
	}
	cases := []struct {
		name string
		typ  types.Type
		v    any
		want string
		kind ForKind
	}{
		{"bit true", types.Type{Kind: types.Bool}, true, "1", ForBool},
		{"bit false", types.Type{Kind: types.Bool}, false, "0", ForBool},
		{"bit from 1", types.Type{Kind: types.Bool}, int64(1), "1", ForBool},
		{"bit from 0", types.Type{Kind: types.Bool}, int64(0), "0", ForBool},
		{"tinyint", types.Type{Kind: types.Int8}, int64(1), "1", ForNumber},
		{"smallint", types.Type{Kind: types.Int16}, int64(-32768), "-32768", ForNumber},
		{"int from int", types.Type{Kind: types.Int32}, 2147483647, "2147483647", ForNumber},
		{"int from int64", types.Type{Kind: types.Int32}, int64(2147483647), "2147483647", ForNumber},
		{"bigint", types.Type{Kind: types.Int64}, int64(-9223372036854775808), "-9223372036854775808", ForNumber},
		{"int from float", types.Type{Kind: types.Int32}, float64(12), "12", ForNumber},
		{"int from decimal", types.Type{Kind: types.Int64}, dec(t, "12", 3, 0), "12", ForNumber},
		{"real", types.Type{Kind: types.Float64, Name: "real"}, float64(float32(123456789)), "1.2345679e+008", ForNumber},
		{"real small", types.Type{Kind: types.Float64, Name: "real"}, float64(float32(0.1)), "1.0000000e-001", ForNumber},
		{"real zero", types.Type{Kind: types.Float64, Name: "real"}, float64(0), "0.0000000e+000", ForNumber},
		{"float", types.Type{Kind: types.Float64, Name: "float"}, -1.5e-5, "-1.500000000000000e-005", ForNumber},
		{"float hundred", types.Type{Kind: types.Float64}, float64(100), "1.000000000000000e+002", ForNumber},
		{"float big", types.Type{Kind: types.Float64}, 1e100, "1.000000000000000e+100", ForNumber},
		{"float from int", types.Type{Kind: types.Float64}, int64(100), "1.000000000000000e+002", ForNumber},
		{"float from decimal", types.Type{Kind: types.Float64}, dec(t, "100", 5, 0), "1.000000000000000e+002", ForNumber},
		{"decimal", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 10, Scale: 2}, dec(t, "12.5", 10, 1), "12.50", ForNumber},
		{"decimal at its scale", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 10, Scale: 2}, dec(t, "12.50", 10, 2), "12.50", ForNumber},
		{"decimal scale 0", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 5, Scale: 0}, dec(t, "7", 5, 0), "7", ForNumber},
		{"decimal rescaled", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 5, Scale: 0}, forDec(t, "7.25", 5, 2), "7", ForNumber},
		{"money of a short decimal", types.Type{Kind: types.Decimal, Name: "money"}, forDec(t, "12345.5", 6, 1), "12345.5000", ForNumber},
		{"decimal untyped", types.Type{Kind: types.Decimal}, dec(t, "-0.5", 3, 1), "-0.5", ForNumber},
		{"decimal negative", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 3, Scale: 1}, dec(t, "-0.5", 3, 1), "-0.5", ForNumber},
		{"decimal zero", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 10, Scale: 4}, dec(t, "0", 10, 0), "0.0000", ForNumber},
		{"decimal wide", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 38, Scale: 2}, dec(t, "12345678901234567890.12", 38, 2), "12345678901234567890.12", ForNumber},
		{"decimal wide rescaled", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 38, Scale: 2}, forDec(t, "12345678901234567890.1", 38, 1), "12345678901234567890.10", ForNumber},
		{"decimal from float", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 10, Scale: 2}, 12.5, "12.50", ForNumber},
		{"decimal from int", types.Type{Kind: types.Decimal, Name: "decimal", Precision: 10, Scale: 2}, int64(3), "3.00", ForNumber},
		{"money", types.Type{Kind: types.Decimal, Name: "money", Precision: 19, Scale: 4}, dec(t, "1.5", 19, 1), "1.5000", ForNumber},
		{"money least", types.Type{Kind: types.Decimal, Name: "money", Precision: 19, Scale: 4}, dec(t, "-922337203685477.5808", 19, 4), "-922337203685477.5808", ForNumber},
		{"money no scale given", types.Type{Kind: types.Decimal, Name: "money"}, dec(t, "1.5", 19, 1), "1.5000", ForNumber},
		{"money from float", types.Type{Kind: types.Decimal, Name: "money"}, 19.99, "19.9900", ForNumber},
		{"smallmoney", types.Type{Kind: types.Decimal, Name: "smallmoney", Precision: 10, Scale: 4}, dec(t, "0", 10, 0), "0.0000", ForNumber},
		{"smallmoney least", types.Type{Kind: types.Decimal, Name: "smallmoney"}, dec(t, "-214748.3648", 10, 4), "-214748.3648", ForNumber},
		{"smallmoney from float", types.Type{Kind: types.Decimal, Name: "smallmoney"}, 3.25, "3.2500", ForNumber},
		{"char padded", types.Type{Kind: types.String, Name: "char", MaxLen: 5}, "ab", "ab   ", ForText},
		{"char empty", types.Type{Kind: types.String, Name: "char", MaxLen: 3}, "", "   ", ForText},
		{"char full", types.Type{Kind: types.String, Name: "char", MaxLen: 5}, "abcde", "abcde", ForText},
		{"nchar padded", types.Type{Kind: types.String, Name: "nchar", MaxLen: 3}, "é", "é  ", ForText},
		{"varchar", types.Type{Kind: types.String, Name: "varchar", MaxLen: 5}, "ab", "ab", ForText},
		{"nvarchar", types.Type{Kind: types.String, Name: "nvarchar", MaxLen: 5}, "ab", "ab", ForText},
		{"string with no length", types.Type{Kind: types.String, Name: "char"}, "ab", "ab", ForText},
		{"date", types.Type{Kind: types.Time, Name: "date"}, at(2020, 2, 29, 0, 0, 0, 0, time.UTC), "2020-02-29", ForText},
		{"datetime2", types.Type{Kind: types.Time, Name: "datetime2", Scale: 7, ScaleDeclared: true}, at(1, 1, 1, 0, 0, 0, 0, time.UTC), "0001-01-01T00:00:00", ForText},
		{"datetime", types.Type{Kind: types.Time, Name: "datetime"}, at(2020, 2, 29, 13, 45, 12, 347000000, time.UTC), "2020-02-29T13:45:12.347", ForText},
		{"smalldatetime", types.Type{Kind: types.Time, Name: "smalldatetime"}, at(2020, 2, 29, 13, 46, 0, 0, time.UTC), "2020-02-29T13:46:00", ForText},
		{"time 7", types.Type{Kind: types.Time, Name: "time", Scale: 7, ScaleDeclared: true}, at(1900, 1, 1, 13, 45, 12, 123456700, time.UTC), "13:45:12.1234567", ForText},
		{"time 0", types.Type{Kind: types.Time, Name: "time", Scale: 0, ScaleDeclared: true}, at(1900, 1, 1, 13, 45, 0, 0, time.UTC), "13:45:00", ForText},
		{"datetimeoffset at zero", types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 3, ScaleDeclared: true}, at(2020, 2, 29, 13, 45, 12, 345000000, time.UTC), "2020-02-29T13:45:12.345Z", ForText},
		{"datetimeoffset", types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 7, ScaleDeclared: true}, at(2020, 2, 29, 13, 45, 12, 345000000, time.FixedZone("", -(5*3600+30*60))), "2020-02-29T13:45:12.3450000-05:30", ForText},
		{"datetime2 at zero offset stays", types.Type{Kind: types.Time, Name: "datetime2", Scale: 3, ScaleDeclared: true}, at(2020, 2, 29, 13, 45, 12, 345000000, time.UTC), "2020-02-29T13:45:12.345", ForText},
		{"varbinary", types.Type{Kind: types.Bytes, Name: "varbinary"}, []byte{1, 2, 3}, "AQID", ForText},
		{"varbinary empty", types.Type{Kind: types.Bytes, Name: "varbinary"}, []byte{}, "", ForText},
		{"binary", types.Type{Kind: types.Bytes, Name: "binary", MaxLen: 3}, []byte{1, 0, 0}, "AQAA", ForText},
		{"base64 characters", types.Type{Kind: types.Bytes}, []byte{0xfb, 0xff, 0xfe}, "+//+", ForText},
		{"uniqueidentifier", types.Type{Kind: types.UUID}, "6f9619ff-8b86-d011-b42d-00c04fc964ff", "6F9619FF-8B86-D011-B42D-00C04FC964FF", ForText},
	}
	for _, c := range cases {
		got, kind := ForCell(c.typ, c.v)
		if got != c.want || kind != c.kind {
			t.Errorf("%s: got %q (kind %d), want %q (kind %d)", c.name, got, kind, c.want, c.kind)
		}
	}
}
