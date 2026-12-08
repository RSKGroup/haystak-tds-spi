// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package control

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

func numText(e *ctrlError) string { return fmt.Sprintf("%d %s", e.SQLNumber(), e.Error()) }

func num(n int64) raiseArg   { return raiseArg{kind: argInt, n: n} }
func small(n int64) raiseArg { return raiseArg{kind: argInt, small: true, n: n} }
func big(n int64) raiseArg   { return raiseArg{kind: argBig, n: n} }
func text(s string) raiseArg { return raiseArg{kind: argText, s: s} }
func bin(n int64) raiseArg   { return raiseArg{kind: argBinary, n: n} }
func null() raiseArg         { return raiseArg{null: true} }

// RAISERROR puts its arguments in the message as SQL Server's formatter does; each answer is SQL Server 2022's (1580).
func TestTheFormatOfAMessage(t *testing.T) {
	for _, c := range []struct {
		msg  string
		args []raiseArg
		want string
	}{
		{"plain", nil, "plain"},
		{"d %d", []raiseArg{num(5)}, "d 5"},
		{"i %i", []raiseArg{num(-5)}, "i -5"},
		{"s %s", []raiseArg{text("abc")}, "s abc"},
		{"u %u", []raiseArg{num(5)}, "u 5"},
		{"u neg %u", []raiseArg{num(-1)}, "u neg 4294967295"},
		{"x %x X %X", []raiseArg{num(255), num(255)}, "x ff X FF"},
		{"o %o", []raiseArg{num(8)}, "o 10"},
		{"%x %o", []raiseArg{num(-1), num(-1)}, "ffffffff 37777777777"},
		{"pct %% done", nil, "pct % done"},
		{"%d%%", []raiseArg{num(50)}, "50%"},
		{"w [%5d] [%-5d] [%05d]", []raiseArg{num(42), num(42), num(42)}, "w [   42] [42   ] [00042]"},
		{"[%+d] [% d]", []raiseArg{num(42), num(42)}, "[+42] [ 42]"},
		{"% d", []raiseArg{num(-3)}, "-3"},
		{"[%#x] [%#o] [%#X]", []raiseArg{num(255), num(8), num(255)}, "[0xff] [010] [0XFF]"},
		{"%#o|%#x|", []raiseArg{num(0), num(0)}, "0|0|"},
		{"[%10s] [%-10s]", []raiseArg{text("ab"), text("ab")}, "[        ab] [ab        ]"},
		{"[%.2s]", []raiseArg{text("abcdef")}, "[ab]"},
		{"%5.2s|", []raiseArg{text("abcdef")}, "   ab|"},
		{"[%*d]", []raiseArg{num(6), num(42)}, "[    42]"},
		{"%*d|", []raiseArg{num(-5), num(3)}, "3|"},
		{"%.*d|", []raiseArg{num(4), num(3)}, "0003|"},
		{"%*.*s|", []raiseArg{num(6), num(2), text("abcdef")}, "    ab|"},
		{"[%.3d]", []raiseArg{num(7)}, "[007]"},
		{"%.0d|", []raiseArg{num(0)}, "|"},
		{"%5.3d|%-8.4d|", []raiseArg{num(7), num(7)}, "  007|0007    |"},
		{"%010d", []raiseArg{num(-3)}, "-000000003"},
		{"%+5d|%-+5d|", []raiseArg{num(3), num(3)}, "   +3|+3   |"},
		{"%05s|", []raiseArg{text("abc")}, "00abc|"},
		{"%+u|", []raiseArg{num(5)}, "5|"},
		{"%1d", []raiseArg{num(5)}, "5"},
		{"%lx %lo %lu %li", []raiseArg{num(255), num(8), num(5), num(6)}, "ff 10 5 6"},
		{"%ls", []raiseArg{text("u")}, "u"},
		{"%d", []raiseArg{bin(31)}, "31"},
		{"%d", []raiseArg{num(-2147483648)}, "-2147483648"},
		{"%I64d", []raiseArg{big(5)}, "5"},
		{"%hd", []raiseArg{small(5)}, "5"},
		{"%s %d", []raiseArg{null(), null()}, "(null) (null)"},
		{"too few %s %d", []raiseArg{text("a")}, "too few a (null)"},
		{"%s %s %s", []raiseArg{text("a"), text("b")}, "a b (null)"},
		{"too many", []raiseArg{text("a")}, "too many"},
		{"50% off", nil, "50(null)ff"},
		{"a%sb", []raiseArg{text("é")}, "aéb"},
		{"%hx|%hu|%ho", []raiseArg{small(255), small(255), small(255)}, "ff|255|377"},
		{"%I64x|%I64u|%I64o", []raiseArg{big(255), big(255), big(255)}, "ff|255|377"},
		{"%d|%u", []raiseArg{bin(4294967295), bin(4294967295)}, "-1|4294967295"},
		{"%d|%u", []raiseArg{bin(65535), bin(65535)}, "65535|65535"},
		{"%x|%X", []raiseArg{num(-255), num(-255)}, "ffffff01|FFFFFF01"},
		{"%05.3d|", []raiseArg{num(7)}, "  007|"},
		{"%-05d|", []raiseArg{num(7)}, "7    |"},
		{"%-*d|", []raiseArg{num(4), num(5)}, "5   |"},
		{"%*d|", []raiseArg{num(4)}, "(null)|"},
		{"%5s|", []raiseArg{null()}, "(null)|"},
		{"%5d|", nil, "(null)|"},
		{"%d %d", []raiseArg{num(1)}, "1 (null)"},
		{"%d|%s", []raiseArg{num(1), text("a"), text("b"), text("c")}, "1|a"},
	} {
		got, err := formatMessage(c.msg, c.args)
		if err != nil || got != c.want {
			t.Errorf("%q: got %q, %v; want %q", c.msg, got, err, c.want)
		}
	}
}

// A format SQL Server refuses is Msg 2787 with the text from the conversion on, and an argument of another type is Msg 2786 with its place (1580).
func TestTheFormatOfAMessageThatSQLServerRefuses(t *testing.T) {
	for _, c := range []struct {
		msg  string
		args []raiseArg
		want string
	}{
		{"bad %y", []raiseArg{num(1)}, "2787 Invalid format specification: '%y'."},
		{"bad %y more text %d", []raiseArg{num(1)}, "2787 Invalid format specification: '%y more text %d'."},
		{"%d %y", []raiseArg{num(1)}, "2787 Invalid format specification: '%y'."},
		{"trail %", nil, "2787 Invalid format specification: '%'."},
		{"%5%", nil, "2787 Invalid format specification: '%5%'."},
		{"%-%", nil, "2787 Invalid format specification: '%-%'."},
		{"%.s|", []raiseArg{text("abc")}, "2787 Invalid format specification: '%.s|'."},
		{"%  d", []raiseArg{num(5)}, "2787 Invalid format specification: '%  d'."},
		{"%--5d|", []raiseArg{num(5)}, "2787 Invalid format specification: '%--5d|'."},
		{"%ls %hs", []raiseArg{text("a"), text("b")}, "2787 Invalid format specification: '%hs'."},
		{"%c", []raiseArg{num(65)}, "2787 Invalid format specification: '%c'."},
		{"%1!d!", []raiseArg{num(5)}, "2787 Invalid format specification: '%1!d!'."},
		{"%d", []raiseArg{text("x")}, "2786 The data type of substitution parameter 1 does not match the expected type of the format specification."},
		{"%s", []raiseArg{num(12)}, "2786 The data type of substitution parameter 1 does not match the expected type of the format specification."},
		{"%d", []raiseArg{big(5)}, "2786 The data type of substitution parameter 1 does not match the expected type of the format specification."},
		{"%d", []raiseArg{{kind: argNumber}}, "2786 The data type of substitution parameter 1 does not match the expected type of the format specification."},
		{"%hd", []raiseArg{num(5)}, "2786 The data type of substitution parameter 1 does not match the expected type of the format specification."},
		{"%I64d", []raiseArg{num(5)}, "2786 The data type of substitution parameter 1 does not match the expected type of the format specification."},
		{"%s %d", []raiseArg{num(1), text("a")}, "2786 The data type of substitution parameter 1 does not match the expected type of the format specification."},
		{"%s %d", []raiseArg{text("a"), text("b")}, "2786 The data type of substitution parameter 2 does not match the expected type of the format specification."},
		{"%*d", []raiseArg{text("a"), num(5)}, "2786 The data type of substitution parameter 1 does not match the expected type of the format specification."},
		{"%*d|", []raiseArg{null(), num(3)}, "2786 The data type of substitution parameter 1 does not match the expected type of the format specification."},
		{"%.*d|", []raiseArg{text("a"), num(3)}, "2786 The data type of substitution parameter 1 does not match the expected type of the format specification."},
		{"%I64s", []raiseArg{text("a")}, "2787 Invalid format specification: '%I64s'."},
	} {
		_, err := formatMessage(c.msg, c.args)
		var ce *ctrlError
		if !errors.As(err, &ce) {
			t.Errorf("%q: no error, want %s", c.msg, c.want)
			continue
		}
		if got := numText(ce); got != c.want {
			t.Errorf("%q: got %s; want %s", c.msg, got, c.want)
		}
		if !ce.Raised() || ce.SQLClass() != 16 || ce.SQLState() != 1 {
			t.Errorf("%q: raised %v class %d state %d, want a raised error of class 16 and state 1", c.msg, ce.Raised(), ce.SQLClass(), ce.SQLState())
		}
	}
}

// An argument of a type RAISERROR does not take is Msg 2748 with its place in the statement, the message, severity and state counted (1580).
func TestAnArgumentOfATypeRaiserrorDoesNotTake(t *testing.T) {
	args := []raiseArg{num(1), declaredArg("decimal(5, 1)")}
	err := refusedArg(args)
	var ce *ctrlError
	if !errors.As(err, &ce) || numText(ce) != "2748 Cannot specify decimal(5,1) data type (parameter 5) as a substitution parameter." {
		t.Fatalf("got %v", err)
	}
	for typ, want := range map[string]string{
		"float": "float", "REAL": "real", "money": "money", "smallmoney": "smallmoney", "bit": "bit", "date": "date", "datetime": "datetime",
		"time": "time(7)", "time(3)": "time(3)", "datetime2": "datetime2(7)", "datetimeoffset(2)": "datetimeoffset(2)", "uniqueidentifier": "uniqueidentifier",
		"sql_variant": "sql_variant", "decimal": "decimal(18,0)", "decimal(7)": "decimal(7,0)", "dec(4,2)": "decimal(4,2)",
	} {
		if a := declaredArg(typ); a.kind != argRefused || a.name != want {
			t.Errorf("%s: kind %d name %q, want a refused %q", typ, a.kind, a.name, want)
		}
	}
	for typ, kind := range map[string]argKind{
		"tinyint": argInt, "smallint": argInt, "int": argInt, "bigint": argBig, "varbinary(4)": argBinary, "binary": argBinary,
		"varchar(10)": argText, "nvarchar(max)": argText, "char(5)": argText, "nchar": argText, "numeric(5,0)": argNumber, "sysname": argText,
	} {
		if a := declaredArg(typ); a.kind != kind {
			t.Errorf("%s: kind %d, want %d", typ, a.kind, kind)
		}
	}
	if refusedArg([]raiseArg{num(1), text("a"), null()}) != nil {
		t.Error("an int, a text and a NULL are taken")
	}
}

// A message of more than 2047 characters ends in three dots after the 2044th, an empty one is a space (1580).
func TestAMessageIsClippedAtTwoThousandAndFortySevenCharacters(t *testing.T) {
	for n, want := range map[int]int{0: 0, 2046: 2046, 2047: 2047, 2048: 2047, 5000: 2047} {
		if got := clipMessage(strings.Repeat("x", n)); len([]rune(got)) != want {
			t.Errorf("%d characters: %d, want %d", n, len([]rune(got)), want)
		}
	}
	if got := clipMessage(strings.Repeat("é", 2048)); got != strings.Repeat("é", 2044)+"..." {
		t.Errorf("2048 national characters: %.20q", got)
	}
	if blankIfEmpty("") != " " || blankIfEmpty("a") != "a" {
		t.Error("an empty message is a space and no other is changed")
	}
}

// The arguments are read as the statement renders its tokens, one space between two; RAISERROR takes its WITH options, which end the statement, and the next statement is its own with no semicolon (1580).
func TestRaiserrorReadsItsOptions(t *testing.T) {
	for _, c := range []struct {
		sql      string
		args     string
		setError bool
		next     string
	}{
		{"RAISERROR('x', 10, 1)", "'x' , 10 , 1", false, ""},
		{"RAISERROR('x', 10, 1) WITH NOWAIT", "'x' , 10 , 1", false, ""},
		{"RAISERROR('x', 10, 1) WITH NOWAIT, SETERROR; PRINT 'a'", "'x' , 10 , 1", true, "PRINT"},
		{"RAISERROR('x', 10, 1) WITH LOG, NOWAIT, SETERROR PRINT 'a'", "'x' , 10 , 1", true, "PRINT"},
		{"RAISERROR('x', 10, 1) with seterror", "'x' , 10 , 1", true, ""},
		{"RAISERROR('a (b) %d', 10, 1, (1)) PRINT 'a'", "'a (b) %d' , 10 , 1 , ( 1 )", false, "PRINT"},
		{"RAISERROR ('x', 10, 1); PRINT 'a'", "'x' , 10 , 1", false, "PRINT"},
		{"RAISERROR('x', 10, 1) SELECT 1", "'x' , 10 , 1", false, "SELECT"},
		{"RAISERROR 50000 'old'", "50000 'old'", false, ""},
		{"RAISERROR('x', 10, 1", "'x' , 10 , 1", false, ""},
		{"RAISERROR()", "", false, ""},
	} {
		blk, err := parse(c.sql)
		if err != nil {
			t.Fatalf("%s: %v", c.sql, err)
		}
		r, ok := blk.Stmts[0].(*Raiserror)
		if !ok || r.Args != c.args || r.SetError != c.setError {
			t.Errorf("%s: %+v, want args %q and SETERROR %v", c.sql, blk.Stmts[0], c.args, c.setError)
			continue
		}
		want := 1
		if c.next != "" {
			want = 2
		}
		if len(blk.Stmts) != want {
			t.Errorf("%s: %d statements, want %d", c.sql, len(blk.Stmts), want)
		}
	}
}

// The type of an expression decides what RAISERROR makes of it as it does for a declared one (1580).
func TestTheTypeOfAnExpressionAsARaiserrorArgument(t *testing.T) {
	for _, c := range []struct {
		typ   types.Type
		kind  argKind
		small bool
		name  string
	}{
		{types.Type{Kind: types.Int8}, argInt, true, ""},
		{types.Type{Kind: types.Int16}, argInt, true, ""},
		{types.Type{Kind: types.Int32}, argInt, false, ""},
		{types.Type{Kind: types.Int64}, argBig, false, ""},
		{types.Type{Kind: types.String}, argText, false, ""},
		{types.Type{Kind: types.Bytes}, argBinary, false, ""},
		{types.Type{Kind: types.Bool}, argRefused, false, "bit"},
		{types.Type{Kind: types.UUID}, argRefused, false, "uniqueidentifier"},
		{types.Type{Kind: types.Float64}, argRefused, false, "float"},
		{types.Type{Kind: types.Float64, Name: "real"}, argRefused, false, "real"},
		{types.Type{Kind: types.Decimal, Precision: 5, Scale: 2}, argNumber, false, ""},
		{types.Type{Kind: types.Decimal, Name: "money"}, argRefused, false, "money"},
		{types.Type{Kind: types.Decimal, Name: "smallmoney"}, argRefused, false, "smallmoney"},
		{types.Type{Kind: types.Time, Name: "date"}, argRefused, false, "date"},
		{types.Type{Kind: types.Time, Name: "datetime"}, argRefused, false, "datetime"},
		{types.Type{Kind: types.Time, Name: "time", Scale: 3, ScaleDeclared: true}, argRefused, false, "time(3)"},
		{types.Type{Kind: types.Time, Name: "time"}, argRefused, false, "time(7)"},
		{types.Type{Kind: types.Time}, argRefused, false, "datetime2(7)"},
		{types.Type{Kind: types.Time, Name: "datetimeoffset", Scale: 0, ScaleDeclared: true}, argRefused, false, "datetimeoffset(0)"},
	} {
		if a := columnArg(c.typ); a.kind != c.kind || a.small != c.small || a.name != c.name {
			t.Errorf("%+v: kind %d small %v name %q, want %d %v %q", c.typ, a.kind, a.small, a.name, c.kind, c.small, c.name)
		}
	}
}
