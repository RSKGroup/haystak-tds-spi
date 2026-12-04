// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package textnum

import (
	"errors"
	"testing"
)

type numbered interface{ SQLNumber() int }

var cases = []struct {
	text, typ string
	want      float64
	num       int
	msg       string
}{
	{"a", "int", 0, 245, "Conversion failed when converting the varchar value 'a' to data type int."},
	{"a", "smallint", 0, 245, "Conversion failed when converting the varchar value 'a' to data type smallint."},
	{"a", "tinyint", 0, 245, "Conversion failed when converting the varchar value 'a' to data type tinyint."},
	{"a", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"a", "bit", 0, 245, "Conversion failed when converting the varchar value 'a' to data type bit."},
	{"a", "float", 0, 8114, "Error converting data type varchar to float."},
	{"", "int", 0, 0, ""},
	{"", "smallint", 0, 0, ""},
	{"", "tinyint", 0, 0, ""},
	{"", "bigint", 0, 0, ""},
	{"", "bit", 0, 0, ""},
	{"", "float", 0.0, 0, ""},
	{" ", "int", 0, 0, ""},
	{" ", "smallint", 0, 0, ""},
	{" ", "tinyint", 0, 0, ""},
	{" ", "bigint", 0, 0, ""},
	{" ", "bit", 0, 0, ""},
	{" ", "float", 0.0, 0, ""},
	{" 5 ", "int", 5, 0, ""},
	{" 5 ", "smallint", 5, 0, ""},
	{" 5 ", "tinyint", 5, 0, ""},
	{" 5 ", "bigint", 5, 0, ""},
	{" 5 ", "bit", 1, 0, ""},
	{" 5 ", "float", 5.0, 0, ""},
	{"5", "int", 5, 0, ""},
	{"5", "smallint", 5, 0, ""},
	{"5", "tinyint", 5, 0, ""},
	{"5", "bigint", 5, 0, ""},
	{"5", "bit", 1, 0, ""},
	{"5", "float", 5.0, 0, ""},
	{"-5", "int", -5, 0, ""},
	{"-5", "smallint", -5, 0, ""},
	{"-5", "tinyint", 0, 244, "The conversion of the varchar value '-5' overflowed an INT1 column. Use a larger integer column."},
	{"-5", "bigint", -5, 0, ""},
	{"-5", "bit", 1, 0, ""},
	{"-5", "float", -5.0, 0, ""},
	{"+5", "int", 5, 0, ""},
	{"+5", "smallint", 5, 0, ""},
	{"+5", "tinyint", 5, 0, ""},
	{"+5", "bigint", 5, 0, ""},
	{"+5", "bit", 1, 0, ""},
	{"+5", "float", 5.0, 0, ""},
	{"2.5", "int", 0, 245, "Conversion failed when converting the varchar value '2.5' to data type int."},
	{"2.5", "smallint", 0, 245, "Conversion failed when converting the varchar value '2.5' to data type smallint."},
	{"2.5", "tinyint", 0, 245, "Conversion failed when converting the varchar value '2.5' to data type tinyint."},
	{"2.5", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"2.5", "bit", 0, 245, "Conversion failed when converting the varchar value '2.5' to data type bit."},
	{"2.5", "float", 2.5, 0, ""},
	{"1e2", "int", 0, 245, "Conversion failed when converting the varchar value '1e2' to data type int."},
	{"1e2", "smallint", 0, 245, "Conversion failed when converting the varchar value '1e2' to data type smallint."},
	{"1e2", "tinyint", 0, 245, "Conversion failed when converting the varchar value '1e2' to data type tinyint."},
	{"1e2", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"1e2", "bit", 0, 245, "Conversion failed when converting the varchar value '1e2' to data type bit."},
	{"1e2", "float", 100.0, 0, ""},
	{"0x10", "int", 0, 245, "Conversion failed when converting the varchar value '0x10' to data type int."},
	{"0x10", "smallint", 0, 245, "Conversion failed when converting the varchar value '0x10' to data type smallint."},
	{"0x10", "tinyint", 0, 245, "Conversion failed when converting the varchar value '0x10' to data type tinyint."},
	{"0x10", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"0x10", "bit", 0, 245, "Conversion failed when converting the varchar value '0x10' to data type bit."},
	{"0x10", "float", 0, 8114, "Error converting data type varchar to float."},
	{"$5", "int", 0, 245, "Conversion failed when converting the varchar value '$5' to data type int."},
	{"$5", "smallint", 0, 245, "Conversion failed when converting the varchar value '$5' to data type smallint."},
	{"$5", "tinyint", 0, 245, "Conversion failed when converting the varchar value '$5' to data type tinyint."},
	{"$5", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"$5", "bit", 0, 245, "Conversion failed when converting the varchar value '$5' to data type bit."},
	{"$5", "float", 0, 8114, "Error converting data type varchar to float."},
	{"1,5", "int", 0, 245, "Conversion failed when converting the varchar value '1,5' to data type int."},
	{"1,5", "smallint", 0, 245, "Conversion failed when converting the varchar value '1,5' to data type smallint."},
	{"1,5", "tinyint", 0, 245, "Conversion failed when converting the varchar value '1,5' to data type tinyint."},
	{"1,5", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"1,5", "bit", 0, 245, "Conversion failed when converting the varchar value '1,5' to data type bit."},
	{"1,5", "float", 0, 8114, "Error converting data type varchar to float."},
	{"99999999999", "int", 0, 248, "The conversion of the varchar value '99999999999' overflowed an int column."},
	{"99999999999", "smallint", 0, 244, "The conversion of the varchar value '99999999999' overflowed an INT2 column. Use a larger integer column."},
	{"99999999999", "tinyint", 0, 244, "The conversion of the varchar value '99999999999' overflowed an INT1 column. Use a larger integer column."},
	{"99999999999", "bigint", 99999999999, 0, ""},
	{"99999999999", "bit", 1, 0, ""},
	{"99999999999", "float", 99999999999.0, 0, ""},
	{"-99999999999", "int", 0, 248, "The conversion of the varchar value '-99999999999' overflowed an int column."},
	{"-99999999999", "smallint", 0, 244, "The conversion of the varchar value '-99999999999' overflowed an INT2 column. Use a larger integer column."},
	{"-99999999999", "tinyint", 0, 244, "The conversion of the varchar value '-99999999999' overflowed an INT1 column. Use a larger integer column."},
	{"-99999999999", "bigint", -99999999999, 0, ""},
	{"-99999999999", "bit", 1, 0, ""},
	{"-99999999999", "float", -99999999999.0, 0, ""},
	{"99999999999999999999", "int", 0, 248, "The conversion of the varchar value '99999999999999999999' overflowed an int column."},
	{"99999999999999999999", "smallint", 0, 244, "The conversion of the varchar value '99999999999999999999' overflowed an INT2 column. Use a larger integer column."},
	{"99999999999999999999", "tinyint", 0, 244, "The conversion of the varchar value '99999999999999999999' overflowed an INT1 column. Use a larger integer column."},
	{"99999999999999999999", "bigint", 0, 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"99999999999999999999", "bit", 1, 0, ""},
	{"99999999999999999999", "float", 1e+20, 0, ""},
	{"300", "int", 300, 0, ""},
	{"300", "smallint", 300, 0, ""},
	{"300", "tinyint", 0, 244, "The conversion of the varchar value '300' overflowed an INT1 column. Use a larger integer column."},
	{"300", "bigint", 300, 0, ""},
	{"300", "bit", 1, 0, ""},
	{"300", "float", 300.0, 0, ""},
	{"-1", "int", -1, 0, ""},
	{"-1", "smallint", -1, 0, ""},
	{"-1", "tinyint", 0, 244, "The conversion of the varchar value '-1' overflowed an INT1 column. Use a larger integer column."},
	{"-1", "bigint", -1, 0, ""},
	{"-1", "bit", 1, 0, ""},
	{"-1", "float", -1.0, 0, ""},
	{"40000", "int", 40000, 0, ""},
	{"40000", "smallint", 0, 244, "The conversion of the varchar value '40000' overflowed an INT2 column. Use a larger integer column."},
	{"40000", "tinyint", 0, 244, "The conversion of the varchar value '40000' overflowed an INT1 column. Use a larger integer column."},
	{"40000", "bigint", 40000, 0, ""},
	{"40000", "bit", 1, 0, ""},
	{"40000", "float", 40000.0, 0, ""},
	{"true", "int", 0, 245, "Conversion failed when converting the varchar value 'true' to data type int."},
	{"true", "smallint", 0, 245, "Conversion failed when converting the varchar value 'true' to data type smallint."},
	{"true", "tinyint", 0, 245, "Conversion failed when converting the varchar value 'true' to data type tinyint."},
	{"true", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"true", "bit", 1, 0, ""},
	{"true", "float", 0, 8114, "Error converting data type varchar to float."},
	{"false", "int", 0, 245, "Conversion failed when converting the varchar value 'false' to data type int."},
	{"false", "smallint", 0, 245, "Conversion failed when converting the varchar value 'false' to data type smallint."},
	{"false", "tinyint", 0, 245, "Conversion failed when converting the varchar value 'false' to data type tinyint."},
	{"false", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"false", "bit", 0, 0, ""},
	{"false", "float", 0, 8114, "Error converting data type varchar to float."},
	{"TRUE", "int", 0, 245, "Conversion failed when converting the varchar value 'TRUE' to data type int."},
	{"TRUE", "smallint", 0, 245, "Conversion failed when converting the varchar value 'TRUE' to data type smallint."},
	{"TRUE", "tinyint", 0, 245, "Conversion failed when converting the varchar value 'TRUE' to data type tinyint."},
	{"TRUE", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"TRUE", "bit", 1, 0, ""},
	{"TRUE", "float", 0, 8114, "Error converting data type varchar to float."},
	{"5 5", "int", 0, 245, "Conversion failed when converting the varchar value '5 5' to data type int."},
	{"5 5", "smallint", 0, 245, "Conversion failed when converting the varchar value '5 5' to data type smallint."},
	{"5 5", "tinyint", 0, 245, "Conversion failed when converting the varchar value '5 5' to data type tinyint."},
	{"5 5", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"5 5", "bit", 0, 245, "Conversion failed when converting the varchar value '5 5' to data type bit."},
	{"5 5", "float", 0, 8114, "Error converting data type varchar to float."},
	{"2.5e0", "int", 0, 245, "Conversion failed when converting the varchar value '2.5e0' to data type int."},
	{"2.5e0", "smallint", 0, 245, "Conversion failed when converting the varchar value '2.5e0' to data type smallint."},
	{"2.5e0", "tinyint", 0, 245, "Conversion failed when converting the varchar value '2.5e0' to data type tinyint."},
	{"2.5e0", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"2.5e0", "bit", 0, 245, "Conversion failed when converting the varchar value '2.5e0' to data type bit."},
	{"2.5e0", "float", 2.5, 0, ""},
	{".5", "int", 0, 245, "Conversion failed when converting the varchar value '.5' to data type int."},
	{".5", "smallint", 0, 245, "Conversion failed when converting the varchar value '.5' to data type smallint."},
	{".5", "tinyint", 0, 245, "Conversion failed when converting the varchar value '.5' to data type tinyint."},
	{".5", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{".5", "bit", 0, 245, "Conversion failed when converting the varchar value '.5' to data type bit."},
	{".5", "float", 0.5, 0, ""},
	{"5.", "int", 0, 245, "Conversion failed when converting the varchar value '5.' to data type int."},
	{"5.", "smallint", 0, 245, "Conversion failed when converting the varchar value '5.' to data type smallint."},
	{"5.", "tinyint", 0, 245, "Conversion failed when converting the varchar value '5.' to data type tinyint."},
	{"5.", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"5.", "bit", 0, 245, "Conversion failed when converting the varchar value '5.' to data type bit."},
	{"5.", "float", 5.0, 0, ""},
	{"-", "int", 0, 0, ""},
	{"-", "smallint", 0, 0, ""},
	{"-", "tinyint", 0, 0, ""},
	{"-", "bigint", 0, 0, ""},
	{"-", "bit", 0, 0, ""},
	{"-", "float", 0, 8114, "Error converting data type varchar to float."},
	{"+", "int", 0, 0, ""},
	{"+", "smallint", 0, 0, ""},
	{"+", "tinyint", 0, 0, ""},
	{"+", "bigint", 0, 0, ""},
	{"+", "bit", 0, 0, ""},
	{"+", "float", 0, 8114, "Error converting data type varchar to float."},
	{"1e400", "int", 0, 245, "Conversion failed when converting the varchar value '1e400' to data type int."},
	{"1e400", "smallint", 0, 245, "Conversion failed when converting the varchar value '1e400' to data type smallint."},
	{"1e400", "tinyint", 0, 245, "Conversion failed when converting the varchar value '1e400' to data type tinyint."},
	{"1e400", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"1e400", "bit", 0, 245, "Conversion failed when converting the varchar value '1e400' to data type bit."},
	{"1e400", "float", 0, 8115, "Arithmetic overflow error converting expression to data type float."},
	{"12.7", "int", 0, 245, "Conversion failed when converting the varchar value '12.7' to data type int."},
	{"12.7", "smallint", 0, 245, "Conversion failed when converting the varchar value '12.7' to data type smallint."},
	{"12.7", "tinyint", 0, 245, "Conversion failed when converting the varchar value '12.7' to data type tinyint."},
	{"12.7", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"12.7", "bit", 0, 245, "Conversion failed when converting the varchar value '12.7' to data type bit."},
	{"12.7", "float", 12.7, 0, ""},
	{"  ", "int", 0, 0, ""},
	{"  ", "smallint", 0, 0, ""},
	{"  ", "tinyint", 0, 0, ""},
	{"  ", "bigint", 0, 0, ""},
	{"  ", "bit", 0, 0, ""},
	{"  ", "float", 0.0, 0, ""},
	{"--5", "int", 0, 245, "Conversion failed when converting the varchar value '--5' to data type int."},
	{"--5", "smallint", 0, 245, "Conversion failed when converting the varchar value '--5' to data type smallint."},
	{"--5", "tinyint", 0, 245, "Conversion failed when converting the varchar value '--5' to data type tinyint."},
	{"--5", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"--5", "bit", 0, 245, "Conversion failed when converting the varchar value '--5' to data type bit."},
	{"--5", "float", 0, 8114, "Error converting data type varchar to float."},
	{"1 2", "int", 0, 245, "Conversion failed when converting the varchar value '1 2' to data type int."},
	{"1 2", "smallint", 0, 245, "Conversion failed when converting the varchar value '1 2' to data type smallint."},
	{"1 2", "tinyint", 0, 245, "Conversion failed when converting the varchar value '1 2' to data type tinyint."},
	{"1 2", "bigint", 0, 8114, "Error converting data type varchar to bigint."},
	{"1 2", "bit", 0, 245, "Conversion failed when converting the varchar value '1 2' to data type bit."},
	{"1 2", "float", 0, 8114, "Error converting data type varchar to float."},
	{"1d2", "float", 100, 0, ""},
	{" 1e2 ", "float", 100, 0, ""},
	{"+.5", "float", 0.5, 0, ""},
	{"1.5E+2", "float", 150, 0, ""},
	{"e5", "float", 0, 8114, "Error converting data type varchar to float."},
	{"1e", "float", 0, 8114, "Error converting data type varchar to float."},
	{".", "float", 0, 8114, "Error converting data type varchar to float."},
	{"nan", "float", 0, 8114, "Error converting data type varchar to float."},
	{"inf", "float", 0, 8114, "Error converting data type varchar to float."},
	{"1e400", "float", 0, 8115, "Arithmetic overflow error converting expression to data type float."},
	{"9223372036854775808", "bigint", 0, 8115, "Arithmetic overflow error converting expression to data type bigint."},
	{"-9223372036854775808", "bigint", -9223372036854775808, 0, ""},
	{"2147483648", "int", 0, 248, "The conversion of the varchar value '2147483648' overflowed an int column."},
	{"-2147483648", "int", -2147483648, 0, ""},
	{"32768", "smallint", 0, 244, "The conversion of the varchar value '32768' overflowed an INT2 column. Use a larger integer column."},
	{"255", "tinyint", 255, 0, ""},
	{"256", "tinyint", 0, 244, "The conversion of the varchar value '256' overflowed an INT1 column. Use a larger integer column."},
	{"00012", "int", 12, 0, ""},
	{"-0", "int", 0, 0, ""},
	{"+-5", "int", 0, 245, "Conversion failed when converting the varchar value '+-5' to data type int."},
	{"5-", "int", 0, 245, "Conversion failed when converting the varchar value '5-' to data type int."},
	{" true ", "bit", 1, 0, ""},
	{"abc  ", "int", 0, 245, "Conversion failed when converting the varchar value 'abc  ' to data type int."},
}

func TestReadsATextAsTheTypeSQLServerDoes(t *testing.T) {
	for _, c := range cases {
		var got float64
		var err error
		if c.typ == "float" {
			got, err = Float(c.text, "float", false)
		} else {
			var n int64
			n, err = Whole(c.text, c.typ, false)
			got = float64(n)
		}
		if c.num == 0 {
			if err != nil || got != c.want {
				t.Errorf("%q as %s: got %v, %v; want %v", c.text, c.typ, got, err, c.want)
			}
			continue
		}
		var n numbered
		if !errors.As(err, &n) || n.SQLNumber() != c.num || err.Error() != c.msg {
			t.Errorf("%q as %s: got %v; want Msg %d %s", c.text, c.typ, err, c.num, c.msg)
		}
	}
}

func TestANationalTextNamesNvarchar(t *testing.T) {
	for _, c := range []struct {
		typ, msg string
		num      int
	}{
		{"int", "Conversion failed when converting the nvarchar value 'a' to data type int.", 245},
		{"bigint", "Error converting data type nvarchar to bigint.", 8114},
		{"float", "Error converting data type nvarchar to float.", 8114},
	} {
		var err error
		if c.typ == "float" {
			_, err = Float("a", "float", true)
		} else {
			_, err = Whole("a", c.typ, true)
		}
		var n numbered
		if !errors.As(err, &n) || n.SQLNumber() != c.num || err.Error() != c.msg {
			t.Errorf("N'a' as %s: got %v; want Msg %d %s", c.typ, err, c.num, c.msg)
		}
	}
	if _, err := Whole("99999999999", "int", true); err == nil || err.Error() != "The conversion of the nvarchar value '99999999999' overflowed an int column." {
		t.Errorf("N'99999999999' as int: got %v", err)
	}
}

func TestReadsATextAsARealOrADenormalAsSQLServerDoes(t *testing.T) {
	cases := []struct {
		text, typ string
		want      float64
		num       int
		msg       string
	}{
		{"1.5", "real", 1.5, 0, ""},
		{"", "real", 0, 0, ""},
		{" 1d2 ", "real", 100, 0, ""},
		{"abc", "real", 0, 8114, "Error converting data type varchar to real."},
		{"3.5e38", "real", 0, 8115, "Arithmetic overflow error converting expression to data type real."},
		{"-3.5e38", "real", 0, 8115, "Arithmetic overflow error converting expression to data type real."},
		{"3.40282357e38", "real", 0, 8115, "Arithmetic overflow error converting expression to data type real."},
		{"3.4028235e38", "real", float64(float32(3.4028235e38)), 0, ""},
		{"-3.4028235e38", "real", float64(float32(-3.4028235e38)), 0, ""},
		{"1e-50", "real", 0, 0, ""},
		{"7e-46", "real", 0, 0, ""},
		{"1e-40", "real", float64(float32(1e-40)), 0, ""},
		{"1e-45", "real", float64(float32(1e-45)), 0, ""},
		{"-1e-50", "real", 0, 0, ""},
		{"1.8e308", "float", 0, 8115, "Arithmetic overflow error converting expression to data type float."},
		{"-1.8e308", "float", 0, 8115, "Arithmetic overflow error converting expression to data type float."},
		{"1.7976931348623157e308", "float", 1.7976931348623157e308, 0, ""},
		{"1e-400", "float", 0, 0, ""},
		{"1e-310", "float", 0, 0, ""},
		{"4.9e-324", "float", 0, 0, ""},
		{"2.3e-308", "float", 2.3e-308, 0, ""},
		{"-2.3e-308", "float", -2.3e-308, 0, ""},
		{"2.2250738585072014e-308", "float", 2.2250738585072014e-308, 0, ""},
		{"2.2250738585072011e-308", "float", 0, 0, ""},
	}
	for _, c := range cases {
		got, err := Float(c.text, c.typ, false)
		if c.num == 0 {
			if err != nil || got != c.want {
				t.Errorf("%q as %s: got %v, %v; want %v", c.text, c.typ, got, err, c.want)
			}
			continue
		}
		var n numbered
		if !errors.As(err, &n) || n.SQLNumber() != c.num || err.Error() != c.msg {
			t.Errorf("%q as %s: got %v; want Msg %d %s", c.text, c.typ, err, c.num, c.msg)
		}
	}
	if _, err := Float("a", "real", true); err == nil || err.Error() != "Error converting data type nvarchar to real." {
		t.Errorf("N'a' as real: got %v", err)
	}
}
