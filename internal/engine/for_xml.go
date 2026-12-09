// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
	"github.com/RSKGroup/haystak-tds-spi/tds/types"
)

// xmlAttr, xmlItem and xmlNode are the tree of a row of a FOR XML document: an element has attributes, then children that are text, text of values of the select list (separated by a space where both are atomic, as data() writes them), markup of a document of its own, or elements.
type xmlAttr struct{ name, value string }

type xmlItem struct {
	text   string
	atomic bool
	raw    bool
	node   *xmlNode
}

type xmlNode struct {
	name  string
	attrs []xmlAttr
	kids  []xmlItem
	isNil bool // an element made for a NULL under XSINIL, written empty with xsi:nil unless something else was put in it
}

const xsiDeclaration = "http://www.w3.org/2001/XMLSchema-instance"

func (n *xmlNode) attr(name string) bool {
	for _, a := range n.attrs {
		if a.name == name {
			return true
		}
	}
	return false
}

// write is the element as text; a node with no name is only its children.
func (n *xmlNode) write(sb *strings.Builder, prevAtomic *bool) {
	if n.name == "" {
		writeKids(sb, n.kids, prevAtomic)
		return
	}
	sb.WriteByte('<')
	sb.WriteString(n.name)
	for _, a := range n.attrs {
		sb.WriteByte(' ')
		sb.WriteString(a.name)
		sb.WriteString(`="`)
		sb.WriteString(xmlAttrText(a.value))
		sb.WriteByte('"')
	}
	if len(n.kids) == 0 {
		if n.isNil {
			sb.WriteString(` xsi:nil="true"`)
		}
		sb.WriteString("/>")
		return
	}
	sb.WriteByte('>')
	atomic := false
	writeKids(sb, n.kids, &atomic)
	sb.WriteString("</")
	sb.WriteString(n.name)
	sb.WriteByte('>')
}

func writeKids(sb *strings.Builder, kids []xmlItem, prevAtomic *bool) {
	for _, k := range kids {
		switch {
		case k.node != nil:
			k.node.write(sb, new(bool))
			*prevAtomic = false
		case k.raw:
			sb.WriteString(k.text)
			*prevAtomic = false
		case k.atomic:
			if *prevAtomic {
				sb.WriteByte(' ')
			}
			sb.WriteString(xmlContent(k.text))
			*prevAtomic = true
		default:
			sb.WriteString(xmlContent(k.text))
			*prevAtomic = false
		}
	}
}

// xmlContent is text as the content of an element: <, > and & by name, a carriage return and the other controls by number.
func xmlContent(s string) string {
	var sb strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			sb.WriteString("&amp;")
		case r == '<':
			sb.WriteString("&lt;")
		case r == '>':
			sb.WriteString("&gt;")
		case r < 0x20 && r != '\t' && r != '\n':
			fmt.Fprintf(&sb, "&#x%02X;", r)
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// xmlAttrText is text as the value of an attribute, which also spells a quote, a tab and a line feed.
func xmlAttrText(s string) string {
	var sb strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			sb.WriteString("&amp;")
		case r == '<':
			sb.WriteString("&lt;")
		case r == '>':
			sb.WriteString("&gt;")
		case r == '"':
			sb.WriteString("&quot;")
		case r < 0x20:
			fmt.Fprintf(&sb, "&#x%02X;", r)
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// xmlNameFault is the first character of s that an XML name cannot have there; ok is false for a name that is all right.
func xmlNameFault(s string) (rune, bool) {
	for i, r := range s {
		switch {
		case unicode.IsLetter(r), r == '_':
		case i > 0 && (unicode.IsDigit(r) || r == '.' || r == '-' || r == '·' || unicode.In(r, unicode.Mn, unicode.Mc)):
		default:
			return r, true
		}
	}
	return 0, false
}

func xmlNameError(what, name string) error {
	r, bad := xmlNameFault(name)
	if !bad {
		return nil
	}
	if r == ':' {
		prefix, _, _ := strings.Cut(name, ":")
		return &numberedError{6846, fmt.Sprintf("XML name space prefix '%s' declaration is missing for FOR XML %s '%s'.", prefix, strings.ToLower(what), name)}
	}
	return &numberedError{6850, fmt.Sprintf("%s '%s' contains an invalid XML identifier as required by FOR XML; '%c'(0x%04X) is the first character at fault.", what, name, r, r)}
}

// xmlColumnName is a column name as RAW and AUTO write it: a character an XML name cannot have is _xHHHH_.
func xmlColumnName(s string) string {
	var sb strings.Builder
	for i, r := range s {
		switch {
		case unicode.IsLetter(r), r == '_', r == ':':
			sb.WriteRune(r)
		case i > 0 && (unicode.IsDigit(r) || r == '.' || r == '-' || r == '·' || unicode.In(r, unicode.Mn, unicode.Mc)):
			sb.WriteRune(r)
		default:
			fmt.Fprintf(&sb, "_x%04X_", r)
		}
	}
	return sb.String()
}

// formatXML is the rows of a statement as the document FOR XML writes: one element per row (RAW, AUTO, PATH) under the root ROOT names.
func formatXML(f *tds.ForClause, src forSourceInfo, cols []catalog.Column, cells [][]forCell, isRaw, isCalc []bool) (string, error) {
	rowName := "row"
	switch {
	case f.Mode == "AUTO":
		rowName = xmlColumnName(src.name)
	case f.NameSet:
		rowName = f.Name
	}
	var build func(row []forCell) (*xmlNode, error)
	switch f.Mode {
	case "PATH":
		specs, err := xmlPathSpecs(cols)
		if err != nil {
			return "", err
		}
		build = func(row []forCell) (*xmlNode, error) { return buildPathRow(f, rowName, specs, row) }
	default:
		if err := rawSchema(f, cols, isRaw, isCalc); err != nil {
			return "", err
		}
		build = func(row []forCell) (*xmlNode, error) { return buildRawRow(f, rowName, row), nil }
	}
	dummy := make([]forCell, len(cols))
	for i := range dummy {
		dummy[i] = forCell{name: cols[i].Name}
	}
	if _, err := build(dummy); err != nil {
		return "", err
	}
	var sb strings.Builder
	atomic := false
	if f.RootSet {
		sb.WriteString("<" + f.Root)
		if f.XSINil {
			sb.WriteString(` xmlns:xsi="` + xsiDeclaration + `"`)
		}
		sb.WriteString(">")
	}
	for _, row := range cells {
		n, err := build(row)
		if err != nil {
			return "", err
		}
		if f.XSINil && !f.RootSet {
			declareXSI(n)
		}
		n.write(&sb, &atomic)
	}
	if f.RootSet {
		sb.WriteString("</" + f.Root + ">")
	}
	return sb.String(), nil
}

// declareXSI puts the declaration of the xsi prefix on the element of a row, or on each element of a row that has no element of its own.
func declareXSI(row *xmlNode) {
	decl := xmlAttr{"xmlns:xsi", xsiDeclaration}
	if row.name != "" {
		row.attrs = append([]xmlAttr{decl}, row.attrs...)
		return
	}
	for _, k := range row.kids {
		if k.node != nil {
			k.node.attrs = append([]xmlAttr{decl}, k.node.attrs...)
		}
	}
}

// rawSchema raises what SQL Server finds in the columns of a RAW or AUTO document before it reads a row: a column with no name (Msg 6809), a binary column with no BINARY BASE64 (Msg 6829 for RAW, 6831 for AUTO) and an attribute written twice (Msg 6810).
func rawSchema(f *tds.ForClause, cols []catalog.Column, isRaw, isCalc []bool) error {
	seen := map[string]bool{}
	for i, c := range cols {
		if c.Name == "" && !isRaw[i] {
			return &numberedError{6809, "Unnamed tables cannot be used as XML identifiers as well as unnamed columns cannot be used for attribute names. Name unnamed columns/tables using AS in the SELECT statement."}
		}
		if c.Type.Kind == types.Bytes && !f.BinaryBase64 {
			if f.Mode == "AUTO" && isCalc[i] {
				return &numberedError{6830, "FOR XML AUTO could not find the table owning the following column '" + c.Name + "' to create a URL address for it. Remove the column, or use the BINARY BASE64 mode, or create the URL directly using the 'dbobject/TABLE[@PK1=\"V1\"]/@COLUMN' syntax."}
			}
			if f.Mode == "AUTO" {
				return &numberedError{6831, "FOR XML AUTO requires primary keys to create references for '" + c.Name + "'. Select primary keys, or use BINARY BASE64 to obtain binary data in encoded form if no primary keys exist."}
			}
			return &numberedError{6829, "FOR XML EXPLICIT and RAW modes currently do not support addressing binary data as URLs in column '" + c.Name + "'. Remove the column, or use the BINARY BASE64 mode, or create the URL directly using the 'dbobject/TABLE[@PK1=\"V1\"]/@COLUMN' syntax."}
		}
		if !f.Elements {
			if seen[c.Name] {
				return &numberedError{6810, "Column name '" + c.Name + "' is repeated. The same attribute cannot be generated more than once on the same XML tag."}
			}
			seen[c.Name] = true
		}
	}
	return nil
}

// buildRawRow is the element of a row of RAW and AUTO: its values as attributes, or as elements under ELEMENTS; a document of its own is an element of the column's name either way.
func buildRawRow(f *tds.ForClause, rowName string, row []forCell) *xmlNode {
	n := &xmlNode{name: rowName}
	for _, c := range row {
		name := xmlColumnName(c.name)
		switch {
		case c.null && f.XSINil:
			n.kids = append(n.kids, xmlItem{node: &xmlNode{name: name, isNil: true}})
		case c.null:
		case c.raw:
			n.kids = append(n.kids, xmlItem{node: &xmlNode{name: name, kids: []xmlItem{{text: c.text, raw: true}}}})
		case f.Elements:
			n.kids = append(n.kids, xmlItem{node: &xmlNode{name: name, kids: []xmlItem{{text: c.text}}}})
		default:
			n.attrs = append(n.attrs, xmlAttr{name, c.text})
		}
	}
	return n
}

// pathSpec is where a column of FOR XML PATH writes: the elements it opens (the names of its path, one inside the other), and whether its value is an attribute of the last of them (or of the row), text of it, or atomic text, which data() writes.
type pathSpec struct {
	name   string
	elems  []string
	attr   string
	atomic bool
}

func xmlPathSpecs(cols []catalog.Column) ([]pathSpec, error) {
	specs := make([]pathSpec, len(cols))
	for i, c := range cols {
		spec := pathSpec{name: c.Name}
		name := c.Name
		if name == "" {
			specs[i] = spec
			continue
		}
		if strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.Contains(name, "//") {
			return nil, &numberedError{6849, "FOR XML PATH error in column '" + name + "' - '//' and leading and trailing '/' are not allowed in simple path expressions."}
		}
		parts := strings.Split(name, "/")
		last := parts[len(parts)-1]
		parts = parts[:len(parts)-1]
		switch {
		case strings.HasPrefix(last, "@"):
			if r, bad := xmlNameFault(last[1:]); bad || last == "@" {
				if last == "@" {
					r = '@'
				}
				return nil, &numberedError{6850, fmt.Sprintf("Column name '%s' contains an invalid XML identifier as required by FOR XML; '%c'(0x%04X) is the first character at fault.", name, r, r)}
			}
			spec.attr = last[1:]
		case last == "*" || last == "text()":
		case last == "data()":
			spec.atomic = true
		default:
			parts = append(parts, last)
		}
		for _, p := range parts {
			if err := xmlNameError("Column name", p); err != nil {
				if ne, ok := err.(*numberedError); ok && ne.number == 6850 {
					r, _ := xmlNameFault(p)
					return nil, &numberedError{6850, fmt.Sprintf("Column name '%s' contains an invalid XML identifier as required by FOR XML; '%c'(0x%04X) is the first character at fault.", name, r, r)}
				}
				return nil, err
			}
		}
		spec.elems = parts
		specs[i] = spec
	}
	return specs, nil
}

// buildPathRow is the element of a row of PATH. Each value goes to the elements its column's path names, which stay open for the columns after it that name the same path (so a/b, a/c are in one a, and a, a are one element), and a column that is not NULL is the only one written (a NULL is an element with xsi:nil under ELEMENTS XSINIL).
func buildPathRow(f *tds.ForClause, rowName string, specs []pathSpec, row []forCell) (*xmlNode, error) {
	root := &xmlNode{name: rowName}
	stack := []*xmlNode{root}
	for i, c := range row {
		sp := specs[i]
		nilElem := c.null && f.XSINil && sp.attr == "" && len(sp.elems) > 0
		if c.null && !nilElem {
			// A NULL writes nothing, but it still ends the elements of the columns before it that its path does not share.
			keep := 0
			for keep < len(sp.elems) && len(stack) > keep+1 && stack[keep+1].name == sp.elems[keep] {
				keep++
			}
			stack = stack[:keep+1]
			continue
		}
		for d, name := range sp.elems {
			if len(stack) > d+1 && stack[d+1].name == name {
				continue
			}
			stack = stack[:d+1]
			child := &xmlNode{name: name}
			stack[d].kids = append(stack[d].kids, xmlItem{node: child})
			stack = append(stack, child)
		}
		stack = stack[:len(sp.elems)+1]
		top := stack[len(stack)-1]
		switch {
		case nilElem:
			// Whatever else goes into the element later or went in before it, it is written empty with xsi:nil only if it has no content.
			top.isNil = true
		case sp.attr != "":
			if rowName == "" && len(sp.elems) == 0 {
				return nil, &numberedError{6864, "Row tag omission (empty row tag name) cannot be used with attribute-centric FOR XML serialization."}
			}
			if top.attr(sp.attr) {
				return nil, &numberedError{6810, "Column name '" + sp.name + "' is repeated. The same attribute cannot be generated more than once on the same XML tag."}
			}
			if len(top.kids) > 0 {
				return nil, &numberedError{6852, "Attribute-centric column '" + sp.name + "' must not come after a non-attribute-centric sibling in XML hierarchy in FOR XML PATH."}
			}
			top.attrs = append(top.attrs, xmlAttr{sp.attr, c.text})
		case c.raw:
			top.kids = append(top.kids, xmlItem{text: c.text, raw: true})
		default:
			top.kids = append(top.kids, xmlItem{text: c.text, atomic: sp.atomic})
		}
	}
	return root, nil
}
