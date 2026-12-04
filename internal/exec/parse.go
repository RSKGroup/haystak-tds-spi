// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"regexp"
	"strings"
	"time"

	"github.com/RSKGroup/haystak-tds-spi/tds"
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

// parseValue is PARSE and TRY_PARSE of v: only a text is read, a text that does not convert is Msg 9819 (NULL for TRY_PARSE), and any other value is Msg 8116.
func parseValue(idx map[string]int, row []any, ve *tds.ValueExpr, v any, env *Env) (any, error) {
	if v == nil {
		if ve.Left.Kind == tds.ValLit {
			return nil, parseArgument("NULL")
		}
		return nil, nil
	}
	s, ok := v.(string)
	if !ok {
		return nil, parseArgument(parseSource(ve, v, env))
	}
	cp := *ve
	cp.Parse, cp.Try, cp.Left = false, true, &tds.ValueExpr{Kind: tds.ValLit, Lit: s}
	if text, ok := parseNormal(ve.Cast, s); ok {
		cp.Left.Lit = text
		if out, _ := convertCall(idx, row, &cp, env); out != nil {
			return out, nil
		}
	}
	if ve.Try {
		return nil, nil
	}
	target := strings.ToLower(ve.Cast)
	if target == "decimal" {
		target = "numeric"
	}
	return nil, &sqlError{9819, "Error converting string value '" + s + "' into data type " + target + " using culture ''."}
}

func parseArgument(name string) error {
	return &sqlError{8116, "Argument data type " + name + " is invalid for argument 1 of parse function."}
}

// parseSource is the type name of a value that is no text, as error 8116 names it.
func parseSource(ve *tds.ValueExpr, v any, env *Env) string {
	if _, ok := v.(time.Time); ok {
		src, _ := temporalType(ve.Left, env)
		return src
	}
	if _, name := numberSource(ve, v, env); name != "" {
		return name
	}
	return "varbinary"
}

var (
	reParseSign    = regexp.MustCompile(`^([+-]?)(\d[\d,]*)(?:\.(\d*))?([+-]?)$`)
	reParseDecimal = regexp.MustCompile(`^([+-]?)(\d[\d,]*(?:\.\d*)?|\.\d+)([+-]?)$`)
)

// parseNormal is the text as the CAST grammar reads it where PARSE reads it as .NET does for the culture en-US: a whole number takes commas, a trailing sign and a point with only zeros after it, a decimal takes commas, and a float has no d exponent; false says PARSE does not read the text.
func parseNormal(target, s string) (string, bool) {
	t := strings.Trim(s, " ")
	if t == "" {
		return "", false
	}
	switch target {
	case "INT", "SMALLINT", "TINYINT", "BIGINT":
		m := reParseSign.FindStringSubmatch(t)
		if m == nil || strings.Trim(m[3], "0") != "" {
			return "", false
		}
		sign := m[1] + m[4]
		return sign + strings.ReplaceAll(m[2], ",", ""), true
	case "DECIMAL", "NUMERIC":
		m := reParseDecimal.FindStringSubmatch(t)
		if m == nil {
			return "", false
		}
		return m[1] + m[3] + strings.ReplaceAll(m[2], ",", ""), true
	case "FLOAT", "REAL":
		if strings.ContainsAny(t, "dD") {
			return "", false
		}
	}
	return t, true
}
