// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// The one column a FOR JSON or FOR XML statement answers is named by SQL Server as these are, and the text of the document goes out in rows of forRowChars characters.
const (
	forJSONColumn = "JSON_F52E2B61-18A1-11d1-B105-00805F49916B"
	forXMLColumn  = "XML_F52E2B61-18A1-11d1-B105-00805F49916B"
	forRowChars   = 2033
)

// forCell is one value of a row of a FOR JSON or FOR XML document, with the name of its column.
type forCell struct {
	name string
	text string
	kind exec.ForKind
	null bool
	raw  bool // the text is a document of its own (a FOR JSON or FOR XML ... TYPE sub-select), which is written as it is
}

// runFor answers a query that ends in FOR JSON or FOR XML: the rows of the query as one document of nvarchar(max) text. The statement the client sent answers the text in rows of 2033 characters under the column name SQL Server gives; a sub-select answers one value, NULL where the query has no rows.
func runFor(ctx context.Context, b tds.Backend, q *tds.Query) (tds.Rows, error) {
	f := q.For
	if err := forStatic(q, f); err != nil {
		return nil, err
	}
	raw, computed := forItems(q, f)
	inner := *q
	inner.For = nil
	rs, err := runTop(ctx, b, &inner)
	if err != nil {
		return nil, err
	}
	cols, data, err := materialize(rs)
	if err != nil {
		return nil, err
	}
	isRaw, isCalc := make([]bool, len(cols)), make([]bool, len(cols))
	for j, c := range cols {
		isRaw[j], isCalc[j] = raw(j, c.Name), computed(j, c.Name)
	}
	cells := make([][]forCell, len(data))
	for i, row := range data {
		cells[i] = make([]forCell, len(cols))
		for j, c := range cols {
			var v any
			if j < len(row) {
				v = row[j]
			}
			cell := forCell{name: c.Name, null: v == nil, raw: isRaw[j]}
			if v != nil {
				cell.text, cell.kind = exec.ForCell(c.Type, v)
			}
			cells[i][j] = cell
		}
	}
	var doc string
	if f.XML {
		doc, err = formatXML(f, forSource(q), cols, cells, isRaw, isCalc)
	} else {
		doc, err = formatJSON(f, forSource(q), cols, cells)
	}
	if err != nil {
		return nil, err
	}
	top := ctx.Value(statementQueryKey{}) == q
	col := catalog.Column{Type: types.Type{Kind: types.String, MaxLen: -1, Name: "nvarchar", Nullable: true}}
	switch {
	case top && f.XML && f.Type:
		// the xml column TYPE asks for has no name
	case top && f.XML:
		col.Name = forXMLColumn
	case top:
		col.Name = forJSONColumn
	}
	var out [][]any
	switch {
	case len(data) == 0:
	case top:
		for _, part := range forChunks(doc) {
			out = append(out, []any{part})
		}
	default:
		out = [][]any{{doc}}
	}
	return exec.Apply([]catalog.Column{col}, out, &tds.Query{})
}

// forChunks is the text in pieces of forRowChars UTF-16 units, none cut between the two units of a character; an empty text is one empty piece.
func forChunks(s string) []string {
	units := utf16.Encode([]rune(s))
	if len(units) <= forRowChars {
		return []string{s}
	}
	var out []string
	for len(units) > 0 {
		n := min(forRowChars, len(units))
		if n < len(units) && units[n-1] >= 0xD800 && units[n-1] < 0xDC00 {
			n--
		}
		out = append(out, string(utf16.Decode(units[:n])))
		units = units[n:]
	}
	return out
}

// forSource is the name FOR XML AUTO gives its elements and whether the statement has a single source for AUTO: the alias of its table, or the table.
type forSourceInfo struct {
	name   string
	none   bool // no table at all
	joined bool // more than one source
}

func forSource(q *tds.Query) forSourceInfo {
	src := forSourceInfo{name: q.FromAlias}
	if src.name == "" {
		src.name = q.Written
	}
	if src.name == "" {
		src.name = q.Table
	}
	src.none = q.Table == "" && q.FromSub == nil
	src.joined = len(q.Joins) > 0 || q.Union != nil
	return src
}

// forStatic raises what SQL Server finds in the statement before it reads a row.
func forStatic(q *tds.Query, f *tds.ForClause) error {
	src := forSource(q)
	if f.Mode == "AUTO" {
		switch {
		case src.none && f.XML:
			return &numberedError{6800, "FOR XML AUTO requires at least one table for generating XML tags. Use FOR XML RAW or add a FROM clause with a table name."}
		case src.none:
			return &numberedError{13600, "FOR JSON AUTO requires at least one table for generating JSON objects. Use FOR JSON PATH or add a FROM clause with a table name."}
		case src.joined:
			kind := "JSON"
			if f.XML {
				kind = "XML"
			}
			return fmt.Errorf("FOR %s AUTO over more than one table is not supported", kind)
		}
	}
	if !f.XML {
		return nil
	}
	if f.NameSet && f.Name != "" {
		if err := xmlNameError("Row name", f.Name); err != nil {
			return err
		}
	}
	if f.RootSet {
		if err := xmlNameError("ROOT name", f.Root); err != nil {
			return err
		}
	}
	if f.Mode == "RAW" && f.NameSet && f.Name == "" && !f.Elements {
		return &numberedError{6864, "Row tag omission (empty row tag name) cannot be used with attribute-centric FOR XML serialization."}
	}
	return nil
}

// forItems says of each output column of a statement whether it carries a document of its own, written as it is in the document of the statement round it (the sub-selects that end in FOR JSON, with the array wrapper, of a FOR JSON, and those that end in FOR XML ... TYPE of a FOR XML), and whether it is computed, not a column of a table. A column is told by its place where the select list has no *, and by its name where it has one.
func forItems(q *tds.Query, f *tds.ForClause) (raw, computed func(i int, name string) bool) {
	own := func(it tds.SelectItem) bool {
		ve := it.Expr
		if ve == nil || ve.Kind != tds.ValSubquery || ve.Sub == nil || ve.Sub.For == nil {
			return false
		}
		sub := ve.Sub.For
		if f.XML {
			return sub.XML && sub.Type
		}
		return !sub.XML && !sub.WithoutArrayWrapper
	}
	rawName, calcName := map[string]bool{}, map[string]bool{}
	rawPlace, calcPlace := map[int]bool{}, map[int]bool{}
	star := false
	for i, it := range q.Select {
		if strings.HasSuffix(it.Column, "*") {
			star = true
		}
		if own(it) {
			rawPlace[i] = true
			rawName[strings.ToLower(it.Alias)] = true
		}
		if it.Column == "" {
			calcPlace[i] = true
			calcName[strings.ToLower(it.Alias)] = true
		}
	}
	tell := func(place map[int]bool, byName map[string]bool) func(i int, n string) bool {
		return func(i int, n string) bool {
			if star {
				return byName[strings.ToLower(n)]
			}
			return place[i]
		}
	}
	return tell(rawPlace, rawName), tell(calcPlace, calcName)
}
