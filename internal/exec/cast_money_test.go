// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"math"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

func TestAMoneyTextIsReadAsSQLServerReadsIt(t *testing.T) {
	for text, want := range map[string]string{
		"":                  "0",
		"  ":                "0",
		"-":                 "0",
		"$":                 "0",
		"$,":                "0",
		".":                 "0",
		",,":                "0",
		"+":                 "0",
		"12.5":              "125000",
		" 12.5 ":            "125000",
		"$12.5":             "125000",
		"1,234.5":           "12345000",
		".5":                "5000",
		"5.":                "50000",
		"-$5":               "-50000",
		"$-5":               "-50000",
		"+$5":               "50000",
		"$ - 5":             "-50000",
		"- 5":               "-50000",
		"-,5":               "-50000",
		"1,,2":              "120000",
		",1":                "10000",
		"1,23.4,5":          "1234500",
		"1.,5":              "15000",
		"12.34567":          "123457",
		"1.23455":           "12346",
		"-1.23455":          "-12346",
		"0.00005":           "1",
		"0.00004":           "0",
		"-0.00004":          "0",
		"0.000049999":       "0",
		"00012":             "120000",
		"1\t":               "10000",
		"1\n":               "10000",
		"1\f":               "10000",
		"1\v":               "10000",
		"1\r":               "10000",
		"1 ":                "10000",
		"123456789012345.5": "1234567890123455000",
		"1e2":               "bad",
		"abc":               "bad",
		"1.2.3":             "bad",
		"12 34":             "bad",
		"1 ,2":              "bad",
		"5$":                "bad",
		"$$5":               "bad",
		"--5":               "bad",
		"-$-5":              "bad",
		"+-5":               "bad",
		"- -5":              "bad",
		",$1":               "bad",
		"$,-5":              "bad",
		",-5":               "bad",
		"\t1":               "bad",
		"+\t5":              "bad",
		"(1)":               "bad",
		".5.":               "bad",
		"5..":               "bad",
		"0x10":              "bad",
	} {
		units, ok := moneyText(text)
		got := "bad"
		if ok {
			got = units.String()
		}
		if got != want {
			t.Errorf("%q is read as %s, want %s", text, got, want)
		}
	}
}

type moneyAmt struct {
	text string
	prec int
}

func TestACastToMoneyReadsItsValueAsSQLServerDoes(t *testing.T) {
	dec := func(s string, p, sc int) *tds.ValueExpr {
		d, _ := sqlvalue.DecimalOf(s, p, sc)
		return &tds.ValueExpr{Kind: tds.ValLit, Lit: d}
	}
	flt := func(f float64) *tds.ValueExpr { return &tds.ValueExpr{Kind: tds.ValLit, Lit: f} }
	row := func(i int, v any) []any {
		r := make([]any, 6)
		r[i] = v
		return r
	}
	const (
		syn235 = "Cannot convert a char value to money. The char value has incorrect syntax."
		syn293 = "Cannot convert char value to smallmoney. The char value has incorrect syntax."
		ovf294 = "The conversion from char data type to smallmoney data type resulted in a smallmoney overflow error."
	)
	cases := []struct {
		name    string
		target  string
		left    *tds.ValueExpr
		row     []any
		want    any
		errNum  int
		errText string
	}{
		{"a text", "MONEY", colOf("t"), row(0, "$1,234.56785"), moneyAmt{"1234.5679", 19}, 0, ""},
		{"a negative text", "MONEY", colOf("t"), row(0, "-$0.5"), moneyAmt{"-0.5000", 19}, 0, ""},
		{"an empty text", "MONEY", colOf("t"), row(0, ""), moneyAmt{"0.0000", 19}, 0, ""},
		{"a text that is no amount", "MONEY", colOf("t"), row(0, "abc"), nil, 235, syn235},
		{"an nvarchar that is no amount", "MONEY", colOf("n"), row(1, "abc"), nil, 235, syn235},
		{"a text that is no smallmoney amount", "SMALLMONEY", colOf("t"), row(0, "abc"), nil, 293, syn293},
		{"a text past a money", "MONEY", colOf("t"), row(0, "922337203685477.5808"), nil, 8115, "Arithmetic overflow error converting expression to data type money."},
		{"a text under a money", "MONEY", colOf("t"), row(0, "-922337203685477.5809"), nil, 8115, "Arithmetic overflow error converting expression to data type money."},
		{"a text that rounds past a money", "MONEY", colOf("t"), row(0, "922337203685477.58075"), nil, 8115, "Arithmetic overflow error converting expression to data type money."},
		{"a text past a smallmoney", "SMALLMONEY", colOf("t"), row(0, "214748.3648"), nil, 294, ovf294},
		{"a text under a smallmoney", "SMALLMONEY", colOf("t"), row(0, "-214748.3649"), nil, 294, ovf294},
		{"a text at the smallmoney maximum", "SMALLMONEY", colOf("t"), row(0, "214748.3647"), moneyAmt{"214748.3647", 10}, 0, ""},
		{"a text at the smallmoney minimum", "SMALLMONEY", colOf("t"), row(0, "-214748.3648"), moneyAmt{"-214748.3648", 10}, 0, ""},
		{"a text that rounds to the smallmoney minimum", "SMALLMONEY", colOf("t"), row(0, "-214748.36484"), moneyAmt{"-214748.3648", 10}, 0, ""},
		{"a text that rounds past the smallmoney maximum", "SMALLMONEY", colOf("t"), row(0, "214748.36475"), nil, 294, ovf294},
		{"an int", "MONEY", colOf("i"), row(3, int64(7)), moneyAmt{"7.0000", 19}, 0, ""},
		{"a Go int", "MONEY", colOf("i"), row(3, 7), moneyAmt{"7.0000", 19}, 0, ""},
		{"an int at the smallmoney limit", "SMALLMONEY", colOf("i"), row(3, int64(214748)), moneyAmt{"214748.0000", 10}, 0, ""},
		{"an int under the smallmoney limit", "SMALLMONEY", colOf("i"), row(3, int64(-214748)), moneyAmt{"-214748.0000", 10}, 0, ""},
		{"an int past a smallmoney", "SMALLMONEY", colOf("i"), row(3, int64(214749)), nil, 220, "Arithmetic overflow error for data type smallmoney, value = 214749."},
		{"an int under a smallmoney", "SMALLMONEY", colOf("i"), row(3, int64(-214749)), nil, 220, "Arithmetic overflow error for data type smallmoney, value = -214749."},
		{"a bigint past a smallmoney", "SMALLMONEY", colOf("g"), row(4, int64(300000)), nil, 8115, "Arithmetic overflow error converting expression to data type smallmoney."},
		{"a bigint at the money limit", "MONEY", colOf("g"), row(4, int64(922337203685477)), moneyAmt{"922337203685477.0000", 19}, 0, ""},
		{"a bigint past a money", "MONEY", colOf("g"), row(4, int64(922337203685478)), nil, 8115, "Arithmetic overflow error converting expression to data type money."},
		{"a bigint under a money", "MONEY", colOf("g"), row(4, int64(-922337203685478)), nil, 8115, "Arithmetic overflow error converting expression to data type money."},
		{"a bit", "MONEY", &tds.ValueExpr{Kind: tds.ValLit, Lit: true}, nil, moneyAmt{"1.0000", 19}, 0, ""},
		{"a false bit", "SMALLMONEY", &tds.ValueExpr{Kind: tds.ValLit, Lit: false}, nil, moneyAmt{"0.0000", 10}, 0, ""},
		{"a decimal is rounded to 4 decimals", "MONEY", dec("1.23455", 10, 5), nil, moneyAmt{"1.2346", 19}, 0, ""},
		{"a negative decimal is rounded away from zero", "MONEY", dec("-1.23455", 10, 5), nil, moneyAmt{"-1.2346", 19}, 0, ""},
		{"a decimal past a smallmoney", "SMALLMONEY", dec("300000.5", 10, 1), nil, nil, 8115, "Arithmetic overflow error converting numeric to data type smallmoney."},
		{"a decimal past a money", "MONEY", dec("922337203685477.5808", 20, 4), nil, nil, 8115, "Arithmetic overflow error converting numeric to data type money."},
		{"a float is rounded to 4 decimals", "MONEY", flt(1.23456), nil, moneyAmt{"1.2346", 19}, 0, ""},
		{"a float is rounded by its binary value up", "MONEY", flt(1.00005), nil, moneyAmt{"1.0001", 19}, 0, ""},
		{"a float is rounded by its binary value down", "MONEY", flt(2.00005), nil, moneyAmt{"2.0000", 19}, 0, ""},
		{"a negative float is rounded away from zero", "MONEY", flt(-0.00005), nil, moneyAmt{"-0.0001", 19}, 0, ""},
		{"a float that rounds to nothing", "MONEY", flt(0.00004), nil, moneyAmt{"0.0000", 19}, 0, ""},
		{"a float past a smallmoney", "SMALLMONEY", flt(300000), nil, nil, 232, "Arithmetic overflow error for type smallmoney, value = 300000.000000."},
		{"a float past a money", "MONEY", flt(1e20), nil, nil, 232, "Arithmetic overflow error for type money, value = 100000000000000000000.000000."},
		{"a float that rounds past a money", "MONEY", flt(922337203685477.58075), nil, nil, 232, "Arithmetic overflow error for type money, value = 922337203685477.620000."},
		{"a float at the money limit", "MONEY", flt(922337203685477.5), nil, moneyAmt{"922337203685477.5000", 19}, 0, ""},
		{"an infinity", "MONEY", flt(math.Inf(1)), nil, nil, 232, "Arithmetic overflow error for type money, value = +Inf."},
		{"a real is read as a real", "MONEY", castOf("REAL", flt(1.23455)), nil, moneyAmt{"1.2345", 19}, 0, ""},
		{"a money past a smallmoney", "SMALLMONEY", castOf("MONEY", flt(300000)), nil, nil, 237, "There is insufficient result space to convert a money value to smallmoney."},
		{"a money in a smallmoney", "SMALLMONEY", castOf("MONEY", flt(5)), nil, moneyAmt{"5.0000", 10}, 0, ""},
		{"a date", "MONEY", dateOf("DATE", textLit("2026-03-06")), nil, nil, 529, "Explicit conversion from data type date to money is not allowed."},
		{"a time", "SMALLMONEY", dateOf("TIME", textLit("12:00")), nil, nil, 529, "Explicit conversion from data type time to smallmoney is not allowed."},
		{"a datetime2", "MONEY", dateOf("DATETIME2", textLit("2026-03-06")), nil, nil, 529, "Explicit conversion from data type datetime2 to money is not allowed."},
	}
	for _, c := range cases {
		ve := castOf(c.target, c.left)
		got, err := castRun(ve, c.row)
		if c.errNum != 0 {
			if err == nil || sqlNumber(err) != c.errNum || err.Error() != c.errText {
				t.Errorf("%s: got %#v, %v; want Msg %d %s", c.name, got, err, c.errNum, c.errText)
			}
			ve.Try = true
			got, err = castRun(ve, c.row)
			if c.errNum == 529 {
				if sqlNumber(err) != 529 {
					t.Errorf("%s: a TRY_CAST is %#v, %v; want Msg 529 still", c.name, got, err)
				}
			} else if err != nil || got != nil {
				t.Errorf("%s: a TRY_CAST is %#v, %v; want NULL", c.name, got, err)
			}
			continue
		}
		if w, isMoney := c.want.(moneyAmt); isMoney {
			if d, isDec := got.(sqlvalue.Decimal); err != nil || !isDec || d.String() != w.text || d.Precision() != w.prec || d.Scale() != 4 {
				t.Errorf("%s: got %#v, %v; want %s of precision %d", c.name, got, err, w.text, w.prec)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %#v, %v; want %#v", c.name, got, err, c.want)
		}
	}
}

func TestACastToMoneyIsTypedAsOne(t *testing.T) {
	for target, want := range map[string]string{"MONEY": "money", "SMALLMONEY": "smallmoney"} {
		if got := castEnv().typeOf(castOf(target, wholeLit(1))).Name; got != want {
			t.Errorf("CAST AS %s is typed %q, want %q", target, got, want)
		}
	}
}

func TestAMoneyIsNamedInError529(t *testing.T) {
	for target, name := range map[string]string{"MONEY": "money", "SMALLMONEY": "smallmoney"} {
		for _, to := range []string{"DATE", "UNIQUEIDENTIFIER"} {
			ve := castOf(to, castOf(target, wholeLit(5)))
			_, err := castRun(ve, nil)
			want := "Explicit conversion from data type " + name + " to " + map[string]string{"DATE": "date", "UNIQUEIDENTIFIER": "uniqueidentifier"}[to] + " is not allowed."
			if err == nil || err.Error() != want {
				t.Errorf("%s to %s: got %v, want %s", name, to, err, want)
			}
		}
	}
}

func TestADatetimeToMoneyIsNotError529(t *testing.T) {
	for _, src := range []string{"DATETIME", "SMALLDATETIME"} {
		if _, err := castRun(castOf("MONEY", dateOf(src, textLit("2026-03-06"))), nil); err != nil {
			t.Errorf("a %s to money raised %v", src, err)
		}
	}
}
