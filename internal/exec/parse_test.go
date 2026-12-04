// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

func parseOf(target string, left *tds.ValueExpr, try bool) *tds.ValueExpr {
	ve := castOf(target, left)
	ve.Parse, ve.Try, ve.CastPrec, ve.CastScale = true, try, 10, 2
	return ve
}

var parsedValue = struct{ any bool }{true}

func TestAParseReadsATextAsDotNetDoes(t *testing.T) {
	row := func(i int, v any) []any {
		r := make([]any, 6)
		r[i] = v
		return r
	}
	badText := func(s, typ string) string {
		return "Error converting string value '" + s + "' into data type " + typ + " using culture ''."
	}
	cases := []struct {
		name    string
		target  string
		left    *tds.ValueExpr
		row     []any
		want    any
		errNum  int
		errText string
	}{
		{"a text", "INT", colOf("t"), row(0, " 12 "), int64(12), 0, ""},
		{"a text with a comma", "INT", colOf("t"), row(0, "1,234"), int64(1234), 0, ""},
		{"a text with doubled commas", "INT", colOf("t"), row(0, "1,,2"), int64(12), 0, ""},
		{"a text with a trailing comma", "INT", colOf("t"), row(0, "1,"), int64(1), 0, ""},
		{"a text with a trailing minus", "INT", colOf("t"), row(0, "5-"), int64(-5), 0, ""},
		{"a text with a trailing plus", "INT", colOf("t"), row(0, "5+"), int64(5), 0, ""},
		{"a text with a zero fraction", "INT", colOf("t"), row(0, "5.00"), int64(5), 0, ""},
		{"a text with a bare point", "INT", colOf("t"), row(0, "1."), int64(1), 0, ""},
		{"a text with a leading comma", "INT", colOf("t"), row(0, ",1"), nil, 9819, badText(",1", "int")},
		{"a text with a leading point", "INT", colOf("t"), row(0, ".5"), nil, 9819, badText(".5", "int")},
		{"a text with two signs", "INT", colOf("t"), row(0, "-5-"), nil, 9819, badText("-5-", "int")},
		{"a text with a fraction", "INT", colOf("t"), row(0, "12.5"), nil, 9819, badText("12.5", "int")},
		{"a text that is no number", "INT", colOf("t"), row(0, "abc"), nil, 9819, badText("abc", "int")},
		{"an empty text", "INT", colOf("t"), row(0, ""), nil, 9819, badText("", "int")},
		{"a space", "INT", colOf("t"), row(0, " "), nil, 9819, badText(" ", "int")},
		{"a text past an int", "INT", colOf("t"), row(0, "99999999999"), nil, 9819, badText("99999999999", "int")},
		{"a text past a tinyint", "TINYINT", colOf("t"), row(0, "300"), nil, 9819, badText("300", "tinyint")},
		{"an nvarchar that is no number", "SMALLINT", colOf("n"), row(1, "abc"), nil, 9819, badText("abc", "smallint")},
		{"a float with an exponent", "FLOAT", colOf("t"), row(0, "1e2"), float64(100), 0, ""},
		{"a float with a d exponent", "FLOAT", colOf("t"), row(0, "1d2"), nil, 9819, badText("1d2", "float")},
		{"a float with a comma", "FLOAT", colOf("t"), row(0, "1,234.5"), nil, 9819, badText("1,234.5", "float")},
		{"a decimal with commas", "DECIMAL", colOf("t"), row(0, "1,234.5"), parsedValue, 0, ""},
		{"a decimal with a leading point", "DECIMAL", colOf("t"), row(0, ".5"), parsedValue, 0, ""},
		{"a decimal with a trailing sign", "DECIMAL", colOf("t"), row(0, "5-"), parsedValue, 0, ""},
		{"a decimal with a trailing comma", "DECIMAL", colOf("t"), row(0, "5,"), parsedValue, 0, ""},
		{"a decimal with a leading comma", "DECIMAL", colOf("t"), row(0, ",5"), nil, 9819, badText(",5", "numeric")},
		{"a decimal with a point alone", "DECIMAL", colOf("t"), row(0, "."), nil, 9819, badText(".", "numeric")},
		{"a decimal with an exponent", "DECIMAL", colOf("t"), row(0, "1e2"), nil, 9819, badText("1e2", "numeric")},
		{"a numeric that is no number", "NUMERIC", colOf("t"), row(0, "abc"), nil, 9819, badText("abc", "numeric")},
		{"a money with a dollar sign", "MONEY", colOf("t"), row(0, "$1,234.5"), moneyAmt{"1234.5000", 19}, 0, ""},
		{"a money with an exponent", "MONEY", colOf("t"), row(0, "1e2"), nil, 9819, badText("1e2", "money")},
		{"a date in ISO form", "DATE", colOf("t"), row(0, "2026-03-06"), parsedValue, 0, ""},
		{"a date month first", "DATE", colOf("t"), row(0, "03/06/2026"), parsedValue, 0, ""},
		{"a date with a month name", "DATE", colOf("t"), row(0, "March 6, 2026"), parsedValue, 0, ""},
		{"a date day first past 12", "DATE", colOf("t"), row(0, "31/12/2026"), nil, 9819, badText("31/12/2026", "date")},
		{"an empty text to a date", "DATE", colOf("t"), row(0, ""), nil, 9819, badText("", "date")},
		{"a text that is no date", "DATETIME2", colOf("t"), row(0, "abc"), nil, 9819, badText("abc", "datetime2")},
		{"an int", "INT", colOf("i"), row(3, int64(5)), nil, 8116, "Argument data type int is invalid for argument 1 of parse function."},
		{"a bigint", "INT", colOf("g"), row(4, int64(5)), nil, 8116, "Argument data type bigint is invalid for argument 1 of parse function."},
		{"a bit", "INT", &tds.ValueExpr{Kind: tds.ValLit, Lit: true}, nil, nil, 8116, "Argument data type bit is invalid for argument 1 of parse function."},
		{"a float", "INT", &tds.ValueExpr{Kind: tds.ValLit, Lit: 5.5}, nil, nil, 8116, "Argument data type float is invalid for argument 1 of parse function."},
		{"a date", "INT", dateOf("DATE", textLit("2026-03-06")), nil, nil, 8116, "Argument data type date is invalid for argument 1 of parse function."},
		{"a binary", "INT", &tds.ValueExpr{Kind: tds.ValLit, Lit: []byte{1}}, nil, nil, 8116, "Argument data type varbinary is invalid for argument 1 of parse function."},
		{"a NULL literal", "INT", &tds.ValueExpr{Kind: tds.ValLit}, nil, nil, 8116, "Argument data type NULL is invalid for argument 1 of parse function."},
		{"a NULL text", "INT", colOf("t"), row(0, nil), nil, 0, ""},
	}
	for _, c := range cases {
		got, err := castRun(parseOf(c.target, c.left, false), c.row)
		if c.errNum != 0 {
			if err == nil || sqlNumber(err) != c.errNum || err.Error() != c.errText {
				t.Errorf("%s: got %#v, %v; want Msg %d %s", c.name, got, err, c.errNum, c.errText)
			}
			got, err = castRun(parseOf(c.target, c.left, true), c.row)
			if c.errNum == 8116 {
				if sqlNumber(err) != 8116 {
					t.Errorf("%s: a TRY_PARSE is %#v, %v; want Msg 8116 still", c.name, got, err)
				}
			} else if err != nil || got != nil {
				t.Errorf("%s: a TRY_PARSE is %#v, %v; want NULL", c.name, got, err)
			}
			continue
		}
		if c.want == parsedValue {
			if err != nil || got == nil {
				t.Errorf("%s: got %#v, %v; want a value", c.name, got, err)
			}
			continue
		}
		if w, isMoney := c.want.(moneyAmt); isMoney {
			if d, isDec := got.(sqlvalue.Decimal); err != nil || !isDec || d.String() != w.text || d.Precision() != w.prec {
				t.Errorf("%s: got %#v, %v; want %s of precision %d", c.name, got, err, w.text, w.prec)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %#v, %v; want %#v", c.name, got, err, c.want)
		}
	}
}

func TestAParseToATypeItDoesNotReadIs10761(t *testing.T) {
	for _, target := range []string{"BIT", "UNIQUEIDENTIFIER", "VARCHAR", "NVARCHAR", "CHAR"} {
		for try, fn := range map[bool]string{false: "PARSE", true: "TRY_PARSE"} {
			ve := parseOf(target, textLit("x"), try)
			err := parseTarget(ve)
			want := "Invalid data type " + map[string]string{"BIT": "bit", "UNIQUEIDENTIFIER": "uniqueidentifier", "VARCHAR": "varchar", "NVARCHAR": "nvarchar", "CHAR": "char"}[target] + " in function " + fn + "."
			if err == nil || sqlNumber(err) != 10761 || err.Error() != want {
				t.Errorf("%s %s: got %v, want Msg 10761 %s", fn, target, err, want)
			}
		}
	}
	for _, target := range []string{"INT", "DATE", "MONEY", "DATETIMEOFFSET", "NUMERIC"} {
		if err := parseTarget(parseOf(target, textLit("x"), false)); err != nil {
			t.Errorf("PARSE %s: %v", target, err)
		}
	}
	if err := parseTarget(castOf("BIT", textLit("x"))); err != nil {
		t.Errorf("a CAST AS BIT: %v", err)
	}
}
