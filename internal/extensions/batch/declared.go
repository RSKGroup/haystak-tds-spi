// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package batch

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// TableColumns is the column list, parentheses included, of a declared table variable's type (TABLE (a int), the AS before it optional), and whether the type is a table.
func TableColumns(typ string) (string, bool) {
	t := strings.TrimSpace(typ)
	if len(t) > 2 && strings.EqualFold(t[:2], "AS") && (t[2] == ' ' || t[2] == '\t' || t[2] == '\n' || t[2] == '\r') {
		t = strings.TrimSpace(t[2:])
	}
	if len(t) < 5 || !strings.EqualFold(t[:5], "TABLE") {
		return "", false
	}
	cols := strings.TrimSpace(t[5:])
	if !strings.HasPrefix(cols, "(") {
		return "", false
	}
	return cols, true
}

// TableName is the temporary table that holds the rows of the table variable of a lowercased name for the life of the batch.
func TableName(name string) string { return "[#@" + name + "]" }

// DeclaredTextType makes a declared char/varchar/nchar/nvarchar length explicit: none means 1 for a variable, not CAST's 30.
func DeclaredTextType(typ string) (string, bool) {
	t := strings.TrimSpace(typ)
	word := strings.ToUpper(firstWord(strings.ReplaceAll(t, "(", " (")))
	switch word {
	case "CHAR", "VARCHAR", "NCHAR", "NVARCHAR":
	default:
		return "", false
	}
	if strings.Contains(t, "(") {
		return t, true
	}
	return word + "(1)", true
}

// fitDeclared fits a DECLARE/SET value to a declared text type: a literal is cut (char padded), anything else CAST; the value of a uniqueidentifier, a real, a bit, a decimal, a float, a money or a date or time is a CAST to it, so it is typed.
func fitDeclared(value, typ string) string {
	cast, ok := DeclaredTextType(typ)
	v := strings.TrimSpace(value)
	if strings.EqualFold(v, "NULL") {
		return typedNull(typ, cast, ok)
	}
	if v != "" && strings.EqualFold(firstWord(strings.ReplaceAll(strings.TrimSpace(typ), "(", " (")), "UNIQUEIDENTIFIER") {
		return "CAST((" + v + ") AS uniqueidentifier)"
	}
	if v != "" && strings.EqualFold(firstWord(strings.TrimSpace(typ)), "REAL") {
		return "CAST((" + v + ") AS real)"
	}
	if v != "" && declaredTyped(typ) {
		return "CAST((" + v + ") AS " + strings.TrimSpace(typ) + ")"
	}
	if !ok || v == "" {
		return grouped(v)
	}
	n, pad := declaredLength(cast)
	if s, prefix, isLit := unquote(v); isLit {
		return prefix + quote(fitText(s, n, pad, false))
	}
	if _, err := strconv.ParseFloat(v, 64); err == nil {
		return quote(fitText(v, n, pad, true))
	}
	return "CAST((" + v + ") AS " + cast + ")"
}

func declaredLength(cast string) (n int, pad bool) {
	upper := strings.ToUpper(cast)
	pad = strings.HasPrefix(upper, "CHAR") || strings.HasPrefix(upper, "NCHAR")
	open, close := strings.IndexByte(cast, '('), strings.IndexByte(cast, ')')
	if open < 0 || close < open {
		return -1, pad
	}
	inner := strings.TrimSpace(cast[open+1 : close])
	if strings.EqualFold(inner, "MAX") {
		return -1, pad
	}
	n, err := strconv.Atoi(inner)
	if err != nil {
		return -1, pad
	}
	return n, pad
}

// fitText cuts s to n characters (a number too wide becomes "*", as SQL Server writes it) and pads char types.
func fitText(s string, n int, pad, number bool) string {
	if n < 0 {
		return s
	}
	if utf8.RuneCountInString(s) > n {
		if number {
			s = "*"
		} else {
			s = string([]rune(s)[:n])
		}
	}
	if pad {
		if k := utf8.RuneCountInString(s); k < n {
			s += strings.Repeat(" ", n-k)
		}
	}
	return s
}

// unquote reads a '...' or N'...' literal; ok is false for anything else.
func unquote(v string) (s, prefix string, ok bool) {
	if len(v) > 0 && (v[0] == 'N' || v[0] == 'n') {
		prefix, v = v[:1], v[1:]
	}
	if len(v) < 2 || v[0] != '\'' || skipString(v, 0) != len(v) {
		return "", "", false
	}
	return strings.ReplaceAll(v[1:len(v)-1], "''", "'"), prefix, true
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// typedNull is a NULL variable as the NULL of its declared type, which a COALESCE or CASE of nothing else needs to have one; a type the engine does not cast to stays the bare NULL.
func typedNull(typ, textCast string, isText bool) string {
	if isText {
		return "CAST(NULL AS " + textCast + ")"
	}
	t := strings.TrimSpace(typ)
	switch strings.ToUpper(firstWord(strings.ReplaceAll(t, "(", " ("))) {
	case "BIT", "TINYINT", "SMALLINT", "INT", "BIGINT", "DECIMAL", "NUMERIC", "MONEY", "SMALLMONEY", "FLOAT", "REAL",
		"DATE", "TIME", "DATETIME", "DATETIME2", "SMALLDATETIME", "DATETIMEOFFSET", "UNIQUEIDENTIFIER", "BINARY", "VARBINARY":
		return "CAST(NULL AS " + t + ")"
	}
	return "NULL"
}

// declaredTyped is a bit, a whole number, a date or a time type, a decimal, a float or a money, which a variable's value is cast to as it is bound so that it is read as that type; the parser reads the cast of a whole literal as the literal, so a filter on a whole number is still pushed to the store as one.
func declaredTyped(typ string) bool {
	switch strings.ToUpper(firstWord(strings.ReplaceAll(strings.TrimSpace(typ), "(", " ("))) {
	case "BIT", "TINYINT", "SMALLINT", "INT", "BIGINT", "DATE", "TIME", "DATETIME", "DATETIME2", "SMALLDATETIME", "DATETIMEOFFSET", "DECIMAL", "NUMERIC", "FLOAT", "MONEY", "SMALLMONEY":
		return true
	}
	return false
}

// grouped is a bound value written so that the text around the variable cannot change how it reads: an expression or a negative number is put in parentheses.
func grouped(v string) string {
	if v == "" || atomic(v) {
		return v
	}
	return "(" + v + ")"
}

func atomic(v string) bool {
	if strings.EqualFold(v, "NULL") {
		return true
	}
	if _, _, ok := unquote(v); ok {
		return true
	}
	if len(v) > 2 && v[0] == '0' && (v[1] == 'x' || v[1] == 'X') {
		return strings.Trim(v[2:], "0123456789abcdefABCDEF") == ""
	}
	if _, err := strconv.ParseFloat(v, 64); err == nil && v[0] != '-' && v[0] != '+' && !strings.ContainsAny(v, "iInN") {
		return true
	}
	open := strings.IndexByte(v, '(')
	if open < 0 || v[len(v)-1] != ')' {
		return false
	}
	for _, c := range []byte(v[:open]) {
		if !isNamePart(c) && c != ' ' {
			return false
		}
	}
	depth := 0
	for i := open; i < len(v); {
		switch v[i] {
		case '\'':
			i = skipString(v, i)
			continue
		case '[':
			i = skipBracket(v, i)
			continue
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 && i != len(v)-1 {
				return false
			}
		}
		i++
	}
	return depth == 0
}

// SplitTopCommas cuts s at the commas outside parentheses, strings and [names].
func SplitTopCommas(s string) []string { return splitTopCommas(s) }

// CloseParen is the index of the parenthesis that closes the one at s[open], or -1; strings, [names] and comments do not count.
func CloseParen(s string, open int) int {
	depth := 0
	for i := open; i < len(s); {
		if j := SkipComment(s, i); j > i {
			i = j
			continue
		}
		switch s[i] {
		case '\'':
			i = skipString(s, i)
		case '[':
			i = skipBracket(s, i)
		case '(':
			depth++
			i++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
			i++
		default:
			i++
		}
	}
	return -1
}

// SplitValues cuts the list of a VALUES clause, (a, b), (c, d), into the text of each value of each row; ok is false for text that is not such a list.
func SplitValues(list string) ([][]string, bool) {
	var rows [][]string
	i := 0
	for {
		i = skipSpace(list, i)
		if i >= len(list) || list[i] != '(' {
			return nil, false
		}
		end := CloseParen(list, i)
		if end < 0 {
			return nil, false
		}
		var row []string
		for _, v := range splitTopCommas(list[i+1 : end]) {
			row = append(row, strings.TrimSpace(v))
		}
		rows = append(rows, row)
		i = skipSpace(list, end+1)
		if i >= len(list) || list[i] == ';' {
			return rows, true
		}
		if list[i] != ',' {
			return nil, false
		}
		i++
	}
}

func skipSpace(s string, i int) int {
	for i < len(s) {
		if j := SkipComment(s, i); j > i {
			i = j
		} else if isSpace(s[i]) {
			i++
		} else {
			break
		}
	}
	return i
}
