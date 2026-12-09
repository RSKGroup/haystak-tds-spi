// Copyright 2026 RSKGroup, LLC.
// SPDX-License-Identifier: Apache-2.0

package exec

import (
	"errors"
	"strconv"
	"strings"

	"github.com/RSKGroup/haystak-tds-spi/tds/catalog"
)

// NameSource names the columns of a WITH name or a derived table as SQL Server does: the list when there is one, else the query's own names, with Msg 8155, 8156, 8158 and 8159.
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

// UnboundNameError is Msg 4104 for a column that goes by a qualifier no source has.
func UnboundNameError(name string) error {
	return &sqlError{4104, "The multi-part identifier \"" + name + "\" could not be bound."}
}

// OneColumnError is Msg 116, for a sub-select of IN, ANY, SOME, ALL or a comparison that answers more or fewer than one column.
func OneColumnError() error {
	return &sqlError{116, "Only one expression can be specified in the select list when the subquery is not introduced with EXISTS."}
}

// errSubqueryMany is Msg 512, for a sub-select used as a value that answers more than one row.
var errSubqueryMany error = &sqlError{512, "Subquery returned more than 1 value. This is not permitted when the subquery follows =, !=, <, <= , >, >= or when the subquery is used as an expression."}

// RecursionLimitError is Msg 530, for a recursive WITH query that runs past the levels OPTION (MAXRECURSION n) allows, which are 100 where the statement names none.
func RecursionLimitError(limit int) error {
	return &sqlError{530, "The statement terminated. The maximum recursion " + strconv.Itoa(limit) + " has been exhausted before statement completion."}
}

type rowsThenError struct{ err error }

func (e *rowsThenError) Error() string  { return e.err.Error() }
func (e *rowsThenError) Unwrap() error  { return e.err }
func (e *rowsThenError) SQLNumber() int { return errNumber(e.err) }

// AfterRows marks an error that SQL Server raises while it is sending rows, so the rows it sent before the error stay in the answer.
func AfterRows(err error) error { return &rowsThenError{err} }

// IsAfterRows says whether the error was marked by AfterRows.
func IsAfterRows(err error) bool {
	var r *rowsThenError
	return errors.As(err, &r)
}

// InvalidObjectError is Msg 208, for a table or a WITH name that is not there, which SQL Server names as the statement wrote it.
func InvalidObjectError(name string) error {
	if strings.HasPrefix(name, "@") {
		return UndeclaredVariableError(name)
	}
	return &sqlError{208, "Invalid object name '" + name + "'."}
}

// UndeclaredVariableError is Msg 1087, for a table variable that no DECLARE of the batch made.
func UndeclaredVariableError(name string) error {
	return &sqlError{1087, "Must declare the table variable \"" + name + "\"."}
}
