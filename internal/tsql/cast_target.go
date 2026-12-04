// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package tsql

import (
	"math"
	"strconv"
	"strings"
)

// castTypes are the type names SQL Server 2022 reads in a CAST or CONVERT, and how many attributes in parentheses each takes: 0 none, 1 a length or scale (and MAX where the type has one), 2 a precision and scale.
var castTypes = map[string]int{
	"BIGINT": 0, "BIT": 0, "DATE": 0, "DATETIME": 0, "IMAGE": 0, "INT": 0, "INTEGER": 0, "MONEY": 0, "NTEXT": 0, "ROWVERSION": 0,
	"SMALLDATETIME": 0, "SMALLINT": 0, "SMALLMONEY": 0, "SQL_VARIANT": 0, "TEXT": 0, "TIMESTAMP": 0, "TINYINT": 0, "UNIQUEIDENTIFIER": 0,
	"XML": 0, "GEOGRAPHY": 0, "GEOMETRY": 0, "HIERARCHYID": 0,
	"BINARY": 1, "CHAR": 1, "CHARACTER": 1, "NCHAR": 1, "NVARCHAR": 1, "VARBINARY": 1, "VARCHAR": 1, "SYSNAME": 1, "FLOAT": 1, "REAL": 1,
	"TIME": 1, "DATETIME2": 1, "DATETIMEOFFSET": 1,
	"DECIMAL": 2, "DEC": 2, "NUMERIC": 2,
}

// canonicalTypes are the names SQL Server shows in an error for the spellings it reads as another type.
var canonicalTypes = map[string]string{"CHARACTER": "char", "INTEGER": "int"}

func hasMaxLength(name string) bool {
	switch name {
	case "VARCHAR", "NVARCHAR", "VARBINARY", "SYSNAME", "FLOAT", "REAL":
		return true
	}
	return false
}

// castTarget reads the type of a CAST, CONVERT or PARSE and holds the errors SQL Server finds in it once the statement has parsed: a name that is not a type (Msg 243), attributes the type does not take (Msg 291), a length or precision that is 0 (Msg 1001), too large (Msg 131, 2717) or a scale that is not (Msg 192, 1002); text in the parentheses that is not a whole number is Msg 102.
func (p *parser) castTarget() (string, int, error) {
	qualified := ""
	if p.peek().kind == tIdent && p.peekN(1).kind == tDot && (p.peekN(2).kind == tIdent || p.peekN(2).kind == tKeyword) {
		qualified = p.peek().text + "." + p.peekN(2).text
		if strings.EqualFold(p.peek().text, "sys") {
			qualified = ""
		}
		p.next()
		p.next()
	}
	at := p.pos
	if p.peek().isWord("DOUBLE") && p.peekN(1).isWord("PRECISION") {
		p.next()
		p.toks[p.pos] = token{kind: tIdent, text: "FLOAT"}
		at = p.pos
	}
	typ, n, err := p.castType()
	if err != nil {
		return typ, n, err
	}
	if qualified != "" {
		p.holdBindErr(&sqlError{243, "Type " + qualified + " is not a defined system type."})
		return typ, n, nil
	}
	return typ, n, p.checkTarget(at)
}

func (p *parser) checkTarget(at int) error {
	written := p.toks[at].text
	name := strings.ToUpper(written)
	if name == "DEC" {
		name = "DECIMAL"
	}
	attrs, known := castTypes[name]
	if !known {
		if p.castFn != "" {
			p.holdBindErr(&sqlError{10761, "Invalid data type " + written + " in function " + p.castFn + "."})
			return nil
		}
		p.holdBindErr(&sqlError{243, "Type " + written + " is not a defined system type."})
		return nil
	}
	end := p.pos
	if at+1 >= end || p.toks[at+1].kind != tLParen {
		return nil
	}
	var vals []int
	max := false
	i := at + 2
	for ; i < end; i++ {
		t := p.toks[i]
		switch {
		case t.kind == tNumber && !strings.ContainsAny(t.text, ".eExX") && wholeInt(t.text):
			v, _ := strconv.Atoi(t.text)
			vals = append(vals, v)
		case t.isWord("MAX") && len(vals) == 0:
			max = true
		default:
			return p.syntaxAt(i)
		}
		i++
		if i >= end {
			return p.syntaxAt(end)
		}
		if p.toks[i].kind == tRParen {
			break
		}
		if p.toks[i].kind != tComma || max || len(vals) == 2 {
			return p.syntaxAt(i)
		}
	}
	lower := strings.ToLower(name)
	if c, ok := canonicalTypes[name]; ok {
		lower = c
	}
	switch {
	case max && !hasMaxLength(name):
		err := p.syntaxAt(at).(*syntaxError)
		err.keyword = true // SQL Server names the type as a keyword here, as it does for CHAR(MAX)
		return err
	case attrs == 0 || (len(vals) == 2 && attrs == 1):
		if len(vals) == 2 && attrs == 1 && vals[1] > vals[0] {
			p.holdBindErr(&sqlError{192, "The scale must be less than or equal to the precision."})
		} else {
			p.holdBindErr(&sqlError{291, "CAST or CONVERT: invalid attributes specified for type '" + lower + "'"})
		}
	case len(vals) == 0:
	case attrs == 2:
		switch {
		case vals[0] == 0:
			p.holdBindErr(&sqlError{1001, "Line 1: Length or precision specification 0 is invalid."})
		case vals[0] > 38 && len(vals) == 2:
			p.holdBindErr(&sqlError{2717, "The size (" + strconv.Itoa(vals[0]) + ") given to the type '" + lower + "' exceeds the maximum allowed (38)."})
		case len(vals) == 2 && vals[1] > vals[0]:
			p.holdBindErr(&sqlError{192, "The scale must be less than or equal to the precision."})
		}
	case name == "TIME" || name == "DATETIME2" || name == "DATETIMEOFFSET":
		if vals[0] > 7 {
			p.holdBindErr(&sqlError{1002, "Line 1: Specified scale " + strconv.Itoa(vals[0]) + " is invalid."})
		}
	case name == "FLOAT" || name == "REAL" || name == "SYSNAME":
		if vals[0] == 0 {
			p.holdBindErr(&sqlError{1001, "Line 1: Length or precision specification 0 is invalid."})
		}
	default:
		limit, what := 8000, "type"
		if (name == "NCHAR" || name == "NVARCHAR") && vals[0] <= 8000 {
			limit, what = 4000, "convert specification"
		}
		switch {
		case vals[0] == 0:
			p.holdBindErr(&sqlError{1001, "Line 1: Length or precision specification 0 is invalid."})
		case vals[0] > limit:
			p.holdBindErr(&sqlError{131, "The size (" + strconv.Itoa(vals[0]) + ") given to the " + what + " '" + lower + "' exceeds the maximum allowed for any data type (" + strconv.Itoa(limit) + ")."})
		}
	}
	return nil
}

func wholeInt(s string) bool {
	n, err := strconv.ParseInt(s, 10, 64)
	return err == nil && n <= math.MaxInt32
}

// syntaxAt is the syntax error near the token at position i.
func (p *parser) syntaxAt(i int) error {
	was := p.pos
	p.pos = min(i, len(p.toks)-1)
	err := p.syntaxNear()
	p.pos = was
	return err
}
