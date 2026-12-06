// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strconv"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/internal/culture"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/sqlvalue"
)

var parseTargets = map[string]bool{
	"INT": true, "SMALLINT": true, "TINYINT": true, "BIGINT": true, "DECIMAL": true, "NUMERIC": true, "FLOAT": true, "REAL": true,
	"MONEY": true, "SMALLMONEY": true, "DATE": true, "TIME": true, "DATETIME": true, "SMALLDATETIME": true, "DATETIME2": true, "DATETIMEOFFSET": true,
}

// parseTarget is error 10761 for a PARSE or TRY_PARSE to a type PARSE does not read, which SQL Server raises at compile.
func parseTarget(ve *tds.ValueExpr) error {
	if !ve.Parse || parseTargets[ve.Cast] {
		return nil
	}
	fn := "PARSE"
	if ve.Try {
		fn = "TRY_PARSE"
	}
	return &sqlError{10761, "Invalid data type " + strings.ToLower(ve.Cast) + " in function " + fn + "."}
}

// parseValue is PARSE and TRY_PARSE of v under the culture of its USING (en-US where it has none): only a text is read, a culture SQL Server has no data for is Msg 9818, a text that does not convert is Msg 9819 (NULL for TRY_PARSE), and any other value is Msg 8116.
func parseValue(idx map[string]int, row []any, ve *tds.ValueExpr, v any, env *Env) (any, error) {
	if v == nil && ve.Left.Kind == tds.ValLit {
		return nil, parseArgument("NULL", 1)
	}
	if _, ok := v.(string); !ok && v != nil {
		return nil, parseArgument(parseSource(ve.Left, ve, v, env), 1)
	}
	c, name := culture.Default(), ""
	if len(ve.Args) > 0 {
		cv, err := evalValue(idx, row, ve.Args[0], env)
		if err != nil {
			return nil, err
		}
		cs, isText := cv.(string)
		if cv != nil && !isText {
			return nil, parseArgument(parseSource(ve.Args[0], &tds.ValueExpr{Left: ve.Args[0]}, cv, env), 2)
		}
		if !isText {
			return nil, parseCulture("NULL")
		}
		found := false
		if c, found = culture.Lookup(cs); !found {
			return nil, parseCulture(cs)
		}
		name = cs
	}
	if v == nil {
		return nil, nil
	}
	s := v.(string)
	cp := *ve
	cp.Parse, cp.Try, cp.Args, cp.Left = false, true, nil, &tds.ValueExpr{Kind: tds.ValLit, Lit: s}
	if text, ok := parseText(ve, s, c); ok {
		cp.Left.Lit = text
		if out, _ := convertCall(idx, row, &cp, env); out != nil {
			return out, nil
		}
		if ve.Cast == "SMALLDATETIME" && ParsePastSmallDate(text) {
			return nil, errParseSmalldate
		}
	}
	if ve.Try {
		return nil, nil
	}
	target := strings.ToLower(ve.Cast)
	if target == "decimal" {
		target = "numeric"
	}
	return nil, &sqlError{9819, "Error converting string value '" + s + "' into data type " + target + " using culture '" + name + "'."}
}

// ParseSmalldateMessage is what SQL Server raises (error 6521) from PARSE and TRY_PARSE of a date outside a smalldatetime: its own cast of the .NET value, with the stack.
const ParseSmalldateMessage = "A .NET Framework error occurred during statement execution: \r\nSystem.InvalidCastException: Specified cast is not valid.\r\nSystem.InvalidCastException: \r\n   at System.Data.SqlServer.Internal.CXVariantBase.SqlDateTimeToSmallDate(SqlDateTime sdt)\r\n   at System.Data.SqlServer.Internal.SqlParseIntrinsicImpl.<>c.<ParseSmalldate>b__10_0(CXVariantBase* pxvar, String strParse, CultureInfo ci)\r\n."

var errParseSmalldate = &sqlError{6521, ParseSmalldateMessage}

// ParsePastSmallDate says the text a PARSE read for a smalldatetime is a date outside the type but inside a datetime's range (before 1753 SQL Server's own cast fails and PARSE is error 9819, TRY_PARSE NULL).
func ParsePastSmallDate(text string) bool {
	d, ok := sqlvalue.ParseDate(text, sqlvalue.NoStyle)
	return ok && d.Year() >= 1753 && pastDateRange(d, "SMALLDATETIME")
}

// ParseTarget says PARSE reads a text as the type (its base name in any case).
func ParseTarget(name string) bool { return parseTargets[strings.ToUpper(name)] }

// ParseReading is the text CAST reads for what s spells as the type target (upper case, its base name) under the culture c; false says PARSE does not read it.
func ParseReading(target, s string, c *culture.Culture) (string, bool) {
	return parseText(&tds.ValueExpr{Cast: target}, s, c)
}

func parseCulture(name string) error {
	return &sqlError{9818, "The culture parameter '" + name + "' provided in the function call is not supported."}
}

func parseArgument(name string, arg int) error {
	return &sqlError{8116, "Argument data type " + name + " is invalid for argument " + strconv.Itoa(arg) + " of parse function."}
}

// parseSource is the type name of a value that is no text, as error 8116 names it.
func parseSource(expr, ve *tds.ValueExpr, v any, env *Env) string {
	if _, ok := v.(time.Time); ok {
		src, _ := temporalType(expr, env)
		return src
	}
	if _, name := numberSource(ve, v, env); name != "" {
		return name
	}
	return "varbinary"
}
