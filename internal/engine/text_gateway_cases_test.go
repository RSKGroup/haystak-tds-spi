// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/RSKGroup/haystak-tds-spi/examples/inmem"
	"github.com/RSKGroup/haystak-tds-spi/internal/engine"
)

// textOnlyHere are expressions of the string functions the report evaluator does not implement; each Want is the text SQL Server 2022 prints.
var textOnlyHere = []struct{ name, expr, want string }{
	{"text of NULL: ASCII(NULL)", "ASCII(CAST(NULL AS varchar(10)))", "NULL"},
	{"text of NULL: ASCII(untyped NULL)", "ASCII(NULL)", "NULL"},
	{"text of NULL: UNICODE(NULL)", "UNICODE(CAST(NULL AS varchar(10)))", "NULL"},
	{"text of NULL: UNICODE(untyped NULL)", "UNICODE(NULL)", "NULL"},
	{"text of NULL: SOUNDEX(NULL)", "SOUNDEX(CAST(NULL AS varchar(10)))", "NULL"},
	{"text of NULL: SOUNDEX(untyped NULL)", "SOUNDEX(NULL)", "NULL"},
	{"text of NULL: QUOTENAME(NULL)", "QUOTENAME(CAST(NULL AS varchar(10)))", "NULL"},
	{"text of NULL: QUOTENAME(untyped NULL)", "QUOTENAME(NULL)", "NULL"},
	{"text of NULL: CONCAT_WS NULL operand", "CONCAT_WS(',', 'a', CAST(NULL AS varchar(10)), 'b')", "a,b"},
	{"text of NULL: CONCAT_WS NULL separator", "CONCAT_WS(CAST(NULL AS varchar(10)), 'a', 'b')", "ab"},
	{"text of NULL: CONCAT_WS all NULL operands", "CONCAT_WS(',', CAST(NULL AS varchar(10)), CAST(NULL AS varchar(10)))", ""},
	{"text of NULL: REPLICATE NULL text", "REPLICATE(CAST(NULL AS varchar(10)), 2)", "NULL"},
	{"text of NULL: REPLICATE NULL count", "REPLICATE('a', NULL)", "NULL"},
	{"text of NULL: REPLICATE of a value", "REPLICATE('ab', 3)", "ababab"},
	{"text of NULL: STUFF NULL text", "STUFF(CAST(NULL AS varchar(10)), 1, 1, 'x')", "NULL"},
	{"text of NULL: STUFF NULL start", "STUFF('abc', NULL, 1, 'x')", "NULL"},
	{"text of NULL: STUFF NULL length", "STUFF('abc', 1, NULL, 'x')", "NULL"},
	{"text of NULL: STUFF NULL insert", "STUFF('abc', 1, 1, CAST(NULL AS varchar(10)))", "bc"},
	{"text of NULL: STUFF of a value", "STUFF('abcdef', 2, 3, 'XY')", "aXYef"},
	{"text of NULL: SPACE NULL", "SPACE(NULL)", "NULL"},
	{"text of NULL: SPACE of a value", "'[' + SPACE(3) + ']'", "[   ]"},
	{"text of NULL: NCHAR NULL", "NCHAR(NULL)", "NULL"},
	{"text of NULL: PATINDEX NULL pattern", "PATINDEX(CAST(NULL AS varchar(10)), 'abc')", "NULL"},
	{"text of NULL: PATINDEX NULL text", "PATINDEX('%b%', CAST(NULL AS varchar(10)))", "NULL"},
	{"text of NULL: TRANSLATE NULL text", "TRANSLATE(CAST(NULL AS varchar(10)), 'a', 'b')", "NULL"},
	{"text of NULL: TRANSLATE NULL from", "TRANSLATE('abc', CAST(NULL AS varchar(10)), 'b')", "NULL"},
	{"text of NULL: TRANSLATE NULL to", "TRANSLATE('abc', 'a', CAST(NULL AS varchar(10)))", "NULL"},
	{"text of NULL: STRING_ESCAPE NULL text", "STRING_ESCAPE(CAST(NULL AS varchar(10)), 'json')", "NULL"},
	{"text of NULL: DIFFERENCE NULL first", "DIFFERENCE(CAST(NULL AS varchar(10)), 'a')", "NULL"},
	{"text of NULL: DIFFERENCE NULL second", "DIFFERENCE('a', CAST(NULL AS varchar(10)))", "NULL"},
	{"text of NULL: DATALENGTH NULL", "DATALENGTH(CAST(NULL AS varchar(10)))", "NULL"},
	{"text of NULL: FORMAT NULL format", "FORMAT(12.5, CAST(NULL AS varchar(10)))", "12.5"},
	{"text arguments: REPLICATE of a number", "REPLICATE(12, 2)", "1212"},
	{"text arguments: REPLICATE zero times", "'[' + REPLICATE('a', 0) + ']'", "[]"},
	{"text arguments: REPLICATE a negative count", "REPLICATE('a', -1)", "NULL"},
	{"text arguments: SPACE a negative count", "SPACE(-1)", "NULL"},
	{"text arguments: SPACE zero", "'[' + SPACE(0) + ']'", "[]"},
	{"text arguments: STUFF of a number", "STUFF(12345, 2, 2, 99)", "19945"},
	{"text arguments: STUFF past the end", "STUFF('abc', 3, 5, 'x')", "abx"},
	{"text arguments: STUFF start past the end", "STUFF('abc', 4, 1, 'x')", "NULL"},
	{"text arguments: STUFF start zero", "STUFF('abc', 0, 1, 'x')", "NULL"},
	{"text arguments: STUFF a negative length", "STUFF('abc', 1, -1, 'x')", "NULL"},
	{"text arguments: SOUNDEX of a number", "SOUNDEX(123)", "0000"},
	{"text arguments: ASCII of a number", "ASCII(123)", "49"},
	{"text arguments: TRANSLATE of a number", "TRANSLATE(12345, '2', '9')", "19345"},
	{"text arguments: DIFFERENCE of numbers", "DIFFERENCE(123, 124)", "4"},
	{"text arguments: CONCAT_WS of numbers", "CONCAT_WS(',', 1, 2.50, 'x')", "1,2.50,x"},
	{"text arguments: CONCAT_WS of NULL after a number", "CONCAT_WS(',', 1, CAST(NULL AS varchar(10)), CAST(NULL AS varchar(10)))", "1"},
	{"text arguments: QUOTENAME default", "QUOTENAME('a]b')", "[a]]b]"},
	{"text arguments: QUOTENAME a bracket", "QUOTENAME('a]b', ']')", "[a]]b]"},
	{"text arguments: QUOTENAME a parenthesis", "QUOTENAME('abc', '(')", "(abc)"},
	{"text arguments: QUOTENAME a closing parenthesis", "QUOTENAME('a)b', ')')", "(a))b)"},
	{"text arguments: QUOTENAME an angle", "QUOTENAME('abc', '<')", "<abc>"},
	{"text arguments: QUOTENAME a brace", "QUOTENAME('abc', '{')", "{abc}"},
	{"text arguments: QUOTENAME a backtick", "QUOTENAME('a`b', '`')", "`a``b`"},
	{"text arguments: QUOTENAME a double quote", "QUOTENAME('a\"b', '\"')", "\"a\"\"b\""},
	{"text arguments: QUOTENAME a single quote", "QUOTENAME('a''b', '''')", "'a''b'"},
	{"text arguments: QUOTENAME another character", "QUOTENAME('abc', 'x')", "NULL"},
	{"text arguments: QUOTENAME an empty character", "QUOTENAME('abc', '')", "[abc]"},
	{"text arguments: QUOTENAME a NULL character", "QUOTENAME('abc', CAST(NULL AS varchar(10)))", "NULL"},
	{"text arguments: QUOTENAME of a number", "QUOTENAME(12)", "[12]"},
	{"text arguments: QUOTENAME 128 characters", "LEN(QUOTENAME(REPLICATE('a', 128)))", "130"},
	{"text arguments: QUOTENAME 129 characters", "QUOTENAME(REPLICATE('a', 129))", "NULL"},
	{"text arguments: PATINDEX of a text", "PATINDEX('%c%', 'abc')", "3"},
	{"soundex of ''", "SOUNDEX('')", "0000"},
	{"soundex of '1a'", "SOUNDEX('1a')", "0000"},
	{"soundex of 'a'", "SOUNDEX('a')", "A000"},
	{"soundex of '  '", "SOUNDEX('  ')", "0000"},
	{"soundex of 'Robert'", "SOUNDEX('Robert')", "R163"},
	{"soundex of 'Rupert'", "SOUNDEX('Rupert')", "R163"},
	{"soundex of ' r'", "SOUNDEX(' r')", "0000"},
	{"soundex of '1'", "SOUNDEX('1')", "0000"},
	{"soundex of 'Tymczak'", "SOUNDEX('Tymczak')", "T522"},
	{"soundex of 'Pfister'", "SOUNDEX('Pfister')", "P236"},
	{"soundex of 'Ashcraft'", "SOUNDEX('Ashcraft')", "A226"},
	{"soundex of 'Lee'", "SOUNDEX('Lee')", "L000"},
	{"soundex of 'Washington'", "SOUNDEX('Washington')", "W252"},
	{"soundex of 'Honeyman'", "SOUNDEX('Honeyman')", "H555"},
	{"difference of empty texts", "DIFFERENCE('', '')", "4"},
	{"difference of digits and a letter", "DIFFERENCE('123', 'a')", "3"},
	{"difference of Robert and Rupert", "DIFFERENCE('Robert', 'Rupert')", "4"},
	{"difference of Smith and Smythe", "DIFFERENCE('Smith', 'Smythe')", "4"},
	{"translate reads letters in either case", "TRANSLATE('abcABC', 'aB', 'xy')", "xycxyC"},
	{"translate takes the first of a repeated character", "TRANSLATE('abc', 'aa', 'xy')", "xbc"},
	{"translate matches a capital with a lower case letter", "TRANSLATE('Abc', 'a', 'x')", "xbc"},
	{"text of NULL: TRANSLATE NULL from and to", "TRANSLATE('abc', CAST(NULL AS varchar(10)), CAST(NULL AS varchar(10)))", "NULL"},
}

func TestStringFunctionsOfTheGatewayOnlyAnswerAsSQLServerDoes(t *testing.T) {
	for _, c := range textOnlyHere {
		t.Run(c.name, func(t *testing.T) {
			got := ""
			rs, err := engine.Query(context.Background(), inmem.New(), "SELECT "+c.expr)
			if err != nil {
				got = "ERROR " + err.Error()
			} else if rows := collect(t, rs); len(rows) != 1 || len(rows[0]) != 1 {
				got = fmt.Sprintf("ROWS %v", rows)
			} else {
				got = printed(rows[0][0])
			}
			if got != c.want {
				t.Errorf("%s\n got %q\nwant %q", c.expr, got, c.want)
			}
		})
	}
}
