// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tdstest

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// wantBinary asserts the first column is a binary or a varbinary of this length (-1 for max): the type a BI client reads as BIGBINARY or BIGVARBINARY.
func wantBinary(name string, maxLen int) checkFn {
	return func(tb testing.TB, cols []catalog.Column, _ [][]any) {
		tb.Helper()
		if len(cols) == 0 {
			tb.Fatalf("no columns")
		}
		if got := cols[0].Type; got.Kind != types.Bytes || !strings.EqualFold(got.Name, name) || got.MaxLen != maxLen {
			tb.Errorf("column type = kind %v name %q length %d, want %s(%d)", got.Kind, got.Name, got.MaxLen, name, maxLen)
		}
	}
}

// wantText asserts the first column is a varchar or an nvarchar (national) of this length (-1 for max, -2 for any: a text literal has no length of its own).
func wantText(national bool, maxLen int) checkFn {
	return func(tb testing.TB, cols []catalog.Column, _ [][]any) {
		tb.Helper()
		if len(cols) == 0 {
			tb.Fatalf("no columns")
		}
		got := cols[0].Type
		name := "varchar"
		if national {
			name = "nvarchar"
		}
		if got.Kind != types.String || !strings.EqualFold(got.Name, name) && (national || got.Name != "") || maxLen != -2 && got.MaxLen != maxLen {
			tb.Errorf("column type = kind %v name %q length %d, want %s(%d)", got.Kind, got.Name, got.MaxLen, name, maxLen)
		}
	}
}

// hexCol asserts the first column, row by row, is these binaries written as 0x and upper case hex, or NULL.
func hexCol(want ...string) checkFn {
	return func(tb testing.TB, _ []catalog.Column, data [][]any) {
		tb.Helper()
		got := make([]string, len(data))
		for i, r := range data {
			switch b := r[0].(type) {
			case nil:
				got[i] = "NULL"
			case []byte:
				got[i] = "0x" + strings.ToUpper(hex.EncodeToString(b))
			default:
				got[i] = "not a binary"
			}
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			tb.Errorf("first column = %v, want %v", got, want)
		}
	}
}

// binaryCases are the places a hex literal is read and a binary is made, each read from SQL Server, so a BI client reads BINARY or VARBINARY bytes where it read a number.
var binaryCases = []Case{
	{Name: "lit/a-hex-literal-is-a-varbinary-of-its-bytes", SQL: "SELECT 0x4142", Check: checks(wantBinary("varbinary", 2), hexCol("0x4142"))},
	{Name: "lit/0x-alone-is-the-empty-varbinary-1", SQL: "SELECT 0x", Check: checks(wantBinary("varbinary", 1), hexCol("0x"))},
	{Name: "lit/an-odd-count-of-digits-has-a-0-in-front", SQL: "SELECT 0xabc", Check: checks(wantBinary("varbinary", 2), hexCol("0x0ABC"))},
	{Name: "lit/a-hex-literal-past-8-bytes-is-not-a-number", SQL: "SELECT 0xFFFFFFFFFFFFFFFFFF", Check: checks(wantBinary("varbinary", 9), hexCol("0xFFFFFFFFFFFFFFFFFF"))},
	{Name: "lit/a-minus-before-a-hex-literal-is-403", SQL: "SELECT -0x10", WantError: "Invalid operator for data type. Operator equals minus, type equals varbinary."},
	{Name: "arith/binary-plus-binary-joins-them", SQL: "SELECT 0x10 + 0x2030", Check: checks(wantBinary("varbinary", 3), hexCol("0x102030"))},
	{Name: "arith/binary-plus-int-is-an-int", SQL: "SELECT 0x10 + 1", Check: checks(wantType(types.Int32, ""), firstCol("17"))},
	{Name: "arith/zero-minus-binary-is-an-int", SQL: "SELECT 0 - 0x10", Check: checks(wantType(types.Int32, ""), firstCol("-16"))},
	{Name: "arith/binary-beside-a-bigint-is-a-bigint", SQL: "SELECT 0xFFFFFFFFFFFFFFFF + CAST(0 AS bigint)", Check: checks(wantType(types.Int64, ""), firstCol("-1"))},
	{Name: "arith/binary-beside-a-money-is-a-money", SQL: "SELECT 0x10 + CAST(1 AS money)", Check: checks(wantMoney("money"), firstCol("1.0016"))},
	{Name: "arith/binary-beside-a-text-is-402", SQL: "SELECT 0x10 + 'a'", WantError: "The data types varbinary and varchar are incompatible in the add operator."},
	{Name: "arith/binary-times-a-text-is-8117", SQL: "SELECT 0x10 * 'a'", WantError: "Operand data type varbinary is invalid for multiply operator."},
	{Name: "cmp/the-shorter-binary-is-read-with-zero-bytes-after-it", SQL: "SELECT CASE WHEN 0x10 = 0x1000 THEN 'y' ELSE 'n' END", Check: firstCol("y")},
	{Name: "cmp/a-binary-beside-an-int-is-read-as-an-int", SQL: "SELECT CASE WHEN 0x0010 = 16 THEN 'y' ELSE 'n' END", Check: firstCol("y")},
	{Name: "conv/cast-a-binary-to-an-int", SQL: "SELECT CAST(0x0100 AS int)", Check: checks(wantType(types.Int32, ""), firstCol("256"))},
	{Name: "conv/cast-a-binary-to-a-money-reads-units-of-0.0001", SQL: "SELECT CAST(0x00000000000186A0 AS money)", Check: checks(wantMoney("money"), firstCol("10.0000"))},
	{Name: "conv/cast-an-int-to-a-varbinary-keeps-its-low-bytes", SQL: "SELECT CAST(16 AS varbinary(2))", Check: checks(wantBinary("varbinary", 2), hexCol("0x0010"))},
	{Name: "conv/cast-to-a-binary-pads-with-zero-bytes", SQL: "SELECT CAST(0x10 AS binary(4))", Check: checks(wantBinary("binary", 4), hexCol("0x10000000"))},
	{Name: "conv/cast-to-a-varbinary-max", SQL: "SELECT CAST(0x10 AS varbinary(max))", Check: checks(wantBinary("varbinary", -1), hexCol("0x10"))},
	{Name: "conv/convert-a-binary-to-text-style-1-is-hex", SQL: "SELECT CONVERT(varchar(10), 0x4142, 1)", Check: firstCol("0x4142")},
	{Name: "conv/cast-a-binary-to-text-is-the-characters", SQL: "SELECT CAST(0x4142 AS varchar(10))", Check: firstCol("AB")},
	{Name: "conv/cast-a-decimal-to-a-varbinary-is-its-stored-form", SQL: "SELECT CAST(CAST(1.5 AS decimal(10,2)) AS varbinary(30))", Check: hexCol("0x0A02000196000000")},
	{Name: "conv/cast-a-date-to-a-varbinary-is-3-bytes", SQL: "SELECT CAST(CAST('2026-03-06' AS date) AS varbinary(30))", Check: hexCol("0x60490B")},
	{Element: "func:DATALENGTH", Name: "DATALENGTH/a-binary-is-its-bytes", SQL: "SELECT DATALENGTH(CAST(0x41 AS binary(5)))", Check: checks(wantType(types.Int32, ""), firstCol("5"))},
	{Element: "func:SUBSTRING", Name: "SUBSTRING/a-binary-is-a-varbinary", SQL: "SELECT SUBSTRING(0x414243, 2, 5)", Check: checks(wantBinary("varbinary", 3), hexCol("0x4243"))},
	{Element: "func:LEN", Name: "LEN/a-binary-is-the-length-of-its-text-without-trailing-spaces", SQL: "SELECT LEN(0x4120)", Check: firstCol("1")},
	{Element: "func:NULLIF", Name: "NULLIF/binaries-are-equal-with-zero-bytes-after-the-shorter", SQL: "SELECT NULLIF(0x10, 0x1000)", Check: checks(wantBinary("varbinary", 1), hexCol("NULL"))},
	{Element: "func:ISNULL", Name: "ISNULL/a-binary-takes-the-type-of-the-first-argument", SQL: "SELECT ISNULL(CAST(NULL AS varbinary(1)), 0x2000)", Check: checks(wantBinary("varbinary", 1), hexCol("0x20"))},
	{Element: "func:ABS", Name: "ABS/a-binary-is-206", SQL: "SELECT ABS(0x10)", WantError: "Operand type clash: varbinary is incompatible with float"},
	{Element: "func:COALESCE", Name: "COALESCE/a-binary-beside-a-text-is-the-text", SQL: "SELECT COALESCE(0x41, 'abcdef')", Check: checks(wantText(false, -2), firstCol("A"))},
	{Element: "func:COALESCE", Name: "COALESCE/a-NULL-binary-beside-a-text-is-the-text", SQL: "SELECT COALESCE(CAST(NULL AS varbinary(4)), 'abcdef')", Check: checks(wantText(false, -2), firstCol("abcdef"))},
	{Element: "func:COALESCE", Name: "COALESCE/a-binary-longer-than-the-text-gives-its-length", SQL: "SELECT COALESCE(0x4142434445, 'ab')", Check: checks(wantText(false, -2), firstCol("ABCDE"))},
	{Element: "func:COALESCE", Name: "COALESCE/a-binary-beside-an-nvarchar-is-an-nvarchar", SQL: "SELECT COALESCE(0x41, N'abcdef')", Check: checks(wantText(true, -2), firstCol("A"))},
	{Element: "func:COALESCE", Name: "COALESCE/a-binary-read-as-an-nvarchar-is-two-bytes-a-character", SQL: "SELECT COALESCE(0x41424344, N'a')", Check: checks(wantText(true, -2), firstCol("\u4241\u4443"))},
	{Element: "func:COALESCE", Name: "COALESCE/a-varbinary-max-beside-a-text-is-a-varchar-max", SQL: "SELECT COALESCE(CAST(NULL AS varbinary(max)), 'ab')", Check: checks(wantText(false, -1), firstCol("ab"))},
	{Element: "func:COALESCE", Name: "COALESCE/a-binary-past-127-is-its-character-in-the-code-page", SQL: "SELECT COALESCE(0x80, 'abcdef')", Check: firstCol("\u20ac")},
	{Element: "func:COALESCE", Name: "COALESCE/the-empty-binary-beside-a-text-is-the-empty-text", SQL: "SELECT COALESCE(0x, 'abcdef')", Check: checks(wantText(false, -2), firstCol(""))},
	{Element: "func:COALESCE", Name: "COALESCE/a-text-first-is-still-the-text", SQL: "SELECT COALESCE('abcdef', 0x41)", Check: checks(wantText(false, -2), firstCol("abcdef"))},
	{Element: "func:COALESCE", Name: "COALESCE/a-binary-beside-a-binary-is-still-a-binary", SQL: "SELECT COALESCE(0x41, 0x4243)", Check: checks(wantBinary("varbinary", 2), hexCol("0x41"))},
	{Element: "func:COALESCE", Name: "COALESCE/a-binary-beside-an-int-is-an-int", SQL: "SELECT COALESCE(0x41, 5)", Check: checks(wantType(types.Int32, ""), firstCol("65"))},
	{Element: "func:CHOOSE", Name: "CHOOSE/a-binary-beside-a-text-is-the-text", SQL: "SELECT CHOOSE(1, 0x41, 'abcdef')", Check: checks(wantText(false, -2), firstCol("A"))},
	{Element: "func:CHOOSE", Name: "CHOOSE/the-text-chosen-after-a-binary", SQL: "SELECT CHOOSE(2, 0x41, 'abcdef')", Check: checks(wantText(false, -2), firstCol("abcdef"))},
	{Name: "IIF/a-binary-beside-a-text-is-the-text", SQL: "SELECT IIF(1 = 1, 0x41, 'abcdef')", Check: checks(wantText(false, -2), firstCol("A"))},
	{Name: "case/a-binary-beside-a-text-is-the-text", SQL: "SELECT CASE WHEN 1 = 1 THEN 0x4142434445 ELSE 'ab' END", Check: checks(wantText(false, -2), firstCol("ABCDE"))},
	{Name: "case/a-text-chosen-beside-a-binary", SQL: "SELECT CASE WHEN 1 = 0 THEN 0x41 ELSE 'abcdef' END", Check: checks(wantText(false, -2), firstCol("abcdef"))},
}
