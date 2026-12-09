// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"fmt"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
	"github.com/RSKGroup/haystak-tds-spi/tds"
	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// formatJSON is the rows of a statement as the document FOR JSON writes: an array of one object per row (the objects alone with WITHOUT_ARRAY_WRAPPER, the array under a key with ROOT). Where PATH is the mode, a dot in a column name nests its value in the objects before it.
func formatJSON(f *tds.ForClause, _ forSourceInfo, cols []catalog.Column, cells [][]forCell) (string, error) {
	paths, err := jsonPaths(f, cols)
	if err != nil {
		return "", err
	}
	rows := make([]string, len(cells))
	for i, row := range cells {
		rows[i] = jsonRow(paths, row, f.IncludeNullValues)
	}
	doc := strings.Join(rows, ",")
	if !f.WithoutArrayWrapper {
		doc = "[" + doc + "]"
	}
	if f.RootSet {
		doc = "{" + jsonString(f.Root) + ":" + doc + "}"
	}
	return doc, nil
}

func jsonConflict(name string) error {
	return &numberedError{13601, "Property '" + name + "' cannot be generated in JSON output due to a conflict with another column name or alias. Use different names and aliases for each column in SELECT list."}
}

// jsonPaths is the keys each column is written under, from the root object of a row: the parts of its name between dots in PATH mode. A column with no name is Msg 13605, and one whose key is another's, or whose object another has left behind, Msg 13601.
func jsonPaths(f *tds.ForClause, cols []catalog.Column) ([][]string, error) {
	paths := make([][]string, len(cols))
	used := map[string]bool{} // each key written, whole path to it, an object or a value
	var open []string
	for i, c := range cols {
		if c.Name == "" {
			return nil, &numberedError{13605, "Column expressions and data sources without names or aliases cannot be formatted as JSON text using FOR JSON clause. Add alias to the unnamed column or table."}
		}
		segs := []string{c.Name}
		if f.Mode == "PATH" {
			if strings.HasPrefix(c.Name, ".") || strings.HasSuffix(c.Name, ".") || strings.Contains(c.Name, "..") {
				return nil, &numberedError{13603, "Property '" + c.Name + "' cannot be generated in JSON output due to invalid character in the column name or alias. Column name or alias that contains '..', starts or ends with '.' is not allowed in query that has FOR JSON clause."}
			}
			segs = strings.Split(c.Name, ".")
		}
		paths[i] = segs
		prefix := segs[:len(segs)-1]
		open = open[:commonPrefix(open, prefix)]
		for j := len(open); j < len(prefix); j++ {
			full := strings.Join(prefix[:j+1], "\x00")
			if used[full] {
				return nil, jsonConflict(c.Name)
			}
			used[full] = true
			open = append(open, prefix[j])
		}
		leaf := strings.Join(segs, "\x00")
		if used[leaf] {
			return nil, jsonConflict(c.Name)
		}
		used[leaf] = true
	}
	return paths, nil
}

func commonPrefix(a, b []string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

// jsonRow is the object of one row: a NULL is left out unless includeNull.
func jsonRow(paths [][]string, cells []forCell, includeNull bool) string {
	var sb strings.Builder
	sb.WriteByte('{')
	var open []string
	members := []int{0}
	member := func() {
		if members[len(members)-1] > 0 {
			sb.WriteByte(',')
		}
		members[len(members)-1]++
	}
	for i, cell := range cells {
		if cell.null && !includeNull {
			continue
		}
		prefix := paths[i][:len(paths[i])-1]
		keep := commonPrefix(open, prefix)
		for len(open) > keep {
			sb.WriteByte('}')
			open, members = open[:len(open)-1], members[:len(members)-1]
		}
		for _, name := range prefix[keep:] {
			member()
			sb.WriteString(jsonString(name))
			sb.WriteString(":{")
			open, members = append(open, name), append(members, 0)
		}
		member()
		sb.WriteString(jsonString(paths[i][len(paths[i])-1]))
		sb.WriteByte(':')
		sb.WriteString(jsonValue(cell))
	}
	for range open {
		sb.WriteByte('}')
	}
	sb.WriteByte('}')
	return sb.String()
}

func jsonValue(c forCell) string {
	switch {
	case c.null:
		return "null"
	case c.raw, c.kind == exec.ForNumber:
		return c.text
	case c.kind == exec.ForBool:
		if c.text == "1" {
			return "true"
		}
		return "false"
	}
	return jsonString(c.text)
}

// jsonString is s in quotes as SQL Server escapes it: a quote, a backslash and a slash with a backslash, the controls by name or as \u00xx.
func jsonString(s string) string {
	var sb strings.Builder
	sb.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			sb.WriteString(`\"`)
		case '\\':
			sb.WriteString(`\\`)
		case '/':
			sb.WriteString(`\/`)
		case '\b':
			sb.WriteString(`\b`)
		case '\f':
			sb.WriteString(`\f`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&sb, `\u%04x`, r)
			} else {
				sb.WriteRune(r)
			}
		}
	}
	sb.WriteByte('"')
	return sb.String()
}
