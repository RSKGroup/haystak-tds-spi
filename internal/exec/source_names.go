// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// NameSource names the columns of a source that has a name of its own, a WITH name or a derived table, as SQL Server does: the names of its column list when it has one, else the names the query gives, and the errors for a list that does not fit the columns (Msg 8158, 8159, raised alone), a column with no name (Msg 8155, one for each) and a name given twice (Msg 8156, for the first).
func NameSource(cols []catalog.Column, names []string, owner string) ([]catalog.Column, error) {
	var errs orderErrors
	out := cols
	switch {
	case len(names) > len(cols):
		return nil, &sqlError{8159, "'" + owner + "' has fewer columns than were specified in the column list."}
	case len(names) > 0 && len(names) < len(cols):
		return nil, &sqlError{8158, "'" + owner + "' has more columns than were specified in the column list."}
	case len(names) > 0:
		out = make([]catalog.Column, len(cols))
		for i, c := range cols {
			c.Name = names[i]
			out[i] = c
		}
	default:
		for i, c := range cols {
			if c.Name == "" {
				errs.add(8155, "No column name was specified for column "+strconv.Itoa(i+1)+" of '"+owner+"'.")
			}
		}
	}
	if dup := firstRepeated(out); dup != "" {
		errs.add(8156, "The column '"+dup+"' was specified multiple times for '"+owner+"'.")
	}
	if err := errs.result(); err != nil {
		return nil, err
	}
	return out, nil
}

// firstRepeated is the spelling of the first column name that an earlier column already has, ignoring case.
func firstRepeated(cols []catalog.Column) string {
	seen := make(map[string]bool, len(cols))
	for _, c := range cols {
		n := c.Name
		if dot := strings.LastIndex(n, "."); dot >= 0 {
			n = n[dot+1:]
		}
		if n == "" {
			continue
		}
		k := strings.ToLower(n)
		if seen[k] {
			return n
		}
		seen[k] = true
	}
	return ""
}

// CheckArmCount is SQL Server's Msg 205 for the arms of a set operation, or a recursive WITH query and its anchor, that do not carry the same number of columns.
func CheckArmCount(want, got int) error {
	if want == got {
		return nil
	}
	return &sqlError{205, "All queries combined using a UNION, INTERSECT or EXCEPT operator must have an equal number of expressions in their target lists."}
}

// OneColumnError is Msg 116, for a sub-select of IN, ANY, SOME, ALL or a comparison that answers more or fewer than one column.
func OneColumnError() error {
	return &sqlError{116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."}
}
