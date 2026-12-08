// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
)

// identityCall is the IDENTITY(type, seed, increment) that leads an item of the select list of a SELECT INTO, with the alias its column takes.
type identityCall struct {
	name       string // int, bigint, smallint, tinyint, decimal or numeric
	decl       string // the type as a CAST declares it
	prec       int    // the digits of a decimal or numeric
	seed, incr int64
	alias      string
}

// systemTypes are the names SQL Server knows as a data type.
var systemTypes = map[string]bool{
	"int": true, "bigint": true, "smallint": true, "tinyint": true, "decimal": true, "numeric": true, "float": true, "real": true, "money": true,
	"smallmoney": true, "bit": true, "datetime": true, "datetime2": true, "smalldatetime": true, "date": true, "time": true, "datetimeoffset": true,
	"char": true, "varchar": true, "nchar": true, "nvarchar": true, "text": true, "ntext": true, "binary": true, "varbinary": true, "image": true,
	"uniqueidentifier": true, "sql_variant": true, "xml": true, "timestamp": true, "rowversion": true, "geography": true, "geometry": true, "hierarchyid": true, "sysname": true,
}

// takeIdentity reads the IDENTITY call that leads an item of the select list of sql (`IDENTITY(...) AS c`, `IDENTITY(...) c` or `c = IDENTITY(...)`). It gives the statement with the call replaced by a constant of its type, so that the SELECT runs as a query, and what the call said; a statement with no such call comes back as it was with a nil call. table is the name the INTO gives.
func takeIdentity(sql, table string) (string, *identityCall, error) {
	p := newLx(sql)
	depth := make([]int, len(p.t))
	d := 0
	for i, t := range p.t {
		if t.kind == 'p' && t.text == ")" {
			d--
		}
		depth[i] = d
		if t.kind == 'p' && t.text == "(" {
			d++
		}
	}
	top := func(i int, words ...string) bool {
		if depth[i] != 0 || p.t[i].kind != 'w' {
			return false
		}
		for _, w := range words {
			if strings.EqualFold(p.t[i].text, w) {
				return true
			}
		}
		return false
	}
	start := -1
	for i := range p.t {
		if top(i, "SELECT") {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return sql, nil, nil
	}
	p.i = start
	if p.eat("DISTINCT") {
		start = p.i
	}
	if p.eat("TOP") {
		if p.isPunct(0, "(") {
			p.i = p.closing(p.i) + 1
		} else {
			p.i++
		}
		p.eat("PERCENT")
		if p.is(0, "WITH") && p.is(1, "TIES") {
			p.i += 2
		}
		start = p.i
	}
	var found *identityCall
	var from, to int
	item := start
	for i := start; i <= len(p.t); i++ {
		end := i == len(p.t) || top(i, "INTO", "FROM") || (depth[i] == 0 && p.t[i].kind == 'p' && p.t[i].text == ";")
		if !end && !(depth[i] == 0 && p.t[i].kind == 'p' && p.t[i].text == ",") {
			continue
		}
		p.i = item
		call, first, last, err := p.identityItem(i)
		if err != nil {
			return sql, nil, err
		}
		if call != nil {
			if found != nil {
				return sql, nil, &numberedError{8109, "Attempting to add multiple identity columns to table '" + table + "' using the SELECT INTO statement."}
			}
			found, from, to = call, p.t[first].at, p.t[last].end
		}
		item = i + 1
		if end {
			break
		}
	}
	if found == nil {
		return sql, nil, nil
	}
	for i := range p.t {
		if top(i, "UNION", "INTERSECT", "EXCEPT") {
			return sql, nil, &numberedError{1057, "The IDENTITY function cannot be used with a SELECT INTO statement containing a UNION, INTERSECT or EXCEPT operator."}
		}
	}
	return sql[:from] + "CAST(0 AS " + found.decl + ") AS [" + strings.ReplaceAll(found.alias, "]", "]]") + "]" + sql[to:], found, nil
}

// identityItem reads the select item that starts at the cursor and ends before token end: when it is an IDENTITY call, what it says and the first and last token it spans; otherwise a nil call.
func (p *lx) identityItem(end int) (call *identityCall, first, last int, err error) {
	first = p.i
	lead := ""
	if p.i+3 < end && (p.cur().kind == 'w' || p.cur().kind == 'q') && p.isPunct(1, "=") {
		lead = p.cur().text
		p.i += 2
	}
	if !p.is(0, "IDENTITY") || !p.isPunct(1, "(") {
		return nil, 0, 0, nil
	}
	p.i++
	closeAt := p.closing(p.i)
	if closeAt < 0 {
		return nil, 0, 0, p.syntax()
	}
	p.i++
	if p.cur().kind != 'w' && p.cur().kind != 'q' {
		return nil, 0, 0, p.syntax()
	}
	typeName := p.cur().text
	p.i++
	var args []string
	if p.isPunct(0, "(") {
		stop := p.closing(p.i)
		for p.i++; p.i < stop; p.i++ {
			if p.cur().kind == 'n' {
				args = append(args, p.cur().text)
			} else if !p.isPunct(0, ",") {
				return nil, 0, 0, p.syntax()
			}
		}
		p.i = stop + 1
	}
	var numbers [2]string
	given := 0
	for given < 2 && p.eatPunct(",") {
		sign := ""
		if p.isPunct(0, "-") || p.isPunct(0, "+") {
			sign = p.cur().text
			p.i++
		}
		if p.cur().kind != 'n' || strings.ContainsAny(p.cur().text, "eE") {
			return nil, 0, 0, p.syntax()
		}
		numbers[given] = sign + p.cur().text
		p.i++
		given++
		if given == 1 && !p.isPunct(0, ",") {
			return nil, 0, 0, p.syntax()
		}
	}
	if p.i != closeAt {
		return nil, 0, 0, p.syntax()
	}
	p.i = closeAt + 1
	last = closeAt
	switch {
	case lead != "":
		call = &identityCall{alias: lead}
	default:
		p.eat("AS")
		name, ok := p.ident()
		if !ok {
			return nil, 0, 0, p.syntax()
		}
		call, last = &identityCall{alias: name}, p.i-1
	}
	if err := call.read(typeName, args, numbers, given); err != nil {
		return nil, 0, 0, err
	}
	return call, first, last, nil
}

// read takes the type, the seed and the increment of the call as SQL Server does, each refusal under its own number.
func (c *identityCall) read(typeName string, args []string, numbers [2]string, given int) error {
	lower := strings.ToLower(typeName)
	var errs []error
	if !systemTypes[lower] {
		errs = append(errs, withState(243, "Type "+typeName+" is not a defined system type.", 3))
	}
	prec, scale := 18, 0
	if len(args) > 0 {
		prec, _ = strconv.Atoi(args[0])
	}
	if len(args) > 1 {
		scale, _ = strconv.Atoi(args[1])
	}
	switch {
	case lower == "int" || lower == "bigint" || lower == "smallint" || lower == "tinyint":
		c.name, c.decl = lower, lower
	case (lower == "decimal" || lower == "numeric") && scale == 0:
		c.name, c.prec, c.decl = lower, prec, lower+"("+strconv.Itoa(prec)+",0)"
	default:
		who, state := typeName, uint8(1)
		if systemTypes[lower] {
			who = lower
		}
		if lower == "rowversion" {
			who = "timestamp"
		}
		if lower == "float" || lower == "real" || lower == "money" || lower == "smallmoney" {
			who, state = c.alias, 2
		}
		errs = append(errs, withState(2749, "Identity column '"+who+"' must be of data type int, bigint, smallint, tinyint, or decimal or numeric with a scale of 0, unencrypted, and constrained to be nonnullable.", state))
	}
	if len(errs) > 0 {
		return exec.ErrorList(errs)
	}
	if given > 0 {
		seed, ok, fraction := parseInteger(numbers[0])
		if !ok || !c.holds(seed) {
			state := uint8(1)
			if fraction {
				state = 2
			}
			return withState(2752, "Identity column '"+c.alias+"' contains invalid SEED.", state)
		}
		c.seed = seed
	} else {
		c.seed = 1
	}
	c.incr = 1
	if given > 1 {
		incr, ok, fraction := parseInteger(numbers[1])
		if !ok || incr == 0 || !c.holds(incr) {
			state := uint8(1)
			switch {
			case fraction:
				state = 3
			case incr == 0:
				state = 2
			}
			return withState(2753, "Identity column '"+c.alias+"' contains invalid INCREMENT.", state)
		}
		c.incr = incr
	}
	return nil
}

// parseInteger reads a whole number written as SQL Server takes it (a trailing point is no fraction); fraction is whether the text has a fractional digit.
func parseInteger(s string) (n int64, ok, fraction bool) {
	whole, rest, _ := strings.Cut(s, ".")
	if rest != "" {
		return 0, false, true
	}
	n, err := strconv.ParseInt(whole, 10, 64)
	return n, err == nil, false
}

// holds is whether v is a value of the column's type.
func (c *identityCall) holds(v int64) bool {
	switch c.name {
	case "tinyint":
		return v >= 0 && v <= math.MaxUint8
	case "smallint":
		return v >= math.MinInt16 && v <= math.MaxInt16
	case "int":
		return v >= math.MinInt32 && v <= math.MaxInt32
	case "decimal", "numeric":
		limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(c.prec)), nil)
		limit.Sub(limit, big.NewInt(1))
		return new(big.Int).Abs(big.NewInt(v)).Cmp(limit) <= 0
	}
	return true
}

// number gives the identity value of each of n rows, the seed and then the increment on, and the value the next row takes; a value past the type is Msg 8115.
func (c *identityCall) number(n int) (vals []int64, next int64, err error) {
	v := new(big.Int).SetInt64(c.seed)
	step := big.NewInt(c.incr)
	for range n {
		if !v.IsInt64() || !c.holds(v.Int64()) {
			return nil, 0, &stateNumbered{numberedError{8115, "Arithmetic overflow error converting IDENTITY to data type " + c.typeName() + "."}, 1}
		}
		vals = append(vals, v.Int64())
		v.Add(v, step)
	}
	return vals, c.seed + int64(n)*c.incr, nil
}

// typeName is the name of the type in a message about its range, as the call wrote it.
func (c *identityCall) typeName() string { return c.name }
