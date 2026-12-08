// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/internal/exec"
)

// insertKind is where the values of an INSERT come from.
type insertKind int

const (
	fromValues insertKind = iota
	fromSelect
	fromExec
)

// listedName is the column a name of an insert's column list means: the last part of a dotted name, unquoted.
func listedName(c string) string {
	c = strings.TrimSpace(c)
	last, in := 0, byte(0)
	for i := 0; i < len(c); i++ {
		switch {
		case in != 0:
			if c[i] == in {
				in = 0
			}
		case c[i] == '[':
			in = ']'
		case c[i] == '"':
			in = '"'
		case c[i] == '.':
			last = i + 1
		}
	}
	return strings.Trim(c[last:], "[]\" ")
}

// columnAt is the position of the column a name gives, or -1.
func (t *tempTable) columnAt(name string) int {
	for i, c := range t.cols {
		if strings.EqualFold(c.Name, name) {
			return i
		}
	}
	return -1
}

// unknownNames is Msg 207 for each name of an insert's column list (as listedName gave them) that the table lacks.
func (t *tempTable) unknownNames(cols []string) []error {
	var errs []error
	for _, c := range cols {
		if t.columnAt(c) < 0 {
			errs = append(errs, &numberedError{207, "Invalid column name '" + c + "'."})
		}
	}
	return errs
}

// repeated is Msg 264 for the first column a list of names the table has gives twice, or nil.
func (t *tempTable) repeated(cols []string) error {
	for i, c := range cols {
		for _, d := range cols[:i] {
			if strings.EqualFold(c, d) {
				return &numberedError{264, "The column name '" + t.cols[t.columnAt(c)].Name + "' is specified more than once in the SET clause or column list of an INSERT. A column cannot be assigned more than one value in the same clause. Modify the clause to make sure that a column is updated only once. If this statement updates or inserts columns into a view, column aliasing can conceal the duplication in your code."}
			}
		}
	}
	return nil
}

// listErrors is what SQL Server finds wrong with the names of a column list once nothing else is: Msg 207 for each name the table lacks, else Msg 264 for a name twice.
func (t *tempTable) listErrors(cols []string) error {
	if errs := t.unknownNames(cols); len(errs) > 0 {
		return exec.ErrorList(errs)
	}
	return t.repeated(cols)
}

// identityColumn is the position of the identity column of the table, or -1.
func (t *tempTable) identityColumn() int {
	for _, k := range t.insertable() {
		if t.cols[k].Identity {
			return k
		}
	}
	return -1
}

// shape reads the number of values an INSERT gives against the table, as SQL Server does before it stores a row. With a column list the values must match it: Msg 109 or 110 for VALUES, 120 or 121 for a SELECT, 213 for EXEC. With none they go to the columns in table order, less the computed ones and, where there is one value too few, the identity column; Msg 213 for any other count and Msg 8101 for a value given the identity column. It gives the column list the rows are stored under (nil for the whole table in order).
func (t *tempTable) shape(cols []string, width int, kind insertKind) ([]string, error) {
	if len(cols) > 0 {
		switch {
		case width == len(cols):
			return cols, nil
		case kind == fromExec:
			return nil, errCount213()
		case width < len(cols) && kind == fromValues:
			return nil, &numberedError{109, "There are more columns in the INSERT statement than values specified in the VALUES clause. The number of values in the VALUES clause must match the number of columns specified in the INSERT statement."}
		case width > len(cols) && kind == fromValues:
			return nil, &numberedError{110, "There are fewer columns in the INSERT statement than values specified in the VALUES clause. The number of values in the VALUES clause must match the number of columns specified in the INSERT statement."}
		case width < len(cols):
			return nil, &numberedError{120, "The select list for the INSERT statement contains fewer items than the insert list. The number of SELECT values must match the number of INSERT columns."}
		}
		return nil, &numberedError{121, "The select list for the INSERT statement contains more items than the insert list. The number of SELECT values must match the number of INSERT columns."}
	}
	all := t.insertable()
	id := t.identityColumn()
	switch {
	case width == len(all) && id >= 0:
		return nil, &numberedError{8101, "An explicit value for the identity column in table '" + t.shownName() + "' can only be specified when a column list is used and IDENTITY_INSERT is ON."}
	case width == len(all):
		return nil, nil
	case id >= 0 && width == len(all)-1:
		return t.withoutIdentity(), nil
	}
	return nil, errCount213()
}

// shownName is the name of the table in a message: a table variable is @t, not the #@t it is kept under.
func (t *tempTable) shownName() string {
	if rest, ok := strings.CutPrefix(t.name, "#@"); ok {
		return "@" + rest
	}
	return t.name
}

// withoutIdentity is the names of the columns an insert with no list gives values to, less the identity column.
func (t *tempTable) withoutIdentity() []string {
	var out []string
	for _, k := range t.insertable() {
		if !t.cols[k].Identity {
			out = append(out, t.cols[k].Name)
		}
	}
	return out
}

func errCount213() error {
	return &numberedError{213, "Column name or number of supplied values does not match table definition."}
}

// sourceWidthError turns the refusal of a SELECT whose width is not the list's, which its own cast reads as 8158 or 8159 of the derived table it puts the SELECT in, into the number SQL Server gives an INSERT; any other error comes back as it was.
func sourceWidthError(err error, listed bool) error {
	if err == nil || !strings.HasPrefix(err.Error(), "'src' ") {
		return err
	}
	switch exec.NameErrorNumber(err) {
	case 8159:
		if listed {
			return &numberedError{120, "The select list for the INSERT statement contains fewer items than the insert list. The number of SELECT values must match the number of INSERT columns."}
		}
		return errCount213()
	case 8158:
		if listed {
			return &numberedError{121, "The select list for the INSERT statement contains more items than the insert list. The number of SELECT values must match the number of INSERT columns."}
		}
		return errCount213()
	}
	return err
}
